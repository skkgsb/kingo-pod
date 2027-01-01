package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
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
	for _, dir := range []string{papers, rules} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return searchLaptop{l, t}, f, papers, rules
}

// tokenIn is the token that kp share add or show printed.
func tokenIn(out string) string {
	_, rest, _ := strings.Cut(out, "\n  Token    ")
	token, _, _ := strings.Cut(rest, "\n")
	return token
}

// ran counts the commands of the system that began with words.
func (l *laptop) ran(words ...string) int {
	n := 0
	for _, c := range l.commands {
		if len(c) >= len(words) && slices.Equal(c[:len(words)], words) {
			n++
		}
	}
	return n
}

// kp share (Frank, 31 Dec 2026): each person has a token and folders of
// their own, the search runs without an agent, and kp down leaves it.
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
	kim := tokenIn(r.out)
	if r.code != 0 || !strings.Contains(r.out, "✓ kim can search ~/papers.\n") || len(kim) != 64 ||
		!strings.Contains(r.out, `"Authorization": "Bearer `+kim+`"`) || !strings.Contains(r.out, "claude mcp add --transport http documents http://127.0.0.1:3301/mcp") {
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

	// a second person, with a token of their own; the folder of the first
	// is mounted once
	r = s.run("", "share", "add", "park", papers, rules)
	park := tokenIn(r.out)
	if got := s.opens(park); r.code != 0 || park == kim || len(got) != 2 || got["papers"] != search.ID(papers) || got["rules"] != search.ID(rules) || len(mounts(f)) != 2 {
		t.Errorf("park: %d %q opens %v, mounted: %v", r.code, r.err, got, mounts(f))
	}
	if got := s.opens(kim); !opensOnly(got, "papers", search.ID(papers)) {
		t.Errorf("kim opens %v once park is there", got)
	}
	if s.ran("loginctl", "enable-linger") != 1 {
		t.Error("kp turned lingering on again")
	}
	// one more folder: the same token
	if r := s.run("", "share", "add", "kim", "~/rules"); r.code != 0 || tokenIn(r.out) != "" || !strings.Contains(r.out, "✓ kim can search ~/papers and ~/rules.") || len(s.opens(kim)) != 2 {
		t.Errorf("one more: %d %q %q, opens %v", r.code, r.out, r.err, s.opens(kim))
	}
	if r := s.run("", "share", "show", "kim"); r.code != 0 || tokenIn(r.out) != kim {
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
	// added again, a person gets another token: the old one stays shut
	r = s.run("", "share", "add", "park", "~/rules")
	if again := tokenIn(r.out); r.code != 0 || again == park || s.opens(park) != nil || s.opens(again) == nil {
		t.Errorf("added again: %d %q", r.code, r.err)
	}

	// off: nobody, no service, and nothing left of what the search noted;
	// the list stays
	r = s.run("", "share", "off")
	if r.code != 0 || !strings.Contains(r.out, "The list stays, with kim and park.") || !strings.Contains(r.out, "loginctl disable-linger") ||
		exists(unit) || s.ran("systemctl", "--user", "disable", "--now", share.Service) != 1 || s.access() != nil || f.called("volume", "rm", apps.SearchContainer) != 1 {
		t.Errorf("off: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "status"); strings.Contains(r.out, "Shared ") {
		t.Errorf("status when it is off: %q", r.out)
	}
	if r := s.run("", "share", "on"); r.code != 0 || !opensOnlyTwo(s.opens(kim)) || !exists(unit) {
		t.Errorf("on again: %d %q, opens %v", r.code, r.err, s.opens(kim))
	}
	// the last person: the sharing ends by itself
	s.run("", "share", "remove", "park")
	if r := s.run("", "share", "remove", "kim"); r.code != 0 || !strings.Contains(r.out, "Nobody is on your list now, so kingo-pod stopped sharing the search.") || exists(unit) || s.access() != nil {
		t.Errorf("the last one: %d %q %q", r.code, r.out, r.err)
	}
}

func opensOnlyTwo(m map[string]string) bool { return len(m) == 2 }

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
	kim := tokenIn(s.run("", "share", "add", "kim", "~/papers").out)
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
	if r := s.run("", "share", "off"); r.code != 0 || s.opens(kim) != nil || s.opens(s.token()) == nil || f.called("volume", "rm", apps.SearchContainer) != 0 {
		t.Errorf("share off: %d %q %q", r.code, r.out, r.err)
	}
}

// What kp share add refuses changes nothing.
func TestSearchSharedRefuses(t *testing.T) {
	s, f, papers, _ := sharingLaptop(t)
	dir := practice(t, s.laptop)
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// as an agent would, to reach another folder
	if err := os.Symlink(papers, filepath.Join(dir, "documents")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, folder, want string }{
		{"min ji", "~/papers", "cannot be a person's name"},
		{"kim", "~/nothing", "there is no folder"},
		{"kim", "~", "home folder"},
		{"kim", "~/.config", "hidden folder"},
		{"kim", "~/projects", "holds the project practice"},
		{"kim", dir, "it is the project's own folder"},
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
	if r := s.run("", "share", "add", "kim", "~/papers"); r.code == 0 || !strings.Contains(r.err, "needs a computer with Linux that is always on") {
		t.Errorf("on a Mac: %d %q", r.code, r.err)
	}
	s.goos, s.podman = "linux", nil
	if r := s.run("", "share", "add", "kim", "~/papers"); r.code == 0 || !strings.Contains(r.err, "sudo apt-get install -y podman") {
		t.Errorf("without Podman: %d %q", r.code, r.err)
	}
	if exists(s.places.ShareFile()) || len(s.commands) != 0 || len(mounts(f)) != 0 {
		t.Errorf("something changed: %v %v", s.commands, mounts(f))
	}
}

// A folder that became a link since is not mounted, at any start.
func TestSearchSharedFolderBecomesALink(t *testing.T) {
	s, f, papers, rules := sharingLaptop(t)
	dir := practice(t, s.laptop)
	shared := filepath.Join(dir, "shared")
	if err := os.Mkdir(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := s.run("", "share", "add", "kim", shared, rules); r.code != 0 || len(mounts(f)) != 2 {
		t.Fatalf("add: %d %q", r.code, r.err)
	}
	if err := os.Remove(shared); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(papers, shared); err != nil {
		t.Fatal(err)
	}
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
		if err := os.MkdirAll(filepath.Dir(program), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(program+".new", nil, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(program+".new", program); err != nil {
			t.Fatal(err)
		}
	}
	put()
	kim := tokenIn(s.run("", "share", "add", "kim", "~/papers", "~/rules").out)
	away := rules + "-away"
	if err := os.Rename(rules, away); err != nil {
		t.Fatal(err)
	}

	keep := func() (wait func() int) {
		a, _ := s.app()
		a.ShareEvery = 20 * time.Millisecond
		done := make(chan int, 1)
		go func() { done <- a.Run([]string{"share", "keep"}) }()
		return func() int {
			select {
			case code := <-done:
				return code
			case <-time.After(20 * time.Second):
				t.Fatal("kp share keep did not end")
				return 0
			}
		}
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s did not come: mounted %v", what, mounts(f))
			}
		}
	}
	made := func() int { return f.called("run", "-d", "--name", apps.SearchContainer) }

	ended := keep()
	until("the search without the folder that is away", func() bool { return len(mounts(f)) == 1 && s.opens(kim) != nil })
	if err := os.Rename(away, rules); err != nil {
		t.Fatal(err)
	}
	until("the search with the folder that is back", func() bool { return len(mounts(f)) == 2 && s.opens(kim) != nil })
	n, looks := made(), f.called("ps")
	until("some more looks", func() bool { return f.called("ps") > looks+5 })
	if made() != n {
		t.Error("it made a search that runs anew")
	}
	// as a crash, or podman rm by hand
	f.Run(t.Context(), nil, nil, nil, "rm", "-f", apps.SearchContainer)
	until("the search after a crash", func() bool { return made() == n+1 && s.opens(kim) != nil })
	// it runs, and its port is dead
	f.onStop(apps.SearchContainer)
	until("the search that did not answer", func() bool {
		return f.called("start", apps.SearchContainer) == 1 && s.opens(kim) != nil
	})
	put() // kp update
	if code := ended(); code != 0 || len(s.restarts) != 1 || !slices.Equal(s.restarts[0], []string{program, "kp", "share", "keep"}) {
		t.Errorf("a new kp: %d %v", code, s.restarts)
	}

	ended = keep()
	if r := s.run("", "share", "off"); r.code != 0 {
		t.Errorf("off: %d %q", r.code, r.err)
	}
	if code := ended(); code != 0 || s.access() != nil {
		t.Errorf("after off: %d, the list: %v", code, s.access())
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
