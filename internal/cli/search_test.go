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
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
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
	searchDownNote = "But the search did not start this time"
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

// accessList is kingo-pod's list for the search, as the search reads it.
type accessList struct {
	Tokens  map[string]map[string]string
	Outside *struct {
		search.Outside
		Keys []string
	}
}

// list is that list now; empty when there is none, as while kp looks at a
// search that just started. The service asks for it beside the test, and so
// it ends no test.
func (s searchLaptop) list() (list accessList) {
	s.t.Helper()
	data, err := os.ReadFile(filepath.Join(s.places.SearchAccess(), "access.json"))
	if errors.Is(err, os.ErrNotExist) {
		return list
	}
	if err == nil {
		err = json.Unmarshal(data, &list)
	}
	if err == nil && list.Outside != nil && list.Outside.Keys == nil {
		err = errors.New("no keys")
	}
	if err != nil {
		s.t.Errorf("the search cannot read its list: %v\n%s", err, data)
	}
	return list
}

// access are the folders by their names, for each token's SHA-256; nil when
// there is no list.
func (s searchLaptop) access() map[string]map[string]string {
	s.t.Helper()
	return s.list().Tokens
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

// in runs kp in the folder dir.
func (l *laptop) in(dir string, args ...string) result {
	l.t.Helper()
	return l.typed("", dir, args...)
}

// typed is in, with what the student types when kp asks.
func (l *laptop) typed(input, dir string, args ...string) result {
	l.t.Helper()
	was := l.cwd
	l.cwd = dir
	defer func() { l.cwd = was }()
	return l.run(input, args...)
}

// must is in, for a line that has to work.
func (l *laptop) must(dir string, args ...string) result {
	l.t.Helper()
	return l.mustType("", dir, args...)
}

// mustType is typed, for a line that has to work.
func (l *laptop) mustType(input, dir string, args ...string) result {
	l.t.Helper()
	r := l.typed(input, dir, args...)
	if r.code != 0 {
		l.t.Fatalf("kp %v: %d %q %q", args, r.code, r.out, r.err)
	}
	return r
}

// kp search (plan 3, part B; Frank, 2 Jan 2027: a list of folders): the
// project's agents get the document search, one container for the laptop,
// with a token of the project's own; the sandbox opens its port and the
// folders on the list, to read, the agent calls its tools without a question
// and learns of the folders at its start. Without Podman the agent starts
// without it, and its note says so.
func TestSearch(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	if r := l.run("", "search", "add", "~"); r.code == 0 || !strings.Contains(r.err, "you have no project yet. Type kpc: it makes your playground") {
		t.Errorf("without a project: %d %q", r.code, r.err)
	}
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	docs := filepath.Join(dir, "documents")
	profile := func() string { return read(t, profileFile(t, l, "kingo-claude-course-key")) }
	port := func() bool { return strings.Contains(profile(), strconv.Itoa(apps.SearchPort)) }

	if r := l.run("", "kpc", dir); r.code != 0 || port() || s.note(searchUpNote) || s.note(searchDownNote) || s.token() != "" {
		t.Fatalf("without it: %d %q", r.code, r.err)
	}
	if r := l.in(dir, "search"); r.code != 0 || r.out != "The agents of practice search no documents. To let them search a folder: kp search add ~/papers\n" {
		t.Errorf("the empty list: %d %q %q", r.code, r.out, r.err)
	}
	for _, c := range []struct {
		code int
		args []string
		says string
	}{
		{1, []string{"search", "maybe"}, `kp search takes add, remove or serve, not "maybe". To find something in your documents, ask your agent`},
		{2, []string{"search", "add"}, "kp search add needs a folder, for example: kp search add ~/papers"},
		{2, []string{"search", "remove"}, "kp search remove needs a folder of the list, for example: kp search remove ~/papers"},
		{1, []string{"search", "remove", "documents"}, "the agents of practice search no documents. Nothing changed"},
		{2, []string{"search", "add", "a", "b", "--via", "search.example.org/c"}, "--via goes with one folder. Take one line for each"},
		{2, []string{"search", "add", "~", "--via", "~/papers"}, "--via takes the other computer and its folder, for example: --via search.example.org/reports"},
		{2, []string{"projects", "search", "on", dir}, "this is kp search now, for example: kp search add ~/papers"},
	} {
		if r := l.in(dir, c.args...); r.code != c.code || !strings.Contains(r.err, c.says) {
			t.Errorf("kp %v: %d %q", c.args, r.code, r.err)
		}
	}
	if _, err := os.Stat(l.places.SearchSecret()); err == nil || isDir(l.places.SearchAccess()) || isDir(docs) {
		t.Error("a laptop without the search has its files")
	}

	// documents is the project's own, wherever the student is, and the
	// first folder brings what a student should know of the search
	home := filepath.Join(l.places.Home, "documents")
	os.MkdirAll(home, 0o755)
	r := l.in(l.places.Home, "search", "add", "documents")
	for _, says := range []string{"✓ kingo-pod made the folder documents in practice.\n", "✓ The agents of practice search ~/projects/practice/documents from their next start.\n",
		"The search runs on this laptop, in a container without the internet. ", "about 1.6 GB", "it reads PDF, Word, PowerPoint, Excel, pictures, scans and text.\n",
		"What they find goes to the provider of their model.\n"} {
		if r.code != 0 || !strings.Contains(r.out, says) {
			t.Fatalf("add documents lacks %q: %d %q %q", says, r.code, r.out, r.err)
		}
	}
	os.Remove(home)
	if p := projects(t, l).Projects[0]; p.Search != "on" || !slices.Equal(p.SearchFolders, []string{"documents"}) || !isDir(docs) {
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
	if r := l.in(dir, "search", "add", "documents"); r.code != 0 || r.out != "The agents of practice search ~/projects/practice/documents already.\n" {
		t.Errorf("add again: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.in(dir, "search"); r.code != 0 || r.out != "The agents of practice search here:\n  ~/projects/practice/documents   the search needs Podman\n" {
		t.Errorf("the list without Podman: %d %q %q", r.code, r.out, r.err)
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
	if r := l.in(dir, "search"); !strings.Contains(r.out, "  ~/projects/practice/documents   the search starts with the agent\n") {
		t.Errorf("the list before the first start: %q", r.out)
	}

	// with Podman: its container, in a network with no way out, its port
	// only on 127.0.0.1, without capabilities, on a file system it can
	// only read, with the list and the project's folder to read
	if r := l.run("", "kpc", dir); r.code != 0 || !port() || !s.note(searchUpNote) || s.note(searchDownNote) ||
		!s.note("They search these folders: documents (its files: "+docs+").") || !strings.Contains(r.err, "✓ The document search for the agents is running.") {
		t.Fatalf("with Podman: %d %q", r.code, r.err)
	}
	id := search.ID(docs)
	if f.called("network", "create", "--internal", "--label", "io.kp.search=1", apps.SearchContainer) != 1 ||
		f.called("run", "-d", "--name", apps.SearchContainer, "--label", "io.kp.search=1", "--network", apps.SearchContainer,
			"-p", "127.0.0.1:3301:8080", "--memory", "4g", "--memory-swap", "4g", "--cap-drop", "all", "--security-opt", "no-new-privileges",
			"--read-only", "--stop-timeout", "10", "-v", apps.SearchContainer+":/data", "-v", l.places.SearchAccess()+":/access:ro",
			"-v", l.places.SearchLine()+":/line", "-v", docs+":/folders/"+id+":ro", "--label") != 1 {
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
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || searches(f) != 1 || s.token() != first {
		t.Errorf("again: %d %q %v", r.code, r.err, f.calls)
	}

	// kp search: how far it is with each folder; kp status says more
	for _, c := range []struct{ docs, search, status string }{
		{`{%q: {"looked": true, "closed": {}, "read": 3, "waiting": 1, "unsupported": {".hwp": 2}, "errors": [["a.pdf", "no text"]], "pages": 40}}`,
			"3 of 4 documents read", "3 of 4 documents read, 2 of a kind it cannot read, 1 with a problem"},
		{`{%q: {"looked": true, "closed": {}, "read": 1, "waiting": 0, "unsupported": {}, "errors": [], "pages": 2}}`, "1 document", "1 document"},
		{`{%q: {"looked": true, "closed": {}, "read": 0, "waiting": 0, "unsupported": {}, "errors": [], "pages": 0}}`, "0 documents", "0 documents"},
		{`{%q: {"looked": false, "closed": {}, "read": 0, "waiting": 0, "unsupported": {}, "errors": [], "pages": 0}}`, "reads it now", "reads it now"},
		{`{%q: {"looked": true, "closed": {"": "cannot be opened"}, "read": 1, "waiting": 0, "unsupported": {}, "errors": [], "pages": 2}}`, "cannot be opened now", "cannot be opened now"},
		{`{"another": {}, "%.0s": {}}`, "waits for the agent's next start", "waits for the agent's next start"},
	} {
		f.docs = fmt.Sprintf(c.docs, id)
		if r := l.in(dir, "search"); r.out != "The agents of practice search here:\n  ~/projects/practice/documents   "+c.search+"\n" {
			t.Errorf("kp search, %s: %q %q", c.docs, r.out, r.err)
		}
		if r := l.in(dir, "status"); !strings.Contains(r.out, "Documents  ~/projects/practice/documents   "+c.status+"\n") {
			t.Errorf("kp status, %s: %q %q", c.docs, r.out, r.err)
		}
	}

	// one more folder, outside the project: the agent may read its files
	// too, and the container is made anew, with both
	papers := filepath.Join(l.places.Home, "papers")
	os.MkdirAll(papers, 0o755)
	r = l.must(dir, "search", "~/papers") // the short line, without add
	if r.out != "✓ The agents of practice search ~/papers from their next start.\n  What they find goes to the provider of their model.\n" {
		t.Errorf("one more: %q %q", r.out, r.err)
	}
	if got := projects(t, l).Projects[0].SearchFolders; !slices.Equal(got, []string{"documents", papers}) {
		t.Errorf("the project's folders: %q", got)
	}
	if got := s.opens(first); len(got) != 2 || got["papers"] != search.ID(papers) || got["documents"] != id {
		t.Errorf("the list after add, before any start: %v", got)
	}
	f.docs = fmt.Sprintf(`{%q: {"looked": true, "read": 3}, %q: {"looked": false, "closed": {"": "it is not there"}}}`, id, search.ID(papers))
	if r := l.in(dir, "search"); r.out != "The agents of practice search here:\n  ~/projects/practice/documents   3 documents\n  ~/papers                        waits for the agent's next start\n" {
		t.Errorf("the list, before the container has the folder: %q", r.out)
	}
	if os.Rename(papers, papers+"-old"); !strings.Contains(l.in(dir, "search").out, "  ~/papers                        cannot be opened now\n") {
		t.Errorf("the list, without the folder: %q", l.in(dir, "search").out)
	}
	os.Rename(papers+"-old", papers)
	if r := l.in(dir, "search", "add", "~/papers"); r.code != 0 || r.out != "The agents of practice search ~/papers already.\n" {
		t.Errorf("add again: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note("They search these folders: documents (its files: "+docs+"), papers (its files: "+papers+").") ||
		f.called("rm", "-f", "-t", "10", apps.SearchContainer) != 1 || searches(f) != 2 {
		t.Errorf("after add: %d %q %v", r.code, r.err, f.calls)
	}
	if opens := fmt.Sprint(readJSON(t, profileFile(t, l, "kingo-claude-course-key"))["filesystem"].(map[string]any)["read"]); !strings.Contains(opens, papers) || strings.Contains(opens, docs) {
		t.Errorf("the folders the agent may read: %s", opens)
	}
	if opens := fmt.Sprint(readJSON(t, profileFile(t, l, "kingo-claude-course-key"))["filesystem"].(map[string]any)["allow"]); strings.Contains(opens, papers) {
		t.Errorf("the agent may change a folder it searches: %s", opens)
	}
	want := []string{docs + ":/folders/" + id + ":ro", papers + ":/folders/" + search.ID(papers) + ":ro"}
	slices.Sort(want)
	if got := mounts(f); !slices.Equal(sorted(got), want) {
		t.Errorf("its folders: %q, want %q", got, want)
	}
	if r := l.in(dir, "search"); !strings.Contains(r.out, "  ~/papers                        cannot be opened now\n") {
		t.Errorf("the list, once the container has the folder: %q", r.out)
	}

	// folders the search does not take
	for want, said := range map[string]string{
		"~/nowhere":           "",
		"~":                   "",
		"~/projects":          "~/projects holds the project practice. Choose a folder in it or beside it",
		"~/projects/practice": "the project's own folder",
		"~/.ssh":              "",
	} {
		r := l.in(dir, "search", "add", want)
		if r.code == 0 || !strings.Contains(r.err, said) || !strings.Contains(r.err, "kp: ") {
			t.Errorf("add %s: %d %q", want, r.code, r.err)
		}
	}
	// one that does not do, among others: nothing changes
	more := filepath.Join(l.places.Home, "more")
	os.MkdirAll(more, 0o755)
	if r := l.in(dir, "search", "add", "~/more", "~/nowhere"); r.code == 0 {
		t.Errorf("add two, one of them not there: %q", r.out)
	}
	if got := projects(t, l).Projects[0].SearchFolders; len(got) != 2 {
		t.Errorf("a refused folder is on the list: %q", got)
	}

	// what an agent could do in its project: a link in the folder's place.
	// kingo-pod leaves it and the folder behind it alone, and says so
	os.Remove(docs)
	os.Symlink(papers, docs)
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "! The search of practice leaves out ~/projects/practice/documents: ") ||
		!strings.Contains(r.err, "To take it off the list: kp search remove ~/projects/practice/documents\n") {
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
	if r := l.in(dir, "search", "remove", "~/projects/practice/documents"); r.code != 0 ||
		!strings.Contains(r.out, "✓ The agents of practice no longer search ~/projects/practice/documents. The folder stays as it is.\n") {
		t.Errorf("remove a folder that became a link: %d %q %q", r.code, r.out, r.err)
	}
	if got := projects(t, l).Projects[0].SearchFolders; !slices.Equal(got, []string{papers}) {
		t.Errorf("after that remove: %q", got)
	}
	// and a link in the project is no folder to add: the student would
	// give the agents the folder it leads to
	for _, want := range []string{"~/projects/practice/documents", "~/projects/practice/documents/2026", "./documents"} {
		if r := l.in(dir, "search", "add", want); r.code == 0 || !strings.Contains(r.err, "/projects/practice/documents"+isALink) {
			t.Errorf("add %s, a link in the project: %d %q", want, r.code, r.err)
		}
	}
	// by its name alone it is the project's own folder, which a link is not
	if r := l.in(dir, "search", "add", "documents"); r.code == 0 || !strings.Contains(r.err, "the agents cannot search ~/projects/practice/documents: ") {
		t.Errorf("add documents, a link: %d %q", r.code, r.err)
	}
	os.Remove(docs)
	os.MkdirAll(docs, 0o755)
	l.must(dir, "search", "add", "~/projects/practice/documents")

	// a folder goes: off the list at once
	if r := l.in(dir, "search", "remove", "~/elsewhere"); r.code == 0 ||
		!strings.Contains(r.err, "the agents of practice do not search ~/elsewhere. They search ~/papers and ~/projects/practice/documents") {
		t.Errorf("remove a folder that is not on the list: %d %q", r.code, r.err)
	}
	if r := l.in(l.places.Home, "search", "remove", "papers"); r.code != 0 || r.out != "✓ The agents of practice no longer search ~/papers. The folder stays as it is.\n"+
		"  The search deletes what it noted of the documents when it runs next, unless it searches the same folder for somebody else.\n" {
		t.Errorf("remove: %d %q %q", r.code, r.out, r.err)
	}
	if got := s.opens(first); !opensOnly(got, "documents", id) || !isDir(papers) {
		t.Errorf("the list after remove: %v", got)
	}
	// the folder in the project is made again at the start
	os.Remove(docs)
	if r := l.run("", "kpc", dir); r.code != 0 || !isDir(docs) || !slices.Equal(mounts(f), []string{docs + ":/folders/" + id + ":ro"}) ||
		strings.Contains(fmt.Sprint(readJSON(t, profileFile(t, l, "kingo-claude-course-key"))["filesystem"]), papers) {
		t.Errorf("after remove: %d %q %q", r.code, r.err, mounts(f))
	}

	// a folder in another one of the list
	drafts := filepath.Join(docs, "drafts")
	os.MkdirAll(drafts, 0o755)
	l.must(dir, "search", "add", drafts)
	if r := l.in(dir, "search", "remove", drafts); r.code != 0 || !strings.HasPrefix(r.out, "! The agents of practice still search ~/projects/practice/documents/drafts, because ~/projects/practice/documents holds it. To end that too: kp search remove ~/projects/practice/documents\n") {
		t.Errorf("remove a folder in another one: %d %q %q", r.code, r.out, r.err)
	}
	// two in others, one of them in two: one line ends it all
	old, notes := filepath.Join(drafts, "old"), filepath.Join(docs, "notes")
	mkdirs(t, old, notes)
	l.must(dir, "search", "add", notes, old, drafts, filepath.Join(l.places.Home, "papers"))
	if r := l.in(dir, "search", "remove", notes, old); r.code != 0 || !strings.HasPrefix(r.out, "! The agents of practice still search ~/projects/practice/documents/notes and ~/projects/practice/documents/drafts/old, because ~/projects/practice/documents and ~/projects/practice/documents/drafts hold them. To end that too: kp search remove ~/projects/practice/documents ~/projects/practice/documents/drafts\n") {
		t.Errorf("remove a folder in two others: %d %q %q", r.code, r.out, r.err)
	}
	l.must(dir, "search", "remove", "~/papers", drafts)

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

	// the last folder of the last project that searched: the container
	// and what it noted go now
	r = l.in(dir, "search", "remove", "documents")
	if r.code != 0 || projects(t, l).Projects[0].Search != "off" || r.out != "✓ The agents of practice no longer search ~/projects/practice/documents. The folder stays as it is.\n"+
		"  Their list is empty now.\n  This laptop searches for no project now, so kingo-pod deleted the search's container and what it noted of your documents.\n" ||
		f.called("volume", "rm", apps.SearchContainer) != 1 || !isDir(docs) {
		t.Fatalf("the last one: %d %q %q %v", r.code, r.out, r.err, f.calls)
	}
	if list := s.access(); list != nil || isDir(l.places.SearchAccess()) {
		t.Errorf("the list after it: %v", list)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || port() || s.note(searchUpNote) || s.note(searchDownNote) || s.token() != "" || strings.Contains(r.err, "document search") {
		t.Errorf("no folder, and the agent still gets it: %d %q", r.code, r.err)
	}
	if r := l.in(dir, "status"); strings.Contains(r.out, "Documents") {
		t.Errorf("status, without a folder: %q", r.out)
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
	// outside a project's folder, kp asks which one is meant; without a
	// terminal it takes the one used last, and names it
	if r := l.run("", "search"); !strings.HasPrefix(r.out, "The agents of admin search no documents.") {
		t.Errorf("the project used last: %d %q %q", r.code, r.out, r.err)
	}
	if r, saw := l.answering(l.places.Home, []string{"practice", "esc"}, "search"); !strings.Contains(saw[0], "The search of which project?") || !strings.Contains(saw[0], "admin") || !strings.Contains(saw[1], "practice") {
		t.Errorf("which project: %d %q %q", r.code, r.err, saw)
	}
	l.must(thesis, "search", "add", "documents", shared)
	if r := l.must(admin, "search", "add", shared); !strings.Contains(r.out, "✓ The agents of admin search ~/shared papers from their next start.\n  The search runs on this laptop") {
		t.Errorf("the first folder of the second project: %q", r.out)
	}
	if p := projects(t, l).Projects; !slices.Equal(p[0].SearchFolders, []string{"documents", shared}) || p[1].Search != "on" || !slices.Equal(p[1].SearchFolders, []string{shared}) {
		t.Errorf("their folders: %+v", p)
	}
	if r := l.run("", "kpc", thesis); r.code != 0 {
		t.Fatal(r.err)
	}
	one := s.token()
	if r := l.run("", "kpc", admin); r.code != 0 || !s.note("They search these folders: shared papers (its files: "+shared+").") {
		t.Fatalf("the second project: %d %q", r.code, r.err)
	}
	two := s.token()
	docs := filepath.Join(thesis, "documents")
	if one == two || len(s.access()) != 2 || len(s.opens(one)) != 2 || !opensOnly(s.opens(two), "shared papers", search.ID(shared)) || s.opens(one)["documents"] != search.ID(docs) {
		t.Errorf("tokens %q %q, the list %v", one, two, s.access())
	}
	// the same folders as at the first start: the container stays
	want := sorted([]string{docs + ":/folders/" + search.ID(docs) + ":ro", shared + ":/folders/" + search.ID(shared) + ":ro"})
	if got := mounts(f); !slices.Equal(sorted(got), want) || searches(f) != 1 {
		t.Errorf("its folders: %q, want %q; made %d times", got, want, searches(f))
	}

	// the list of one of two is empty: the search itself deletes what
	// nobody searches any more, and stays for the other
	if r := l.in(admin, "search", "remove", shared); r.code != 0 || f.called("volume", "rm") != 0 ||
		!strings.Contains(r.out, "The search deletes what it noted of the documents when it runs next, unless it searches the same folder for somebody else.") {
		t.Errorf("an empty list in one of two: %d %q %q", r.code, r.out, r.err)
	}
	// a folder again: a new token, and the one of before opens nothing
	l.must(admin, "search", "add", shared)
	if r := l.run("", "kpc", admin); r.code != 0 || s.token() == two || len(s.token()) != 64 || s.opens(two) != nil ||
		!opensOnly(s.opens(s.token()), "shared papers", search.ID(shared)) {
		t.Errorf("after an empty list: the token %q, before %q, the list %v", s.token(), two, s.access())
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

// A project's search may go without kp search remove, as with a course's new
// version, and then the next start of an agent ends it. That start waits for
// nobody: while another kp is at the apps, as for a download, a later one
// does it.
func TestSearchEndsAtALaterStart(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s, f := searchLaptop{l, t}, serveSearch(t)
	l.podman = f
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	l.must(dir, "search", "add", "documents")
	if r := l.run("", "kpc", dir); r.code != 0 || len(s.access()) != 1 {
		t.Fatalf("kpc: %d %q, the list %v", r.code, r.err, s.access())
	}
	l.changeProjects(func(now *project.List) { now.Projects[0].Search, now.Projects[0].SearchFolders = "", nil })
	if r := s.atOnce(func() result { return l.run("", "kpc", dir) }); r.code != 0 || strings.Contains(r.err, "search") || len(s.access()) != 0 || !f.runs(apps.SearchContainer) {
		t.Errorf("kpc beside another kp: %d %q, the list %v, the search runs: %v", r.code, r.err, s.access(), f.runs(apps.SearchContainer))
	}
	// the next one: no other kp comes between its look and the end
	a, _ := l.app()
	now, err := a.loadProjects()
	if err != nil {
		t.Fatal(err)
	}
	looks, env := 0, a.Getenv
	a.Getenv = func(name string) string {
		if name == "TZ" { // kp looks for Podman, for the end
			looks++
			if unlock, err := fsx.TryLock(l.places.AppsLock()); !errors.Is(err, fsx.ErrHeld) {
				t.Errorf("another kp could come between: %v", err)
				unlock()
			}
		}
		return env(name)
	}
	if a.searchFor(t.Context(), &now.Projects[0]); looks == 0 || f.runs(apps.SearchContainer) || isDir(l.places.SearchAccess()) {
		t.Errorf("the next one: %d looks, the search runs: %v", looks, f.runs(apps.SearchContainer))
	}
	if unlock, err := fsx.TryLock(l.places.AppsLock()); err != nil {
		t.Errorf("it keeps the lock: %v", err)
	} else {
		unlock()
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
	if r := l.in(dir, "search"); !strings.Contains(r.out, "The agents of ai-mba-2027 search here:\n  ~/ai-mba-2027/documents   the search needs Podman\n") {
		t.Errorf("the list: %q", r.out)
	}
	if r := l.in(dir, "search", "add", "documents"); r.code != 0 || !strings.Contains(r.out, "The agents of ai-mba-2027 search ~/ai-mba-2027/documents already.") {
		t.Errorf("add: %d %q %q", r.code, r.out, r.err)
	}
	// a folder more keeps the course's
	more := filepath.Join(l.places.Home, "more")
	os.MkdirAll(more, 0o755)
	l.must(dir, "search", "add", "~/more")
	if list := projects(t, l); !slices.Equal(list.Projects[0].SearchFolders, []string{"documents", more}) {
		t.Errorf("one more: %q", list.Projects[0].SearchFolders)
	}
	if r := l.in(dir, "search", "remove", "documents", "~/more"); r.code != 0 || !strings.Contains(r.out, "✓ The agents of ai-mba-2027 no longer search ~/ai-mba-2027/documents and ~/more. The folders stay as they are.\n  Their list is empty now.\n") {
		t.Errorf("remove: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || s.note(searchDownNote) || strings.Contains(r.err, "document search") {
		t.Errorf("an empty list, and the agent still gets it: %d %q", r.code, r.err)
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
	l.must(dir, "search", "add", "documents", outside)

	// an agent's link was in the folder's place while Podman mounted it
	f.swapNext = true
	r := l.run("", "kpc", dir)
	if r.code != 0 || !s.note(searchDownNote) || s.note(searchUpNote) || s.token() != "" || f.runs(apps.SearchContainer) || f.called("rm", "-f", "-t", "0", apps.SearchContainer) != 1 ||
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
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || !f.runs(apps.SearchContainer) || searches(f) != 2 || len(s.opens(s.token())) != 2 {
		t.Fatalf("the start after it: %d %q %v", r.code, r.err, s.access())
	}
	// the folder was replaced by another while the container ran: anew, once
	f.searchWrong = true
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || !f.runs(apps.SearchContainer) || searches(f) != 3 {
		t.Errorf("a folder replaced since: %d %q, made %d times", r.code, r.err, searches(f))
	}
	// and when the new one is wrong again, it goes
	f.searchWrong, f.swapNext = true, true
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchDownNote) || f.runs(apps.SearchContainer) || searches(f) != 4 {
		t.Errorf("wrong again: %d %q, made %d times", r.code, r.err, searches(f))
	}
	// no container ever started with the list there
	if slices.Contains(f.openAtRun, true) || len(f.openAtRun) != 4 {
		t.Errorf("the list while the containers started: %v", f.openAtRun)
	}

	// Podman fails at the look: the container goes all the same, and the
	// list stays away
	f.lookFails = errors.New("exit status 125")
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchDownNote) || f.runs(apps.SearchContainer) || searches(f) != 5 || s.access() != nil ||
		!strings.Contains(r.err, "kingo-pod could not make sure that the search's container holds the right folders: podman exec "+apps.SearchContainer+" failed: exit status 125. kingo-pod removed the container. The agent starts without it.") {
		t.Errorf("a look that fails: %d %q, the list %v", r.code, r.err, s.access())
	}
	f.lookFails = nil

	// a kingo-pod that ended between the container's start and the look
	// (Ctrl-C, a closed terminal) leaves a container without the list. A
	// change to a project does not bring the list back; the next start
	// looks first, and then does
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || searches(f) != 6 {
		t.Fatalf("up again: %d %q", r.code, r.err)
	}
	if err := search.Shut(l.places.SearchAccess()); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(l.places.Home, "more")
	os.MkdirAll(other, 0o755)
	if r := l.in(dir, "search", "add", other); r.code != 0 || s.access() != nil {
		t.Errorf("add, while the list is away: %d %q, the list %v", r.code, r.err, s.access())
	}
	if r := l.in(dir, "search", "remove", other); r.code != 0 || s.access() != nil {
		t.Errorf("remove, while the list is away: %d %q, the list %v", r.code, r.err, s.access())
	}
	looks := f.called("exec", apps.SearchContainer, "python", "-c")
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || searches(f) != 6 || len(s.opens(s.token())) != 2 ||
		f.called("exec", apps.SearchContainer, "python", "-c") != looks+1 {
		t.Errorf("the start after a kingo-pod that ended early: %d %q, the list %v", r.code, r.err, s.access())
	}

	// a container that must be made anew, but its image cannot be got (a
	// new version, and no network): the one of before runs on, and a
	// search that runs keeps the list it read. So the list stays where
	// it is, and a change to a project still reaches the search
	if r := l.in(dir, "search", "add", other); r.code != 0 || len(s.opens(s.token())) != 3 {
		t.Fatalf("add: %d %q, the list %v", r.code, r.err, s.access())
	}
	f.noImages, f.pullFails = true, errors.New("no network")
	removed, mine := f.called("rm", "-f"), s.token()
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchDownNote) || !f.runs(apps.SearchContainer) || searches(f) != 6 || f.called("rm", "-f") != removed ||
		len(s.opens(mine)) != 3 || !strings.Contains(r.err, "! The document search for the agents did not start: ") {
		t.Errorf("a start without the new image: %d %q, the list %v", r.code, r.err, s.access())
	}
	f.noImages, f.pullFails = false, nil
	if r := l.in(dir, "search", "remove", other); r.code != 0 || len(s.opens(mine)) != 2 {
		t.Errorf("remove, with the container of before: %d %q, the list %v", r.code, r.err, s.access())
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || searches(f) != 6 {
		t.Errorf("the start after it: %d %q", r.code, r.err)
	}

	// a project whose search went off without kp writing its list (here:
	// the list could not be written) loses its token at its next start;
	// it was the last, so the container and what it noted go then too
	token := s.token()
	os.Chmod(l.places.SearchAccess(), 0o555)
	if r := l.in(dir, "search", "remove", "documents", outside); r.code == 0 || projects(t, l).Projects[0].Search != "off" || s.opens(token) == nil {
		t.Fatalf("off with a list that cannot be written: %d %q %q", r.code, r.out, r.err)
	}
	os.Chmod(l.places.SearchAccess(), 0o755)
	if r := l.run("", "kpc", dir); r.code != 0 || s.access() != nil || isDir(l.places.SearchAccess()) || f.runs(apps.SearchContainer) ||
		f.called("volume", "rm", apps.SearchContainer) != 1 || strings.Contains(r.err, "document search") {
		t.Errorf("the start of a project whose search went off: %d %q %v", r.code, r.err, s.access())
	}
	if r := l.in(dir, "search", "remove", "documents"); r.code == 0 || f.called("volume", "rm", apps.SearchContainer) != 1 ||
		!strings.Contains(r.err, "the agents of practice search no documents. Nothing changed") {
		t.Errorf("remove again: %d %q %q", r.code, r.out, r.err)
	}
	// a start that comes to the container only now, after another
	// kingo-pod turned the last project's search off, makes none
	a, _ := l.app()
	if _, err := (searchDoor{a, ""}).Folders(); err == nil || err.Error() != "no project searches documents any more" {
		t.Errorf("the folders for a start, with no project that searches: %v", err)
	}
}

// A further folder that a project's agents may change, and a course's
// folder in ~/hermes, are places where an agent can put a link, like the
// project itself: search add follows no link there, and the look after a
// start asks for a folder in them.
func TestSearchWhereAgentsWrite(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	shared, hermes, private := filepath.Join(l.places.Home, "shared"), l.places.Hermes("ai-mba"), filepath.Join(l.places.Home, "private")
	mkdirs(t, filepath.Join(shared, "papers"), filepath.Join(hermes, "papers"), private)
	link(t, private, filepath.Join(shared, "link"))
	link(t, private, filepath.Join(hermes, "link"))
	f := serveSearch(t)
	l.podman = f
	// while the agents may only read it, a link in it is the student's
	l.must(dir, "search", "add", filepath.Join(shared, "link"))
	l.must(dir, "search", "remove", private)
	a, _ := l.app()
	list := projects(t, l)
	if err := a.addFolder(list, list.ByID(list.Projects[0].ID), shared, true); err != nil {
		t.Fatal(err)
	}
	for _, top := range []string{shared, hermes} {
		at, papers := filepath.Join(top, "link"), filepath.Join(top, "papers")
		if r := l.in(dir, "search", "add", at); r.code == 0 || !strings.Contains(r.err, at+isALink) {
			t.Errorf("add %s: %d %q", at, r.code, r.err)
		}
		l.must(dir, "search", "add", papers)
		f.calls = nil
		if r := l.run("", "kpc", dir); r.code != 0 {
			t.Fatalf("kpc: %d %q", r.code, r.err)
		}
		var looks [][]string
		for _, c := range f.calls {
			if c[0] == "run" && slices.Contains(c, "--rm") {
				looks = append(looks, c)
			}
		}
		if len(looks) != 1 || !slices.Contains(looks[0], top+":/projects/0:ro") ||
			!slices.Equal(asked(looks[0]), []string{"/projects/0", "papers", "/projects/0", "."}) {
			t.Errorf("the look at %s: %q", papers, looks)
		}
		l.must(dir, "search", "remove", papers)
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
		r := l.in(dir, "search", "add", want)
		if r.code == 0 || !strings.Contains(r.err, "this laptop cannot search "+short+" itself: it is in a cloud folder, and macOS does not let Podman, where the search runs, open those.\n"+
			"  If another computer searches the same folder: kp search add "+quoteArg(short)+" --via "+quoteArg("search.example.org/"+filepath.Base(short))+"\n"+
			"  Else copy the documents to a folder outside the cloud, and add that one") {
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
	for _, want := range []string{"documents", "./documents"} {
		if r := l.in(thesis, "search", "add", want); r.code == 0 || !strings.Contains(r.err, "this laptop cannot search "+inThesis+" itself"+cloud) {
			t.Errorf("add %s in the cloud: %d %q %q", want, r.code, r.out, r.err)
		}
		os.MkdirAll(filepath.Join(thesis, "documents"), 0o755)
	}
	// Podman is not asked at all when nothing else is left to search
	l.goos = "linux"
	for in, want := range map[string]string{thesis: "documents", dir: "~/OneDrive/Chair (교수)"} {
		if r := l.must(in, "search", "add", want); strings.Contains(r.out+r.err, "cloud folder") {
			t.Errorf("add %s under Linux: %q %q", want, r.out, r.err)
		}
	}
	l.goos = "darwin"
	f := serveSearch(t)
	l.podman = f
	installed(t, l, "nono", "claude")
	s := searchLaptop{l, t}
	if r := l.run("", "kpc", thesis); r.code != 0 || !s.note(searchDownNote) || searches(f) != 0 ||
		!strings.Contains(r.err, "! The search of thesis leaves out "+inThesis+strings.Replace(cloud, "it is", "is", 1)+". To take it off the list: kp search remove "+inThesis+"\n") {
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
	l.must("", "projects", "new", other)
	l.must(other, "search", "add", "documents")
	l.must(dir, "search", "add", "documents", papers, deep)
	mount := func(dir string) string { return dir + ":/folders/" + search.ID(dir) + ":ro" }
	says := func(folder, why string) string {
		return "! The search of practice leaves out " + folder + ": " + why + ". Copy the documents to another folder. To try this one again: kp down, then start the agent. To take it off the list: kp search remove " + folder + "\n"
	}
	const why = "Podman, where the search runs, may not open it"

	// each is left out: Podman names one at a time
	f.shut = []string{papers, deep}
	r := l.run("", "kpc", dir)
	if r.code != 0 || !s.note(searchUpNote) || searches(f) != 3 || !strings.Contains(r.err, says("~/papers", why)) || !strings.Contains(r.err, says("~/papers/deep", why)) {
		t.Fatalf("the first start: %d %q, made %d times", r.code, r.err, searches(f))
	}
	want := sorted([]string{mount(docs), mount(filepath.Join(other, "documents"))})
	if got := sorted(mounts(f)); !slices.Equal(got, want) {
		t.Errorf("its folders: %q, want %q", got, want)
	}
	if slices.Contains(f.openAtRun, true) {
		t.Errorf("the list was there while the container started: %v", f.openAtRun)
	}
	// it runs on, and the project hears it again; the other one does not
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || searches(f) != 3 || !strings.Contains(r.err, says("~/papers", why)) {
		t.Errorf("the second start: %d %q, made %d times", r.code, r.err, searches(f))
	}
	if r := l.run("", "kpc", other); r.code != 0 || !s.note(searchUpNote) || searches(f) != 3 || strings.Contains(r.err, "leaves out") {
		t.Errorf("the other project: %d %q, made %d times", r.code, r.err, searches(f))
	}
	// one may be opened now: tried again after kp down
	f.shut = []string{papers}
	r = l.run("", "down")
	if r.code != 0 || !strings.Contains(r.out, "Start them again with: kp up\n  The document search for the agents stopped too. The next start of an agent that uses it starts it again.\n") {
		t.Errorf("down: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note(searchUpNote) || searches(f) != 5 || strings.Contains(r.err, says("~/papers/deep", why)) || !strings.Contains(r.err, says("~/papers", why)) {
		t.Errorf("after kp down: %d %q, made %d times", r.code, r.err, searches(f))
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
	l.must(dir, "search", "add", long)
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
