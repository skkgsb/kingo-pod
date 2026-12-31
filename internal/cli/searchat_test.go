package cli

import (
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

const (
	teamAddress = "https://search.example.org"
	teamKey     = "kim-0123456789abcdef0123456789abcdef"
	teamUpNote  = "on another computer: the MCP server documents-search (" + teamAddress + ")"
	teamDown    = "another computer (" + teamAddress + "), but that search did not answer this time"
)

// teamSearch has a document search on another computer answer at
// teamAddress, to whoever has one of the keys it holds.
func teamSearch(l *laptop, takes ...string) http.HandlerFunc {
	return l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !slices.Contains(takes, key) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"serverInfo":{"name":"documents","version":"1.0.0"}}}`)
	})
}

// teamIs has h answer at teamAddress, and returns it.
func (l *laptop) teamIs(h http.HandlerFunc) http.HandlerFunc {
	l.team.Store(&h)
	return h
}

// noTeam is the laptop away from the network of the search.
func noTeam(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }

// kp projects search add <address> (Frank, 31 Dec 2026): the project's
// agents ask a document search on another computer, with a key that lies
// with the student's others. Nothing starts here and no port opens; when
// it does not answer, the agent starts without it and knows.
func TestSearchAtAnAddress(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	s := searchLaptop{l, t}
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	f := serveSearch(t)
	l.podman = f
	at := func(i int) []string { return projects(t, l).Projects[i].SearchAt }
	kept := func() *keys.File {
		t.Helper()
		k, err := keys.Load(l.places.KeysFile())
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	before := len(kept().Keys)
	add := func(input, address, dir string) result {
		return l.run(input, "projects", "search", "add", address, dir)
	}
	refused := func(what string, r result, says string) {
		t.Helper()
		if r.code == 0 || !strings.Contains(r.err, says) || len(at(0)) != 0 || len(kept().Keys) != before {
			t.Errorf("%s: %d %q, %v", what, r.code, r.err, at(0))
		}
	}

	refused("http", add(teamKey, "http://search.example.org", dir), "It takes an https address, such as https://search.example.org")
	refused("this laptop", add(teamKey, "https://localhost", dir), "localhost")
	l.teamIs(noTeam)
	refused("no answer", add(teamKey, teamAddress, dir), "the document search at "+teamAddress+" does not answer")
	l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"serverInfo":{"name":"documents"}}}`)
	})
	refused("a search that is open to all", add(teamKey, teamAddress, dir), "no document search of kingo-pod answers there")
	open := teamSearch(l, teamKey)
	var asked atomic.Int32
	l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			asked.Add(1)
		}
		open(w, r)
	})
	refused("OpenRouter's key, a slip of the paste", add(goodKey, teamAddress, dir), "this looks like a key for OpenRouter, not for the document search at "+teamAddress)
	if asked.Load() != 0 {
		t.Error("the search got OpenRouter's key")
	}
	refused("a wrong key", add("kim-wrong-0123456789", teamAddress, dir), "does not take this key")
	refused("no key", add("\n", teamAddress, dir), "you gave no key")

	r := add(teamKey+"\n", teamAddress+"/mcp", dir)
	if r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice ask the document search at "+teamAddress+" from their next start.") ||
		!strings.Contains(r.out, "nothing starts for it here") || !strings.Contains(r.out, "goes to its model's provider") ||
		!strings.Contains(r.out, "To stop asking there: kp projects search remove "+teamAddress) || strings.Contains(r.out+r.err, teamKey) {
		t.Fatalf("add: %d %q %q", r.code, r.out, r.err)
	}
	k, ok := kept().Find("search at search")
	if !ok || k.Search() != teamAddress || k.Value != teamKey || !slices.Equal(at(0), []string{teamAddress}) {
		t.Errorf("kept: %+v, %v", k, at(0))
	}
	if p := projects(t, l).Projects[0]; p.Search != "" || isDir(filepath.Join(dir, "documents")) {
		t.Errorf("the search on this laptop came on too: %+v", p)
	}
	if r := add("", teamAddress, dir); r.code != 0 || !strings.Contains(r.out, "ask the document search at "+teamAddress+" already") {
		t.Errorf("again: %d %q %q", r.code, r.out, r.err)
	}

	// the agent gets the server and the key; nothing starts, no port opens
	key := func() string { return envOf(l.execEnv)(search.TokenVarAt(0)) }
	if r := l.run("", "kpc", dir); r.code != 0 || key() != teamKey || s.token() != "" || !s.note(teamUpNote) || s.note(searchUpNote) || s.note(searchDownNote) {
		t.Errorf("kpc: %d %q, %q", r.code, r.err, l.exec)
	}
	if f.called("run") != 0 || strings.Contains(read(t, profileFile(t, l, "kingo-claude-course-key")), strconv.Itoa(apps.SearchPort)) {
		t.Errorf("a container or a port for it: %v", f.calls)
	}
	// beside the search on this laptop
	if r := l.run("", "projects", "search", "on", dir); r.code != 0 {
		t.Fatalf("on: %q", r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || key() != teamKey || s.token() == "" || !s.note(teamUpNote) || !s.note(searchUpNote) {
		t.Errorf("kpc with both: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "search", "off", dir); r.code != 0 || !strings.Contains(r.out, "search no documents on this laptop any more") ||
		!strings.Contains(r.out, "They still ask the document search at "+teamAddress) || len(at(0)) != 1 {
		t.Errorf("off: %d %q %q", r.code, r.out, r.err)
	}

	// a second project takes the key that is there
	other := filepath.Join(l.places.Home, "projects", "team")
	if r := l.run("", "projects", "new", other); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := add("", teamAddress, other); r.code != 0 || len(kept().Keys) != before+1 || !slices.Equal(at(1), at(0)) {
		t.Errorf("a second project: %d %q, %v", r.code, r.err, at(1))
	}

	// the keys, the status, the check
	if r := l.run("", "keys"); !strings.Contains(r.out, "opens the document search at "+teamAddress) || strings.Contains(r.out, teamKey) {
		t.Errorf("kp keys: %q", r.out)
	}
	if r := l.run("", "keys", "check", "search at search"); r.code != 0 || !strings.Contains(r.out, "✓ The document search at "+teamAddress+" accepts your key") {
		t.Errorf("kp keys check: %d %q %q", r.code, r.out, r.err)
	}
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, teamAddress+" · answers") {
		t.Errorf("kp status: %q", r.out)
	}

	// the person who runs it took the key away: kpc says so and starts
	teamSearch(l)
	if r := l.run("", "kpc", dir); r.code != 0 || key() != "" || !s.note(teamDown) || s.note(teamUpNote) || !strings.Contains(r.err, "does not take your key \"search at search\" any more") ||
		!strings.Contains(r.err, "The agent starts without it.") {
		t.Errorf("a key taken away: %d %q", r.code, r.err)
	}
	if r := l.run("", "status"); !strings.Contains(r.out, teamAddress+" · does not take your key any more") {
		t.Errorf("kp status: %q", r.out)
	}
	if r := l.run("", "keys", "check", "search at search"); r.code == 0 || !strings.Contains(r.out, "does not accept your key") {
		t.Errorf("kp keys check: %d %q", r.code, r.out)
	}
	// a new key under the same name, for both projects
	const newKey = "kim-new-0123456789abcdef"
	teamSearch(l, newKey)
	if r := l.run("kim-half\n", "keys", "add", "search at search", "--replace"); r.code == 0 || !strings.Contains(r.err, "does not take this key") {
		t.Errorf("a wrong new key: %d %q %q", r.code, r.out, r.err)
	}
	if k, _ := kept().Find("search at search"); k.Value != teamKey {
		t.Errorf("a key that the search refuses took the place of the one there")
	}
	if r := add(newKey, teamAddress, dir); r.code != 0 || !strings.Contains(r.err, "does not take your key \"search at search\" any more") || len(kept().Keys) != before+1 {
		t.Errorf("a new key: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run(newKey+"\n", "keys", "add", "search at search", "--replace"); r.code != 0 || !strings.Contains(r.out, "The document search at "+teamAddress+" accepts it.") {
		t.Errorf("kp keys add --replace: %d %q %q", r.code, r.out, r.err)
	}
	if k, _ := kept().Find("search at search"); k.Value != newKey {
		t.Errorf("the key is still the one of before")
	}
	// away from its network, and in a dry run, which asks nobody
	l.teamIs(noTeam)
	if r := l.run("", "kpc", dir); r.code != 0 || key() != "" || !s.note(teamDown) || !strings.Contains(r.err, "or over a VPN. The agent starts without it.") {
		t.Errorf("no answer: %d %q", r.code, r.err)
	}
	if r := l.run("", "status"); !strings.Contains(r.out, teamAddress+" · does not answer now") {
		t.Errorf("kp status: %q", r.out)
	}
	l.env["KINGO_DRY_RUN"] = "1"
	if r := l.run("", "kpc", dir); r.code != 0 || strings.Contains(r.err, teamAddress) {
		t.Errorf("a dry run: %d %q", r.code, r.err)
	}
	delete(l.env, "KINGO_DRY_RUN")

	// away with it: the key stays until the student removes it
	if r := l.run("", "projects", "search", "remove", teamAddress, dir); r.code != 0 || !strings.Contains(r.out, "no longer ask the document search at "+teamAddress) || strings.Contains(r.out, "kp keys remove") || len(at(0)) != 0 {
		t.Errorf("remove: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "projects", "search", "remove", teamAddress, dir); r.code == 0 || !strings.Contains(r.err, "do not ask a document search at "+teamAddress) {
		t.Errorf("remove again: %d %q", r.code, r.err)
	}
	// back again, with the key that stayed
	teamSearch(l, newKey)
	if r := add("", teamAddress, dir); r.code != 0 || len(kept().Keys) != before+1 || len(at(0)) != 1 {
		t.Errorf("add after remove: %d %q %q", r.code, r.out, r.err)
	}
	l.teamIs(noTeam)
	// the key gone under a project that still asks
	if r := l.run("", "keys", "remove", "search at search", "--yes"); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := l.run("", "kpc", other); r.code != 0 || !strings.Contains(r.err, "There is no key for the document search at "+teamAddress+" any more. To give it one: kp projects search add "+teamAddress) {
		t.Errorf("without its key: %d %q", r.code, r.err)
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
	if r := l.run(teamKey, "projects", "search", "add", teamAddress, dir); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := l.run("", "keys", "remove", "search at search", "--yes"); r.code != 0 {
		t.Fatal(r.err)
	}
	f, err := keys.Load(l.places.KeysFile())
	if err != nil {
		t.Fatal(err)
	}
	const other = "other-0123456789abcdef0123456789abcdef"
	f.Keys = append(f.Keys, keys.Key{Name: "search at search", Kind: keys.SearchKind("https://search.example.com"), Value: other})
	if err := f.Save(l.places.KeysFile()); err != nil {
		t.Fatal(err)
	}
	var asked atomic.Int32
	l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		asked.Add(1)
		w.WriteHeader(http.StatusUnauthorized)
	})
	l.cwd = dir
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "There is no key for the document search at "+teamAddress) {
		t.Errorf("kpc: %d %q", r.code, r.err)
	}
	if r := l.run("", "status"); !strings.Contains(r.out, teamAddress+" · there is no key for it. To give it one: kp projects search add "+teamAddress) {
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
	const old = "https://old.example.org"
	list := projects(t, l)
	list.Projects[0].SearchAt = []string{old}
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	open := teamSearch(l, teamKey)
	l.teamIs(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "Bearer "+teamKey { // the key is here: the other terminal was first
			now := projects(t, l)
			now.Projects[0].SearchAt = nil
			if err := now.Save(l.places.ProjectsFile()); err != nil {
				t.Error(err)
			}
		}
		open(w, r)
	})
	if r := l.run(teamKey, "projects", "search", "add", teamAddress, dir); r.code != 0 {
		t.Fatal(r.err)
	}
	if at := projects(t, l).Projects[0].SearchAt; !slices.Equal(at, []string{teamAddress}) {
		t.Errorf("the searches of the project: %v", at)
	}
}
