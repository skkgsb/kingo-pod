package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakeapps"
)

// searchLaptop is what the tests of the document search look at.
type searchLaptop struct {
	*laptop
	t *testing.T
}

const (
	searchUpNote   = "This project lets you search the student's documents: the MCP server documents"
	searchDownNote = "but the search did not start this time"
)

func (s searchLaptop) note(n string) bool { return strings.Contains(strings.Join(s.exec, " "), n) }

// token is the token the agent got at the last start; "" for none.
func (s searchLaptop) token() string { return envOf(s.execEnv)(search.TokenVar) }

// lookLine is the podman run line, up to what it mounts, of the container
// that kingo-pod starts for one look alone (apps.searchOnce).
func lookLine(more ...string) []string {
	return append([]string{"run", "--rm", "--pull", "never", "--label", "io.kp.search=1", "--network", "none", "--read-only", "--cap-drop", "all",
		"--security-opt", "no-new-privileges", "--entrypoint", "python"}, more...)
}

// asked is what a look asks for: the pairs after its script.
func asked(call []string) []string { return call[slices.Index(call, "-c")+2:] }

// access is kingo-pod's list for the search: for each token's SHA-256,
// the folders by their names; nil when there is no list.
func (s searchLaptop) access() map[string]map[string]string {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.places.SearchAccess(), "access.json"))
	if err != nil {
		return nil
	}
	var list struct {
		Tokens map[string]map[string]string `json:"tokens"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		s.t.Fatal(err)
	}
	return list.Tokens
}

// opens are the folders the list opens for token, by their names.
func (s searchLaptop) opens(token string) map[string]string {
	sum := sha256.Sum256([]byte(token))
	return s.access()[hex.EncodeToString(sum[:])]
}

// serveSearch is a Podman whose document search answers while its
// container is there.
func serveSearch(t *testing.T) *fakePodman {
	stop := func() {}
	serve := func(name string) {
		if name == apps.SearchContainer {
			stop = fakeapps.Serve(t, apps.SearchPort, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/health" {
					w.WriteHeader(http.StatusNotFound)
				}
			}))
		}
	}
	end := func(name string) {
		if name == apps.SearchContainer {
			stop()
			stop = func() {}
		}
	}
	return &fakePodman{live: true, onStart: serve, onStop: end, onRm: end,
		onRun: func(args []string) {
			if slices.Contains(args, apps.SearchContainer) {
				serve(apps.SearchContainer)
			}
		}}
}

// mounts are the folders of the last container made for the search, as
// "<folder>:/folders/<id>:ro".
func mounts(f *fakePodman) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, c := range f.calls {
		if c[0] != "run" || !slices.Contains(c, apps.SearchContainer) {
			continue
		}
		out = nil
		for i, a := range c {
			if a == "-v" && strings.Contains(c[i+1], ":/folders/") {
				out = append(out, c[i+1])
			}
		}
	}
	return out
}

// kp projects search on|off (plan 3, part B): the project's agents get the
// document search, one container for the laptop, with a token of the
// project's own; the sandbox opens its port, the agent calls its tools
// without a question and learns of the folders at its start. Without
// Podman the agent starts without it, and its note says so.
func TestProjectsSearch(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	docs := filepath.Join(dir, "documents")
	port := func() bool {
		return strings.Contains(read(t, profileFile(t, l, "kingo-claude-course-key")), strconv.Itoa(apps.SearchPort))
	}

	if r := l.run("", "kpc", dir); r.code != 0 || port() || s.note(searchUpNote) || s.note(searchDownNote) || s.token() != "" {
		t.Fatalf("without it: %d %q", r.code, r.err)
	}
	if _, err := os.Stat(l.places.SearchSecret()); err == nil || isDir(l.places.SearchAccess()) || isDir(docs) {
		t.Error("a laptop without the search has its files")
	}
	if r := l.run("", "projects", "search", "maybe", dir); r.code == 0 || !strings.Contains(r.err, "kp projects search takes on or off") {
		t.Errorf("maybe: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "search", "off", dir); r.code != 0 || !strings.Contains(r.out, "The agents of practice search no documents. Nothing changed.") || isDir(l.places.SearchAccess()) {
		t.Errorf("off, when it is off: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "projects", "search", "remove", "documents", dir); r.code == 0 || !strings.Contains(r.err, "the agents of practice search no documents. Nothing changed") {
		t.Errorf("remove, when it is off: %d %q", r.code, r.err)
	}

	r := l.run("", "projects", "search", "on", "~/projects/practice")
	if r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice search your documents in ~/projects/practice/documents from their next start: PDF, Word, PowerPoint, Excel, pictures, scans and text.\n") ||
		!strings.Contains(r.out, "One more folder, in the project or outside: kp projects search add <folder>") ||
		!strings.Contains(r.out, "goes to its model's provider") || !strings.Contains(r.out, "To turn it off again: kp projects search off") {
		t.Fatalf("on: %d %q %q", r.code, r.out, r.err)
	}
	if p := projects(t, l).Projects[0]; p.Search != "on" || len(p.SearchFolders) != 0 || !isDir(docs) {
		t.Errorf("on: %+v, the folder is there: %v", p, isDir(docs))
	}
	if fi, err := os.Stat(l.places.SearchSecret()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the secret: %v", err)
	}
	// the list of who may search what comes with the first start of the
	// search, once kingo-pod looked at its container
	if list := s.access(); list != nil || isDir(l.places.SearchAccess()) {
		t.Errorf("a list before any start: %v", list)
	}
	if r := l.run("", "projects", "search", "on", dir); !strings.Contains(r.out, "The agents of practice search your documents already, in ~/projects/practice/documents.") {
		t.Errorf("on again: %q", r.out)
	}
	if r := l.run("", "projects"); !strings.Contains(r.out, "document search") {
		t.Errorf("the list of projects does not say so: %q", r.out)
	}

	// without Podman: the agent starts without it, and knows
	if r := l.run("", "kpc", dir); r.code != 0 || port() || !s.note(searchDownNote) || s.note(searchUpNote) || s.token() != "" ||
		!strings.Contains(r.err, "! The document search for the agents runs in Podman, which is not on this laptop. Get it with sudo apt-get install -y podman. The agent starts without the document search.") {
		t.Errorf("without Podman: %d %q", r.code, r.err)
	}
	// a dry run writes nothing and starts nothing
	f := serveSearch(t)
	l.podman = f
	l.env["KINGO_DRY_RUN"] = "1"
	if r := l.run("", "kpc", dir); r.code != 0 || f.called("run") != 0 || s.access() != nil {
		t.Errorf("a dry run: %d %q %v", r.code, r.err, f.calls)
	}
	delete(l.env, "KINGO_DRY_RUN")

	// with Podman: its container, in a network with no way out, its port
	// only on 127.0.0.1, without capabilities, on a file system it can
	// only read, with the list and the project's folder to read
	if r := l.run("", "kpc", dir); r.code != 0 || !port() || !s.note(searchUpNote) || s.note(searchDownNote) ||
		!s.note("They search these folders: documents.") || !strings.Contains(r.err, "✓ The document search for the agents is running.") {
		t.Fatalf("with Podman: %d %q", r.code, r.err)
	}
	id := search.ID(docs)
	if f.called("network", "create", "--internal", "--label", "io.kp.search=1", apps.SearchContainer) != 1 ||
		f.called("run", "-d", "--name", apps.SearchContainer, "--label", "io.kp.search=1", "--network", apps.SearchContainer,
			"-p", "127.0.0.1:3301:8080", "--memory", "4g", "--memory-swap", "4g", "--cap-drop", "all", "--security-opt", "no-new-privileges",
			"--read-only", "--stop-timeout", "10", "-v", apps.SearchContainer+":/data", "-v", l.places.SearchAccess()+":/access:ro",
			"-v", docs+":/folders/"+id+":ro", "--label") != 1 {
		t.Errorf("its network and container: %v", f.calls)
	}
	// then kp asks the container which folder it got, and a container for
	// this look alone which one is at that place in the project, and
	// which the project's own folder is. The list of who may search what
	// was not there when the container started: it answered nobody before
	// that look
	if f.called(lookLine("-v", dir+":/projects/0:ro")...) != 1 || f.called("exec", apps.SearchContainer, "python", "-c") != 1 {
		t.Errorf("the look at its folders: %v", f.calls)
	}
	for _, c := range f.calls {
		if c[0] == "run" && slices.Contains(c, "--rm") && !slices.Equal(asked(c), []string{"/projects/0", "documents", "/projects/0", "."}) ||
			c[0] == "exec" && slices.Contains(c, "-c") && !slices.Equal(asked(c), []string{"/folders/" + id, "."}) {
			t.Errorf("the look asks for %q", asked(c))
		}
	}
	if !slices.Equal(f.openAtRun, []bool{false}) {
		t.Errorf("the list was there when the search's container started: %v", f.openAtRun)
	}
	first := s.token()
	if len(first) != 64 || !opensOnly(s.opens(first), "documents", id) || len(s.access()) != 1 {
		t.Errorf("the agent's token %q and the list %v", first, s.access())
	}
	cfg := agentDir(t, l, "claude")
	if mcp := read(t, filepath.Join(cfg, "kingo-mcp.json")); !strings.Contains(mcp, apps.SearchMCP()) || !strings.Contains(mcp, "${"+search.TokenVar+"}") || strings.Contains(mcp, first) {
		t.Errorf("Claude Code's servers: %s", mcp)
	}
	if allow := fmt.Sprint(readJSON(t, filepath.Join(cfg, "kingo-settings.json"))["permissions"]); !strings.Contains(allow, "mcp__documents") {
		t.Errorf("Claude Code asks before the search: %s", allow)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || f.called("run", "-d", "--name", apps.SearchContainer) != 1 || s.token() != first {
		t.Errorf("again: %d %q %v", r.code, r.err, f.calls)
	}

	// kp status: what the search read of the project's folders
	l.cwd = dir
	f.docs = fmt.Sprintf(`{%q: {"looked": true, "closed": {}, "read": 3, "waiting": 1, "unsupported": {".hwp": 2}, "errors": [["a.pdf", "no text"]], "pages": 40}}`, id)
	if r := l.run("", "status"); !strings.Contains(r.out, "Documents") ||
		!strings.Contains(r.out, "3 documents read, 1 not read yet, 2 of a kind it cannot read, 1 with a problem in ~/projects/practice/documents\n") {
		t.Errorf("status: %q %q", r.out, r.err)
	}
	f.docs = fmt.Sprintf(`{%q: {"looked": false, "closed": {}, "read": 1, "waiting": 0, "unsupported": {}, "errors": [], "pages": 2}}`, id)
	if r := l.run("", "status"); !strings.Contains(r.out, "1 document read in ~/projects/practice/documents · it is looking at them now\n") {
		t.Errorf("status, at its start: %q", r.out)
	}
	f.docs = fmt.Sprintf(`{%q: {"looked": true, "closed": {"": "cannot be opened"}, "read": 1, "waiting": 0, "unsupported": {}, "errors": [], "pages": 2}}`, id)
	if r := l.run("", "status"); !strings.Contains(r.out, "1 document read in ~/projects/practice/documents · 1 folder cannot be opened now\n") {
		t.Errorf("status, a folder that is shut: %q", r.out)
	}
	l.cwd = ""

	// one more folder, outside the project: the container is made anew,
	// with both
	papers := filepath.Join(l.places.Home, "papers")
	os.MkdirAll(papers, 0o755)
	r = l.run("", "projects", "search", "add", "~/papers", dir)
	if r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice search your documents in ~/projects/practice/documents and ~/papers from their next start") ||
		strings.Contains(r.out, "To turn it off again") {
		t.Fatalf("add: %d %q %q", r.code, r.out, r.err)
	}
	if got := projects(t, l).Projects[0].SearchFolders; !slices.Equal(got, []string{"documents", papers}) {
		t.Errorf("the project's folders: %q", got)
	}
	if got := s.opens(first); len(got) != 2 || got["papers"] != search.ID(papers) || got["documents"] != id {
		t.Errorf("the list after add, before any start: %v", got)
	}
	if r := l.run("", "projects", "search", "add", "~/papers", dir); r.code != 0 || !strings.Contains(r.out, "The agents of practice search ~/papers already.") {
		t.Errorf("add again: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note("They search these folders: documents, papers.") ||
		f.called("rm", "-f", "-t", "10", apps.SearchContainer) != 1 || f.called("run", "-d", "--name", apps.SearchContainer) != 2 {
		t.Errorf("after add: %d %q %v", r.code, r.err, f.calls)
	}
	want := []string{docs + ":/folders/" + id + ":ro", papers + ":/folders/" + search.ID(papers) + ":ro"}
	slices.Sort(want)
	if got := mounts(f); !slices.Equal(sorted(got), want) {
		t.Errorf("its folders: %q, want %q", got, want)
	}

	// folders the search does not take
	for want, said := range map[string]string{
		"~/nowhere":           "",
		"~":                   "",
		"~/projects":          "~/projects holds the project practice. Choose a folder in it or beside it",
		"~/projects/practice": "the project's own folder",
	} {
		r := l.run("", "projects", "search", "add", want, dir)
		if r.code == 0 || !strings.Contains(r.err, said) || !strings.Contains(r.err, "kp: ") {
			t.Errorf("add %s: %d %q", want, r.code, r.err)
		}
	}
	if got := projects(t, l).Projects[0].SearchFolders; len(got) != 2 {
		t.Errorf("a refused folder is on the list: %q", got)
	}

	// what an agent could do in its project: a link in the folder's place.
	// kingo-pod leaves it and the folder behind it alone, and says so
	os.Remove(docs)
	os.Symlink(papers, docs)
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "! The search of practice leaves out ~/projects/practice/documents: ") ||
		!strings.Contains(r.err, "kp projects search remove ~/projects/practice/documents ~/projects/practice") {
		t.Errorf("a link: %d %q", r.code, r.err)
	}
	if got := mounts(f); !slices.Equal(got, []string{papers + ":/folders/" + search.ID(papers) + ":ro"}) {
		t.Errorf("with a link, its folders: %q", got)
	}
	if fi, err := os.Lstat(docs); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("kingo-pod touched the link: %v", err)
	}
	// the line kingo-pod named takes the folder with the link off the
	// list, not the folder the link leads to
	if r := l.run("", "projects", "search", "remove", "~/projects/practice/documents", "~/projects/practice"); r.code != 0 ||
		!strings.Contains(r.out, "✓ The agents of practice no longer search ~/projects/practice/documents.") {
		t.Errorf("remove a folder that became a link: %d %q %q", r.code, r.out, r.err)
	}
	if got := projects(t, l).Projects[0].SearchFolders; !slices.Equal(got, []string{papers}) {
		t.Errorf("after that remove: %q", got)
	}
	// and a link in the project is no folder to add: the student would
	// give the agents the folder it leads to
	for _, want := range []string{"~/projects/practice/documents", "~/projects/practice/documents/2026"} {
		if r := l.run("", "projects", "search", "add", want, dir); r.code == 0 ||
			!strings.Contains(r.err, "the agents cannot use ~/projects/practice/documents: it is a link, or lies behind one, and kingo-pod follows no link here") {
			t.Errorf("add %s, a link in the project: %d %q", want, r.code, r.err)
		}
	}
	os.Remove(docs)
	os.MkdirAll(docs, 0o755)
	if r := l.run("", "projects", "search", "add", "~/projects/practice/documents", dir); r.code != 0 {
		t.Fatalf("add the folder again: %q", r.err)
	}

	// a folder goes: off the list at once; the last one stays
	if r := l.run("", "projects", "search", "remove", "~/elsewhere", dir); r.code == 0 ||
		!strings.Contains(r.err, "the agents of practice do not search ~/elsewhere. They search ~/papers and ~/projects/practice/documents") {
		t.Errorf("remove a folder that is not on the list: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "search", "remove", "~/papers", dir); r.code != 0 ||
		!strings.Contains(r.out, "✓ The agents of practice no longer search ~/papers. Its documents stay as they are. The search deletes what it noted of them when it runs next, unless another project searches the same folder.") {
		t.Errorf("remove: %d %q %q", r.code, r.out, r.err)
	}
	if got := s.opens(first); !opensOnly(got, "documents", id) || !isDir(papers) {
		t.Errorf("the list after remove: %v", got)
	}
	if r := l.run("", "projects", "search", "remove", "documents", dir); r.code == 0 ||
		!strings.Contains(r.err, "~/projects/practice/documents is the only folder the agents of practice search. To stop the search: kp projects search off") {
		t.Errorf("remove the last one: %d %q", r.code, r.err)
	}
	// the folder in the project is made again at the start
	if r := l.run("", "kpc", dir); r.code != 0 || !isDir(docs) || !slices.Equal(mounts(f), []string{docs + ":/folders/" + id + ":ro"}) {
		t.Errorf("after remove: %d %q %q", r.code, r.err, mounts(f))
	}

	// kp down stops it with the apps
	if r := l.run("", "down"); r.code != 0 || f.called("stop", "-t", "10", apps.SearchContainer) != 1 {
		t.Errorf("down: %d %q %v", r.code, r.err, f.calls)
	}
	// the next start starts that container again: like a new one, it
	// starts without the list, which comes back after the look
	looks := f.called("exec", apps.SearchContainer, "python", "-c")
	if r := l.run("", "kpc", dir); r.code != 0 || f.called("start", apps.SearchContainer) != 1 || !slices.Equal(f.openAtStart, []bool{false}) ||
		f.called("exec", apps.SearchContainer, "python", "-c") != looks+1 || s.opens(s.token()) == nil {
		t.Errorf("the start after down: %d %q, the list at its start %v, now %v", r.code, r.err, f.openAtStart, s.access())
	}

	// off in the last project that searched: the container and what it
	// noted go now
	r = l.run("", "projects", "search", "off", dir)
	if r.code != 0 || projects(t, l).Projects[0].Search != "off" ||
		!strings.Contains(r.out, "✓ The agents of practice search no documents any more. Your documents stay as they are. No project searches documents now, so kingo-pod deleted the search's container and what it noted of them.") ||
		f.called("volume", "rm", apps.SearchContainer) != 1 {
		t.Fatalf("off: %d %q %q %v", r.code, r.out, r.err, f.calls)
	}
	if list := s.access(); list != nil || isDir(l.places.SearchAccess()) {
		t.Errorf("the list after off: %v", list)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || port() || s.note(searchUpNote) || s.note(searchDownNote) || s.token() != "" || strings.Contains(r.err, "document search") {
		t.Errorf("off, and the agent still gets it: %d %q", r.code, r.err)
	}
	l.cwd = dir
	if r := l.run("", "status"); strings.Contains(r.out, "Documents") {
		t.Errorf("status, off: %q", r.out)
	}
}

// opensOnly reports whether m is exactly {name: id}.
func opensOnly(m map[string]string, name, id string) bool { return len(m) == 1 && m[name] == id }

func sorted(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)
	return s
}

// Two projects with the search: one container with the folders of both,
// each once; each project's agent has a token of its own, which opens only
// its folders. A project that is forgotten leaves the list.
func TestSearchOfTwoProjects(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	thesis := practice(t, l)
	admin := newProject(t, l, "admin")
	installed(t, l, "nono", "claude")
	shared := filepath.Join(l.places.Home, "shared papers")
	os.MkdirAll(shared, 0o755)
	f := serveSearch(t)
	l.podman = f
	for _, line := range [][]string{
		{"projects", "search", "on", thesis},
		{"projects", "search", "add", shared, thesis},
		{"projects", "search", "add", shared, admin}, // turns it on, with this folder alone
	} {
		if r := l.run("", line...); r.code != 0 {
			t.Fatalf("%v: %q", line, r.err)
		}
	}
	if p := projects(t, l).Projects; p[1].Search != "on" || !slices.Equal(p[1].SearchFolders, []string{shared}) {
		t.Errorf("add turns the search on: %+v", p[1])
	}
	if r := l.run("", "kpc", thesis); r.code != 0 {
		t.Fatal(r.err)
	}
	one := s.token()
	if r := l.run("", "kpc", admin); r.code != 0 || !s.note("They search these folders: shared papers.") {
		t.Fatalf("the second project: %d %q", r.code, r.err)
	}
	two := s.token()
	docs := filepath.Join(thesis, "documents")
	if one == two || len(s.access()) != 2 || len(s.opens(one)) != 2 || !opensOnly(s.opens(two), "shared papers", search.ID(shared)) || s.opens(one)["documents"] != search.ID(docs) {
		t.Errorf("tokens %q %q, the list %v", one, two, s.access())
	}
	// the same folders as at the first start: the container stays
	want := sorted([]string{docs + ":/folders/" + search.ID(docs) + ":ro", shared + ":/folders/" + search.ID(shared) + ":ro"})
	if got := mounts(f); !slices.Equal(sorted(got), want) || f.called("run", "-d", "--name", apps.SearchContainer) != 1 {
		t.Errorf("its folders: %q, want %q; made %d times", got, want, f.called("run", "-d", "--name", apps.SearchContainer))
	}

	// off in one of two: the search itself deletes what no project
	// searches any more, and stays for the other
	if r := l.run("", "projects", "search", "off", admin); r.code != 0 || f.called("volume", "rm") != 0 ||
		!strings.Contains(r.out, "The search deletes what it noted of them when it runs next, unless another project searches the same folder.") {
		t.Errorf("off in one of two: %d %q %q", r.code, r.out, r.err)
	}
	// on again: a new token, and the one of before opens nothing
	if r := l.run("", "projects", "search", "on", admin); r.code != 0 {
		t.Fatalf("on again: %q", r.err)
	}
	if r := l.run("", "kpc", admin); r.code != 0 || s.token() == two || len(s.token()) != 64 || s.opens(two) != nil ||
		!opensOnly(s.opens(s.token()), "shared papers", search.ID(shared)) {
		t.Errorf("after off and on: the token %q, before %q, the list %v", s.token(), two, s.access())
	}
	two = s.token()

	if r := l.run("", "projects", "remove", thesis, "--yes"); r.code != 0 {
		t.Fatalf("forget: %q", r.err)
	}
	if list := s.access(); len(list) != 1 || !opensOnly(s.opens(two), "shared papers", search.ID(shared)) || s.opens(one) != nil {
		t.Errorf("the list after a project went: %v", list)
	}
	// the last project with the search goes: so do the container and what
	// it noted of the documents
	if r := l.run("", "projects", "remove", admin, "--yes"); r.code != 0 || f.called("volume", "rm", apps.SearchContainer) != 1 ||
		s.access() != nil || isDir(l.places.SearchAccess()) || strings.Contains(r.err, "document search") {
		t.Errorf("forget the last project that searched: %d %q %q", r.code, r.out, r.err)
	}
}

// A course lets its agents search documents with [agents] search = true
// (plan 3, part B): its project has the search without kp projects. What
// the student chooses counts over it.
func TestCourseGivesSearch(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	srv := tlsServer(t, l)
	l.run(goodKey+"\n", "keys", "add", "course key")
	if r := l.run("", "course", "new", "~/courses/ai-mba-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	spec := filepath.Join(l.places.Home, "courses", "ai-mba-2027", course.SpecFile)
	data, err := os.ReadFile(spec)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(spec, append(data, "\n[agents]\nsearch = true\n"...), 0o644)
	srv.put("/ai-mba-2027.kp", buildCourse(t, l, "ai-mba-2027", "1.0.0", "First version.", "", nil))
	if r := l.run("", "install", l.tls.URL+"/ai-mba-2027.kp"); r.code != 0 {
		t.Fatalf("install: %s %s", r.out, r.err)
	}
	installed(t, l, "nono", "claude")
	dir := filepath.Join(l.places.Home, "ai-mba-2027")
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchDownNote) || !strings.Contains(r.err, "! The document search for the agents runs in Podman") || !isDir(filepath.Join(dir, "documents")) {
		t.Fatalf("the course's project: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects"); !strings.Contains(r.out, "document search") {
		t.Errorf("the list does not say that the course gives it: %q", r.out)
	}
	if r := l.run("", "projects", "search", "on", dir); !strings.Contains(r.out, "search your documents already") {
		t.Errorf("on: %q", r.out)
	}
	if r := l.run("", "projects", "search", "off", dir); r.code != 0 || !strings.Contains(r.out, "✓ The agents of ai-mba-2027 search no documents any more.") {
		t.Errorf("off: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || s.note(searchDownNote) || strings.Contains(r.err, "document search") {
		t.Errorf("off, and the agent still gets it: %d %q", r.code, r.err)
	}
	if list := s.access(); list != nil {
		t.Errorf("a list, though the search never started: %v", list)
	}
}

// Podman follows a link when it mounts a folder, some time after kp looked
// at the path. So kp asks the container which folders it got, at every
// start (apps.searchSame), and the container answers nobody before: the
// list of who may search what is away while it starts, and comes only
// after that look. One that got another folder is removed, and the agent
// starts without the search. A folder that was replaced since an earlier
// start gets the container made anew. (Code reviews of part B, 31 Dec
// 2026.)
func TestSearchGetsItsOwnFolders(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	docs := filepath.Join(dir, "documents")
	outside := filepath.Join(l.places.Home, "papers")
	os.MkdirAll(outside, 0o755)
	f := serveSearch(t)
	l.podman = f
	for _, line := range [][]string{{"projects", "search", "on", dir}, {"projects", "search", "add", outside, dir}} {
		if r := l.run("", line...); r.code != 0 {
			t.Fatalf("%v: %q", line, r.err)
		}
	}
	made := func() int { return f.called("run", "-d", "--name", apps.SearchContainer) }
	there := func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return slices.ContainsFunc(f.made, func(run []string) bool { return slices.Contains(run, apps.SearchContainer) })
	}

	// an agent's link was in the folder's place while Podman mounted it
	f.swapNext = true
	r := l.run("", "kpc", dir)
	if r.code != 0 || !s.note(searchDownNote) || s.note(searchUpNote) || s.token() != "" || there() || f.called("rm", "-f", "-t", "0", apps.SearchContainer) != 1 ||
		!strings.Contains(r.err, "! The document search for the agents did not start: the search's container got another folder in the place of "+docs+": the folder changed while the container started") ||
		!strings.Contains(r.err, "kingo-pod removed the container. Start the agent again. The agent starts without it.") {
		t.Fatalf("another folder in the container: %d %q %v", r.code, r.err, f.calls)
	}
	// it answered nobody: there was no list while it was there
	if s.access() != nil {
		t.Errorf("the list is there, though the container did not pass: %v", s.access())
	}
	// only the folder in the project is asked for: no agent writes on the
	// way to the one outside. And what the container may have noted under
	// that folder's ID goes
	for _, c := range f.calls {
		switch {
		case c[0] != "run" || !slices.Contains(c, "--rm"):
		case slices.Contains(c, apps.SearchContainer+":/data"):
			if c[len(c)-1] != search.ID(docs) || slices.Contains(c, search.ID(outside)) {
				t.Errorf("the indexes that go: %q", c[len(c)-2:])
			}
		case slices.ContainsFunc(c, func(a string) bool { return strings.Contains(a, outside) }) ||
			!slices.Equal(asked(c), []string{"/projects/0", "documents", "/projects/0", "."}):
			t.Errorf("the look: %q", c)
		}
	}
	if f.called(lookLine("-v", apps.SearchContainer+":/data")...) != 1 {
		t.Errorf("what it noted under the folder's ID stays: %v", f.calls)
	}
	// the next start finds the right folders, and opens the list
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || !there() || made() != 2 || len(s.opens(s.token())) != 2 {
		t.Fatalf("the start after it: %d %q %v", r.code, r.err, s.access())
	}
	// the folder was replaced by another while the container ran: anew, once
	f.searchWrong = true
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || !there() || made() != 3 {
		t.Errorf("a folder replaced since: %d %q, made %d times", r.code, r.err, made())
	}
	// and when the new one is wrong again, it goes
	f.searchWrong, f.swapNext = true, true
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchDownNote) || there() || made() != 4 {
		t.Errorf("wrong again: %d %q, made %d times", r.code, r.err, made())
	}
	// no container ever started with the list there
	if slices.Contains(f.openAtRun, true) || len(f.openAtRun) != 4 {
		t.Errorf("the list while the containers started: %v", f.openAtRun)
	}

	// Podman fails at the look: the container goes all the same, and the
	// list stays away
	f.lookFails = errors.New("exit status 125")
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchDownNote) || there() || made() != 5 || s.access() != nil ||
		!strings.Contains(r.err, "kingo-pod could not make sure that the search's container holds the right folders: podman exec "+apps.SearchContainer+" failed: exit status 125. kingo-pod removed the container. The agent starts without it.") {
		t.Errorf("a look that fails: %d %q, the list %v", r.code, r.err, s.access())
	}
	f.lookFails = nil

	// a kingo-pod that ended between the container's start and the look
	// (Ctrl-C, a closed terminal) leaves a container without the list. A
	// change to a project does not bring the list back; the next start
	// looks first, and then does
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || made() != 6 {
		t.Fatalf("up again: %d %q", r.code, r.err)
	}
	if err := search.Shut(l.places.SearchAccess()); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(l.places.Home, "more")
	os.MkdirAll(other, 0o755)
	if r := l.run("", "projects", "search", "add", other, dir); r.code != 0 || s.access() != nil {
		t.Errorf("add, while the list is away: %d %q, the list %v", r.code, r.err, s.access())
	}
	if r := l.run("", "projects", "search", "remove", other, dir); r.code != 0 || s.access() != nil {
		t.Errorf("remove, while the list is away: %d %q, the list %v", r.code, r.err, s.access())
	}
	looks := f.called("exec", apps.SearchContainer, "python", "-c")
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || made() != 6 || len(s.opens(s.token())) != 2 ||
		f.called("exec", apps.SearchContainer, "python", "-c") != looks+1 {
		t.Errorf("the start after a kingo-pod that ended early: %d %q, the list %v", r.code, r.err, s.access())
	}

	// a container that must be made anew, but its image cannot be got (a
	// new version, and no network): the one of before runs on, and a
	// search that runs keeps the list it read. So the list stays where
	// it is, and a change to a project still reaches the search
	if r := l.run("", "projects", "search", "add", other, dir); r.code != 0 || len(s.opens(s.token())) != 3 {
		t.Fatalf("add: %d %q, the list %v", r.code, r.err, s.access())
	}
	f.noImages, f.pullFails = true, errors.New("no network")
	removed, mine := f.called("rm", "-f"), s.token()
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchDownNote) || !there() || made() != 6 || f.called("rm", "-f") != removed ||
		len(s.opens(mine)) != 3 || !strings.Contains(r.err, "! The document search for the agents did not start: ") {
		t.Errorf("a start without the new image: %d %q, the list %v", r.code, r.err, s.access())
	}
	f.noImages, f.pullFails = false, nil
	if r := l.run("", "projects", "search", "remove", other, dir); r.code != 0 || len(s.opens(mine)) != 2 {
		t.Errorf("remove, with the container of before: %d %q, the list %v", r.code, r.err, s.access())
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || made() != 6 {
		t.Errorf("the start after it: %d %q", r.code, r.err)
	}

	// a project whose search went off without kp writing its list (here:
	// the list could not be written) loses its token at its next start;
	// it was the last, so the container and what it noted go then too
	token := s.token()
	os.Chmod(l.places.SearchAccess(), 0o555)
	if r := l.run("", "projects", "search", "off", dir); r.code == 0 || projects(t, l).Projects[0].Search != "off" || s.opens(token) == nil {
		t.Fatalf("off with a list that cannot be written: %d %q %q", r.code, r.out, r.err)
	}
	os.Chmod(l.places.SearchAccess(), 0o755)
	if r := l.run("", "kpc", dir); r.code != 0 || s.access() != nil || isDir(l.places.SearchAccess()) || there() ||
		f.called("volume", "rm", apps.SearchContainer) != 1 || strings.Contains(r.err, "document search") {
		t.Errorf("the start of a project whose search went off: %d %q %v", r.code, r.err, s.access())
	}
	if r := l.run("", "projects", "search", "off", dir); r.code != 0 || f.called("volume", "rm", apps.SearchContainer) != 1 ||
		!strings.Contains(r.out, "The agents of practice search no documents. Nothing changed.") {
		t.Errorf("off again: %d %q %q", r.code, r.out, r.err)
	}
	// a start that comes to the container only now, after another
	// kingo-pod turned the last project's search off, makes none
	a, _ := l.app()
	if _, err := (searchDoor{a, ""}).Folders(); err == nil || err.Error() != "no project searches documents any more" {
		t.Errorf("the folders for a start, with no project that searches: %v", err)
	}
}

// A further folder that a project's agents may change (kp projects
// folders) is a place where an agent can put a link, like the project
// itself: search add follows no link there, and the look after a start
// asks for a folder in it.
func TestSearchInAFolderAgentsChange(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	shared, private := filepath.Join(l.places.Home, "shared"), filepath.Join(l.places.Home, "private")
	os.MkdirAll(filepath.Join(shared, "papers"), 0o755)
	os.MkdirAll(private, 0o755)
	if err := os.Symlink(private, filepath.Join(shared, "link")); err != nil {
		t.Fatal(err)
	}
	f := serveSearch(t)
	l.podman = f
	// while the agents may only read it, a link in it is the student's
	if r := l.run("", "projects", "search", "add", "~/shared/link", dir); r.code != 0 {
		t.Fatalf("a link in a folder that no agent changes: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "search", "off", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	a, _ := l.app()
	list := projects(t, l)
	if err := a.addFolder(list, list.ByID(list.Projects[0].ID), "~/shared", true); err != nil {
		t.Fatal(err)
	}
	if r := l.run("", "projects", "search", "add", "~/shared/link", dir); r.code == 0 ||
		!strings.Contains(r.err, "the agents cannot use ~/shared/link: it is a link, or lies behind one, and kingo-pod follows no link here: an agent could have put it there to reach another folder. Give the path of the folder itself, without the link") {
		t.Errorf("a link in a folder that the agents change: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "search", "add", "~/shared/papers", dir); r.code != 0 {
		t.Fatalf("a folder in it: %d %q", r.code, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 {
		t.Fatalf("kpc: %d %q", r.code, r.err)
	}
	var looks [][]string
	for _, c := range f.calls {
		if c[0] == "run" && slices.Contains(c, "--rm") {
			looks = append(looks, c)
		}
	}
	if len(looks) != 1 || !slices.Contains(looks[0], shared+":/projects/0:ro") ||
		!slices.Equal(asked(looks[0]), []string{"/projects/0", "papers", "/projects/0", "."}) {
		t.Errorf("the look at a folder in a folder that the agents change: %q", looks)
	}
}

// Hermes writes in ~/hermes/<course>, outside every project: a link there
// may be its own, so search add follows none, and the look after a start
// asks for a folder there too.
func TestSearchInHermesFolder(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	hermes, private := l.places.Hermes("ai-mba"), filepath.Join(l.places.Home, "private")
	os.MkdirAll(filepath.Join(hermes, "reports"), 0o755)
	os.MkdirAll(private, 0o755)
	if err := os.Symlink(private, filepath.Join(hermes, "link")); err != nil {
		t.Fatal(err)
	}
	f := serveSearch(t)
	l.podman = f
	if r := l.run("", "projects", "search", "add", "~/hermes/ai-mba/link", dir); r.code == 0 ||
		!strings.Contains(r.err, "the agents cannot use ~/hermes/ai-mba/link: it is a link, or lies behind one") {
		t.Errorf("a link in Hermes' folder: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "search", "add", "~/hermes/ai-mba/reports", dir); r.code != 0 {
		t.Fatalf("a folder in it: %d %q", r.code, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 {
		t.Fatalf("kpc: %d %q", r.code, r.err)
	}
	if !slices.ContainsFunc(f.calls, func(c []string) bool {
		return c[0] == "run" && slices.Contains(c, "--rm") && slices.Contains(c, hermes+":/projects/0:ro") &&
			slices.Equal(asked(c), []string{"/projects/0", "reports", "/projects/0", "."})
	}) {
		t.Errorf("no look at a folder in Hermes' folder: %v", f.calls)
	}
}

// kp uninstall with keys and data promises that what the search noted of
// the documents goes. While Podman's machine stands still it cannot, and
// kp says so, with the line that deletes it.
func TestUninstallSaysWhenSearchNotesStay(t *testing.T) {
	const stays = "! What the document search noted of your documents stays in Podman, whose machine does not run. To delete it: podman machine start && podman rm -f kingo-pod-document-search && podman volume rm kingo-pod-document-search"
	l := setupLaptop(t)
	l.goos = "darwin"
	l.podman = &fakePodman{machines: `[{"Name":"podman-machine-default*","Default":true,"Running":false,"Memory":"4294967296"}]`}
	setup := func() {
		t.Helper()
		if r := l.run("", "setup"); r.code != 0 {
			t.Fatalf("setup: %d %q %q", r.code, r.out, r.err)
		}
	}
	// a laptop where no project ever searched has no notes
	setup()
	if r := l.run("", "uninstall", "--yes", "--keys-and-data"); r.code != 0 || strings.Contains(r.err, "document search") {
		t.Errorf("no search ever: %d %q", r.code, r.err)
	}
	// a search that started once leaves kingo-pod's folder for its list
	started := func() {
		t.Helper()
		setup()
		if err := search.Shut(l.places.SearchAccess()); err != nil {
			t.Fatal(err)
		}
	}
	// without data, the notes stay by design
	started()
	if r := l.run("", "uninstall", "--yes"); r.code != 0 || strings.Contains(r.err, "document search") {
		t.Errorf("without data: %d %q", r.code, r.err)
	}
	started()
	if r := l.run("", "uninstall", "--yes", "--keys-and-data"); r.code != 0 || !strings.Contains(r.err, stays) {
		t.Errorf("with data: %d %q %q", r.code, r.out, r.err)
	}
}

// On a Mac, macOS lets Podman open no cloud folder (part C, tried 31 Dec
// 2026): kp says so when the folder is added, by the link in the home
// folder too. Under Linux the files are there.
func TestSearchOfACloudFolder(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	drive := filepath.Join(l.places.Home, "Library", "CloudStorage", "OneDrive-School")
	os.MkdirAll(filepath.Join(drive, "Chair (교수)"), 0o755)
	if err := os.Symlink(drive, filepath.Join(l.places.Home, "OneDrive")); err != nil {
		t.Fatal(err)
	}
	icloud := filepath.Join(l.places.Home, "Library", "Mobile Documents", "com~apple~CloudDocs", "Papers")
	os.MkdirAll(icloud, 0o755)
	l.goos = "darwin"
	for want, short := range map[string]string{
		"~/OneDrive/Chair (교수)": "~/Library/CloudStorage/OneDrive-School/Chair (교수)",
		icloud:                  "~/Library/Mobile Documents/com~apple~CloudDocs/Papers",
	} {
		r := l.run("", "projects", "search", "add", want, dir)
		if r.code == 0 || !strings.Contains(r.err, "the agents cannot search "+short+": it is in a cloud folder, and macOS does not let Podman, where the search runs, open those. Copy the documents to ~/projects/practice/documents, or to another folder outside the cloud") {
			t.Errorf("%s on a Mac: %d %q %q", want, r.code, r.out, r.err)
		}
	}
	if p := projects(t, l).Projects[0]; p.Search == "on" || len(p.SearchFolders) != 0 {
		t.Errorf("a folder that was refused turned the search on: %+v", p)
	}
	// a project that is in the cloud itself, and so its folder documents
	l.goos = "linux"
	thesis := filepath.Join(drive, "thesis")
	if r := l.run("", "projects", "new", thesis); r.code != 0 {
		t.Fatalf("a project in the cloud: %q", r.err)
	}
	l.goos = "darwin"
	const cloud = ": it is in a cloud folder, and macOS does not let Podman, where the search runs, open those"
	const inThesis = "~/Library/CloudStorage/OneDrive-School/thesis/documents"
	if r := l.run("", "projects", "search", "on", thesis); r.code == 0 || !strings.Contains(r.err, "cannot let the agents search "+inThesis+cloud+". Give them a folder outside the cloud: kp projects search add <folder>") {
		t.Errorf("on in the cloud: %d %q %q", r.code, r.out, r.err)
	}
	os.MkdirAll(filepath.Join(thesis, "documents"), 0o755)
	if r := l.run("", "projects", "search", "add", filepath.Join(thesis, "documents"), thesis); r.code == 0 || !strings.Contains(r.err, inThesis+cloud+". Copy the documents to a folder outside the cloud, then add that one") {
		t.Errorf("its own folder: %d %q %q", r.code, r.out, r.err)
	}
	// Podman is not asked at all when nothing else is left to search
	l.goos = "linux"
	for _, line := range [][]string{{"projects", "search", "on", thesis}, {"projects", "search", "add", "~/OneDrive/Chair (교수)", dir}} {
		if r := l.run("", line...); r.code != 0 || strings.Contains(r.out+r.err, "cloud folder") {
			t.Errorf("%v under Linux: %d %q %q", line, r.code, r.out, r.err)
		}
	}
	l.goos = "darwin"
	f := serveSearch(t)
	l.podman = f
	installed(t, l, "nono", "claude")
	s := searchLaptop{l, t}
	if r := l.run("", "kpc", thesis); r.code != 0 || !s.note(searchDownNote) || f.called("run", "-d", "--name", apps.SearchContainer) != 0 ||
		!strings.Contains(r.err, "! The search of thesis leaves out "+inThesis+strings.Replace(cloud, "it is", "is", 1)+". To search another folder: kp projects search add <folder> ~/Library/CloudStorage/OneDrive-School/thesis\n") {
		t.Errorf("a start in the cloud: %d %q", r.code, r.err)
	}
}

// Podman makes no container when it may not open one of the folders, and
// the search's is the one of every project: it starts without that folder,
// and the start of its project says so. A container that runs so is kept;
// after kp down the folder is tried again.
func TestSearchWithoutAFolderPodmanMayNotOpen(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	f := serveSearch(t)
	l.podman = f
	docs := filepath.Join(dir, "documents")
	papers := filepath.Join(l.places.Home, "papers")
	deep := filepath.Join(papers, "deep")
	other := filepath.Join(l.places.Home, "projects", "other")
	os.MkdirAll(deep, 0o755)
	for _, line := range [][]string{{"projects", "new", other}, {"projects", "search", "on", other}, {"projects", "search", "on", dir},
		{"projects", "search", "add", papers, dir}, {"projects", "search", "add", deep, dir}} {
		if r := l.run("", line...); r.code != 0 {
			t.Fatalf("%v: %d %q", line, r.code, r.err)
		}
	}
	mount := func(dir string) string { return dir + ":/folders/" + search.ID(dir) + ":ro" }
	made := func() int { return f.called("run", "-d", "--name", apps.SearchContainer) }
	says := func(folder, why string) string {
		return "! The search of practice leaves out " + folder + ": " + why + ". Copy the documents to another folder. To try this one again: kp down, then start the agent. To take it off the list: kp projects search remove " + folder + " ~/projects/practice\n"
	}
	const why = "Podman, where the search runs, may not open it"

	// each is left out: Podman names one at a time
	f.shut = []string{papers, deep}
	r := l.run("", "kpc", dir)
	if r.code != 0 || !s.note(searchUpNote) || made() != 3 || !strings.Contains(r.err, says("~/papers", why)) || !strings.Contains(r.err, says("~/papers/deep", why)) {
		t.Fatalf("the first start: %d %q, made %d times", r.code, r.err, made())
	}
	want := sorted([]string{mount(docs), mount(filepath.Join(other, "documents"))})
	if got := sorted(mounts(f)); !slices.Equal(got, want) {
		t.Errorf("its folders: %q, want %q", got, want)
	}
	if slices.Contains(f.openAtRun, true) {
		t.Errorf("the list was there while the container started: %v", f.openAtRun)
	}
	// it runs on, and the project hears it again; the other one does not
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || made() != 3 || !strings.Contains(r.err, says("~/papers", why)) {
		t.Errorf("the second start: %d %q, made %d times", r.code, r.err, made())
	}
	if r := l.run("", "kpc", other); r.code != 0 || !s.note(searchUpNote) || made() != 3 || strings.Contains(r.err, "leaves out") {
		t.Errorf("the other project: %d %q, made %d times", r.code, r.err, made())
	}
	// one may be opened now: tried again after kp down
	f.shut = []string{papers}
	r = l.run("", "down")
	if r.code != 0 || !strings.Contains(r.out, "Start them again with: kp up\n  The document search for the agents stopped too. The next start of an agent that uses it starts it again.\n") {
		t.Errorf("down: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || made() != 5 || strings.Contains(r.err, says("~/papers/deep", why)) || !strings.Contains(r.err, says("~/papers", why)) {
		t.Errorf("after kp down: %d %q, made %d times", r.code, r.err, made())
	}
	if got := mounts(f); !slices.Contains(got, mount(deep)) || slices.Contains(got, mount(papers)) {
		t.Errorf("its folders after kp down: %q", got)
	}

	// none it may open: no search, and the agent starts without it
	f.shut = []string{docs, papers, deep, filepath.Join(other, "documents")}
	l.run("", "down")
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchDownNote) || s.access() != nil ||
		!strings.Contains(r.err, says("~/projects/practice/documents", why)) || !strings.Contains(r.err, "! The document search for the agents did not start: ") {
		t.Errorf("none: %d %q %v", r.code, r.err, s.access())
	}
	// a folder in a project is left out, and its look too; the look at the
	// others counts as ever: one that an agent swapped ends the start
	f.shut = []string{filepath.Join(other, "documents")}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || strings.Contains(r.err, "leaves out") {
		t.Errorf("another project's folder: %d %q", r.code, r.err)
	}
	var in, on []string
	for _, c := range f.calls {
		switch {
		case c[0] == "exec" && slices.Contains(c, apps.SearchContainer) && slices.Contains(c, "-c"):
			in = asked(c)
		case c[0] == "run" && slices.Contains(c, "--rm") && slices.Contains(c, "-c"):
			on = asked(c)
		}
	}
	if !slices.Equal(in, []string{"/folders/" + search.ID(docs), "."}) || !slices.Equal(on, []string{"/projects/0", "documents", "/projects/0", "."}) {
		t.Errorf("the look: %q %q", in, on)
	}
	l.run("", "down")
	f.shut, f.swapNext = []string{papers}, true
	r = l.run("", "kpc", dir)
	if r.code != 0 || !s.note(searchDownNote) || s.access() != nil || !strings.Contains(r.err, "got another folder in the place of ") || strings.Count(r.err, "leaves out ~/papers:") != 1 {
		t.Errorf("swapped, with one left out: %d %q %v", r.code, r.err, s.access())
	}
	f.shut = []string{papers}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) {
		t.Fatalf("after it: %d %q", r.code, r.err)
	}
	f.searchWrong = true // replaced since: made anew, and said once
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || strings.Count(r.err, "leaves out ~/papers:") != 1 {
		t.Errorf("replaced since, with one left out: %d %q", r.code, r.err)
	}

	// a path longer than what kp shows of Podman's words
	long := filepath.Join(l.places.Home, strings.Repeat("가", 60), strings.Repeat("나", 60), strings.Repeat("다", 60))
	os.MkdirAll(long, 0o755)
	if r := l.run("", "projects", "search", "add", long, dir); r.code != 0 {
		t.Fatalf("a long path: %q", r.err)
	}
	f.shut = []string{papers, long}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || strings.Count(r.err, "leaves out") != 2 {
		t.Errorf("a long path: %d %q", r.code, r.err)
	}
	l.run("", "down")

	// another error of Podman's is no folder's fault
	f.shut, f.runFails = nil, errors.New("exit status 125")
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchDownNote) || strings.Contains(r.err, "leaves out") {
		t.Errorf("another error: %d %q", r.code, r.err)
	}
}
