package cli

import (
	"context"
	"errors"
	"maps"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
	"github.com/skkgsb/kingo-pod/v2/internal/serve"
)

// servingLaptop is a computer with Linux, Podman and systemd, and the
// folders ~/papers and ~/rules with documents.
func servingLaptop(t *testing.T) (s searchLaptop, f *fakePodman, papers, rules string) {
	l := newLaptop(t)
	l.goos = "linux"
	f = serveSearch(t)
	l.podman = f
	l.output = func(_ context.Context, name string, args ...string) ([]byte, error) {
		// loginctl show-user says yes once enable-linger ran
		if name == "loginctl" && slices.ContainsFunc(l.commands, func(c []string) bool {
			return slices.Equal(c, []string{"loginctl", "enable-linger", strconv.Itoa(os.Getuid())})
		}) {
			return []byte("yes\n"), nil
		}
		return []byte("no\n"), nil
	}
	papers, rules = filepath.Join(l.places.Home, "papers"), filepath.Join(l.places.Home, "rules")
	mkdirs(t, papers, rules)
	return searchLaptop{l, t}, f, papers, rules
}

var searchKey = regexp.MustCompile(`\b[0-9a-f]{64}\b`)

// keyIn is the first search key in what kp printed; "" for none.
func keyIn(out string) string { return searchKey.FindString(out) }

// serve runs kp search serve.
func (s searchLaptop) serve(args ...string) result {
	s.t.Helper()
	return s.run("", append([]string{"search", "serve"}, args...)...)
}

// kept are the folders whose indexes the search keeps, for nobody now.
func (s searchLaptop) kept() []string { return slices.Sorted(maps.Values(s.access()["kept"])) }

// serving is kp search serve in a terminal, with what the student answers.
func (s searchLaptop) serving(answers ...string) (result, []string) {
	s.t.Helper()
	return s.answering(s.places.Home, answers, "search", "serve")
}

// change changes the list, as kp in another terminal does.
func (s searchLaptop) change(do func(*serve.List)) {
	s.t.Helper()
	a, _ := s.app()
	if _, err := a.changeServing(func(l *serve.List) error { do(l); return nil }); err != nil {
		s.t.Error(err)
	}
}

// anotherHolds takes the lock in file, as another kingo-pod does, until
// release, or until the test ends.
func anotherHolds(t *testing.T, file string) (release func()) {
	t.Helper()
	release, err := fsx.Lock(file)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	return release
}

// behind runs kp search serve while another kingo-pod is at the apps, as for
// a download. goOn ends that, and gives what this one said.
func (s searchLaptop) behind(args ...string) (goOn func() result) {
	s.t.Helper()
	release := anotherHolds(s.t, s.places.AppsLock())
	done := make(chan result, 1)
	go func() { done <- s.serve(args...) }()
	return func() result {
		release()
		return <-done
	}
}

// waitsForTheList runs do, which waits while another kingo-pod changes the
// list.
func (s searchLaptop) waitsForTheList(do func() error) error {
	s.t.Helper()
	unlock := anotherHolds(s.t, s.places.ProjectsLock())
	defer unlock()
	done := make(chan error, 1)
	go func() { done <- do() }()
	select {
	case err := <-done:
		s.t.Error("kp did not wait for the list")
		return err
	case <-time.After(100 * time.Millisecond):
	}
	unlock()
	return <-done
}

// atOnce runs do while another kingo-pod is at the apps, as for a download:
// do waits for nothing.
func (s searchLaptop) atOnce(do func() result) result {
	s.t.Helper()
	release := anotherHolds(s.t, s.places.AppsLock())
	defer release()
	late := time.AfterFunc(5*time.Second, release)
	r := do()
	if !late.Stop() {
		s.t.Error("kp waited for another one")
	}
	return r
}

// often is how often kp search serve keep looks in most tests.
const often = 20 * time.Millisecond

// keep runs kp search serve keep as the service does, with a look every so
// often, and gives the func that waits for its end.
func (s searchLaptop) keep(every time.Duration) (wait func() int) {
	a, _ := s.app()
	a.ServeEvery = every
	done := make(chan int, 1)
	go func() { done <- a.Run(serve.Keep) }()
	return func() int {
		s.t.Helper()
		select {
		case code := <-done:
			return code
		case <-time.After(20 * time.Second):
			s.t.Fatal("kp search serve keep did not end")
			return 0
		}
	}
}

// until waits for ok, which the service brings about.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s did not come", what)
		}
	}
}

// systemctlStop is how systemd ends the service.
func systemctlStop(t *testing.T) {
	t.Helper()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
}

// enabled reports whether the service runs with the computer, by what kp
// told systemd last, and its file is there.
func (s searchLaptop) enabled() bool {
	on := false
	for _, c := range s.commands {
		if begins(c, []string{"systemctl", "--user", "enable", serve.Service}) {
			on = true
		} else if begins(c, []string{"systemctl", "--user", "disable"}) {
			on = false
		}
	}
	return on && exists(s.places.UserUnit(serve.Service))
}

// ran counts the commands of the system that began with words.
func (l *laptop) ran(words ...string) int {
	n := 0
	for _, c := range l.commands {
		if begins(c, words) {
			n++
		}
	}
	return n
}

// refuse has the commands of the system that begin with words fail.
func (l *laptop) refuse(words ...string) {
	l.refuses = func(c []string) error {
		if begins(c, words) {
			return errors.New("exit status 1")
		}
		return nil
	}
}

// kp search serve (Frank, 31 Dec 2026; 2 Jan 2027: a list of folders): each
// person has a search key and folders of their own, the search runs without
// an agent, and kp down leaves it. Here without an address: for programs on
// this computer, such as a web server of the student's own.
func TestServe(t *testing.T) {
	s, f, papers, rules := servingLaptop(t)
	unit := s.places.UserUnit(serve.Service)

	if r := s.serve(); r.code != 0 || r.out != "Nobody else can search here. To let a person search a folder: kp search serve add ~/reports kim\n" {
		t.Errorf("nobody: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("on"); r.code == 0 || !strings.Contains(r.err, "nobody is on your list, and this computer has no address for others. For example: kp search serve add ~/reports kim") || exists(unit) {
		t.Errorf("on, with nobody: %d %q", r.code, r.err)
	}
	if r := s.serve("off"); r.code != 0 || r.out != "Nobody else can search here anyway. Nothing changed.\n" {
		t.Errorf("off, with nobody: %d %q %q", r.code, r.out, r.err)
	}
	r := s.serve("add", "~/papers", "kim")
	kim := keyIn(r.out)
	if r.code != 0 || len(kim) != 64 || r.out != "✓ kim can search ~/papers.\n"+
		"  But only on this computer, at http://127.0.0.1:3301/mcp. For other computers, give it an address: kp search serve on search.example.org\n\n"+
		"The search key of kim: "+kim+"\n\n"+
		"What their agents find goes to the providers of their models. This computer cannot see which ones, so agree on them.\n" {
		t.Fatalf("add: %d %q %q", r.code, r.out, r.err)
	}
	if got := s.opens(kim); !opensOnly(got, "papers", search.ID(papers)) || !slices.Equal(mounts(f), []string{papers + ":/folders/" + search.ID(papers) + ":ro"}) {
		t.Errorf("kim opens %v, mounted: %v", got, mounts(f))
	}
	if text := read(t, unit); !strings.Contains(text, `ExecStart="`+s.places.Program()+`" search serve keep`) {
		t.Errorf("the service:\n%s", text)
	}
	if s.ran("systemctl", "--user", "daemon-reload") != 1 || s.ran("systemctl", "--user", "enable", serve.Service) != 1 || s.ran("systemctl", "--user", "restart", serve.Service) != 1 || s.ran("loginctl", "enable-linger") != 1 {
		t.Errorf("systemd: %v", s.commands)
	}
	if r := s.serve("add", "kim", "~/papers"); r.code != 0 || r.out != "kim can search ~/papers already.\n" {
		t.Errorf("add again: %d %q %q", r.code, r.out, r.err)
	}

	// a second person, with a key of their own; the folder of the first is
	// mounted once
	r = s.serve("add", "park", papers, rules)
	park := keyIn(r.out)
	if got := s.opens(park); r.code != 0 || park == kim || len(got) != 2 || got["papers"] != search.ID(papers) || got["rules"] != search.ID(rules) || len(mounts(f)) != 2 ||
		!strings.Contains(r.out, "✓ park can search ~/papers and ~/rules.\n") {
		t.Errorf("park: %d %q %q opens %v, mounted: %v", r.code, r.out, r.err, got, mounts(f))
	}
	if got := s.opens(kim); !opensOnly(got, "papers", search.ID(papers)) {
		t.Errorf("kim opens %v once park is there", got)
	}
	if s.ran("loginctl", "enable-linger") != 1 {
		t.Error("kp turned lingering on again")
	}
	// one more folder, without add: the same key
	if r := s.serve("~/rules", "kim"); r.code != 0 || keyIn(r.out) != "" || !strings.Contains(r.out, "✓ kim can search ~/rules.\n") || !strings.Contains(r.out, "  The search key of kim stays the same.\n") || len(s.opens(kim)) != 2 {
		t.Errorf("one more: %d %q %q, opens %v", r.code, r.out, r.err, s.opens(kim))
	}
	if r := s.serve("show", "kim"); r.code != 0 || r.out != "\nThe search key of kim: "+kim+"\n" {
		t.Errorf("show: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("show", "lee"); r.code == 0 || !strings.Contains(r.err, "lee is not on your list. On it: kim and park") {
		t.Errorf("show another: %d %q", r.code, r.err)
	}
	f.docs = `{"` + search.ID(papers) + `": {"looked": true, "read": 12}}`
	if r := s.serve(); !strings.Contains(r.out, "  ~/rules    added within a minute   kim, park\n") {
		t.Errorf("a folder that the search does not know yet: %q", r.out)
	}
	f.docs = `{"` + search.ID(papers) + `": {"looked": true, "read": 12}, "` + search.ID(rules) + `": {"looked": true, "read": 3}}`
	if r := s.serve(); r.code != 0 || r.out != "Others search here, on this computer only:\n  ~/papers   12 documents   kim, park\n  ~/rules    3 documents    kim, park\n" {
		t.Errorf("list: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "status"); !strings.Contains(r.out, "Others     search here: kim and park · who may search what: kp search serve\n") {
		t.Errorf("status: %q", r.out)
	}

	// kp down leaves the search, and says so; --all stops it too
	if r := s.run("", "down"); r.code != 0 || f.called("stop", "-t", "10", apps.SearchContainer) != 0 ||
		!strings.Contains(r.out, "  The document search goes on running, because others search here: kim and park. To stop it too: kp down --all\n") {
		t.Errorf("down: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "down", "--all"); r.code != 0 || f.called("stop", "-t", "10", apps.SearchContainer) != 1 || s.ran("systemctl", "--user", "stop", serve.Service) != 1 ||
		!strings.Contains(r.out, "  Until it runs again, kim and park cannot search here. kp search serve on starts it, and so does a restart of this computer.\n") {
		t.Errorf("down --all: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve(); r.out != "! The search does not run now. To start it: kp search serve on. What went wrong before: journalctl --user -u "+serve.Service+"\n"+
		"Others search here, on this computer only:\n  ~/papers   kim, park\n  ~/rules    kim, park\n" {
		t.Errorf("list after down --all: %q", r.out)
	}
	if r := s.serve("on"); r.code != 0 || r.out != "✓ Others can search here, on this computer only, also after a restart.\n" || f.called("start", apps.SearchContainer) != 1 || s.opens(kim) == nil {
		t.Errorf("on: %d %q %q", r.code, r.out, r.err)
	}

	// a folder less for one, then the person; the other one stays
	if r := s.serve("remove", "~/papers", "park"); r.code != 0 || r.out != "✓ park can no longer search ~/papers.\n" || !opensOnly(s.opens(park), "rules", search.ID(rules)) || len(s.opens(kim)) != 2 {
		t.Errorf("a folder less: %d %q %q, opens %v", r.code, r.out, r.err, s.opens(park))
	}
	if r := s.serve("remove", "park", "~/papers"); r.code == 0 || !strings.Contains(r.err, "park cannot search ~/papers anyway. Nothing changed") {
		t.Errorf("again: %d %q", r.code, r.err)
	}
	if r := s.serve("remove", "park"); r.code != 0 || r.out != "✓ park is off your list: the search key opens nothing any more.\n" || s.opens(park) != nil || s.opens(kim) == nil || !exists(unit) {
		t.Errorf("remove park: %d %q %q", r.code, r.out, r.err)
	}
	// added again, a person gets another key: the old one stays shut
	r = s.serve("add", "park", "~/rules")
	again := keyIn(r.out)
	if r.code != 0 || again == park || s.opens(park) != nil || s.opens(again) == nil {
		t.Errorf("added again: %d %q", r.code, r.err)
	}
	// a folder that nobody else may search any more: who has no other one
	// is off the list
	if r := s.serve("remove", "rules"); r.code != 0 || r.out != "✓ Nobody else can search ~/rules any more. The folder stays as it is.\n  park is off your list: the search key opens nothing any more.\n" ||
		s.opens(again) != nil || !opensOnly(s.opens(kim), "papers", search.ID(papers)) || !isDir(rules) {
		t.Errorf("remove a folder: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("add", "~/rules", "park", "lee"); r.code != 0 || len(searchKey.FindAllString(r.out, -1)) != 2 || !strings.Contains(r.out, "✓ park and lee can search ~/rules.\n") {
		t.Errorf("two people: %d %q %q", r.code, r.out, r.err)
	}
	s.serve("remove", "lee")

	// off: nobody searches, and no service runs; the list stays, and what
	// the search noted of the documents
	stopped := f.called("stop", "-t", "10", apps.SearchContainer)
	r = s.serve("off")
	if r.code != 0 || !strings.HasPrefix(r.out, "✓ Nobody else can search here now. Your list and the search keys stay.\n  To go on: kp search serve on\n") || !strings.Contains(r.out, "loginctl disable-linger") ||
		s.enabled() || s.ran("systemctl", "--user", "disable", "--now", "--no-block", serve.Service) != 1 {
		t.Errorf("off: %d %q %q", r.code, r.out, r.err)
	}
	both := sorted([]string{search.ID(papers), search.ID(rules)})
	if len(s.access()) != 1 || !slices.Equal(s.kept(), both) || f.called("stop", "-t", "10", apps.SearchContainer) != stopped+1 || f.called("volume", "rm", apps.SearchContainer) != 0 {
		t.Errorf("after off: the list: %v", s.access())
	}
	if r := s.run("", "status"); strings.Contains(r.out, "Others ") {
		t.Errorf("status when it is off: %q", r.out)
	}
	if r := s.serve(); r.code != 0 || r.out != "Nobody else can search here now. Your list is still there:\n  ~/papers   kim\n  ~/rules    park\n" {
		t.Errorf("list when it is off: %d %q", r.code, r.out)
	}
	// a new person does not let the others in again
	if r := s.serve("add", "~/papers", "lee"); r.code != 0 || !strings.HasPrefix(r.out, "✓ lee can search ~/papers.\n  But nobody can search here now. To go on: kp search serve on\n") || keyIn(r.out) == "" || s.enabled() || s.opens(kim) != nil || s.opens(keyIn(r.out)) != nil {
		t.Errorf("add when it is off: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("show", "lee"); !strings.HasPrefix(r.out, "Nobody can search here now. To go on: kp search serve on\n") {
		t.Errorf("show when it is off: %q", r.out)
	}
	s.serve("remove", "lee")
	if r := s.serve("on"); r.code != 0 || r.out != "✓ kim and park can search here again, on this computer only.\n" || len(s.opens(kim)) != 1 || s.kept() != nil || !s.enabled() {
		t.Errorf("on again: %d %q %q, opens %v", r.code, r.out, r.err, s.opens(kim))
	}
	// the last person: the serving ends by itself, and what the search
	// noted goes
	s.serve("remove", "park")
	networks := f.called("network", "rm", apps.SearchContainer)
	if r := s.serve("remove", "~/papers", "kim"); r.code != 0 || !strings.HasPrefix(r.out, "✓ kim can no longer search ~/papers.\n  kim is off your list: the search key opens nothing any more.\n  Nobody is on your list now.\n") || !strings.Contains(r.out, "loginctl disable-linger") ||
		s.enabled() || s.access() != nil || f.called("volume", "rm", apps.SearchContainer) != 1 || f.called("network", "rm", apps.SearchContainer) != networks+1 {
		t.Errorf("the last one: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("remove", "kim"); r.code == 0 || !strings.Contains(r.err, "nobody is on your list. Nothing changed") {
		t.Errorf("remove with nobody: %d %q", r.code, r.err)
	}
}

func exists(file string) bool {
	_, err := os.Lstat(file)
	return err == nil
}

// Words come in any order, and a word that could be a folder or a person is
// taken for neither: the wrong one would let somebody search a folder that
// nobody named.
func TestServeWords(t *testing.T) {
	s, _, papers, rules := servingLaptop(t)
	s.cwd = s.places.Home
	refused := func(says string, args ...string) {
		t.Helper()
		before, _ := os.ReadFile(s.places.ServeFile())
		r := s.serve(args...)
		after, _ := os.ReadFile(s.places.ServeFile())
		if r.code == 0 || !strings.Contains(r.err, says) || string(before) != string(after) {
			t.Errorf("%q: %d %q %q", args, r.code, r.out, r.err)
		}
	}
	refused(`"papers" would be a person here, but there is a folder of that name too. For the folder, type: ./papers. Nothing changed`, "add", "papers", "kim")
	refused(`kp search serve takes add, remove, on or off, not "maybe". Alone, it shows your list`, "maybe")
	refused(`kp search serve takes add, remove, on or off, not "kim"`, "kim", "~/papers")
	refused(`kp search serve takes add, remove, on or off, not "search.example.org"`, "search.example.org") // its address, without on
	refused("kp search serve add needs a folder, for example: kp search serve add ~/reports kim", "add")
	refused("kp search serve add needs a folder, for example: kp search serve add ~/reports kim", "add", "kim")
	refused("kp search serve add needs a person too, for example: kp search serve add ~/reports kim", "add", "~/papers")
	refused("kp search serve remove needs a folder or a person of your list, for example: kp search serve remove ~/reports kim", "remove")
	if r := s.serve("add", "kim", "./papers", "lee", "rules/"); r.code != 0 || !strings.Contains(r.out, "✓ kim and lee can search ~/papers and ~/rules.\n") {
		t.Errorf("in any order: %d %q %q", r.code, r.out, r.err)
	}
	refused("choi is not on your list. On it: kim and lee", "remove", "choi")
	refused("nobody else searches ~/nothing. Nothing changed", "remove", "~/nothing")

	// two folders of one name, one behind the other at the same address
	other := filepath.Join(s.places.Home, "b", "papers")
	mkdirs(t, other)
	refused("others know a folder here by its name, and both ~/b/papers and ~/papers are called papers. Rename one of them. Nothing changed", "add", other, "choi")
	refused("and both", "add", filepath.Join(s.places.Home, "b"), other, "choi")
	// the name of a folder on the list may be a new person's: choi would
	// search ~/rules, and the person rules nothing
	s.cwd = ""
	for _, args := range [][]string{{"add", "~/papers", "rules", "choi"}, {"add", "rules", "choi"}, {"rules", "choi"}} {
		refused(`"rules" would be a person here, but there is a folder of that name too. For the folder, type: ~/rules. Nothing changed`, args...)
	}
	// to take it off the list, its name will do
	if r := s.serve("remove", "rules"); r.code != 0 || r.out != "✓ Nobody else can search ~/rules any more. The folder stays as it is.\n" {
		t.Errorf("remove a folder by its name: %d %q %q", r.code, r.out, r.err)
	}
	// a person called as a folder: from then on the name alone says neither
	if r := s.serve("add", "~/papers", "rules"); r.code != 0 {
		t.Fatalf("rules is a person: %d %q", r.code, r.err)
	}
	if r := s.serve("add", "~/rules", "kim"); r.code != 0 {
		t.Fatal(r.err)
	}
	for _, verb := range []string{"add", "remove"} {
		refused("rules is a person on your list, and a folder too. For the folder, type its path: ~/rules. For the person, take the menu of kp search serve. Nothing changed", verb, "rules", "kim")
	}
	if r := s.serve("remove", "~/rules"); r.code != 0 {
		t.Errorf("the folder by its path: %d %q", r.code, r.err)
	}
	// a folder that is gone goes off the list all the same
	if err := os.Rename(papers, papers+"-old"); err != nil {
		t.Fatal(err)
	}
	if r := s.serve("remove", "~/papers", "lee"); r.code != 0 || !strings.Contains(r.out, "✓ lee can no longer search ~/papers.\n  lee is off your list: the search key opens nothing any more.\n") {
		t.Errorf("a folder that is gone: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("remove", "kim", "rules"); r.code != 0 || !strings.Contains(r.out, "✓ kim and rules are off your list: their search keys open nothing any more.\n  Nobody is on your list now.\n") || !isDir(rules) {
		t.Errorf("both people: %d %q %q", r.code, r.out, r.err)
	}
}

// The menus of kp search serve: the list, who may search a folder, and the
// people with their search keys.
func TestServeMenus(t *testing.T) {
	s, f, papers, rules := servingLaptop(t)
	// nothing yet: kp asks for all of it, here without an address
	r, saw := s.serving("~/papers", "kim, lee", "")
	if r.code != 0 || !strings.HasPrefix(r.out, "Nobody else can search here yet. kingo-pod asks for a folder, the people, an address in a domain of yours, and the API token of Cloudflare for it.\n✓ kim and lee can search ~/papers.\n") {
		t.Fatalf("the first time: %d %q %q", r.code, r.out, r.err)
	}
	for i, title := range []string{"Which folder may others search?", "Who may search ~/papers? One name or more", "At which address do the others reach this computer? Enter alone: none for now"} {
		if !strings.Contains(saw[i], title) {
			t.Errorf("question %d: %s", i, saw[i])
		}
	}
	keys := searchKey.FindAllString(r.out, -1)
	f.docs = `{"` + search.ID(papers) + `": {"looked": true, "read": 12}}`
	// Esc changes nothing
	r, saw = s.serving("esc")
	for _, line := range []string{"Others search here, on this computer only", "~/papers   12 documents   kim, lee", "+ Add another folder", "People and their search keys", "Give this computer an address for the others", "Stop for now"} {
		if !strings.Contains(saw[0], line) {
			t.Errorf("the menu lacks %q:\n%s", line, saw[0])
		}
	}
	if r.code == 0 || !strings.Contains(r.err, "you stopped. Nothing changed") {
		t.Errorf("Esc: %d %q", r.code, r.err)
	}
	// another folder, for one of them and for somebody new
	r, saw = s.serving("+ Add another folder", "~/rules", "kim,somebody new", "choi")
	if r.code != 0 || !strings.Contains(r.out, "✓ kim and choi can search ~/rules.\n") || !strings.Contains(r.out, "The search key of kim stays the same.") || len(searchKey.FindAllString(r.out, -1)) != 1 || !strings.Contains(saw[2], "Who may search ~/rules?") {
		t.Errorf("another folder: %d %q %q %q", r.code, r.out, r.err, saw)
	}
	if len(s.opens(keys[0])) != 2 || len(s.opens(keys[1])) != 1 {
		t.Errorf("kim opens %v, lee %v", s.opens(keys[0]), s.opens(keys[1]))
	}
	// the list of who may search one: untick and tick
	r, saw = s.serving("~/papers", "kim,choi")
	if r.code != 0 || !strings.HasPrefix(r.out, "✓ kim can no longer search ~/papers.\n✓ choi can search ~/papers.\n") || !opensOnly(s.opens(keys[0]), "rules", search.ID(rules)) {
		t.Errorf("tick: %d %q %q %q", r.code, r.out, r.err, saw)
	}
	if r, _ := s.serving("~/papers", ""); r.code != 0 || r.out != "Nothing changed.\n" {
		t.Errorf("Enter alone: %d %q %q", r.code, r.out, r.err)
	}
	// the people
	if r, saw := s.serving("People and their search keys", "lee", "Show the message for lee again"); r.code != 0 || keyIn(r.out) != keys[1] || !strings.Contains(saw[1], "choi   ~/rules and ~/papers") {
		t.Errorf("show: %d %q %q %q", r.code, r.out, r.err, saw)
	}
	r, _ = s.serving("People and their search keys", "lee", "Give lee a new search key")
	if again := keyIn(r.out); r.code != 0 || !strings.HasPrefix(r.out, "✓ The old search key of lee opens nothing any more.\n") || again == keys[1] || s.opens(keys[1]) != nil || !opensOnly(s.opens(again), "papers", search.ID(papers)) {
		t.Errorf("a new key: %d %q %q", r.code, r.out, r.err)
	}
	if r, _ := s.serving("People and their search keys", "kim", "Take kim off the list"); r.code != 0 || s.opens(keys[0]) != nil {
		t.Errorf("off the list: %d %q %q", r.code, r.out, r.err)
	}
	// nobody ticked any more: the folder leaves the list, and who has no
	// other one
	if r, _ := s.serving("~/papers", "lee,choi"); r.code != 0 || !strings.Contains(r.out, "✓ lee and choi can no longer search ~/papers.\n  lee is off your list") {
		t.Errorf("nobody: %d %q %q", r.code, r.out, r.err)
	}
	// a pause, and on again
	if r, _ := s.serving("Stop for now"); r.code != 0 || s.enabled() {
		t.Errorf("stop: %d %q %q", r.code, r.out, r.err)
	}
	r, saw = s.serving("Go on", "")
	if r.code != 0 || !strings.Contains(r.out, "✓ choi can search here again, on this computer only.\n") || !strings.Contains(saw[0], "Nobody else can search here now. Your list is still there") || strings.Contains(saw[0], "Stop for now") {
		t.Errorf("go on: %d %q %q %q", r.code, r.out, r.err, saw)
	}
	// kp asks for what a line leaves out
	if r, saw := s.answering(s.places.Home, []string{"~/papers"}, "search", "serve", "add", "choi"); r.code != 0 || !strings.Contains(saw[0], "Which folder may choi search?") || !strings.Contains(r.out, "✓ choi can search ~/papers.") {
		t.Errorf("add a person: %d %q %q %q", r.code, r.out, r.err, saw)
	}
	if r, _ := s.answering(s.places.Home, []string{"somebody new", ""}, "search", "serve", "add", "~/rules"); r.code == 0 || !strings.Contains(r.err, "you named nobody. Nothing changed") {
		t.Errorf("somebody new without a name: %d %q %q", r.code, r.out, r.err)
	}
}

// Somebody else in the place of the only person on the list: the serving goes
// on as it was, without a question for an address, and a pause stays one.
func TestServeSomebodyElse(t *testing.T) {
	s, f, _, _ := servingLaptop(t)
	s.serve("add", "~/papers", "kim")
	swap := func(off, in string) result {
		t.Helper()
		r, _ := s.serving("~/papers", off+",somebody new", in)
		return r
	}
	list := func() string { return read(t, s.places.ServeFile()) }
	before := list()
	if r := swap("kim", "no/name"); r.code == 0 || !strings.Contains(r.err, `"no/name" cannot be a person's name here.`) || list() != before {
		t.Errorf("no name: %d %q %q, the list:\n%s", r.code, r.out, r.err, list())
	}
	r := swap("kim", "lee")
	lee := keyIn(r.out)
	if r.code != 0 || !strings.HasPrefix(r.out, "✓ kim can no longer search ~/papers.\n  kim is off your list: the search key opens nothing any more.\n✓ lee can search ~/papers.\n") ||
		!f.runs(apps.SearchContainer) || !s.enabled() || f.called("volume", "rm", apps.SearchContainer) != 0 || len(s.opens(lee)) != 1 {
		t.Errorf("lee for kim: %d %q %q", r.code, r.out, r.err)
	}
	// the search does not start now: who goes is gone all the same
	f.psFails = errors.New("exit status 125")
	r = swap("lee", "park")
	if f.psFails = nil; r.code == 0 || !strings.HasPrefix(r.out, "✓ lee can no longer search ~/papers.\n") || !strings.Contains(r.err, "park can search ~/papers from now on, but the search did not start: ") || s.opens(lee) != nil {
		t.Errorf("park for lee, without Podman: %d %q %q, lee opens %v", r.code, r.out, r.err, s.opens(lee))
	}
	s.serve("off")
	if r := swap("park", "choi"); r.code != 0 || !strings.Contains(r.out, "✓ choi can search ~/papers.\n  But nobody can search here now. To go on: kp search serve on\n") || s.opens(keyIn(r.out)) != nil || f.runs(apps.SearchContainer) || s.enabled() {
		t.Errorf("choi for park, in a pause: %d %q %q", r.code, r.out, r.err)
	}
}

// Another terminal lets kim in while the list with ticks is open here: lee,
// whom the student unticks there, is out all the same.
func TestServeTicksWhileAnotherAdds(t *testing.T) {
	s, _, papers, _ := servingLaptop(t)
	lee := keyIn(s.serve("add", "~/papers", "lee").out)
	s.serve("add", "~/rules", "kim")
	r, _ := s.answeringWhile(func(answered int) {
		if answered == 1 { // the list with ticks is open
			s.change(func(l *serve.List) { l.Find("kim").Folders = append(l.Find("kim").Folders, papers) })
		}
	}, s.places.Home, []string{"~/papers", "kim,lee"}, "search", "serve")
	if r.code != 0 || !strings.HasPrefix(r.out, "✓ lee can no longer search ~/papers.\n  lee is off your list: the search key opens nothing any more.\n✓ kim can search ~/papers.\n") || s.opens(lee) != nil {
		t.Errorf("%d %q %q, lee opens %v", r.code, r.out, r.err, s.opens(lee))
	}
}

// Who loses a folder may still search what is in it, with another one of
// theirs that holds it: kp says so.
func TestServeFolderInAnother(t *testing.T) {
	s, _, papers, _ := servingLaptop(t)
	mkdirs(t, filepath.Join(papers, "drafts"))
	s.serve("add", "~/papers", "~/papers/drafts", "~/rules", "kim")
	s.serve("add", "~/papers/drafts", "lee")
	const still = "! kim may still search ~/papers/drafts, because ~/papers holds it. To end that too: kp search serve remove ~/papers kim\n"
	if r := s.serve("remove", "~/papers/drafts", "~/rules", "kim"); r.code != 0 || r.out != "✓ kim can no longer search ~/rules.\n"+still {
		t.Errorf("for kim: %d %q %q", r.code, r.out, r.err)
	}
	s.serve("add", "~/papers/drafts", "kim")
	if r := s.serve("remove", "~/papers/drafts"); r.code != 0 || r.out != still+"  lee is off your list: the search key opens nothing any more.\n" {
		t.Errorf("for all: %d %q %q", r.code, r.out, r.err)
	}
	s.serve("add", "~/papers/drafts", "kim")
	s.serve("add", "~/papers", "lee")
	if r := s.serve("remove", "~/papers", "~/papers/drafts", "kim"); r.code != 0 || !strings.HasPrefix(r.out, "✓ kim can no longer search ~/papers and ~/papers/drafts.\n  kim is off your list") {
		t.Errorf("both of kim's: %d %q %q", r.code, r.out, r.err)
	}
	// closed to one of two
	s.serve("add", "~/papers", "~/papers/drafts", "kim")
	s.serve("add", "~/rules", "~/papers/drafts", "choi")
	if r := s.serve("remove", "~/papers/drafts", "kim", "choi"); r.code != 0 || r.out != still+"✓ choi can no longer search ~/papers/drafts.\n" {
		t.Errorf("for kim and choi: %d %q %q", r.code, r.out, r.err)
	}
	s.serve("remove", "kim", "choi")
	// two of theirs hold it: kp names both, in a line for all people with the
	// same folders
	mkdirs(t, filepath.Join(papers, "drafts", "old"))
	s.serve("add", "~/papers/drafts/old", "~/papers/drafts", "~/papers", "kim")
	s.serve("add", "~/papers/drafts/old", "~/papers/drafts", "lee")
	s.serve("add", "~/papers/drafts/old", "~/papers", "choi")
	r := s.serve("remove", "~/papers/drafts/old")
	if r.code != 0 || r.out != "! lee and kim may still search ~/papers/drafts/old, because ~/papers and ~/papers/drafts hold it. To end that too: kp search serve remove ~/papers ~/papers/drafts lee kim\n"+
		"! choi may still search ~/papers/drafts/old, because ~/papers holds it. To end that too: kp search serve remove ~/papers choi\n" {
		t.Errorf("in two of theirs: %d %q %q", r.code, r.out, r.err)
	}
}

// Whatever a remove leaves open, the lines that kp prints with it end it, all
// of them one after the other: here for lists that the dice make.
func TestServeRemoveEndsIt(t *testing.T) {
	s, _, _, _ := servingLaptop(t)
	var dirs []string
	for _, dir := range []string{"a", "a/b", "a/b/c", "a/d", "e"} {
		dirs = append(dirs, filepath.Join(s.places.Home, filepath.FromSlash(dir)))
	}
	mkdirs(t, dirs...)
	dice := rand.New(rand.NewPCG(2027, 1))
	some := func(of []string) []string {
		return slices.DeleteFunc(slices.Clone(of), func(string) bool { return dice.IntN(3) == 0 })
	}
	a, _ := s.app()
	lines := 0
	for range 60 {
		now := serve.List{} // nobody can search, so this needs no Podman
		for _, name := range []string{"kim", "lee", "choi"} {
			if theirs := some(dirs); len(theirs) > 0 {
				now.People = append(now.People, serve.Person{ID: project.NewID(), Name: name, Folders: theirs})
			}
		}
		s.change(func(l *serve.List) { *l = now })
		names := some(namesOf(now.People))
		if dice.IntN(3) == 0 {
			names = nil // from everybody
		}
		off := some(slices.DeleteFunc(slices.Clone(dirs), func(dir string) bool { // what all of them have, or anybody
			has := func(p serve.Person) bool { return slices.Contains(p.Folders, dir) }
			return !slices.ContainsFunc(now.People, has) || slices.ContainsFunc(now.People, func(p serve.Person) bool { return slices.Contains(names, p.Name) && !has(p) })
		}))
		if len(off) == 0 {
			continue
		}
		r := s.serve(slices.Concat([]string{"remove"}, off, names)...)
		if r.code != 0 {
			t.Errorf("remove %v %v: %d %q", off, names, r.code, r.err)
		}
		for line := range strings.Lines(r.out) {
			_, line, more := strings.Cut(line, "To end that too: kp search serve ")
			if !more {
				continue
			}
			lines++
			if again := s.serve(strings.Fields(line)...); again.code != 0 || strings.Contains(again.out, "!") {
				t.Errorf("%+v, remove %v %v\nsaid %s%s: %q %q", now.People, off, names, r.out, line, again.out, again.err)
			}
		}
		for _, p := range a.serving().People {
			for _, dir := range off {
				if (len(names) == 0 || slices.Contains(names, p.Name)) && slices.ContainsFunc(p.Folders, func(f string) bool { return holds(f, dir) }) {
					t.Errorf("%+v, remove %v %v\nsaid %s%s still searches %s, with %v", now.People, off, names, r.out, p.Name, dir, p.Folders)
				}
			}
		}
	}
	if lines < 20 {
		t.Errorf("only %d lines tried", lines)
	}
}

// Another terminal changes the list while kp asks here for the first
// address: what this one decided by the old list no longer counts.
func TestServeFirstWhileAnotherAdds(t *testing.T) {
	s, _ := noAddress(t)
	papers, rules := filepath.Join(s.places.Home, "papers"), filepath.Join(s.places.Home, "rules")
	r, _ := s.answeringWhile(func(answered int) {
		if answered == 0 { // lee comes on the list, and then it is off
			s.change(func(l *serve.List) {
				l.People = []serve.Person{{ID: project.NewID(), Name: "lee", Folders: []string{rules}}}
			})
		}
	}, s.places.Home, []string{"search.example.org", cloudflareKey}, "search", "serve", "add", "~/papers", "kim")
	a, _ := s.app()
	if now := a.serving(); r.code == 0 || !strings.Contains(r.err, "your list changed in another terminal while kingo-pod asked. Your command changed nothing. Type it again") || now.On || now.Address != nil || len(now.People) != 1 || exists(s.places.ServeAddress()) {
		t.Errorf("%d %q %q, the list: %+v", r.code, r.out, r.err, now)
	}
	// again: kim comes on the list, and nobody gets in
	if r := s.serve("add", papers, "kim"); r.code != 0 || !strings.Contains(r.out, "  But nobody can search here now. To go on: kp search serve on\n") || a.serving().On {
		t.Errorf("again: %d %q %q", r.code, r.out, r.err)
	}
}

// A project's agents and the people use one search, and neither ends the
// other's.
func TestServeBesideAProject(t *testing.T) {
	s, f, papers, _ := servingLaptop(t)
	dir := practice(t, s.laptop)
	installed(t, s.laptop, "nono", "claude")
	s.must(dir, "search", "add", "documents")
	if r := s.run("", "kpc", dir); r.code != 0 || s.token() == "" {
		t.Fatalf("kpc: %d %q", r.code, r.err)
	}
	agent := s.token()
	kim := keyIn(s.serve("add", "kim", "~/papers").out)
	if len(mounts(f)) != 2 || !opensOnly(s.opens(kim), "papers", search.ID(papers)) || !opensOnly(s.opens(agent), "documents", search.ID(filepath.Join(dir, "documents"))) {
		t.Errorf("both: mounted %v, kim opens %v, the agent %v", mounts(f), s.opens(kim), s.opens(agent))
	}
	made := searches(f)
	if r := s.run("", "kpc", dir); r.code != 0 || searches(f) != made || s.token() != agent {
		t.Errorf("a start of the agent made the search anew: %d %q", r.code, r.err)
	}
	if r := s.in(dir, "search", "remove", "documents"); r.code != 0 || s.opens(agent) != nil || s.opens(kim) == nil || f.called("volume", "rm", apps.SearchContainer) != 0 ||
		!strings.Contains(r.out, "unless it searches the same folder for somebody else") {
		t.Errorf("the project's list empty: %d %q %q", r.code, r.out, r.err)
	}
	s.must(dir, "search", "add", "documents")
	s.run("", "kpc", dir)
	stopped := f.called("stop", "-t", "10", apps.SearchContainer)
	if r := s.serve("off"); r.code != 0 || s.opens(kim) != nil || s.opens(s.token()) == nil || f.called("stop", "-t", "10", apps.SearchContainer) != stopped {
		t.Errorf("serve off: %d %q %q", r.code, r.out, r.err)
	}
	// the next start of the agent leaves their folders out
	if r := s.run("", "kpc", dir); r.code != 0 || len(mounts(f)) != 1 || s.opens(s.token()) == nil {
		t.Errorf("kpc while it is off: %d %q, mounted %v", r.code, r.err, mounts(f))
	}
	stopped = f.called("stop", "-t", "10", apps.SearchContainer)
	// the last one that searches stops it, and leaves what it noted for
	// the people on the list
	if r := s.in(dir, "search", "remove", "documents"); r.code != 0 || !slices.Equal(s.kept(), []string{search.ID(papers)}) ||
		f.called("stop", "-t", "10", apps.SearchContainer) != stopped+1 || f.called("volume", "rm", apps.SearchContainer) != 0 {
		t.Errorf("the project's list empty after that: %d %q %q, the list: %v", r.code, r.out, r.err, s.access())
	}
	// an agent's start does not start it for them either, and waits for
	// nothing, also while another kp works on the apps
	if r := s.atOnce(func() result { return s.run("", "kpc", dir) }); r.code != 0 || s.token() != "" {
		t.Errorf("kpc after that: %d %q", r.code, r.err)
	}
}

// What kp search serve add refuses changes nothing.
func TestServeRefuses(t *testing.T) {
	s, f, papers, _ := servingLaptop(t)
	dir := practice(t, s.laptop)
	mkdirs(t, filepath.Join(dir, ".git"))
	// as an agent would, to reach another folder
	link(t, papers, filepath.Join(dir, "documents"))
	for _, c := range []struct{ name, folder, want string }{
		{"min ji", "~/papers", "cannot be a person's name"},
		{"kim", "~/nothing", "there is no folder"},
		{"kim", "~", "home folder"},
		{"kim", "~/.config", "hidden folder"},
		{"kim", filepath.Join(dir, ".git"), "it is hidden"},
		{"kim", filepath.Join(dir, "documents"), "is a link, and kingo-pod follows no link"},
	} {
		if r := s.serve("add", c.name, c.folder); r.code == 0 || !strings.Contains(r.err, c.want) {
			t.Errorf("%s %s: %d %q", c.name, c.folder, r.code, r.err)
		}
	}
	// one wrong folder of two: none of them
	if r := s.serve("add", "kim", "~/papers", "~/nothing"); r.code == 0 {
		t.Error("one of two is wrong, and kim is added")
	}
	s.goos = "darwin"
	for _, line := range []string{"", "add kim ~/papers", "on"} {
		if r := s.serve(strings.Fields(line)...); r.code == 0 || !strings.Contains(r.err, "kp search serve needs a computer that runs Linux itself and is always on, such as an office PC. Nothing changed") {
			t.Errorf("kp search serve %s on a Mac: %d %q", line, r.code, r.err)
		}
	}
	s.goos, s.wsl = "linux", true
	if r := s.serve("add", "kim", "~/papers"); r.code == 0 || !strings.Contains(r.err, "needs a computer that runs Linux itself") {
		t.Errorf("under WSL: %d %q", r.code, r.err)
	}
	s.wsl, s.podman = false, nil
	if r := s.serve("add", "kim", "~/papers"); r.code == 0 || !strings.Contains(r.err, "sudo apt-get install -y podman") {
		t.Errorf("without Podman: %d %q", r.code, r.err)
	}
	if exists(s.places.ServeFile()) || len(s.commands) != 0 || len(mounts(f)) != 0 {
		t.Errorf("something changed: %v %v", s.commands, mounts(f))
	}
}

// Others may search a project, and a folder that holds one: the search reads
// nothing hidden of it.
func TestServeAProject(t *testing.T) {
	s, f, _, _ := servingLaptop(t)
	dir := practice(t, s.laptop)
	for _, want := range []string{dir, filepath.Dir(dir)} {
		if r := s.serve("add", "kim", want); r.code != 0 || !slices.Contains(mounts(f), want+":/folders/"+search.ID(want)+":ro") {
			t.Errorf("%s: %d %q, mounted %v", want, r.code, r.err, mounts(f))
		}
	}
}

// What does not work on the way. The serving begins only once systemd took
// the service, ends also where a step of it fails, and kp down --all stops
// the apps in any case. A list that cannot be read lets nobody in.
func TestServeFails(t *testing.T) {
	s, f, papers, _ := servingLaptop(t)
	unit := s.places.UserUnit(serve.Service)
	s.refuse("systemctl", "--user", "enable")
	if r := s.serve("add", "kim", "~/papers"); r.code == 0 || !strings.Contains(r.err, "systemd did not take it (systemctl --user enable "+serve.Service+"): exit status 1. Nothing changed") ||
		exists(s.places.ServeFile()) || exists(unit) || len(mounts(f)) != 0 {
		t.Errorf("without systemd: %d %q", r.code, r.err)
	}
	s.refuse("loginctl", "enable-linger")
	r := s.serve("add", "kim", "~/papers")
	kim := keyIn(r.out)
	if r.code != 0 || kim == "" || !strings.Contains(r.err, "! The search ends when you log out: exit status 1. To let it run on, type: sudo loginctl enable-linger $USER") {
		t.Errorf("without lingering: %d %q %q", r.code, r.out, r.err)
	}
	// systemd takes it, and does not start it: the search runs, and nothing
	// starts it again
	s.refuse("systemctl", "--user", "restart")
	const again = " (systemctl --user restart " + serve.Service + "): exit status 1. To try again: kp search serve on"
	if r := s.serve("on"); r.code == 0 || r.err != "kp: others may search here now, but nothing keeps the search running: systemd did not take it"+again+"\n" || !f.runs(apps.SearchContainer) {
		t.Errorf("on without a start of the service: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("add", "lee", "~/papers"); r.code == 0 || !strings.Contains(r.err, "kp: lee can search ~/papers from now on, but nothing keeps the search running: systemd did not take it"+again+". The message for each person: kp search serve, then People and their search keys\n") {
		t.Errorf("add without a start of the service: %d %q %q", r.code, r.out, r.err)
	}
	s.serve("remove", "lee")
	// without systemd now, the service of before stays: it starts the
	// search after a restart
	service := read(t, unit)
	s.refuse("systemctl", "--user", "daemon-reload")
	s.env["PATH"] = "/opt/other/bin" // which the new service would have
	if r := s.serve("add", "park", "~/papers"); r.code == 0 || !strings.Contains(r.err, "Nothing changed") || read(t, unit) != service {
		t.Errorf("a second person without systemd: %d %q, the service:\n%s", r.code, r.err, read(t, unit))
	}
	s.refuse("systemctl", "--user", "stop")
	if r := s.run("", "down", "--all"); r.code != 0 || !strings.Contains(r.err, "So the search starts again within a minute. To stop it: kp search serve off") || !strings.Contains(r.out, "✓ The apps are stopped now.") || f.called("stop", "-t", "10", apps.SearchContainer) != 1 {
		t.Errorf("down --all: %d %q %q", r.code, r.out, r.err)
	}

	// an off that could not end the service: nobody searches, and it is
	// done again
	s.refuses = nil
	s.serve("on")
	s.refuse("systemctl", "--user", "disable")
	if r := s.serve("off"); r.code == 0 || s.opens(kim) != nil {
		t.Errorf("off without systemd: %d %q", r.code, r.err)
	}
	s.refuses = nil
	if r := s.serve("off"); r.code != 0 || !strings.Contains(r.out, "Nobody else can search here anyway.") || s.enabled() {
		t.Errorf("off again: %d %q %q", r.code, r.out, r.err)
	}

	s.serve("on")
	if s.opens(kim) == nil {
		t.Fatal("kim cannot search")
	}
	if err := os.WriteFile(s.places.ServeFile(), []byte("on = maybe"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"", "on", "add park ~/papers", "remove kim", "show kim"} {
		if r := s.serve(strings.Fields(line)...); r.code == 0 || !strings.Contains(r.err, "kingo-pod cannot read "+s.places.ServeFile()) {
			t.Errorf("kp search serve %s with a list that cannot be read: %d %q", line, r.code, r.err)
		}
	}
	if r := s.run("", "status"); r.code != 0 || strings.Count(r.err, "Until it can, nobody on that list searches your documents.") != 1 {
		t.Errorf("status with a list that cannot be read: %d %q", r.code, r.err)
	}
	// off ends it all the same, and the search keeps what it noted: a typo
	// must not cost the hours it read
	if r := s.serve("off"); r.code == 0 || !strings.Contains(r.err, "kingo-pod cannot read") || s.enabled() || s.opens(kim) != nil || !slices.Equal(s.kept(), []string{search.ID(papers)}) {
		t.Errorf("off with a list that cannot be read: %d %q, the list: %v", r.code, r.err, s.access())
	}
	// nor the start of an agent
	dir := practice(t, s.laptop)
	installed(t, s.laptop, "nono", "claude")
	s.must(dir, "search", "add", "documents")
	if r := s.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "kingo-pod cannot read "+s.places.ServeFile()) || !slices.Contains(s.kept(), search.ID(papers)) || f.called("volume", "rm", apps.SearchContainer) != 0 {
		t.Errorf("kpc with a list that cannot be read: %d %q, the list: %v", r.code, r.err, s.access())
	}
}

// Another terminal turns the serving on again while kp search serve off waits
// for a start there: the service stays, and off says how it is.
func TestServeOffAndOn(t *testing.T) {
	s, f, _, _ := servingLaptop(t)
	s.serve("add", "~/papers", "kim")
	goOn := s.behind("off")
	until(t, "the list that is off", func() bool {
		l, err := serve.Load(s.places.ServeFile())
		return err == nil && !l.On
	})
	s.change(func(l *serve.List) { l.On = true })
	if r := goOn(); r.code == 0 || r.out != "" || r.err != "kp: another terminal turned it on again meanwhile, so others can search here. To end that: kp search serve off\n" ||
		!s.enabled() || !f.runs(apps.SearchContainer) {
		t.Errorf("off, and on meanwhile: %d %q %q, the service: %v, the search runs: %v", r.code, r.out, r.err, s.enabled(), f.runs(apps.SearchContainer))
	}
	// its last step waits for whoever changes the list just then
	a, _ := s.app()
	if err := s.waitsForTheList(a.endServeService); err != nil || !s.enabled() {
		t.Errorf("the service's end, and it is on: %v, the service: %v", err, s.enabled())
	}
	if r := s.serve("off"); r.code != 0 || !strings.HasPrefix(r.out, "✓ Nobody else can search here now.") || s.enabled() || f.runs(apps.SearchContainer) {
		t.Errorf("off: %d %q %q", r.code, r.out, r.err)
	}
}

// putBack undoes what came after it: another text, a file that was not
// there. What it could not read, it leaves.
func TestPutBack(t *testing.T) {
	file := filepath.Join(t.TempDir(), "in", "file")
	write := func(text string) {
		t.Helper()
		if err := fsx.WriteFile(file, []byte(text), 0o600, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	back := putBack(file, 0o600, 0o700)
	if err := back(); err != nil {
		t.Errorf("nothing came: %v", err)
	}
	write("new")
	if err := back(); err != nil || exists(file) {
		t.Errorf("none was there: %v, and it is there: %v", err, exists(file))
	}
	write("before")
	back = putBack(file, 0o600, 0o700)
	write("new")
	if err := back(); err != nil || read(t, file) != "before" {
		t.Errorf("another text: %v, %q", err, read(t, file))
	}
	if os.Getuid() == 0 {
		return // root reads every file
	}
	os.Chmod(file, 0)
	back = putBack(file, 0o600, 0o700)
	write("new")
	if err := back(); err == nil || read(t, file) != "new" {
		t.Errorf("one that it could not read: %v, %q", err, read(t, file))
	}
}

// The search's first start downloads for minutes, and another terminal ends
// meanwhile what it is for: the start makes no container for nobody, and kp
// says why it stopped.
func TestServeEndsInTheFirstDownload(t *testing.T) {
	const off, changed = "another terminal turned the search off meanwhile. To go on: kp search serve on. ", "another terminal changed the address meanwhile. To see your list: kp search serve. "
	for _, c := range []struct {
		address      string
		line, says   string // what the other terminal types, and what kp says there
		why          string // what kp says here
		runs, listed bool   // whether the search runs then, and the address is on the list
	}{
		{"", "off", "✓ Nobody else can search here now. Your list and the search keys stay.\n", off, false, false},
		{"", "remove kim", "✓ kim is off your list: the search key opens nothing any more.\n", off, false, false},
		{"search.example.org", "off", "✓ Nobody else can search here now. Your list, the search keys and the address stay.\n", off, false, true},
		{"search.example.org", "remove search.example.org", "✓ This computer does not answer at search.example.org any more. ", changed, true, false},
	} {
		t.Run(c.line+", "+c.address, func(t *testing.T) {
			s, f := noAddress(t)
			f.noImages, f.onPull = true, func() {
				f.onPull = nil
				if r := s.serve(strings.Fields(c.line)...); r.code != 0 || !strings.HasPrefix(r.out, c.says) || r.err != "" {
					t.Errorf("the other one: %d %q %q", r.code, r.out, r.err)
				}
			}
			answers := []string{c.address}
			if c.address != "" {
				answers = append(answers, cloudflareKey)
			}
			if r, _ := s.answering(s.places.Home, answers, "search", "serve", "add", "~/papers", "kim"); r.code == 0 || !strings.Contains(r.err, "\nkp: kim can search ~/papers from now on, but "+c.why) || strings.Contains(r.out, "✓") {
				t.Errorf("add: %d %q %q", r.code, r.out, r.err)
			}
			if dir := s.places.ServeAddress(); f.runs(apps.SearchContainer) != c.runs || isDir(s.places.SearchAccess()) != c.runs || s.enabled() != c.runs || servers(f) != 0 || serve.HasKey(dir) != c.listed || serve.Started(dir) {
				t.Errorf("the search runs: %v, its folder is there: %v, the service: %v, web servers: %d, the API token is there: %v, and Caddy's file: %v", f.runs(apps.SearchContainer), isDir(s.places.SearchAccess()), s.enabled(), servers(f), serve.HasKey(dir), serve.Started(dir))
			}
		})
	}
}

// The other terminal turns it off, and ends before it ended the search, as
// with Ctrl-C: the start does that itself then.
func TestServeOffHalfwayInAStart(t *testing.T) {
	s, f := noAddress(t)
	f.noImages, f.onPull = true, func() {
		if f.runs(apps.SearchContainer) { // the download of the web server
			s.change(func(l *serve.List) { l.On = false })
			s.refuse("systemctl", "--user", "disable")
		}
	}
	r, _ := s.answering(s.places.Home, []string{"search.example.org", cloudflareKey}, "search", "serve", "add", "~/papers", "kim")
	if r.code == 0 || !strings.Contains(r.err, "but another terminal turned the search off meanwhile. To go on: kp search serve on. ") || strings.Count(r.err, ". To try again: kp search serve off\n") != 1 || searches(f) != 1 ||
		f.runs(apps.SearchContainer) || f.runs(apps.AddressContainer) || s.enabled() {
		t.Errorf("add: %d %q %q, made %d times, the search runs: %v, the web server: %v, the service: %v", r.code, r.out, r.err, searches(f), f.runs(apps.SearchContainer), f.runs(apps.AddressContainer), s.enabled())
	}
}

// Once there may be a container, which the search's folder says, an off waits
// for the start, and ends the search then.
func TestServeOffInAStart(t *testing.T) {
	s, f, _, _ := servingLaptop(t)
	f.runFails = errors.New("no room")
	if r := s.serve("add", "~/papers", "kim"); r.code == 0 || !isDir(s.places.SearchAccess()) {
		t.Errorf("the container does not start: %d %q, the folder is there: %v", r.code, r.err, isDir(s.places.SearchAccess()))
	}
	f.runFails = nil
	if r := s.serve("on"); r.code != 0 || !f.runs(apps.SearchContainer) {
		t.Fatalf("on: %d %q", r.code, r.err)
	}
	if err := search.Shut(s.places.SearchAccess()); err != nil { // as right before each start
		t.Fatal(err)
	}
	if r := s.behind("off")(); r.code != 0 || f.runs(apps.SearchContainer) {
		t.Errorf("off: %d %q %q, and the search runs: %v", r.code, r.out, r.err, f.runs(apps.SearchContainer))
	}
}

// Another program holds the port of the search: the people are on the list,
// and the service tries again, unless systemd did not start it either.
func TestServePortTaken(t *testing.T) {
	s, f, _, _ := servingLaptop(t)
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(apps.SearchPort))
	if err != nil {
		t.Fatal(err)
	}
	const taken = "but the search did not start: port 3301, which the document search needs, is taken by another program on this computer. Stop that program first. "
	if r := s.serve("add", "kim", "~/papers"); r.code == 0 || f.runs(apps.SearchContainer) ||
		!strings.Contains(r.err, "kim can search ~/papers from now on, "+taken+"kingo-pod tries again every minute, and kp search serve says how it is. The message for each person: kp search serve, then People and their search keys\n") {
		t.Errorf("add: %d %q %q", r.code, r.out, r.err)
	}
	s.refuse("systemctl", "--user", "restart")
	if r := s.serve("on"); r.code == 0 || r.err != "kp: others may search here now, "+taken+"To try again: kp search serve on\n" {
		t.Errorf("on, and systemd does not start the service: %d %q %q", r.code, r.out, r.err)
	}
	s.refuses = nil
	l.Close()
	if r := s.serve("on"); r.code != 0 || !f.runs(apps.SearchContainer) {
		t.Errorf("on, with the port free: %d %q", r.code, r.err)
	}
}

// A folder that is gone is named and left out; another folder that took
// its place since, as when a cloud's program made its own anew, is mounted
// at the next start.
func TestServeFolderGoes(t *testing.T) {
	s, f, papers, rules := servingLaptop(t)
	s.serve("add", "kim", "~/papers", "~/rules")
	if r := s.serve("on"); r.code != 0 || searches(f) != 1 {
		t.Fatalf("on with the same folders: %d %q, made %d times", r.code, r.err, searches(f))
	}
	if err := os.Rename(papers, papers+"-old"); err != nil {
		t.Fatal(err)
	}
	if r := s.serve("on"); r.code != 0 || !strings.Contains(r.err, "! The search leaves out ~/papers: it is gone.") || len(mounts(f)) != 1 {
		t.Errorf("one is gone: %d %q, mounted %v", r.code, r.err, mounts(f))
	}
	if r := s.serve(); !strings.Contains(r.out, "! The search leaves out ~/papers: it is gone.") || !strings.Contains(r.out, "  ~/papers   cannot be opened now    kim\n") {
		t.Errorf("the list: %q", r.out)
	}
	if err := os.Rename(rules, rules+"-old"); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, papers, rules)
	if s.serve("on"); searches(f) != 3 || len(mounts(f)) != 2 {
		t.Errorf("both are there again: made %d times, mounted %v", searches(f), mounts(f))
	}
	if err := os.Rename(rules, rules+"-older"); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, rules)
	if s.serve("on"); searches(f) != 4 {
		t.Errorf("another folder in the place of one: made %d times", searches(f))
	}
}

// A folder that became a link since is not mounted, at any start.
func TestServeFolderBecomesALink(t *testing.T) {
	s, f, papers, rules := servingLaptop(t)
	dir := practice(t, s.laptop)
	served := filepath.Join(dir, "served")
	mkdirs(t, served)
	if r := s.serve("add", "kim", served, rules); r.code != 0 || len(mounts(f)) != 2 {
		t.Fatalf("add: %d %q", r.code, r.err)
	}
	if err := os.Remove(served); err != nil {
		t.Fatal(err)
	}
	link(t, papers, served)
	if r := s.serve("on"); r.code != 0 || !slices.Equal(mounts(f), []string{rules + ":/folders/" + search.ID(rules) + ":ro"}) {
		t.Errorf("on: %d %q, mounted %v", r.code, r.err, mounts(f))
	}
	// the line that takes it off names the folder itself, not what the
	// link leads to
	if r := s.serve("remove", "~/projects/practice/served"); r.code != 0 || !strings.Contains(r.out, "✓ Nobody else can search ~/projects/practice/served any more.") {
		t.Errorf("remove it: %d %q %q", r.code, r.out, r.err)
	}
}

// kp search serve keep, which the service runs, starts the search when it
// does not run, takes in a folder that comes later, leaves it alone while it
// runs as it should, makes way for a new kp, and ends with the serving.
func TestServeKeeps(t *testing.T) {
	s, f, _, rules := servingLaptop(t)
	program := s.places.Program()
	put := func() {
		t.Helper()
		mkdirs(t, filepath.Dir(program))
		if err := os.WriteFile(program+".new", nil, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(program+".new", program); err != nil {
			t.Fatal(err)
		}
	}
	put()
	kim := keyIn(s.serve("add", "kim", "~/papers", "~/rules").out)
	away := rules + "-away"
	if err := os.Rename(rules, away); err != nil {
		t.Fatal(err)
	}

	// also past a start, which waits until the search answers
	moreLooks := func() {
		t.Helper()
		looks := f.called("ps")
		until(t, "some more looks", func() bool { return f.called("ps") > looks+5 })
	}

	ended := s.keep(often)
	until(t, "the search without the folder that is away", func() bool { return len(mounts(f)) == 1 && s.opens(kim) != nil })
	if err := os.Rename(away, rules); err != nil {
		t.Fatal(err)
	}
	until(t, "the search with the folder that is back", func() bool { return len(mounts(f)) == 2 && s.opens(kim) != nil })
	moreLooks()
	n := searches(f)
	moreLooks()
	if searches(f) != n {
		t.Error("it made a search that runs anew")
	}
	// as a crash, or podman rm by hand
	f.Run(t.Context(), nil, nil, nil, "rm", "-f", apps.SearchContainer)
	until(t, "the search after a crash", func() bool { return searches(f) == n+1 && s.opens(kim) != nil })
	moreLooks()
	// it runs, and its port is dead
	f.onStop(apps.SearchContainer)
	until(t, "the search that did not answer", func() bool {
		return f.called("start", apps.SearchContainer) == 1 && s.opens(kim) != nil
	})
	put() // kp update
	if code := ended(); code != 0 || len(s.restarts) != 1 || !slices.Equal(s.restarts[0], []string{program, "kp", "search", "serve", "keep"}) {
		t.Errorf("a new kp: %d %v", code, s.restarts)
	}

	// a list that cannot be read: nobody searches, and it waits
	list := read(t, s.places.ServeFile())
	if err := os.WriteFile(s.places.ServeFile(), []byte("on = maybe"), 0o600); err != nil {
		t.Fatal(err)
	}
	ended = s.keep(often)
	until(t, "a list with nobody", func() bool { return s.opens(kim) == nil })
	// in one step, as kp writes it: of half a list the service would think
	// that nobody is on it, and end
	if err := fsx.WriteFile(s.places.ServeFile(), []byte(list), 0o600, 0o700); err != nil {
		t.Fatal(err)
	}
	until(t, "the search with the list that is back", func() bool { return s.opens(kim) != nil })
	systemctlStop(t)
	if code := ended(); code != 0 || s.opens(kim) == nil {
		t.Errorf("after systemd's stop: %d, the list: %v", code, s.access())
	}

	ended = s.keep(often)
	if r := s.serve("off"); r.code != 0 {
		t.Errorf("off: %d %q", r.code, r.err)
	}
	if code := ended(); code != 0 || s.opens(kim) != nil || len(s.kept()) != 2 {
		t.Errorf("after off: %d, the list: %v", code, s.access())
	}
}

// Another folder took the place of one in a project, as when an agent
// deleted it and made it again: the service gives the search that one.
func TestServeKeepsAFolderInAProject(t *testing.T) {
	s, f, _, _ := servingLaptop(t)
	served := filepath.Join(practice(t, s.laptop), "served")
	mkdirs(t, served)
	s.serve("add", "kim", served)
	ended := s.keep(often)
	if err := os.Rename(served, served+"-old"); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, served)
	until(t, "the search with the new folder", func() bool {
		return searches(f) == 2 && f.runs(apps.SearchContainer)
	})
	systemctlStop(t)
	if code := ended(); code != 0 {
		t.Errorf("it ended with %d", code)
	}
}

// A look that failed, as at a start of the computer while Podman does not
// answer yet: the next one comes soon.
func TestServeKeepsSoon(t *testing.T) {
	s, f, _, _ := servingLaptop(t)
	s.serve("add", "kim", "~/papers")
	f.Run(t.Context(), nil, nil, nil, "rm", "-f", apps.SearchContainer)
	podman := func(err error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.psFails = err
	}
	podman(errors.New("exit status 125"))
	looks, began := f.called("ps"), time.Now()
	ended := s.keep(8 * time.Second)
	until(t, "a look that fails", func() bool { return f.called("ps") > looks })
	podman(nil)
	until(t, "the search", func() bool { return f.runs(apps.SearchContainer) })
	if took := time.Since(began); took > 4*time.Second {
		t.Errorf("the next look came after %s", took)
	}
	systemctlStop(t)
	if code := ended(); code != 0 {
		t.Errorf("it ended with %d", code)
	}
}

// kp uninstall takes the service away; the list goes with the data only.
func TestServeUninstall(t *testing.T) {
	for _, all := range []bool{false, true} {
		s, _, _, _ := servingLaptop(t)
		s.serve("add", "kim", "~/papers")
		args := []string{"uninstall", "--yes"}
		if all {
			args = append(args, "--keys-and-data")
		}
		if r := s.run("", args...); r.code != 0 || exists(s.places.UserUnit(serve.Service)) || s.ran("systemctl", "--user", "disable", "--now", serve.Service) != 1 || exists(s.places.ServeFile()) == all ||
			!strings.Contains(r.out, "✓ Nobody else can search on this computer any more.\n") || !strings.Contains(r.out, "loginctl disable-linger") {
			t.Errorf("%v: %d %q %q", args, r.code, r.out, r.err)
		}
		if l, err := serve.Load(s.places.ServeFile()); err != nil || len(l.Now()) != 0 || (len(l.People) == 1) == all {
			t.Errorf("%v: the list after it: %+v %v", args, l, err)
		}
	}
	// also when the list cannot change, as kp cannot read the projects
	s, f, _, _ := servingLaptop(t)
	s.serve("add", "kim", "~/papers")
	mkdirs(t, filepath.Dir(s.places.ProjectsFile()))
	if err := os.WriteFile(s.places.ProjectsFile(), []byte("projects = maybe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := s.run("", "uninstall", "--yes"); r.code != 0 || !strings.Contains(r.err, "! kingo-pod cannot read "+s.places.ProjectsFile()) || exists(s.places.UserUnit(serve.Service)) || f.runs(apps.SearchContainer) {
		t.Errorf("with projects that kp cannot read: %d %q %q, the search runs: %v", r.code, r.out, r.err, f.runs(apps.SearchContainer))
	}
}
