package cli

import (
	"context"
	"errors"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
	"github.com/skkgsb/kingo-pod/v2/internal/share"
)

// sharingLaptop is a computer with Linux, Podman and systemd, and the
// folders ~/papers and ~/rules with documents.
func sharingLaptop(t *testing.T) (s searchLaptop, f *fakePodman, papers, rules string) {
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

// keyIn is the search key that kp share add or show printed.
func keyIn(out string) string {
	_, rest, _ := strings.Cut(out, "\n  Search key  ")
	key, _, _ := strings.Cut(rest, "\n")
	return key
}

// kept are the folders whose indexes the search keeps, for nobody now.
func (s searchLaptop) kept() []string { return slices.Sorted(maps.Values(s.access()["kept"])) }

// often is how often kp share keep looks in most tests.
const often = 20 * time.Millisecond

// keep runs kp share keep as the service does, with a look every so often,
// and gives the func that waits for its end.
func (s searchLaptop) keep(every time.Duration) (wait func() int) {
	a, _ := s.app()
	a.ShareEvery = every
	done := make(chan int, 1)
	go func() { done <- a.Run([]string{"share", "keep"}) }()
	return func() int {
		s.t.Helper()
		select {
		case code := <-done:
			return code
		case <-time.After(20 * time.Second):
			s.t.Fatal("kp share keep did not end")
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

// kp share (Frank, 31 Dec 2026): each person has a search key and folders
// of their own, the search runs without an agent, and kp down leaves it.
func TestSearchShared(t *testing.T) {
	s, f, papers, rules := sharingLaptop(t)
	unit := s.places.UserUnit(share.Service)

	if r := s.run("", "share"); r.code != 0 || !strings.Contains(r.out, "You share the document search with nobody.") {
		t.Errorf("nobody: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "share", "on"); r.code == 0 || !strings.Contains(r.err, "kp share add <person> <documents>") || exists(unit) {
		t.Errorf("on, with nobody: %d %q", r.code, r.err)
	}
	r := s.run("", "share", "add", "kim", "~/papers")
	kim := keyIn(r.out)
	if r.code != 0 || !strings.Contains(r.out, "✓ kim can search ~/papers.\n") || len(kim) != 64 || !strings.Contains(r.out, "\n  Address     http://127.0.0.1:3301/mcp\n") {
		t.Fatalf("add: %d %q %q", r.code, r.out, r.err)
	}
	if got := s.opens(kim); !opensOnly(got, "papers", search.ID(papers)) || !slices.Equal(mounts(f), []string{papers + ":/folders/" + search.ID(papers) + ":ro"}) {
		t.Errorf("kim opens %v, mounted: %v", got, mounts(f))
	}
	if text := read(t, unit); !strings.Contains(text, `ExecStart="`+s.places.Program()+`" share keep`) {
		t.Errorf("the service:\n%s", text)
	}
	if s.ran("systemctl", "--user", "daemon-reload") != 1 || s.ran("systemctl", "--user", "enable", share.Service) != 1 || s.ran("systemctl", "--user", "restart", share.Service) != 1 || s.ran("loginctl", "enable-linger") != 1 {
		t.Errorf("systemd: %v", s.commands)
	}

	// a second person, with a key of their own; the folder of the first is
	// mounted once
	r = s.run("", "share", "add", "park", papers, rules)
	park := keyIn(r.out)
	if got := s.opens(park); r.code != 0 || park == kim || len(got) != 2 || got["papers"] != search.ID(papers) || got["rules"] != search.ID(rules) || len(mounts(f)) != 2 {
		t.Errorf("park: %d %q opens %v, mounted: %v", r.code, r.err, got, mounts(f))
	}
	if got := s.opens(kim); !opensOnly(got, "papers", search.ID(papers)) {
		t.Errorf("kim opens %v once park is there", got)
	}
	if s.ran("loginctl", "enable-linger") != 1 {
		t.Error("kp turned lingering on again")
	}
	// one more folder: the same key
	if r := s.run("", "share", "add", "kim", "~/rules"); r.code != 0 || keyIn(r.out) != "" || !strings.Contains(r.out, "✓ kim can search ~/papers and ~/rules.") || len(s.opens(kim)) != 2 {
		t.Errorf("one more: %d %q %q, opens %v", r.code, r.out, r.err, s.opens(kim))
	}
	if r := s.run("", "share", "show", "kim"); r.code != 0 || keyIn(r.out) != kim {
		t.Errorf("show: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "share", "show", "lee"); r.code == 0 || !strings.Contains(r.err, "lee is not on your list. On it: kim and park") {
		t.Errorf("show another: %d %q", r.code, r.err)
	}
	f.docs = `{"` + search.ID(papers) + `": {"looked": true, "read": 12}, "` + search.ID(rules) + `": {"looked": true, "read": 3}}`
	if r := s.run("", "share"); r.code != 0 || !strings.Contains(r.out, "  kim   ~/papers and ~/rules\n  park  ~/papers and ~/rules\n") || !strings.Contains(r.out, "Documents: 15 documents read in ~/papers and ~/rules") || strings.Contains(r.out, kim) {
		t.Errorf("list: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "status"); !strings.Contains(r.out, "Shared     the document search, with kim and park") {
		t.Errorf("status: %q", r.out)
	}

	// kp down leaves the search, and says so; --all stops it too
	if r := s.run("", "down"); r.code != 0 || f.called("stop", "-t", "10", apps.SearchContainer) != 0 ||
		!strings.Contains(r.out, "The document search goes on running, because you share it with kim and park. To stop it too: kp down --all") {
		t.Errorf("down: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "down", "--all"); r.code != 0 || f.called("stop", "-t", "10", apps.SearchContainer) != 1 || s.ran("systemctl", "--user", "stop", share.Service) != 1 ||
		!strings.Contains(r.out, "You share it with kim and park: they cannot search until it runs again. kp share on starts it") {
		t.Errorf("down --all: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "share"); !strings.Contains(r.out, "! The search does not run now. To start it: kp share on") {
		t.Errorf("list after down --all: %q", r.out)
	}
	if r := s.run("", "share", "on"); r.code != 0 || !strings.Contains(r.out, "✓ You share the document search with kim and park.") || f.called("start", apps.SearchContainer) != 1 || s.opens(kim) == nil {
		t.Errorf("on: %d %q %q", r.code, r.out, r.err)
	}

	// a folder less, then the person; the other one stays
	if r := s.run("", "share", "remove", "park", "~/papers"); r.code != 0 || !strings.Contains(r.out, "✓ park can search only ~/rules now.") || !opensOnly(s.opens(park), "rules", search.ID(rules)) {
		t.Errorf("a folder less: %d %q %q, opens %v", r.code, r.out, r.err, s.opens(park))
	}
	if r := s.run("", "share", "remove", "park", "~/papers"); r.code == 0 || !strings.Contains(r.err, "park cannot search ~/papers anyway. On the list for park: ~/rules") {
		t.Errorf("again: %d %q", r.code, r.err)
	}
	if r := s.run("", "share", "remove", "park"); r.code != 0 || !strings.Contains(r.out, "✓ park cannot search your documents any more") || s.opens(park) != nil || s.opens(kim) == nil || !exists(unit) {
		t.Errorf("remove park: %d %q %q", r.code, r.out, r.err)
	}
	// added again, a person gets another key: the old one stays shut
	r = s.run("", "share", "add", "park", "~/rules")
	if again := keyIn(r.out); r.code != 0 || again == park || s.opens(park) != nil || s.opens(again) == nil {
		t.Errorf("added again: %d %q", r.code, r.err)
	}

	// off: nobody searches, and no service runs; the list stays, and what
	// the search noted of the documents
	stopped := f.called("stop", "-t", "10", apps.SearchContainer)
	r = s.run("", "share", "off")
	if r.code != 0 || !strings.Contains(r.out, "The list stays, with kim and park, and so does what the search noted of the documents.") || !strings.Contains(r.out, "loginctl disable-linger") ||
		exists(unit) || s.ran("systemctl", "--user", "disable", "--now", share.Service) != 1 {
		t.Errorf("off: %d %q %q", r.code, r.out, r.err)
	}
	both := sorted([]string{search.ID(papers), search.ID(rules)})
	if len(s.access()) != 1 || !slices.Equal(s.kept(), both) || f.called("stop", "-t", "10", apps.SearchContainer) != stopped+1 || f.called("volume", "rm", apps.SearchContainer) != 0 {
		t.Errorf("after off: the list: %v", s.access())
	}
	if r := s.run("", "status"); strings.Contains(r.out, "Shared ") {
		t.Errorf("status when it is off: %q", r.out)
	}
	if r := s.run("", "share"); r.code != 0 || !strings.Contains(r.out, "These people are on your list, but you do not share the search now.") {
		t.Errorf("list when it is off: %d %q", r.code, r.out)
	}
	// a new person does not let the others in again
	if r := s.run("", "share", "add", "lee", "~/papers"); r.code != 0 || !strings.Contains(r.out, "✓ lee is on your list, for ~/papers. You do not share the search now.") || keyIn(r.out) != "" || exists(unit) || s.opens(kim) != nil {
		t.Errorf("add when it is off: %d %q %q", r.code, r.out, r.err)
	}
	s.run("", "share", "remove", "lee")
	if r := s.run("", "share", "on"); r.code != 0 || len(s.opens(kim)) != 2 || s.kept() != nil || !exists(unit) {
		t.Errorf("on again: %d %q, opens %v", r.code, r.err, s.opens(kim))
	}
	// the last person: the sharing ends by itself, and what the search
	// noted goes
	s.run("", "share", "remove", "park")
	networks := f.called("network", "rm", apps.SearchContainer)
	if r := s.run("", "share", "remove", "kim"); r.code != 0 || !strings.Contains(r.out, "Nobody is on your list now, so kingo-pod stopped sharing the search.") ||
		exists(unit) || s.access() != nil || f.called("volume", "rm", apps.SearchContainer) != 1 || f.called("network", "rm", apps.SearchContainer) != networks+1 {
		t.Errorf("the last one: %d %q %q", r.code, r.out, r.err)
	}
}

func exists(file string) bool {
	_, err := os.Lstat(file)
	return err == nil
}

// A project's agents and the people share one search, and neither ends the
// other's.
func TestSearchSharedBesideAProject(t *testing.T) {
	s, f, papers, _ := sharingLaptop(t)
	dir := practice(t, s.laptop)
	installed(t, s.laptop, "nono", "claude")
	s.run("", "projects", "search", "on", dir)
	if r := s.run("", "kpc", dir); r.code != 0 || s.token() == "" {
		t.Fatalf("kpc: %d %q", r.code, r.err)
	}
	agent := s.token()
	kim := keyIn(s.run("", "share", "add", "kim", "~/papers").out)
	if len(mounts(f)) != 2 || !opensOnly(s.opens(kim), "papers", search.ID(papers)) || !opensOnly(s.opens(agent), "documents", search.ID(filepath.Join(dir, "documents"))) {
		t.Errorf("both: mounted %v, kim opens %v, the agent %v", mounts(f), s.opens(kim), s.opens(agent))
	}
	made := f.called("run", "-d", "--name", apps.SearchContainer)
	if r := s.run("", "kpc", dir); r.code != 0 || f.called("run", "-d", "--name", apps.SearchContainer) != made || s.token() != agent {
		t.Errorf("a start of the agent made the search anew: %d %q", r.code, r.err)
	}
	if r := s.run("", "projects", "search", "off", dir); r.code != 0 || s.opens(agent) != nil || s.opens(kim) == nil || f.called("volume", "rm", apps.SearchContainer) != 0 {
		t.Errorf("the project's search off: %d %q %q", r.code, r.out, r.err)
	}
	s.run("", "projects", "search", "on", dir)
	s.run("", "kpc", dir)
	stopped := f.called("stop", "-t", "10", apps.SearchContainer)
	if r := s.run("", "share", "off"); r.code != 0 || s.opens(kim) != nil || s.opens(s.token()) == nil || f.called("stop", "-t", "10", apps.SearchContainer) != stopped {
		t.Errorf("share off: %d %q %q", r.code, r.out, r.err)
	}
	// the next start of the agent leaves their folders out
	if r := s.run("", "kpc", dir); r.code != 0 || len(mounts(f)) != 1 || s.opens(s.token()) == nil {
		t.Errorf("kpc while it is off: %d %q, mounted %v", r.code, r.err, mounts(f))
	}
	stopped = f.called("stop", "-t", "10", apps.SearchContainer)
	// the last one that searches stops it, and leaves what it noted for
	// the people on the list
	if r := s.run("", "projects", "search", "off", dir); r.code != 0 || !slices.Equal(s.kept(), []string{search.ID(papers)}) ||
		f.called("stop", "-t", "10", apps.SearchContainer) != stopped+1 || f.called("volume", "rm", apps.SearchContainer) != 0 {
		t.Errorf("the project's search off after that: %d %q %q, the list: %v", r.code, r.out, r.err, s.access())
	}
	// an agent's start does not start it for them either, and waits for
	// nothing, also while another kp works on the apps
	a, _ := s.app()
	m, err := a.manager("")
	if err != nil {
		t.Fatal(err)
	}
	release, err := fsx.Lock(m.Lock)
	if err != nil {
		t.Fatal(err)
	}
	late := time.AfterFunc(5*time.Second, release)
	if r := s.run("", "kpc", dir); r.code != 0 || s.token() != "" {
		t.Errorf("kpc after that: %d %q", r.code, r.err)
	}
	if !late.Stop() {
		t.Error("the start of an agent waited for another kp")
	} else {
		release()
	}
}

// What kp share add refuses changes nothing.
func TestSearchSharedRefuses(t *testing.T) {
	s, f, papers, _ := sharingLaptop(t)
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
		if r := s.run("", "share", "add", c.name, c.folder); r.code == 0 || !strings.Contains(r.err, c.want) {
			t.Errorf("%s %s: %d %q", c.name, c.folder, r.code, r.err)
		}
	}
	// one wrong folder of two: none of them
	if r := s.run("", "share", "add", "kim", "~/papers", "~/nothing"); r.code == 0 {
		t.Error("one of two is wrong, and kim is added")
	}
	s.goos = "darwin"
	if r := s.run("", "share", "add", "kim", "~/papers"); r.code == 0 || !strings.Contains(r.err, "needs a computer that runs Linux itself and is always on") {
		t.Errorf("on a Mac: %d %q", r.code, r.err)
	}
	s.goos, s.wsl = "linux", true
	if r := s.run("", "share", "add", "kim", "~/papers"); r.code == 0 || !strings.Contains(r.err, "needs a computer that runs Linux itself") {
		t.Errorf("under WSL: %d %q", r.code, r.err)
	}
	s.wsl, s.podman = false, nil
	if r := s.run("", "share", "add", "kim", "~/papers"); r.code == 0 || !strings.Contains(r.err, "sudo apt-get install -y podman") {
		t.Errorf("without Podman: %d %q", r.code, r.err)
	}
	if exists(s.places.ShareFile()) || len(s.commands) != 0 || len(mounts(f)) != 0 {
		t.Errorf("something changed: %v %v", s.commands, mounts(f))
	}
}

// A project may be shared, and a folder that holds one: the search reads
// nothing hidden of it.
func TestSearchSharedProject(t *testing.T) {
	s, f, _, _ := sharingLaptop(t)
	dir := practice(t, s.laptop)
	for _, want := range []string{dir, filepath.Dir(dir)} {
		if r := s.run("", "share", "add", "kim", want); r.code != 0 || !slices.Contains(mounts(f), want+":/folders/"+search.ID(want)+":ro") {
			t.Errorf("%s: %d %q, mounted %v", want, r.code, r.err, mounts(f))
		}
	}
}

// What does not work on the way. The sharing begins only once systemd took
// the service, ends also where a step of it fails, and kp down --all stops
// the apps in any case. A list that cannot be read lets nobody in.
func TestSearchSharedFails(t *testing.T) {
	s, f, papers, _ := sharingLaptop(t)
	unit := s.places.UserUnit(share.Service)
	refuse := func(words ...string) {
		s.refuses = func(c []string) error {
			if begins(c, words) {
				return errors.New("exit status 1")
			}
			return nil
		}
	}
	refuse("systemctl", "--user", "enable")
	if r := s.run("", "share", "add", "kim", "~/papers"); r.code == 0 || !strings.Contains(r.err, "systemd did not take it (systemctl --user enable "+share.Service+"): exit status 1. Nothing changed") ||
		exists(s.places.ShareFile()) || exists(unit) || len(mounts(f)) != 0 {
		t.Errorf("without systemd: %d %q", r.code, r.err)
	}
	refuse("loginctl", "enable-linger")
	r := s.run("", "share", "add", "kim", "~/papers")
	kim := keyIn(r.out)
	if r.code != 0 || kim == "" || !strings.Contains(r.err, "! The search ends when you log out: exit status 1. To let it run on, type: sudo loginctl enable-linger $USER") {
		t.Errorf("without lingering: %d %q %q", r.code, r.out, r.err)
	}
	// without systemd now, the service of before stays: it starts the
	// search after a restart
	service := read(t, unit)
	refuse("systemctl", "--user", "daemon-reload")
	s.env["PATH"] = "/opt/other/bin" // which the new service would have
	if r := s.run("", "share", "add", "park", "~/papers"); r.code == 0 || !strings.Contains(r.err, "Nothing changed") || read(t, unit) != service {
		t.Errorf("a second person without systemd: %d %q, the service:\n%s", r.code, r.err, read(t, unit))
	}
	refuse("systemctl", "--user", "stop")
	if r := s.run("", "down", "--all"); r.code != 0 || !strings.Contains(r.err, "So the search starts again within a minute. To end the sharing: kp share off") || !strings.Contains(r.out, "✓ The apps are stopped now.") || f.called("stop", "-t", "10", apps.SearchContainer) != 1 {
		t.Errorf("down --all: %d %q %q", r.code, r.out, r.err)
	}

	// kp share off that could not end the service: nobody searches, and it
	// is done again
	s.refuses = nil
	s.run("", "share", "on")
	refuse("systemctl", "--user", "disable")
	if r := s.run("", "share", "off"); r.code == 0 || s.opens(kim) != nil {
		t.Errorf("off without systemd: %d %q", r.code, r.err)
	}
	s.refuses = nil
	if r := s.run("", "share", "off"); r.code != 0 || !strings.Contains(r.out, "You do not share the document search.") || exists(unit) {
		t.Errorf("off again: %d %q %q", r.code, r.out, r.err)
	}

	s.run("", "share", "on")
	if s.opens(kim) == nil {
		t.Fatal("kim cannot search")
	}
	if err := os.WriteFile(s.places.ShareFile(), []byte("on = maybe"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"share", "share on", "share add park ~/papers", "share remove kim", "share show kim"} {
		if r := s.run("", strings.Fields(line)...); r.code == 0 || !strings.Contains(r.err, "kingo-pod cannot read "+s.places.ShareFile()) {
			t.Errorf("kp %s with a list that cannot be read: %d %q", line, r.code, r.err)
		}
	}
	if r := s.run("", "status"); r.code != 0 || strings.Count(r.err, "Until it can, nobody on that list searches your documents.") != 1 {
		t.Errorf("status with a list that cannot be read: %d %q", r.code, r.err)
	}
	// off ends it all the same, and the search keeps what it noted: a typo
	// must not cost the hours it read
	if r := s.run("", "share", "off"); r.code == 0 || !strings.Contains(r.err, "kingo-pod cannot read") || exists(unit) || s.opens(kim) != nil || !slices.Equal(s.kept(), []string{search.ID(papers)}) {
		t.Errorf("off with a list that cannot be read: %d %q, the list: %v", r.code, r.err, s.access())
	}
	// nor the start of an agent
	dir := practice(t, s.laptop)
	installed(t, s.laptop, "nono", "claude")
	s.run("", "projects", "search", "on", dir)
	if r := s.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "kingo-pod cannot read "+s.places.ShareFile()) || !slices.Contains(s.kept(), search.ID(papers)) || f.called("volume", "rm", apps.SearchContainer) != 0 {
		t.Errorf("kpc with a list that cannot be read: %d %q, the list: %v", r.code, r.err, s.access())
	}
}

// Another program holds the port of the search.
func TestSearchSharedPortTaken(t *testing.T) {
	s, f, _, _ := sharingLaptop(t)
	l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(apps.SearchPort))
	if err != nil {
		t.Fatal(err)
	}
	r := s.run("", "share", "add", "kim", "~/papers")
	l.Close()
	if r.code == 0 || f.runs(apps.SearchContainer) ||
		!strings.Contains(r.err, "the search does not run yet: port 3301, which the document search needs, is taken by another program on this computer. Stop that program first. kingo-pod tries again every minute") {
		t.Errorf("add: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "share", "on"); r.code != 0 || !f.runs(apps.SearchContainer) {
		t.Errorf("on, with the port free: %d %q", r.code, r.err)
	}
}

// A folder that is gone is named and left out; another folder that took
// its place since, as when a cloud's program made its own anew, is mounted
// at the next start.
func TestSearchSharedFolderGoes(t *testing.T) {
	s, f, papers, rules := sharingLaptop(t)
	made := func() int { return f.called("run", "-d", "--name", apps.SearchContainer) }
	s.run("", "share", "add", "kim", "~/papers", "~/rules")
	if r := s.run("", "share", "on"); r.code != 0 || made() != 1 {
		t.Fatalf("on with the same folders: %d %q, made %d times", r.code, r.err, made())
	}
	if err := os.Rename(papers, papers+"-old"); err != nil {
		t.Fatal(err)
	}
	if r := s.run("", "share", "on"); r.code != 0 || !strings.Contains(r.err, "! The search leaves out ~/papers: it is gone.") || len(mounts(f)) != 1 {
		t.Errorf("one is gone: %d %q, mounted %v", r.code, r.err, mounts(f))
	}
	if r := s.run("", "share"); !strings.Contains(r.out, "! The search leaves out ~/papers: it is gone.") {
		t.Errorf("the list: %q", r.out)
	}
	if err := os.Rename(rules, rules+"-old"); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, papers, rules)
	if s.run("", "share", "on"); made() != 3 || len(mounts(f)) != 2 {
		t.Errorf("both are there again: made %d times, mounted %v", made(), mounts(f))
	}
	if err := os.Rename(rules, rules+"-older"); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, rules)
	if s.run("", "share", "on"); made() != 4 {
		t.Errorf("another folder in the place of one: made %d times", made())
	}
}

// A folder that became a link since is not mounted, at any start.
func TestSearchSharedFolderBecomesALink(t *testing.T) {
	s, f, papers, rules := sharingLaptop(t)
	dir := practice(t, s.laptop)
	shared := filepath.Join(dir, "shared")
	mkdirs(t, shared)
	if r := s.run("", "share", "add", "kim", shared, rules); r.code != 0 || len(mounts(f)) != 2 {
		t.Fatalf("add: %d %q", r.code, r.err)
	}
	if err := os.Remove(shared); err != nil {
		t.Fatal(err)
	}
	link(t, papers, shared)
	if r := s.run("", "share", "on"); r.code != 0 || !slices.Equal(mounts(f), []string{rules + ":/folders/" + search.ID(rules) + ":ro"}) {
		t.Errorf("on: %d %q, mounted %v", r.code, r.err, mounts(f))
	}
}

// kp share keep, which the service runs, starts the search when it does
// not run, takes in a folder that comes later, leaves it alone while it
// runs as it should, makes way for a new kp, and ends with the sharing.
func TestSearchSharedKeeps(t *testing.T) {
	s, f, _, rules := sharingLaptop(t)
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
	kim := keyIn(s.run("", "share", "add", "kim", "~/papers", "~/rules").out)
	away := rules + "-away"
	if err := os.Rename(rules, away); err != nil {
		t.Fatal(err)
	}

	made := func() int { return f.called("run", "-d", "--name", apps.SearchContainer) }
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
	n := made()
	moreLooks()
	if made() != n {
		t.Error("it made a search that runs anew")
	}
	// as a crash, or podman rm by hand
	f.Run(t.Context(), nil, nil, nil, "rm", "-f", apps.SearchContainer)
	until(t, "the search after a crash", func() bool { return made() == n+1 && s.opens(kim) != nil })
	moreLooks()
	// it runs, and its port is dead
	f.onStop(apps.SearchContainer)
	until(t, "the search that did not answer", func() bool {
		return f.called("start", apps.SearchContainer) == 1 && s.opens(kim) != nil
	})
	put() // kp update
	if code := ended(); code != 0 || len(s.restarts) != 1 || !slices.Equal(s.restarts[0], []string{program, "kp", "share", "keep"}) {
		t.Errorf("a new kp: %d %v", code, s.restarts)
	}

	// a list that cannot be read: nobody searches, and it waits
	list := read(t, s.places.ShareFile())
	if err := os.WriteFile(s.places.ShareFile(), []byte("on = maybe"), 0o600); err != nil {
		t.Fatal(err)
	}
	ended = s.keep(often)
	until(t, "a list with nobody", func() bool { return s.opens(kim) == nil })
	if err := os.WriteFile(s.places.ShareFile(), []byte(list), 0o600); err != nil {
		t.Fatal(err)
	}
	until(t, "the search with the list that is back", func() bool { return s.opens(kim) != nil })
	systemctlStop(t)
	if code := ended(); code != 0 || s.opens(kim) == nil {
		t.Errorf("after systemd's stop: %d, the list: %v", code, s.access())
	}

	ended = s.keep(often)
	if r := s.run("", "share", "off"); r.code != 0 {
		t.Errorf("off: %d %q", r.code, r.err)
	}
	if code := ended(); code != 0 || s.opens(kim) != nil || len(s.kept()) != 2 {
		t.Errorf("after off: %d, the list: %v", code, s.access())
	}
}

// Another folder took the place of one in a project, as when an agent
// deleted it and made it again: the service gives the search that one.
func TestSearchSharedKeepsAFolderInAProject(t *testing.T) {
	s, f, _, _ := sharingLaptop(t)
	shared := filepath.Join(practice(t, s.laptop), "shared")
	mkdirs(t, shared)
	s.run("", "share", "add", "kim", shared)
	ended := s.keep(often)
	if err := os.Rename(shared, shared+"-old"); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, shared)
	until(t, "the search with the new folder", func() bool {
		return f.called("run", "-d", "--name", apps.SearchContainer) == 2 && f.runs(apps.SearchContainer)
	})
	systemctlStop(t)
	if code := ended(); code != 0 {
		t.Errorf("it ended with %d", code)
	}
}

// A look that failed, as at a start of the computer while Podman does not
// answer yet: the next one comes soon.
func TestSearchSharedKeepsSoon(t *testing.T) {
	s, f, _, _ := sharingLaptop(t)
	s.run("", "share", "add", "kim", "~/papers")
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
func TestSearchSharedUninstall(t *testing.T) {
	for _, all := range []bool{false, true} {
		s, _, _, _ := sharingLaptop(t)
		s.run("", "share", "add", "kim", "~/papers")
		args := []string{"uninstall", "--yes"}
		if all {
			args = append(args, "--keys-and-data")
		}
		if r := s.run("", args...); r.code != 0 || exists(s.places.UserUnit(share.Service)) || s.ran("systemctl", "--user", "disable", "--now", share.Service) != 1 || exists(s.places.ShareFile()) == all ||
			!strings.Contains(r.out, "✓ You do not share the document search with kim any more.\n") || !strings.Contains(r.out, "loginctl disable-linger") {
			t.Errorf("%v: %d %q %q", args, r.code, r.out, r.err)
		}
		if l, err := share.Load(s.places.ShareFile()); err != nil || len(l.Now()) != 0 || (len(l.People) == 1) == all {
			t.Errorf("%v: the list after it: %+v %v", args, l, err)
		}
	}
}
