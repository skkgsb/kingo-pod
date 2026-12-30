package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
func (s searchLaptop) token() string {
	for _, e := range s.execEnv {
		if v, ok := strings.CutPrefix(e, search.TokenVar+"="); ok {
			return v
		}
	}
	return ""
}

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
	return &fakePodman{live: true,
		onRun: func(args []string) {
			if slices.Contains(args, apps.SearchContainer) {
				stop = fakeapps.Serve(t, apps.SearchPort, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/health" {
						w.WriteHeader(http.StatusNotFound)
					}
				}))
			}
		},
		onRm: func(name string) {
			if name == apps.SearchContainer {
				stop()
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
	if list := s.access(); len(list) != 1 {
		t.Errorf("the list after on: %v", list)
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
	if r := l.run("", "kpc", dir); r.code != 0 || f.called("run") != 0 || len(s.access()) != 1 {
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
	os.Remove(docs)

	// a folder goes: off the list at once; the last one stays
	if r := l.run("", "projects", "search", "remove", "~/elsewhere", dir); r.code == 0 ||
		!strings.Contains(r.err, "the agents of practice do not search ~/elsewhere. They search ~/projects/practice/documents and ~/papers") {
		t.Errorf("remove a folder that is not on the list: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "search", "remove", "~/papers", dir); r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice no longer search ~/papers. Its documents stay as they are.") {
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

	r = l.run("", "projects", "search", "off", dir)
	if r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice search no documents any more. Your documents stay as they are") || projects(t, l).Projects[0].Search != "off" {
		t.Fatalf("off: %d %q %q", r.code, r.out, r.err)
	}
	if list := s.access(); list == nil || len(list) != 0 {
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

	if r := l.run("", "projects", "remove", thesis, "--yes"); r.code != 0 {
		t.Fatalf("forget: %q", r.err)
	}
	if list := s.access(); len(list) != 1 || !opensOnly(s.opens(two), "shared papers", search.ID(shared)) || s.opens(one) != nil {
		t.Errorf("the list after a project went: %v", list)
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
	if list := s.access(); list == nil || len(list) != 0 {
		t.Errorf("the list after off: %v", list)
	}
}
