package cli

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

const (
	teamAddress = "https://search.example.org"
	teamName    = "search.example.org"
	teamKey     = "kim-0123456789abcdef0123456789abcdef"
	teamUpNote  = "Another computer, " + teamName + ", searches documents for you: the MCP server documents-search"
	teamDown    = "You cannot search these folders on another computer, " + teamName + ", this time: "
	// teamReports is a folder that the team's search opens, teamFolders two
	teamReports = `{"name": "reports", "looked": true, "closed": false, "read": 412, "waiting": 0}`
	teamFolders = teamReports + `, {"name": "행정 2026", "looked": true, "closed": false, "read": 5, "waiting": 3}`
)

// teamSearch has a document search on another computer answer at
// teamAddress: to whoever has one of the keys it holds, it opens
// teamFolders.
func teamSearch(l *laptop, takes ...string) http.HandlerFunc {
	return teamOpens(l, teamFolders, takes...)
}

// teamOpens is teamSearch for other folders.
func teamOpens(l *laptop, folders string, takes ...string) http.HandlerFunc {
	return l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !slices.Contains(takes, key) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprintf(w, `{"folders": [%s]}`, folders)
	})
}

// teamIs has h answer at teamAddress, and returns it.
func (l *laptop) teamIs(h http.HandlerFunc) http.HandlerFunc {
	l.team.Store(&h)
	return h
}

// noTeam is the laptop away from the network of the search.
func noTeam(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

// via are the folders of project i's list that another computer searches,
// each as "<its address>/<its name there>=<where it is here>".
func (s searchLaptop) via(i int) []string {
	var out []string
	for _, v := range projects(s.t, s.laptop).Projects[i].SearchVia {
		out = append(out, viaName(v)+"="+v.Here)
	}
	return out
}

// keys is the file with the student's keys.
func (s searchLaptop) keys() *keys.File {
	s.t.Helper()
	k, err := keys.Load(s.places.KeysFile())
	if err != nil {
		s.t.Fatal(err)
	}
	return k
}

// changeProjects changes the list of the projects, as by hand or in another
// terminal.
func (l *laptop) changeProjects(change func(*project.List)) {
	l.t.Helper()
	list := projects(l.t, l)
	change(list)
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		l.t.Error(err)
	}
}

// keepKey puts k into the file with the student's keys, as by hand.
func (s searchLaptop) keepKey(k keys.Key) {
	s.t.Helper()
	f := s.keys()
	f.Keys = append(f.Keys, k)
	if err := f.Save(s.places.KeysFile()); err != nil {
		s.t.Fatal(err)
	}
}

// A folder that another computer searches (Frank, 31 Dec 2026; 2 Jan 2027:
// named with its folder, and where that is on this laptop): the project's
// agents ask the search there, with a key that lies with the student's
// others. Nothing starts here and no port opens; when it does not answer,
// the agent starts without it and knows.
func TestSearchVia(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	f := serveSearch(t)
	l.podman = f
	before := len(s.keys().Keys)
	const reports = teamName + "/reports"
	refused := func(what string, r result, says string) {
		t.Helper()
		if r.code == 0 || !strings.Contains(r.err, says) || len(s.via(0)) != 0 || len(s.keys().Keys) != before {
			t.Errorf("%s: %d %q, %v", what, r.code, r.err, s.via(0))
		}
	}
	add := func(input, folder string) result { return l.typed(input, dir, "search", "add", folder) }

	refused("http", add(teamKey, "http://"+reports), "It takes an https address, such as https://search.example.org")
	refused("this laptop", add(teamKey, "https://localhost/reports"), "localhost")
	refused("a folder in a folder", add(teamKey, reports+"/2026"), "its folders have one name each, for example "+teamName+"/reports")
	l.teamIs(noTeam)
	refused("no answer", add(teamKey, reports), "the search at "+teamName+" does not answer: ")
	l.teamIs(func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, `{"folders": [%s]}`, teamReports) })
	refused("a search that is open to all", add(teamKey, reports), "no document search of kingo-pod answers there")
	open := teamSearch(l, teamKey)
	var asked atomic.Int32
	l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			asked.Add(1)
		}
		open(w, r)
	})
	refused("OpenRouter's key, a slip of the paste", add(goodKey, reports), "this looks like a key for OpenRouter, not for the document search at "+teamName)
	if asked.Load() != 0 {
		t.Error("the search got OpenRouter's key")
	}
	refused("a wrong key", add("kim-wrong-0123456789", reports), teamName+" does not accept this search key. Ask the person who runs the search there for a new one. Nothing changed")
	refused("no key", add("\n", reports), "you gave no search key")

	r := add(teamKey+"\n", reports)
	if r.code != 0 || !strings.Contains(r.out, "✓ "+teamName+" accepts your search key. kingo-pod keeps it with your keys, as \"search at search\".\n") ||
		!strings.Contains(r.out, "✓ The agents of practice search "+reports+" from their next start. "+teamName+" does the searching.\n  The files are not on this laptop.\n  What they find goes to the provider of their model.\n") ||
		strings.Contains(r.out, "about 1.6 GB") || strings.Contains(r.out+r.err, teamKey) {
		t.Fatalf("add: %d %q %q", r.code, r.out, r.err)
	}
	k, ok := s.keys().Find("search at search")
	if !ok || k.Search() != teamAddress || k.Value != teamKey || !slices.Equal(s.via(0), []string{reports + "="}) {
		t.Errorf("kept: %+v, %v", k, s.via(0))
	}
	if p := projects(t, l).Projects[0]; p.Search != "" || isDir(filepath.Join(dir, "documents")) {
		t.Errorf("the search on this laptop came on too: %+v", p)
	}
	if r := l.must(dir, "search", reports); r.out != "The agents of practice search "+reports+" already.\n" {
		t.Errorf("again: %q %q", r.out, r.err)
	}
	if r := l.must(dir, "search"); r.out != "The agents of practice search here:\n  "+reports+"   412 documents\n" {
		t.Errorf("the list: %q %q", r.out, r.err)
	}
	if r := add("", teamName+"/secret"); r.code == 0 || !strings.Contains(r.err, "your search key opens no folder secret at "+teamName+". It opens reports and 행정 2026. The list stays as it is") {
		t.Errorf("a folder the key does not open: %d %q", r.code, r.err)
	}

	// the agent gets the server, for that folder alone, and the key;
	// nothing starts, no port opens
	key := func() string { return envOf(l.execEnv)(search.TokenVarAt(0)) }
	server := func() string { return read(t, filepath.Join(agentDir(t, l, "claude"), "kingo-mcp.json")) }
	if r := l.run("", "kpc", dir); r.code != 0 || key() != teamKey || s.token() != "" || !s.note(teamUpNote) || s.note(searchUpNote) || s.note(searchDownNote) ||
		!s.note("They search these folders: reports (you cannot open its files).") || !strings.Contains(server(), `"`+teamAddress+`/mcp?folder=reports"`) {
		t.Errorf("kpc: %d %q, %q, %s", r.code, r.err, l.exec, server())
	}
	if f.called("run") != 0 || strings.Contains(read(t, profileFile(t, l, "kingo-claude-course-key")), strconv.Itoa(apps.SearchPort)) {
		t.Errorf("a container or a port for it: %v", f.calls)
	}

	// another folder there: no question for the key, and the folder is on
	// this laptop too, by another name
	here := filepath.Join(l.places.Home, "OneDrive", "admin")
	os.MkdirAll(here, 0o755)
	if r := l.must(dir, "search", "add", "~/OneDrive/admin", "--via", teamName+"/행정%202026"); r.out != "✓ The agents of practice search ~/OneDrive/admin from their next start. "+teamName+" does the searching.\n"+
		"  They may open the files in ~/OneDrive/admin, but not change them.\n  What they find goes to the provider of their model.\n" {
		t.Errorf("--via: %q %q", r.out, r.err)
	}
	if got := s.via(0); !slices.Equal(got, []string{reports + "=", teamName + "/행정 2026=" + here}) || len(s.keys().Keys) != before+1 {
		t.Errorf("the list: %q", got)
	}
	if r := l.must(dir, "search"); r.out != "The agents of practice search here:\n"+
		"  "+reports+"   412 documents\n"+
		"  ~/OneDrive/admin             5 of 8 documents read   via "+teamName+"/행정 2026\n" {
		t.Errorf("the list: %q %q", r.out, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note("reports (you cannot open its files), 행정 2026 (its files: "+here+").") ||
		!strings.Contains(server(), `/mcp?folder=reports&folder=%ED%96%89%EC%A0%95%202026"`) && !strings.Contains(server(), `/mcp?folder=reports\u0026folder=%ED%96%89%EC%A0%95%202026"`) {
		t.Errorf("kpc with two: %d %q %q %s", r.code, r.err, l.exec, server())
	}
	opens := readJSON(t, profileFile(t, l, "kingo-claude-course-key"))["filesystem"].(map[string]any)
	if !strings.Contains(fmt.Sprint(opens["read"]), here) || strings.Contains(fmt.Sprint(opens["allow"]), here) {
		t.Errorf("the agent's folders: %v", opens)
	}
	// the student says later where a folder is, and the line says so
	mine := filepath.Join(l.places.Home, "OneDrive", "reports")
	os.MkdirAll(mine, 0o755)
	l.must(dir, "search", "add", "~/OneDrive/reports", "--via", teamName) // the one with the folder's name
	if got := s.via(0); !slices.Equal(got, []string{reports + "=" + mine, teamName + "/행정 2026=" + here}) {
		t.Errorf("where it is here: %q", got)
	}
	if r := l.must(dir, "search"); !strings.Contains(r.out, "  ~/OneDrive/reports   412 documents           via "+teamName+"\n") {
		t.Errorf("the list: %q", r.out)
	}
	// this laptop does not search a folder itself that the other one does
	if r := l.must(dir, "search", "add", "~/OneDrive/reports"); r.out != "The agents of practice search ~/OneDrive/reports already.\n" {
		t.Errorf("the same folder: %q", r.out)
	}
	// one that is gone: the search goes on, and kp says it once
	os.Rename(mine, mine+"-old")
	if r := l.run("", "kpc", dir); r.code != 0 || strings.Count(r.err, "! The agent cannot open the files in ~/OneDrive/reports: ") != 1 ||
		!strings.Contains(r.err, "Its search goes on. To name another folder for it: kp search add <folder> --via "+reports) || !s.note("reports (you cannot open its files), 행정 2026 (its files: ") {
		t.Errorf("a folder that is gone: %d %q", r.code, r.err)
	}
	os.Rename(mine+"-old", mine)

	// beside the search on this laptop
	l.must(dir, "search", "add", "documents")
	if r := l.run("", "kpc", dir); r.code != 0 || key() != teamKey || s.token() == "" || !s.note(teamUpNote) || !s.note(searchUpNote) {
		t.Errorf("kpc with both: %d %q", r.code, r.err)
	}
	if r := l.must(dir, "search", "remove", "documents"); strings.Contains(r.out, "Their list is empty now") || len(s.via(0)) != 2 {
		t.Errorf("without the one here: %q", r.out)
	}

	// a second project takes the key that is there
	other := filepath.Join(l.places.Home, "projects", "team")
	l.must("", "projects", "new", other)
	l.must(other, "search", "add", reports)
	if len(s.keys().Keys) != before+1 || !slices.Equal(s.via(1), []string{reports + "="}) {
		t.Errorf("a second project: %q", s.via(1))
	}

	// the keys, the status, the check
	if r := l.run("", "keys"); !strings.Contains(r.out, "opens the document search at "+teamName) || strings.Contains(r.out, teamKey) {
		t.Errorf("kp keys: %q", r.out)
	}
	if r := l.run("", "keys", "check", "search at search"); r.code != 0 || !strings.Contains(r.out, "✓ The search at "+teamName+" accepts your search key, which opens reports and 행정 2026.\n") {
		t.Errorf("kp keys check: %d %q %q", r.code, r.out, r.err)
	}
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, "Documents  ~/OneDrive/reports   412 documents") {
		t.Errorf("kp status: %q", r.out)
	}
	if r := l.run("", "status", "--all"); !strings.Contains(r.out, "✓ The search at "+teamName+" accepts your search key") {
		t.Errorf("kp status --all: %q", r.out)
	}

	// the other computer closes a folder to the student: the agent goes on
	// with the others, and learns which it cannot search
	teamOpens(l, teamReports, teamKey)
	const shut = "The search at " + teamName + " does not let you search 행정 2026 any more"
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "! "+shut+". The agent starts without it.") || !s.note(teamUpNote) || !s.note(teamDown+"행정 2026 (its files: ") ||
		!strings.Contains(server(), `/mcp?folder=reports"`) {
		t.Errorf("a folder closed: %d %q %s", r.code, r.err, server())
	}
	if r := l.run("", "search"); !strings.Contains(r.out, "  ~/OneDrive/admin     closed to you   via ") {
		t.Errorf("the list with a closed folder: %q", r.out)
	}
	if r := l.run("", "doctor"); !strings.Contains(r.out, "✗ "+shut) {
		t.Errorf("kp doctor, a folder closed: %q", r.out)
	}
	// with none of them left, the agent gets no server that searches all
	teamOpens(l, `{"name": "other"}`, teamKey)
	if r := l.run("", "kpc", dir); r.code != 0 || key() != "" || s.note(teamUpNote) || !s.note(teamDown+"reports (its files: ") || strings.Contains(server(), teamAddress) {
		t.Errorf("none of its folders: %d %q %s", r.code, r.err, server())
	}

	// the person who runs it took the key away: kpc says so and starts
	teamSearch(l)
	const gone = "The search at " + teamName + " does not accept your search key any more. Ask the person who runs it for a new one, and then type: kp search"
	if r := l.run("", "kpc", dir); r.code != 0 || key() != "" || !s.note(teamDown) || s.note(teamUpNote) || !strings.Contains(r.err, "! "+gone+". The agent starts without it.") {
		t.Errorf("a key taken away: %d %q", r.code, r.err)
	}
	for _, page := range [][]string{{"status"}, {"status", "--all"}, {"doctor"}} {
		if r := l.run("", page...); !strings.Contains(r.out, "✗ "+gone) {
			t.Errorf("kp %v: %q", page, r.out)
		}
	}
	if r := l.run("", "search"); !strings.Contains(r.out, "  ~/OneDrive/reports   key refused   via "+teamName+"\n") {
		t.Errorf("the list: %q", r.out)
	}
	if r := l.run("", "keys", "check", "search at search"); r.code == 0 || !strings.Contains(r.out, "does not accept your search key") {
		t.Errorf("kp keys check: %d %q", r.code, r.out)
	}
	// a new key under the same name, for both projects
	const newKey = "kim-new-0123456789abcdef"
	teamSearch(l, newKey)
	if r := l.run("kim-half\n", "keys", "add", "search at search", "--replace"); r.code == 0 || !strings.Contains(r.err, "does not accept this search key") {
		t.Errorf("a wrong new key: %d %q %q", r.code, r.out, r.err)
	}
	if k, _ := s.keys().Find("search at search"); k.Value != teamKey {
		t.Errorf("a key that the search refuses took the place of the one there")
	}
	if r := add(newKey, reports); r.code != 0 || !strings.Contains(r.err, "! "+teamName+" does not accept your search key any more. Ask the person who runs the search there for a new one.") || len(s.keys().Keys) != before+1 {
		t.Errorf("a new key: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run(newKey+"\n", "keys", "add", "search at search", "--replace"); r.code != 0 || !strings.Contains(r.out, "✓ "+teamName+" accepts your search key.") {
		t.Errorf("kp keys add --replace: %d %q %q", r.code, r.out, r.err)
	}
	if k, _ := s.keys().Find("search at search"); k.Value != newKey {
		t.Errorf("the key is still the one of before")
	}
	// away from its network, and in a dry run, which asks nobody
	l.teamIs(noTeam)
	if r := l.run("", "kpc", dir); r.code != 0 || key() != "" || !s.note(teamDown) || !strings.Contains(r.err, "or over a VPN. The agent starts without it.") {
		t.Errorf("no answer: %d %q", r.code, r.err)
	}
	if r := l.run("", "status"); strings.Contains(r.out, "✗") || !strings.Contains(r.out, "Documents  ~/OneDrive/reports   no answer now") {
		t.Errorf("kp status: %q", r.out)
	}
	if r := l.run("", "doctor"); !strings.Contains(r.out, "· The search at "+teamName+" does not answer: ") {
		t.Errorf("kp doctor: %q", r.out)
	}
	if r := add(goodKey, teamName); r.code == 0 || len(s.via(0)) != 2 || strings.Contains(r.out, "Paste") {
		t.Errorf("with a key, and no answer: %d %q %q", r.code, r.out, r.err)
	}
	l.env["KINGO_DRY_RUN"] = "1"
	if r := l.run("", "kpc", dir); r.code != 0 || strings.Contains(r.err, teamName) || !s.note(teamDown) {
		t.Errorf("a dry run: %d %q", r.code, r.err)
	}
	delete(l.env, "KINGO_DRY_RUN")

	// away with them, by the address all at once: the folders and the key
	// stay, also without an answer
	if r := l.in(dir, "search", "remove", teamName+"/nothing"); r.code == 0 || !strings.Contains(r.err, "the agents of practice do not search "+teamName+"/nothing. They search ~/OneDrive/reports and ~/OneDrive/admin") {
		t.Errorf("remove one that is not there: %d %q", r.code, r.err)
	}
	if r := l.must(dir, "search", "remove", teamName); r.out != "✓ The agents of practice no longer search ~/OneDrive/reports and ~/OneDrive/admin. The folders stay as they are.\n  Their list is empty now.\n" || len(s.via(0)) != 0 {
		t.Errorf("remove: %q %q", r.out, r.err)
	}
	if r := l.in(dir, "search", "remove", teamName); r.code == 0 || !strings.Contains(r.err, "the agents of practice search no documents. Nothing changed") {
		t.Errorf("remove again: %d %q", r.code, r.err)
	}
	// the key gone under a project that still asks
	l.must("", "keys", "remove", "search at search", "--yes")
	if r := l.run("", "kpc", other); r.code != 0 || !strings.Contains(r.err, "! You have no search key for the search at "+teamName+". To enter it, type: kp search. The agent starts without it.") {
		t.Errorf("without its key: %d %q", r.code, r.err)
	}
	if r := l.in(other, "search"); !strings.Contains(r.out, "  "+reports+"   no search key\n") {
		t.Errorf("the list without the key: %q", r.out)
	}
	// with the last project that asks there goes what needs the key
	teamSearch(l, teamKey)
	l.mustType(teamKey, other, "search", "add", reports)
	if r := l.must(other, "search", "remove", reports); !strings.Contains(r.out, "  Your search key for "+teamName+" stays with your keys. To remove it too: kp keys remove \"search at search\"\n") {
		t.Errorf("the key that nobody needs: %q", r.out)
	}
}

// The address alone: the folders that the key opens there. The student picks
// some in a terminal; without one, all of them come on the list. And a
// folder on this laptop wants to know which of them it is.
func TestSearchViaTheAddress(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	dir := practice(t, l)
	teamSearch(l, teamKey)
	both := []string{teamName + "/reports=", teamName + "/행정 2026="}
	// the address that other programs take too
	if r := l.typed(teamKey, dir, "search", "add", teamAddress+"/mcp"); r.code != 0 || !slices.Equal(s.via(0), both) ||
		!strings.Contains(r.out, "✓ The agents of practice search "+teamName+"/reports and "+teamName+"/행정 2026 from their next start. ") {
		t.Errorf("the address: %d %q %q %q", r.code, r.out, r.err, s.via(0))
	}
	papers := filepath.Join(l.places.Home, "papers")
	os.MkdirAll(papers, 0o755)
	if r := l.in(dir, "search", "add", "~/papers", "--via", teamName); r.code == 0 || !slices.Equal(s.via(0), both) ||
		!strings.Contains(r.err, "your search key opens several folders at "+teamName+": reports and 행정 2026. Name the one that is ~/papers: kp search add ~/papers --via "+teamName+"/reports") {
		t.Errorf("which one is it: %d %q", r.code, r.err)
	}
	if r := l.in(dir, "search", "add", "~/papers", "--via", teamName+"/secret"); r.code == 0 || !strings.Contains(r.err, "opens no folder secret") {
		t.Errorf("none of them: %d %q", r.code, r.err)
	}
	if r := l.in(dir, "search", "add", "~/nowhere", "--via", teamName+"/reports"); r.code == 0 || !slices.Equal(s.via(0), both) {
		t.Errorf("a folder that is not here: %d %q", r.code, r.err)
	}
	l.must(dir, "search", "remove", teamName)
	// with one folder there, it is that one, whatever its name here is
	teamOpens(l, teamReports, teamKey)
	l.must(dir, "search", "add", "~/papers", "--via", teamName)
	if got := s.via(0); !slices.Equal(got, []string{teamName + "/reports=" + papers}) {
		t.Errorf("the only one: %q", got)
	}
	// a key that opens nothing now
	teamOpens(l, "", teamKey)
	if r := l.in(dir, "search", "add", teamName); r.code == 0 || !strings.Contains(r.err, "your search key opens no folder at "+teamName+" now. Ask the person who runs the search there. The list stays as it is") {
		t.Errorf("no folder: %d %q", r.code, r.err)
	}
}

// A folder that this laptop searched itself, and that another computer
// searches now, is on the list once.
func TestSearchViaInstead(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	dir := practice(t, l)
	teamSearch(l, teamKey)
	f := serveSearch(t)
	l.podman = f
	papers := filepath.Join(l.places.Home, "papers")
	os.MkdirAll(papers, 0o755)
	l.must(dir, "search", "add", "documents", "~/papers")
	if r := l.typed(teamKey, dir, "search", "add", "~/papers", "--via", teamName+"/reports"); r.code != 0 || !strings.Contains(r.out, "  Before, this laptop searched ~/papers itself.\n") {
		t.Fatalf("%d %q %q", r.code, r.out, r.err)
	}
	p := projects(t, l).Projects[0]
	if p.Search != "on" || !slices.Equal(p.SearchFolders, []string{"documents"}) || !slices.Equal(s.via(0), []string{teamName + "/reports=" + papers}) {
		t.Errorf("the lists: %q %q", p.SearchFolders, s.via(0))
	}
	// another computer, or another folder there, searches it from now on: the
	// folder stays on the list once
	l.must(dir, "search", "add", teamName+"/행정 2026")
	r := l.must(dir, "search", "add", "~/papers", "--via", teamName+"/행정 2026")
	if !strings.Contains(r.out, "✓ The agents of practice search ~/papers from their next start. "+teamName+" does the searching.\n  They may open the files in ~/papers, but not change them.\n  Before, ~/papers was on the list as "+teamName+"/reports.\n") || !slices.Equal(s.via(0), []string{teamName + "/행정 2026=" + papers}) {
		t.Errorf("another folder there: %q, %q", r.out, s.via(0))
	}
	if r := l.must(dir, "search", "remove", "~/papers"); !strings.Contains(r.out, "✓ The agents of practice no longer search ~/papers.") || len(s.via(0)) != 0 {
		t.Errorf("remove it: %q, %q", r.out, s.via(0))
	}
	// the project's own folder too: the agent changes its files anyway
	docs := filepath.Join(dir, "documents")
	if r := l.must(dir, "search", "add", "documents", "--via", teamName+"/행정 2026"); !strings.Contains(r.out, "  They may open and change the files in ~/projects/practice/documents, because it is in the project.\n") {
		t.Errorf("a folder in the project: %q", r.out)
	}
	if p := projects(t, l).Projects[0]; p.Search != "off" || len(p.SearchFolders) != 0 || !slices.Contains(s.via(0), teamName+"/행정 2026="+docs) {
		t.Errorf("nothing left for this laptop: %+v", p)
	}
	if r := l.must(dir, "search"); strings.Contains(r.out, "the search starts with the agent") {
		t.Errorf("the list: %q", r.out)
	}
}

// One line names two folders there, and the student says that both are the
// same one here: the last one counts, as it does in two lines one after the
// other. (Both went, and kp said that it searches them: found 2 Jan 2027.)
func TestSearchViaTheSameTwice(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	dir := practice(t, l)
	teamSearch(l, teamKey)
	drive := filepath.Join(l.places.Home, "OneDrive")
	mkdirs(t, filepath.Join(drive, "reports"), filepath.Join(drive, "행정 2026"))
	r, _ := l.answering(dir, []string{teamKey, "Yes, in ~/OneDrive/reports", "another folder", "~/OneDrive/reports"},
		"search", "add", teamName+"/reports", teamName+"/행정 2026")
	if want := []string{teamName + "/행정 2026=" + filepath.Join(drive, "reports")}; r.code != 0 || !slices.Equal(s.via(0), want) {
		t.Errorf("the list: %q, want %q: %d %q", s.via(0), want, r.code, r.err)
	}
	if strings.Count(r.out, "does the searching") != 1 || !strings.Contains(r.out, "✓ The agents of practice search ~/OneDrive/reports from their next start. "+teamName+" does the searching.\n") ||
		!strings.Contains(r.out, "  Before, ~/OneDrive/reports was on the list as "+teamName+"/reports.\n") {
		t.Errorf("says: %q", r.out)
	}
}

// On a Mac, ~/papers and ~/Papers are one folder: it is on the list once, and
// goes by either name. A folder that became a link since is not the one that
// it leads to.
func TestSearchFolderWrittenTwoWays(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	dir := practice(t, l)
	teamSearch(l, teamKey)
	l.podman = serveSearch(t)
	papers, rules := filepath.Join(l.places.Home, "papers"), filepath.Join(l.places.Home, "rules")
	mkdirs(t, papers, rules)
	l.must(dir, "search", "add", "~/papers")
	here := func() []string { return projects(t, l).Projects[0].SearchFolders }
	if isDir(strings.ToUpper(papers)) { // the disk of a Mac
		if r := l.must(dir, "search", "add", "~/Papers"); r.out != "The agents of practice search ~/Papers already.\n" || !slices.Equal(here(), []string{papers}) {
			t.Errorf("added twice: %q, %q", r.out, here())
		}
		r := l.mustType(teamKey, dir, "search", "add", "~/Papers", "--via", teamName+"/reports")
		if !strings.Contains(r.out, "  Before, this laptop searched ~/papers itself.\n") || len(here()) != 0 || len(s.via(0)) != 1 {
			t.Errorf("another computer searches it: %q, %q and %q", r.out, here(), s.via(0))
		}
		if r := l.must(dir, "search", "add", "~/papers", "--via", teamName+"/reports"); r.out != "The agents of practice search ~/Papers already.\n" {
			t.Errorf("and again: %q", r.out)
		}
		if r := l.must(dir, "search", "remove", "~/PAPERS"); len(s.via(0)) != 0 {
			t.Errorf("remove: %q, %q", r.out, s.via(0))
		}
		l.must(dir, "search", "add", "~/papers")
	}
	if err := os.Rename(papers, papers+"-old"); err != nil {
		t.Fatal(err)
	}
	link(t, rules, papers)
	if r := l.must(dir, "search", "add", "~/rules"); !strings.Contains(r.out, "✓ The agents of practice search ~/rules from their next start.\n") || !slices.Equal(here(), []string{papers, rules}) {
		t.Errorf("the folder a link leads to: %q, %q", r.out, here())
	}
}

// On a Mac, Podman opens no cloud folder, so this laptop cannot search one
// itself. Another computer can, and the agent reads its files.
func TestSearchViaOfACloudFolder(t *testing.T) {
	l := newLaptop(t)
	s := searchLaptop{l, t}
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	teamSearch(l, teamKey)
	drive := filepath.Join(l.places.Home, "Library", "CloudStorage", "OneDrive-School")
	mine := filepath.Join(drive, "reports")
	os.MkdirAll(mine, 0o755)
	link(t, drive, filepath.Join(l.places.Home, "OneDrive"))
	if r := l.in(dir, "search", "add", "~/OneDrive/reports"); r.code == 0 || !strings.Contains(r.err, "kp search add ~/Library/CloudStorage/OneDrive-School/reports --via search.example.org/reports") {
		t.Errorf("itself: %d %q", r.code, r.err)
	}
	if r := l.typed(teamKey, dir, "search", "add", "~/OneDrive/reports", "--via", teamName+"/reports"); r.code != 0 || !slices.Equal(s.via(0), []string{teamName + "/reports=" + mine}) {
		t.Fatalf("--via: %d %q %q", r.code, r.err, s.via(0))
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !s.note("reports (its files: "+mine+").") || strings.Contains(r.err, "reports") {
		t.Errorf("kpc: %d %q", r.code, r.err)
	}
	opens := readJSON(t, profileFile(t, l, "kingo-claude-course-key"))["filesystem"].(map[string]any)
	if !strings.Contains(fmt.Sprint(opens["read"]), mine) || strings.Contains(fmt.Sprint(opens["allow"]), mine) {
		t.Errorf("the agent's folders: %v", opens)
	}
}

// A word such as report.pdf can be a folder here or the name of a computer:
// what is here counts, and an address that no network knows was most likely
// meant as a folder.
func TestSearchWordsLikeAnAddress(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	mkdirs(t, filepath.Join(l.places.Home, "notes.old"), filepath.Join(l.places.Home, "a.bc", "papers"))
	a, _ := l.app()
	l.cwd = l.places.Home
	for w, is := range map[string]bool{"notes.old": false, "a.bc/papers": false, "a.bc": false, "./x.org": false, "~/x.org": false, "notes.v2": false, "documents": false,
		"notes.new": true, "a.bd/papers": true, "https://notes.old": true, "search.example.org/reports": true} {
		if a.isElsewhere(w) != is {
			t.Errorf("%s names another computer: %v", w, !is)
		}
	}
	l.must(l.places.Home, "search", "add", "notes.old")
	if got := projects(t, l).Projects[0].SearchFolders; !slices.Equal(got, []string{filepath.Join(l.places.Home, "notes.old")}) {
		t.Errorf("a folder with a dot: %q", got)
	}
	l.cwd = dir
	a.HTTP = &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		return nil, &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: r.URL.Host, IsNotFound: true}}
	})}
	if err := a.searchAdd(t.Context(), []string{"repotrs.old"}, nil); err == nil || err.Error() != "kingo-pod finds no computer called repotrs.old. Its name may be known only in its own network, or over a VPN. There is no folder ~/projects/practice/repotrs.old on this laptop either. Nothing changed" {
		t.Errorf("neither: %v", err)
	}
	if err := a.searchAdd(t.Context(), []string{"https://repotrs.old"}, nil); err == nil || !strings.Contains(err.Error(), "the search at repotrs.old does not answer: no computer of this name is known here. It may answer only in its own network, or over a VPN. Nothing changed") {
		t.Errorf("an address: %v", err)
	}
}

// A key goes to the search it was given for, whatever its name is: another
// search whose key has the name of one that is gone gets nothing of it.
func TestSearchKeyGoesToItsSearchOnly(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	teamSearch(l, teamKey)
	l.mustType(teamKey, dir, "search", "add", teamName+"/reports")
	if r := l.run("", "keys", "remove", "search at search", "--yes"); r.code != 0 {
		t.Fatal(r.err)
	}
	const other = "other-0123456789abcdef0123456789abcdef"
	searchLaptop{l, t}.keepKey(keys.Key{Name: "search at search", Kind: keys.SearchKind("https://search.example.com"), Value: other})
	var asked atomic.Int32
	l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	})
	l.cwd = dir
	const none = "You have no search key for the search at " + teamName + ". To enter it, type: kp search"
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "! "+none) {
		t.Errorf("kpc: %d %q", r.code, r.err)
	}
	if r := l.run("", "status"); !strings.Contains(r.out, "✗ "+none) {
		t.Errorf("kp status: %q", r.out)
	}
	if asked.Load() != 0 {
		t.Error("the first search was asked, and there is no key for it")
	}
}

// Another terminal changes the project's searches while the student looks
// for the key: both changes stay.
func TestSearchAddedWhileAnotherGoes(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	l.changeProjects(func(now *project.List) {
		now.Projects[0].SearchVia = []project.Via{{At: "https://old.example.org", Folder: "old"}}
	})
	open := teamSearch(l, teamKey)
	l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer "+teamKey { // the key is here: the other terminal was first
			l.changeProjects(func(now *project.List) { now.Projects[0].SearchVia = nil })
		}
		open(w, r)
	})
	l.mustType(teamKey, dir, "search", "add", teamName+"/reports")
	if got := (searchLaptop{l, t}).via(0); !slices.Equal(got, []string{teamName + "/reports="}) {
		t.Errorf("the list of the project: %q", got)
	}
}

// Another terminal adds folders while a menu is open here: they stay, with
// what the menu changes.
func TestSearchDroppedWhileAnotherAdds(t *testing.T) {
	const reports, other = teamName + "/reports", teamName + "/행정 2026"
	for row, left := range map[string][2][]string{
		"~/papers": {{"documents", "rules"}, {reports + "=", other + "="}},
		reports:    {{"documents", "papers", "rules"}, {other + "="}},
	} {
		l := newLaptop(t)
		l.goos = "linux"
		s := searchLaptop{l, t}
		dir := practice(t, l)
		teamSearch(l, teamKey)
		l.podman = serveSearch(t)
		rules := filepath.Join(l.places.Home, "rules")
		mkdirs(t, filepath.Join(l.places.Home, "papers"), rules)
		l.must(dir, "search", "add", "documents", "~/papers")
		l.mustType(teamKey, dir, "search", "add", reports)
		menu := &student{t: t, answers: []string{row, "Stop searching it"}}
		l.form = func(f *huh.Form) error {
			if len(menu.answers) == 1 { // the folder's own menu is open
				l.changeProjects(func(now *project.List) {
					p := &now.Projects[0]
					p.SearchFolders, p.SearchVia = append(p.SearchFolders, rules), append(p.SearchVia, project.Via{At: teamAddress, Folder: "행정 2026"})
				})
			}
			return menu.form(f)
		}
		r := l.in(dir, "search")
		if l.form = nil; r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice no longer search "+row+".") {
			t.Errorf("stop searching %s: %d %q %q", row, r.code, r.out, r.err)
		}
		var near []string
		for _, f := range projects(t, l).Projects[0].SearchFolders {
			near = append(near, filepath.Base(f))
		}
		if !slices.Equal(near, left[0]) || !slices.Equal(s.via(0), left[1]) {
			t.Errorf("without %s, the list: %q and %q", row, near, s.via(0))
		}
	}
}

// The key of a document search is no key of a model: no project takes it as
// its own, no agent, and no app, also when a project of an older kingo-pod
// ticked it.
func TestSearchKeyOpensNoModel(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	teamSearch(l, teamKey)
	l.mustType(teamKey, dir, "search", "add", teamName+"/reports")
	const says = `your key "search at search" opens the document search at ` + teamName + `, and no model`
	own := filepath.Join(l.places.Home, "projects", "own")
	if r := l.run("", "projects", "new", own, "--key", "search at search"); r.code == 0 || !strings.Contains(r.err, says) || len(projects(t, l).Projects) != 1 {
		t.Errorf("kp projects new --key: %d %q", r.code, r.err)
	}
	if r := l.run("", "kpc", dir, "--key", "search at search"); r.code == 0 || !strings.Contains(r.err, says) {
		t.Errorf("kpc --key: %d %q", r.code, r.err)
	}
	if r := l.run("", "status", "--all"); !strings.Contains(r.out, "search at search (the document search at "+teamName+")") {
		t.Errorf("kp status --all: %q", r.out)
	}
	f := searchLaptop{l, t}.keys()
	if mine := f.ForModels(); len(mine) != len(f.Keys)-1 || slices.ContainsFunc(mine, func(k keys.Key) bool { return k.Search() != "" }) {
		t.Errorf("the keys for a model: %v", mine)
	}
	a, _ := l.app()
	k, _ := f.Find("search at search")
	ks, err := a.appKeys(&project.Project{Course: "kt-2027", Keys: map[string]string{k.Kind: k.ID()}}, &course.Spec{Apps: course.Apps{From: "2.0.0"}})
	if err != nil || len(ks) != 0 {
		t.Errorf("the apps get %v, %v", ks, err)
	}
	// also while models.toml cannot be read: it says nothing of this key
	if err := os.WriteFile(l.places.ModelsFile(), []byte("broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	ms, err := a.loadModels(nil, nil)
	if km := ms.of(k, nil); err == nil || km.From != noModel {
		t.Errorf("with a broken models.toml: %v, %+v", err, km)
	}
}

// What the student pastes by mistake never leaves the laptop, also a key
// whose beginning says nothing, such as a team's for its own model.
func TestSearchTakesNoOtherKey(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	const model = "0123456789abcdef-of-the-model"
	searchLaptop{l, t}.keepKey(keys.Key{Name: "team model", Kind: "team", Value: model})
	l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		if auth := r.Header.Get("Authorization"); auth != "" {
			t.Errorf("the search got %q", auth)
		}
		w.WriteHeader(http.StatusUnauthorized)
	})
	if r := l.typed(model, dir, "search", "add", teamName+"/reports"); r.code == 0 || !strings.Contains(r.err, `this is your key "team model", which is for team. Nothing changed`) {
		t.Errorf("another key: %d %q", r.code, r.err)
	}
}

// The search moves to another address and keeps its keys: the key of the old
// address goes to the new one only once the student took it off the old one.
func TestSearchMoves(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	searchLaptop{l, t}.keepKey(keys.Key{Name: "search at old", Kind: keys.SearchKind("https://old.example.org"), Value: teamKey})
	teamSearch(l, teamKey)
	add := func() result { return l.typed(teamKey, dir, "search", "add", teamName+"/reports") }
	if r := add(); r.code == 0 || !strings.Contains(r.err, `If that search moved here, remove the key first: kp keys remove "search at old"`) {
		t.Errorf("before: %d %q", r.code, r.err)
	}
	if r := l.run("", "keys", "remove", "search at old", "--yes"); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := add(); r.code != 0 || len(projects(t, l).Projects[0].SearchVia) != 1 {
		t.Errorf("after: %d %q", r.code, r.err)
	}
}

// A key without its value, in a file changed by hand, opens nothing: the
// agent starts without the search.
func TestSearchKeyWithoutValue(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	teamSearch(l, teamKey)
	l.mustType(teamKey, dir, "search", "add", teamName+"/reports")
	kept := slices.DeleteFunc(strings.Split(read(t, l.places.KeysFile()), "\n"), func(line string) bool { return strings.Contains(line, teamKey) })
	if err := os.WriteFile(l.places.KeysFile(), []byte(strings.Join(kept, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
	s := searchLaptop{l, t}
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "The agent starts without it.") || !s.note(teamDown) || s.note(teamUpNote) {
		t.Errorf("kpc: %d %q", r.code, r.err)
	}
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, "✗ The search at "+teamName+" does not accept your search key") || strings.Contains(r.out, "Touch ID guards") {
		t.Errorf("kp status: %q", r.out)
	}
}

// An address that kingo-pod would not have written, in a file changed by
// hand, gets no key, and kp takes it out again.
func TestSearchAddressChangedByHand(t *testing.T) {
	for _, at := range []string{"http://search.example.org", "https://kim@search.example.org", "https://search.example.org?a=1", "https://Search.example.org", "https://localhost:3301", "http://127.0.0.1:5678"} {
		l := newLaptop(t)
		l.goos = "linux"
		dir := practice(t, l)
		installed(t, l, "nono", "claude")
		searchLaptop{l, t}.keepKey(keys.Key{Name: "by hand", Kind: keys.SearchKind(at), Value: teamKey})
		l.changeProjects(func(now *project.List) { now.Projects[0].SearchVia = []project.Via{{At: at, Folder: "reports"}} })
		a, _ := l.app()
		a.HTTP = &http.Client{Transport: noRequests{t}}
		if _, err := a.askSearchAt(t.Context(), at, teamKey, time.Second); err == nil || !strings.Contains(err.Error(), "gets no key") {
			t.Errorf("%s: %v", at, err)
		}
		if r := l.run("", "kpc", dir); r.code != 0 || envOf(l.execEnv)(search.TokenVarAt(0)) != "" || !strings.Contains(r.err, fmt.Sprintf("! The address %q gets no key", at)) {
			t.Errorf("%s: kpc: %d %q", at, r.code, r.err)
		}
		if r := l.run("", "doctor"); !strings.Contains(r.out, fmt.Sprintf("✗ The address %q gets no key", at)) {
			t.Errorf("%s: kp doctor: %q", at, r.out)
		}
		if r := l.in(dir, "search"); !strings.Contains(r.out, "  "+search.Show(at)+"/reports   no answer now\n") {
			t.Errorf("%s: the list: %q", at, r.out)
		}
		if r := l.in(dir, "search", "remove", search.Show(at)+"/reports"); r.code != 0 || len(projects(t, l).Projects[0].SearchVia) != 0 {
			t.Errorf("%s: remove: %d %q", at, r.code, r.err)
		}
	}
}

// noRequests fails the test at any request.
type noRequests struct{ t *testing.T }

func (n noRequests) RoundTrip(r *http.Request) (*http.Response, error) {
	n.t.Errorf("a request to %s", r.URL)
	return nil, http.ErrAbortHandler
}

// A key that Touch ID guards: kp status looks without it, and a start opens
// it with the finger of the model's key.
func TestSearchKeyBehindTouchID(t *testing.T) {
	l, _, dir := touchLaptop(t)
	teamSearch(l, teamKey)
	l.mustType(teamKey, dir, "search", "add", teamName+"/reports")
	if l.keysFileHolds(teamKey) {
		t.Error("the key lies open in keys.toml")
	}
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, "Documents  "+teamName+"/reports   answers\n") {
		t.Errorf("kp status: %q", r.out)
	}
	if r := l.run("", "status", "--all"); !strings.Contains(r.out, "✓ The search at "+teamName+" answers. Touch ID guards your search key for it, so kingo-pod did not try the key") {
		t.Errorf("kp status --all: %q", r.out)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || envOf(l.execEnv)(search.TokenVarAt(0)) != teamKey {
		t.Errorf("kpc: %d %q", r.code, r.err)
	}
}

// Without a yes the key stays, and a project that another terminal removes
// while the student looks for the key stays away.
func TestSearchKeyStays(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	open := teamSearch(l, teamKey, "kim-new-0123456789abcdef")
	l.mustType(teamKey, dir, "search", "add", teamName+"/reports")
	if r := l.run("kim-new-0123456789abcdef", "keys", "add", "search at search"); r.code == 0 || !strings.Contains(r.err, `kp keys add "search at search" --replace`) {
		t.Errorf("without --replace: %d %q", r.code, r.err)
	}
	if r := l.run("", "keys", "add", "search at search", "--replace", "--kind", "openai"); r.code != 2 || !strings.Contains(r.err, "is for the document search at "+teamName) {
		t.Errorf("with --kind: %d %q", r.code, r.err)
	}
	if f, _ := keys.Load(l.places.KeysFile()); func() string { k, _ := f.Find("search at search"); return k.Value }() != teamKey {
		t.Error("another key took its place")
	}
	l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		l.changeProjects(func(now *project.List) { now.Projects = nil })
		open(w, r)
	})
	if r := l.in(dir, "search", "add", teamName+"/reports"); r.code == 0 || !strings.Contains(r.err, "another kingo-pod removed the project meanwhile") || len(projects(t, l).Projects) != 0 {
		t.Errorf("a project that went: %d %q", r.code, r.err)
	}
}
