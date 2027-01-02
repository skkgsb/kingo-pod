package cli

import (
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
	"github.com/skkgsb/kingo-pod/v2/internal/serve"
)

// cloudflareKey looks as an API token of Cloudflare does, and is none.
const cloudflareKey = "abcdefghijklmnopqrstuvwxyz0123456789_-AB"

// addressLaptop is servingLaptop, where kim searches ~/papers, on that
// computer only. The web server of the address answers at the name that it
// read at its start, while the search runs behind it and lets others in at
// that name, with a certificate for 80 days. Cloudflare takes cloudflareKey,
// also with one more letter (what it refuses: TestCheckKey of package
// serve).
func addressLaptop(t *testing.T) (s searchLaptop, f *fakePodman) {
	s, f = noAddress(t)
	if r := s.serve("add", "~/papers", "kim"); r.code != 0 {
		t.Fatalf("add: %d %q", r.code, r.err)
	}
	return s, f
}

// atAddress is addressLaptop, which answers at search.example.org.
func atAddress(t *testing.T) (s searchLaptop, f *fakePodman) {
	t.Helper()
	s, f = addressLaptop(t)
	if r := s.on(cloudflareKey, "search.example.org"); r.code != 0 {
		t.Fatalf("on: %d %q", r.code, r.err)
	}
	return s, f
}

// noAddress is addressLaptop with nobody on the list yet.
func noAddress(t *testing.T) (s searchLaptop, f *fakePodman) {
	s, f, _, _ = servingLaptop(t)
	s.portStart, s.portFile = filepath.Join(s.places.Home, "port-start"), filepath.Join(s.places.Home, "90-kingo-pod.conf")
	s.opensPorts(t, "443")
	cloudflare := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api.cloudflare.com/client/v4/zones") {
			t.Errorf("asked %s", r.URL)
		}
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer "+cloudflareKey) {
			w.WriteHeader(http.StatusForbidden)
		}
		io.WriteString(w, `{"result":[{"id":"z1"}]}`)
	}))
	t.Cleanup(cloudflare.Close)
	s.env["KINGO_PROVIDER_URL"] = cloudflare.URL
	var named atomic.Value // the service may start it while a test asks
	reads := func(starts bool) {
		if starts {
			named.Store(serve.NameIn(s.places.ServeAddress()))
		}
	}
	made, started := f.onRun, f.onStart
	f.onRun = func(args []string) { reads(slices.Contains(args, apps.AddressContainer)); made(args) }
	f.onStart = func(name string) { reads(name == apps.AddressContainer); started(name) }
	s.address = func(name string) (serve.Certificate, error) {
		switch {
		case !strings.HasSuffix(name, ".example.org"):
			t.Errorf("asked %s", name)
		case !f.runs(apps.AddressContainer):
			return serve.Certificate{}, errors.New("connection refused")
		case name != named.Load():
			return serve.Certificate{}, errors.New("remote error: tls: internal error")
		case !f.runs(apps.SearchContainer):
			return serve.Certificate{}, errors.New("the search does not answer there (HTTP 502)")
		}
		if others := s.others(); others == nil || others.Address != name {
			return serve.Certificate{}, errors.New("the search does not answer there (HTTP 403)")
		}
		return serve.Certificate{Until: time.Date(2027, 5, 21, 0, 0, 0, 0, time.Local), Late: time.Date(2027, 5, 6, 0, 0, 0, 0, time.Local)}, nil
	}
	return s, f
}

// opensPorts: programs without root may open the ports from first up.
func (s searchLaptop) opensPorts(t *testing.T, first string) {
	t.Helper()
	if err := os.WriteFile(s.portStart, []byte(first+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// on runs kp search serve on, with key typed for the API token of
// Cloudflare.
func (s searchLaptop) on(key string, args ...string) result {
	s.t.Helper()
	return s.run(key+"\n", append([]string{"search", "serve", "on"}, args...)...)
}

// searches counts the containers made for the search.
func searches(f *fakePodman) int { return f.called("run", "-d", "--name", apps.SearchContainer) }

// servers counts the containers made for the address.
func servers(f *fakePodman) int { return f.called("run", "-d", "--name", apps.AddressContainer) }

// others is what the search's own list says now of other computers; nil:
// none of them gets in.
func (s searchLaptop) others() *search.Outside {
	s.t.Helper()
	if out := s.list().Outside; out != nil {
		return &out.Outside
	}
	return nil
}

// keysOutside are the tokens, by their SHA-256, that count for other
// computers; nil while none of them gets in.
func (s searchLaptop) keysOutside() []string {
	s.t.Helper()
	if out := s.list().Outside; out != nil {
		return out.Keys
	}
	return nil
}

// letsIn are the networks of others: "all" or "none" for that.
func (s searchLaptop) letsIn() string {
	s.t.Helper()
	others := s.others()
	if others == nil {
		return "none"
	}
	return cmp.Or(strings.Join(others.From, " "), "all")
}

// The address: the search at a name for other computers, as long as others
// can search here.
func TestServeAddress(t *testing.T) {
	s, f := addressLaptop(t)
	r := s.on(cloudflareKey, "Search.example.org")
	if r.code != 0 || r.out != "✓ This computer answers at search.example.org now, also after a restart.\n"+
		"  It lets in every computer that reaches this one, with a search key. Its certificate is good until 21 May 2027, and a new one comes by itself.\n"+
		"  The message for each person on your list, with this address: kp search serve, then People and their search keys\n" ||
		!strings.Contains(r.err, "! search.example.org does not lead to any computer yet. In the DNS of its domain, make a record of type A with this name") {
		t.Fatalf("address: %d %q %q", r.code, r.out, r.err)
	}
	dir := s.places.ServeAddress()
	var line []string
	for _, c := range f.calls {
		if slices.Contains(c, apps.AddressContainer) && c[0] == "run" {
			line = c
		}
		if strings.Contains(strings.Join(c, " "), cloudflareKey) {
			t.Errorf("the key is in a command: %q", c)
		}
	}
	sum := ""
	for _, a := range line {
		if v, ok := strings.CutPrefix(a, "io.kp.address.files="); ok {
			sum = v
		}
	}
	want := []string{"run", "-d", "--name", "kingo-pod-address", "--label", "io.kp.address=1", "--network", "host",
		"--memory", "512m", "--cap-drop", "all", "--security-opt", "no-new-privileges", "--read-only", "--stop-timeout", "10",
		"-v", dir + ":/etc/caddy:ro", "-v", "kingo-pod-address:/data", "-v", s.places.SearchLine() + ":/line:ro", "--label", "io.kp.address.files=" + sum}
	if len(sum) != 64 || len(line) != len(want)+3 || !slices.Equal(line[:len(want)], want) || !strings.HasPrefix(line[len(line)-1], "ghcr.io/skkgsb/kingo-pod-address-caddy-cloudflare@sha256:") {
		t.Errorf("the run line:\n%q, want\n%q", line, want)
	}
	if fi, err := os.Stat(s.places.SearchLine()); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("where the web server asks the search: %v, %v, and only this user may open it", fi, err)
	}
	if strings.Contains(r.out+r.err, cloudflareKey) || read(t, filepath.Join(dir, "cloudflare-key")) != cloudflareKey || !strings.Contains(read(t, filepath.Join(dir, "Caddyfile")), "\nhttps://search.example.org {\n") {
		t.Errorf("the files, or what kp said: %q %q", r.out, r.err)
	}

	// what a person gets, and where kp names the address
	kim := keyIn(s.serve("show", "kim").out)
	if r := s.serve("show", "kim"); r.out != "\nSend this to kim, the way you would send a password:\n\n"+
		"    Your agent can search our folder papers now.\n"+
		"    1. In your project, type:  kp search add search.example.org/papers\n"+
		"    2. Paste your search key:  "+kim+"\n" {
		t.Errorf("show: %q", r.out)
	}
	if r := s.serve("add", "~/rules", "kim", "park"); r.code != 0 ||
		!strings.Contains(r.out, "✓ kim and park can search ~/rules.\n  The search key of kim stays the same. In a project, kim types: kp search add search.example.org/rules\n\nSend this to park,") {
		t.Errorf("one known, one new: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("show", "kim"); !strings.Contains(r.out, "Your agent can search our folders papers and rules now.\n    1. In your project, type:  kp search add search.example.org\n") {
		t.Errorf("show with two folders: %q", r.out)
	}
	s.serve("remove", "rules")
	if r := s.serve(); r.code != 0 || !strings.HasPrefix(r.out, "Others search here, at search.example.org:\n  ~/papers   ") || strings.Contains(r.out, "!") {
		t.Errorf("list: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "status"); !strings.Contains(r.out, "search here: kim, at search.example.org · who may search what: kp search serve\n") {
		t.Errorf("status: %q", r.out)
	}

	// again, with Enter for the key, and with other networks: the same
	// container. With another key: another one
	set := func(key string, args ...string) result {
		t.Helper()
		r := s.on(key, append([]string{"search.example.org"}, args...)...)
		if r.code != 0 {
			t.Errorf("on %v: %d %q", args, r.code, r.err)
		}
		return r
	}
	if set(""); servers(f) != 1 || s.letsIn() != "all" || read(t, filepath.Join(dir, "cloudflare-key")) != cloudflareKey {
		t.Errorf("again: made %d times, lets in %s", servers(f), s.letsIn())
	}
	if r := set("", "--from", "192.0.2.0/24", "--from", "198.51.100.7"); servers(f) != 1 || s.letsIn() != "192.0.2.0/24 198.51.100.7/32" || !strings.Contains(r.out, "It lets in only computers of 192.0.2.0/24 and 198.51.100.7/32, with a search key.") {
		t.Errorf("two networks: made %d times, lets in %s, %q", servers(f), s.letsIn(), r.out)
	}
	if r := set(""); servers(f) != 1 || s.letsIn() != "192.0.2.0/24 198.51.100.7/32" || !strings.Contains(r.out, "only computers of 192.0.2.0/24") {
		t.Errorf("without --from, the networks stay: made %d times, lets in %s, %q", servers(f), s.letsIn(), r.out)
	}
	if r := s.serve(); !strings.HasPrefix(r.out, "Others search here, at search.example.org, from 192.0.2.0/24 and 198.51.100.7/32 only:\n") {
		t.Errorf("the list with networks: %q", r.out)
	}
	// the networks alone: kp asks nothing more
	if r := s.serve("on", "--from", "all"); r.code != 0 || servers(f) != 1 || s.letsIn() != "all" || r.out != "✓ Others can search here, at search.example.org, also after a restart.\n" || strings.Contains(s.serve().out, "from") {
		t.Errorf("all again: made %d times, lets in %s, %d %q %q", servers(f), s.letsIn(), r.code, r.out, r.err)
	}
	if set(cloudflareKey + "C"); servers(f) != 2 {
		t.Errorf("another key: made %d times", servers(f))
	}

	// it goes with the serving, and comes back with it, each time as a
	// container of its own
	if s.run("", "down"); !f.runs(apps.AddressContainer) {
		t.Error("kp down stopped it")
	}
	for i, off := range [][]string{{"down", "--all"}, {"search", "serve", "off"}} {
		if r := s.run("", off...); r.code != 0 || f.runs(apps.AddressContainer) {
			t.Errorf("%v: %d %q, and it runs on", off, r.code, r.err)
		}
		// one line says that the search does not run; none more on its address
		if r := s.serve(); strings.Count(r.out, "!") != strings.Count(r.out, "! The search does not run now.") {
			t.Errorf("the list after %v: %q", off, r.out)
		}
		// a start of the service that comes behind an off finds nothing
		a, _ := s.app()
		if err := s.waitsForTheList(func() error { _, _, err := a.addressFiles(); return err }); (err != nil) != (off[0] == "search") {
			t.Errorf("the files after %v: %v", off, err)
		}
		if r := s.serve("on"); r.code != 0 || !f.runs(apps.AddressContainer) || servers(f) != 3+i || strings.Contains(r.err, "!") {
			t.Errorf("on after %v: %d %q, made %d times", off, r.code, r.err, servers(f))
		}
	}
	if r := s.serve("off"); !strings.HasPrefix(r.out, "✓ Nobody else can search here now. Your list, the search keys and the address stay.\n") {
		t.Errorf("off: %q", r.out)
	}
	if r := s.serve("on"); r.out != "✓ kim can search here again, at search.example.org.\n" {
		t.Errorf("on again: %q", r.out)
	}
	// on <address> after kp down --all starts all of it
	s.run("", "down", "--all")
	restarts := s.ran("systemctl", "--user", "restart", serve.Service)
	if set(""); !f.runs(apps.SearchContainer) || !f.runs(apps.AddressContainer) || s.ran("systemctl", "--user", "restart", serve.Service) != restarts+1 {
		t.Errorf("on after down --all: the search runs %v, the web server %v, %v", f.runs(apps.SearchContainer), f.runs(apps.AddressContainer), s.commands)
	}

	// the last person goes: this computer goes on answering, for the next
	// one
	if r := s.serve("remove", "kim"); !strings.Contains(r.out, "  Nobody is on your list now.\n  This computer still answers at search.example.org. To stop that: kp search serve off\n") || !f.runs(apps.AddressContainer) || !f.runs(apps.SearchContainer) || !s.enabled() {
		t.Errorf("the last person: %q, and it runs: %v", r.out, f.runs(apps.AddressContainer))
	}
	if r := s.serve(); r.out != "This computer answers at search.example.org, but nobody may search yet.\n" {
		t.Errorf("the list with nobody: %q", r.out)
	}
	if r := s.run("", "status"); !strings.Contains(r.out, "may search here, but nobody is on your list, at search.example.org · ") {
		t.Errorf("status with nobody: %q", r.out)
	}
	if r := s.run("", "down"); !strings.Contains(r.out, "  The document search goes on running, because this computer answers at search.example.org. To stop it too: kp down --all\n") {
		t.Errorf("down with nobody: %q", r.out)
	}
	if r := s.serve("add", "park", "~/papers"); r.code != 0 || !strings.Contains(r.out, "✓ park can search ~/papers.\n") || !strings.Contains(r.out, "kp search add search.example.org/papers\n") {
		t.Errorf("add: %d %q %q", r.code, r.out, r.err)
	}

	// the networks stay with another name
	set("", "--from", "192.0.2.0/24")
	if r := s.on("", "docs.example.org"); r.code != 0 || !strings.Contains(r.out, "✓ This computer answers at docs.example.org now, also after a restart.\n  It lets in only computers of 192.0.2.0/24,") {
		t.Errorf("another name: %d %q %q", r.code, r.out, r.err)
	}
	set("")

	if err := os.WriteFile(s.portFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if r := s.serve("remove", "search.example.org"); r.code != 0 || !strings.HasPrefix(r.out, "✓ This computer does not answer at search.example.org any more. kingo-pod deleted the certificate and the API token of Cloudflare. Your list stays.\n"+
		"  At Cloudflare, the record in the DNS and the API token are still there. Delete them if nothing else uses them.\n") ||
		!strings.Contains(r.out, "If nothing else does: sudo rm "+s.portFile+" && sudo sysctl net.ipv4.ip_unprivileged_port_start=1024\n") ||
		f.called("rm", "-f", "-t", "10", apps.AddressContainer) == 0 || f.called("volume", "rm", apps.AddressContainer) != 1 || exists(dir) || !f.runs(apps.SearchContainer) {
		t.Errorf("remove the address: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("show", "park"); !strings.HasPrefix(r.out, "\nThe search key of park: ") {
		t.Errorf("show without it: %q", r.out)
	}
	if r := s.serve(); !strings.HasPrefix(r.out, "Others search here, on this computer only:\n") {
		t.Errorf("the list without it: %q", r.out)
	}
	// without an address, its name is a person's that nobody has
	if r := s.serve("remove", "search.example.org"); r.code == 0 || !strings.Contains(r.err, "search.example.org is not on your list. On it: park") {
		t.Errorf("remove it again: %d %q %q", r.code, r.out, r.err)
	}
}

// Only where others can search does the search get the folder in which the
// web server of its address asks it: neither on a Mac nor under WSL.
func TestServeLine(t *testing.T) {
	l := newLaptop(t)
	l.podman = &fakePodman{}
	for _, c := range []struct {
		goos string
		wsl  bool
		want string
	}{{"linux", false, l.places.SearchLine()}, {"linux", true, ""}, {"darwin", false, ""}} {
		l.goos, l.wsl = c.goos, c.wsl
		a, _ := l.app()
		if m, err := a.manager(""); err != nil || m.SearchLine != c.want {
			t.Errorf("%+v: %v, %+v", c, err, m)
		}
	}
}

// halfRemoved is atAddress after a kp search serve remove <address> that
// ended after its first step, as with Ctrl-C while it waits for a download
// in another window.
func halfRemoved(t *testing.T) (searchLaptop, *fakePodman) {
	t.Helper()
	s, f := atAddress(t)
	s.change(func(l *serve.List) { l.Address = nil })
	return s, f
}

// A kp search serve remove <address> goes only halfway: nothing may go on
// answering there, nor the API token stay.
func TestServeAddressGoesHalfway(t *testing.T) {
	looks := func(s searchLaptop) { // the service
		ended := s.keep(often)
		until(s.t, "the end of the address", func() bool { return !exists(s.places.ServeAddress()) })
		systemctlStop(s.t)
		ended()
	}
	for next, do := range map[string]func(searchLaptop, *fakePodman){
		"the same line again": func(s searchLaptop, _ *fakePodman) {
			if r := s.serve("remove", "search.example.org"); r.code != 0 || !strings.HasPrefix(r.out, "✓ This computer does not answer at search.example.org any more.") {
				s.t.Errorf("remove: %d %q %q", r.code, r.out, r.err)
			}
		},
		"the list": func(s searchLaptop, _ *fakePodman) {
			if r := s.serve(); r.code != 0 || !strings.HasPrefix(r.out, "Others search here, on this computer only:\n") {
				s.t.Errorf("the list: %d %q %q", r.code, r.out, r.err)
			}
		},
		"off": func(s searchLaptop, _ *fakePodman) { s.serve("off") },
		"on, and then the service": func(s searchLaptop, _ *fakePodman) {
			restarts := s.ran("systemctl", "--user", "restart")
			if r := s.serve("on"); r.code != 0 || r.out != "✓ Others can search here, on this computer only, also after a restart.\n" || r.err != "" || s.ran("systemctl", "--user", "restart") != restarts+1 {
				s.t.Errorf("on: %d %q %q", r.code, r.out, r.err)
			}
			looks(s)
		},
		"the service, which cannot start the search anew": func(s searchLaptop, f *fakePodman) {
			f.updated(apps.SearchContainer)
			looks(s)
		},
	} {
		t.Run(next, func(t *testing.T) {
			s, f := halfRemoved(t)
			if do(s, f); f.runs(apps.AddressContainer) || f.called("volume", "rm", apps.AddressContainer) != 1 || exists(s.places.ServeAddress()) {
				t.Errorf("the web server runs: %v, and its files are there: %v", f.runs(apps.AddressContainer), exists(s.places.ServeAddress()))
			}
			if next != "off" && !f.runs(apps.SearchContainer) {
				t.Error("the search itself does not run any more")
			}
		})
	}
}

// What is left of an address takes no other word for its own: neither a
// folder on the list nor a mistyped person.
func TestServeRemoveBesideAnAddress(t *testing.T) {
	s, f := halfRemoved(t)
	docs := filepath.Join(s.places.Home, "team.docs")
	mkdirs(t, docs)
	s.change(func(l *serve.List) { l.People[0].Folders = append(l.People[0].Folders, docs) })
	for _, word := range []string{"min.ji", "docs.example.org"} {
		if r := s.serve("remove", word); r.code == 0 || r.out != "" || !strings.Contains(r.err, word+" is not on your list. On it: kim") {
			t.Errorf("remove %s: %d %q %q", word, r.code, r.out, r.err)
		}
	}
	if r := s.serve("remove", "team.docs"); r.code != 0 || r.out != "✓ Nobody else can search ~/team.docs any more. The folder stays as it is.\n" {
		t.Errorf("remove the folder: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("remove", "search.example.org"); r.code != 0 || !strings.HasPrefix(r.out, "✓ This computer does not answer at search.example.org any more.") || f.runs(apps.AddressContainer) {
		t.Errorf("remove the address: %d %q %q", r.code, r.out, r.err)
	}
	// also one whose web server never started, as in the first download
	s, f = noAddress(t)
	s.podman = failing{f, []string{"run", "-d", "--name", apps.SearchContainer}}
	if r := s.on(cloudflareKey, "search.example.org"); r.code == 0 || servers(f) != 0 || !exists(s.places.ServeAddress()) {
		t.Fatalf("on, but the search does not start: %d %q %q", r.code, r.out, r.err)
	}
	if stuck := filepath.Join(s.places.ServeAddress(), "stuck"); os.Getuid() != 0 { // the same line again, until its files can go
		mkdirs(t, filepath.Join(stuck, "file"))
		os.Chmod(stuck, 0o555)
		if r := s.serve("remove", "search.example.org"); r.code == 0 || r.out != "" || !strings.HasSuffix(r.err, "permission denied. It stays on your list. To try again: kp search serve remove search.example.org\n") || !serve.HasKey(s.places.ServeAddress()) {
			t.Errorf("remove the address, and its files cannot go: %d %q %q", r.code, r.out, r.err)
		}
		os.Chmod(stuck, 0o755)
	}
	if r := s.serve("remove", "search.example.org"); r.code != 0 || !strings.HasPrefix(r.out, "✓ This computer does not answer at search.example.org any more.") || exists(s.places.ServeAddress()) {
		t.Errorf("remove the address that never answered: %d %q %q", r.code, r.out, r.err)
	}
	// the API token of an address that never came on the list
	if err := serve.KeepKey(s.places.ServeAddress(), cloudflareKey); err != nil {
		t.Fatal(err)
	}
	a, _ := s.app()
	if err := s.waitsForTheList(func() error { return a.addressEnd(t.Context()) }); err != nil || exists(s.places.ServeAddress()) {
		t.Errorf("the end of an address: %v, the API token is there: %v", err, exists(s.places.ServeAddress()))
	}
}

// An address takes the place of another, whose web server still runs, and its
// kp search serve remove goes only halfway: the same line again ends both.
func TestServeRemoveAnAddressAfterAnother(t *testing.T) {
	s, f := atAddress(t)
	a, _ := s.app()
	if _, err := a.changeServing(func(l *serve.List) error { return a.keepAddress(l, givenAddress{name: "docs.example.org"}) }); err != nil {
		t.Fatal(err)
	}
	s.change(func(l *serve.List) { l.Address = nil })
	if r := s.serve("remove", "docs.example.org"); r.code != 0 || !strings.HasPrefix(r.out, "✓ This computer does not answer at docs.example.org any more.") || f.runs(apps.AddressContainer) || exists(s.places.ServeAddress()) {
		t.Errorf("remove the address that came after another: %d %q %q", r.code, r.out, r.err)
	}
}

// What is left of an address goes while the student is asked for the API
// token: to keep the one of before is no answer then.
func TestServeAddressTokenGoes(t *testing.T) {
	s, _ := halfRemoved(t)
	before := read(t, s.places.ServeFile())
	r, saw := s.answeringWhile(func(int) {
		a, _ := s.app()
		if err := a.addressEnd(t.Context()); err != nil {
			t.Error(err)
		}
	}, s.places.Home, []string{""}, "search", "serve", "on", "search.example.org", "--from", "192.0.2.0/24", "--from", "198.51.100.7")
	if r.code == 0 || !strings.Contains(r.err, "the API token of Cloudflare for search.example.org is gone. To enter it again: kp search serve on search.example.org --from 192.0.2.0/24 --from 198.51.100.7/32\n") || r.out != "" ||
		len(saw) != 1 || !strings.Contains(saw[0], "Enter alone keeps the one kingo-pod has.") || read(t, s.places.ServeFile()) != before || exists(s.places.ServeAddress()) {
		t.Errorf("on: %d %q %q, asked %q, the list:\n%s", r.code, r.out, r.err, saw, read(t, s.places.ServeFile()))
	}
	if r := s.on(cloudflareKey, "search.example.org"); r.code != 0 {
		t.Errorf("the line again, with the token: %d %q", r.code, r.err)
	}
}

// With the API token gone, by hand, the web server could not start any more:
// then nothing changes, and the line that kp prints does what the first one
// should have done. And with a network that is none, written into the list by
// hand, kp cannot read the list: every command says so, and nobody gets in
// until the list is right again.
func TestServeAddressNetworks(t *testing.T) {
	s, f := atAddress(t)
	file := s.places.ServeFile()
	for i, c := range []struct{ line, again, only string }{
		{"on --from 192.0.2.0/24", "on search.example.org --from 192.0.2.0/24", "192.0.2.0/24"},
		{"on", "on search.example.org", "192.0.2.0/24"},
		{"on --from all", "on search.example.org --from all", "all"},
	} {
		before := read(t, file) + s.letsIn()
		os.Remove(filepath.Join(s.places.ServeAddress(), "cloudflare-key"))
		if r := s.serve(strings.Fields(c.line)...); r.code == 0 || r.err != "kp: the API token of Cloudflare for search.example.org is gone. To enter it again: kp search serve "+c.again+"\n" || read(t, file)+s.letsIn() != before {
			t.Errorf("%s without the token: %d %q %q, the list:\n%s", c.line, r.code, r.out, r.err, read(t, file))
		}
		made := servers(f)
		token := cloudflareKey + strings.Repeat("D", i+1) // another one, so that its web server starts anew
		if r := s.run(token+"\n", append([]string{"search", "serve"}, strings.Fields(c.again)...)...); r.code != 0 || servers(f) != made+1 || s.letsIn() != c.only {
			t.Errorf("%s: %d %q %q, lets in %s, made %d times", c.again, r.code, r.out, r.err, s.letsIn(), servers(f)-made)
		}
	}
	s.serve("on", "--from", "192.0.2.0/24")
	right, made := read(t, file), servers(f)
	typed := func(network string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(strings.Replace(right, "192.0.2.0/24", network, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	typed("office")
	for _, line := range []string{"", "on", "on --from 198.51.100.7", "remove search.example.org"} {
		if r := s.serve(strings.Fields(line)...); r.code == 0 || !strings.Contains(r.err, "kingo-pod cannot read "+file+`: "office" is no network. Take one such as 192.0.2.0/24`) {
			t.Errorf("kp search serve %s with a network that is none: %d %q %q", line, r.code, r.out, r.err)
		}
	}
	look := func(want string) { // as the service does each minute
		t.Helper()
		a, _ := s.app()
		if _, err := a.writeSearchList(false); err != nil || s.letsIn() != want || servers(f) != made || !f.runs(apps.AddressContainer) {
			t.Errorf("%v, lets in %s, want %s, and the web server runs: %v, made %d times", err, s.letsIn(), want, f.runs(apps.AddressContainer), servers(f)-made)
		}
	}
	look("none")
	typed("198.51.100.7")
	look("198.51.100.7/32")
	// off ends it also with a list that cannot be read
	typed("office")
	if r := s.serve("off"); r.code == 0 || !strings.Contains(r.err, `"office" is no network`) || s.letsIn() != "none" || f.runs(apps.AddressContainer) {
		t.Errorf("off: %d %q %q, lets in %s", r.code, r.out, r.err, s.letsIn())
	}
}

// What the search's own list takes beside this one cannot be read, or that
// list cannot be written: then no change would count there, and nothing
// changes here either, until it can.
func TestServeChangesNothing(t *testing.T) {
	// another text in a file, and back
	write := func(t *testing.T, file, text string) (mend func()) {
		t.Helper()
		before, none := os.ReadFile(file)
		mkdirs(t, filepath.Dir(file))
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return func() {
			if os.Remove(file); none == nil {
				os.WriteFile(file, before, 0o600)
			}
		}
	}
	// a folder in which nothing can be written, and back
	shut := func(t *testing.T, dir string) (mend func()) {
		t.Helper()
		if os.Getuid() == 0 {
			t.Skip("root writes into every folder")
		}
		os.Chmod(dir, 0o555)
		return func() { os.Chmod(dir, 0o755) }
	}
	for what, c := range map[string]struct {
		says  string
		spoil func(*testing.T, searchLaptop) (mend func())
	}{
		"the projects cannot be read": {"kingo-pod cannot read ", func(t *testing.T, s searchLaptop) func() {
			return write(t, s.places.ProjectsFile(), "projects = maybe")
		}},
		"the secret is another file": {"does not hold kingo-pod's secret", func(t *testing.T, s searchLaptop) func() {
			return write(t, s.places.SearchSecret(), "kim")
		}},
		"the search's list cannot be written": {"kingo-pod could not write its list for the document search: ", func(t *testing.T, s searchLaptop) func() {
			return shut(t, s.places.SearchAccess())
		}},
		"this list cannot be written": {"permission denied. Nothing changed", func(t *testing.T, s searchLaptop) func() {
			return shut(t, filepath.Dir(s.places.ServeFile()))
		}},
	} {
		t.Run(what, func(t *testing.T) {
			s, f := atAddress(t)
			lists := func() string {
				dir := s.places.ServeAddress()
				return fmt.Sprint(read(t, s.places.ServeFile()), s.access(), s.others(), read(t, serve.KeyFile(dir)), serve.NameIn(dir))
			}
			mend, before := c.spoil(t, s), lists()
			defer mend()
			for _, line := range []string{"on --from 192.0.2.0/24", "on docs.example.org", "on docs.example.org, another token", "add ~/rules kim", "add ~/rules lee", "remove kim", "remove search.example.org", "off", ""} {
				words, another := strings.CutSuffix(line, ", another token")
				r := s.atOnce(func() (r result) {
					switch {
					case line == "":
						r, _ = s.serving("People and their search keys", "kim", "Give kim a new search key")
					case another:
						r = s.on(cloudflareKey+"2", strings.Fields(words)[1:]...)
					default:
						r = s.run("\n", append([]string{"search", "serve"}, strings.Fields(line)...)...)
					}
					return r
				})
				if r.code == 0 || !strings.Contains(r.err, c.says) || strings.Contains(r.out, "✓") || lists() != before {
					t.Errorf("kp search serve %s: %d %q %q, the lists:\n%s\nwere\n%s", line, r.code, r.out, r.err, lists(), before)
				}
				if !f.runs(apps.SearchContainer) || !f.runs(apps.AddressContainer) || !s.enabled() {
					t.Errorf("kp search serve %s ended something", line)
				}
			}
			mend()
			if r := s.serve("on", "--from", "192.0.2.0/24"); r.code != 0 || s.letsIn() != "192.0.2.0/24" || servers(f) != 1 {
				t.Errorf("once it can: %d %q, lets in %s, made %d times", r.code, r.err, s.letsIn(), servers(f))
			}
		})
	}
	t.Run("the first address", func(t *testing.T) { // its token goes again
		s, _ := addressLaptop(t)
		token := serve.KeyFile(s.places.ServeAddress())
		defer shut(t, s.places.SearchAccess())()
		if r := s.on(cloudflareKey, "search.example.org"); r.code == 0 || !strings.HasSuffix(r.err, ". Nothing changed\n") || exists(token) {
			t.Errorf("the list cannot be written: %d %q %q, its token is there: %v", r.code, r.out, r.err, exists(token))
		}
	})
	// the first person: the same line again, and the search runs
	s, f := noAddress(t)
	mend := write(t, s.places.SearchSecret(), "kim")
	if r := s.serve("add", "~/papers", "kim"); r.code == 0 || !strings.Contains(r.err, ". Nothing changed\n") || exists(s.places.ServeFile()) || exists(s.places.UserUnit(serve.Service)) {
		t.Errorf("the first person: %d %q %q", r.code, r.out, r.err)
	}
	mend()
	if r := s.serve("add", "~/papers", "kim"); r.code != 0 || keyIn(r.out) == "" || !f.runs(apps.SearchContainer) {
		t.Errorf("the first person again: %d %q %q", r.code, r.out, r.err)
	}
}

// Another name takes the place of the first one at once, also when a
// container cannot start for it: the web server of before answers at the old
// name, and the search lets nobody in there.
func TestServeAnotherName(t *testing.T) {
	for _, next := range []string{apps.SearchContainer, apps.AddressContainer} {
		t.Run("no next image of "+next, func(t *testing.T) {
			s, f := atAddress(t)
			if _, err := s.address("search.example.org"); err != nil {
				t.Fatal(err)
			}
			f.updated(next)
			r := s.on(cloudflareKey, "docs.example.org")
			if _, err := s.address("search.example.org"); r.code == 0 || !strings.Contains(r.err, "podman pull -q failed: no network") || !f.runs(apps.AddressContainer) || err == nil || !strings.Contains(err.Error(), "403") {
				t.Errorf("%d %q %q, and at the old name: %v", r.code, r.out, r.err, err)
			}
			f.comes()
			ended := s.keep(often)
			until(t, "an answer at the new name", func() bool { _, err := s.address("docs.example.org"); return err == nil })
			systemctlStop(t)
			ended()
		})
	}
}

// Another kp turns the serving on again while one that ends it still waits:
// the web server that the other one starts goes on. So does one that started
// before.
func TestServeAddressEndsLate(t *testing.T) {
	s, f := atAddress(t)
	a, _ := s.app()
	for _, off := range []func(*serve.List){func(l *serve.List) { l.On = false }, func(l *serve.List) { l.Address = nil }} {
		list := a.serving()
		s.change(off)
		release := anotherHolds(t, s.places.AppsLock()) // the other one's start
		done := make(chan error, 1)
		go func() { done <- a.addressEnd(t.Context()) }()
		time.Sleep(50 * time.Millisecond) // by now it waits for the other one
		s.change(func(l *serve.List) { *l = *list })
		release()
		if err := <-done; err != nil || !f.runs(apps.AddressContainer) || !exists(filepath.Join(s.places.ServeAddress(), "cloudflare-key")) {
			t.Errorf("%v, the web server runs: %v, and its files are there: %v", err, f.runs(apps.AddressContainer), exists(s.places.ServeAddress()))
		}
	}
}

// Another terminal goes on with the serving, without an address, while this one
// waits to end the web server of the address that it takes off the list: the
// serving stays on.
func TestServeAddressGoesLate(t *testing.T) {
	s, f := atAddress(t)
	s.serve("off")
	disabled := s.ran("systemctl", "--user", "disable")
	goOn := s.behind("remove", "search.example.org")
	until(t, "the list without the address", func() bool {
		l, err := serve.Load(s.places.ServeFile())
		return err == nil && l.Address == nil
	})
	s.change(func(l *serve.List) { l.On = true })
	r := goOn()
	if l, err := serve.Load(s.places.ServeFile()); r.code != 0 || err != nil || !l.On || s.ran("systemctl", "--user", "disable") != disabled || exists(s.places.ServeAddress()) {
		t.Errorf("remove the address, and on meanwhile: %d %q %q, the list: %+v %v, the address is there: %v", r.code, r.out, r.err, l, err, exists(s.places.ServeAddress()))
	}
	if r := s.serve("on"); r.code != 0 || !f.runs(apps.SearchContainer) || f.runs(apps.AddressContainer) {
		t.Errorf("on: %d %q %q", r.code, r.out, r.err)
	}
}

// Before its web server started, the end of an address waits for nothing: the
// search comes first, and may download for minutes, or not come at all.
func TestServeAddressEndsBeforeItsServer(t *testing.T) {
	for line, stays := range map[string]bool{"off": true, "remove search.example.org": false} {
		t.Run(line, func(t *testing.T) {
			s, f := noAddress(t)
			f.noImages, f.pullFails = true, errors.New("no network")
			r, _ := s.answering(s.places.Home, []string{"search.example.org", cloudflareKey}, "search", "serve", "add", "~/papers", "kim")
			if r.code == 0 || !strings.Contains(r.err, "but the search did not start: podman pull -q failed: no network. ") || !s.enabled() {
				t.Fatalf("add: %d %q %q, the service: %v", r.code, r.out, r.err, s.enabled())
			}
			if r := s.atOnce(func() result { return s.serve(strings.Fields(line)...) }); r.code != 0 || !strings.HasPrefix(r.out, "✓ ") || isDir(s.places.ServeAddress()) != stays {
				t.Errorf("%d %q %q, its folder is there: %v", r.code, r.out, r.err, isDir(s.places.ServeAddress()))
			}
		})
	}
}

// Another terminal ends what this one waits for: kp says so at once.
func TestServeAddressEndsWhileItWaits(t *testing.T) {
	const changed = "\nkp: others may search here now, but another terminal changed the address meanwhile. To see your list: kp search serve\n"
	for line, c := range map[string]struct {
		says             string
		searches, serves bool // what runs then: the search, and a web server
	}{
		"off":                       {"\nkp: another terminal turned the search off meanwhile. To go on: kp search serve on\n", false, false},
		"remove search.example.org": {changed, true, false},
		"on docs.example.org":       {changed, true, true},
	} {
		t.Run(line, func(t *testing.T) {
			s, f := addressLaptop(t)
			answers, meanwhile := s.address, false
			s.address = func(name string) (serve.Certificate, error) {
				if meanwhile || !f.runs(apps.AddressContainer) {
					return answers(name)
				}
				meanwhile = true // kp waits for its certificate
				if r := s.run("\n", append([]string{"search", "serve"}, strings.Fields(line)...)...); r.code != 0 {
					t.Errorf("the other one: %d %q %q", r.code, r.out, r.err)
				}
				return serve.Certificate{}, errors.New("no certificate yet")
			}
			begun := time.Now()
			if r := s.on(cloudflareKey, "search.example.org"); r.code == 0 || !strings.HasSuffix(r.err, c.says) || strings.Contains(r.out, "✓") || time.Since(begun) > 10*time.Second {
				t.Errorf("after %v: %d %q %q", time.Since(begun), r.code, r.out, r.err)
			}
			if f.runs(apps.SearchContainer) != c.searches || f.runs(apps.AddressContainer) != c.serves || s.enabled() != c.searches {
				t.Errorf("the search runs: %v, the web server: %v, the service: %v", f.runs(apps.SearchContainer), f.runs(apps.AddressContainer), s.enabled())
			}
		})
	}
}

// A container takes seconds to stop: who changes a list then does not wait
// for it. But nobody changes one while kp deletes a container with the files
// that belong to it, such as the API token.
func TestServeListsAreFreeMeanwhile(t *testing.T) {
	s, f := atAddress(t)
	var held []string // the steps at which the lists were not free
	step := func(what string, then func(string)) func(string) {
		return func(name string) {
			unlock, err := fsx.TryLock(s.places.ProjectsLock())
			if err == nil {
				unlock()
			} else if errors.Is(err, fsx.ErrHeld) {
				held = append(held, what+" "+name)
			} else {
				t.Error(err)
			}
			then(name)
		}
	}
	f.onStop, f.onRm = step("stop", f.onStop), step("rm", f.onRm)
	if r := s.serve("off"); r.code != 0 || f.runs(apps.SearchContainer) || f.runs(apps.AddressContainer) || held != nil {
		t.Errorf("off: %d %q, the lists were not free at %q", r.code, r.err, held)
	}
	s.serve("remove", "search.example.org")
	s.serve("remove", "kim")
	if want := []string{"rm " + apps.AddressContainer, "rm " + apps.SearchContainer}; !slices.Equal(held, want) {
		t.Errorf("the lists were not free at %q, want %q", held, want)
	}
}

// updated is Podman after a kp update, when the next image of the container
// called name does not come: the one that is there was made by the kp before.
func (f *fakePodman) updated(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.noImages { // the others are here
		f.noImages, f.pulled = true, map[string]bool{}
		for _, run := range f.calls {
			if run[0] == "run" && slices.Contains(run, "-d") {
				f.pulled[imageOf(run)] = true
			}
		}
	}
	f.pullFails = errors.New("no network")
	for _, run := range f.calls {
		if run[0] == "run" && slices.Contains(run, name) {
			delete(f.pulled, imageOf(run))
		}
	}
	for _, run := range f.made {
		if slices.Contains(run, name) {
			run[slices.IndexFunc(run, func(a string) bool { return strings.HasPrefix(a, "io.kp.config=") })] = "io.kp.config=before"
		}
	}
}

// comes: the images come now.
func (f *fakePodman) comes() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pullFails = nil
}

// imageOf is the image in a podman run line.
func imageOf(run []string) string {
	return run[slices.IndexFunc(run, func(a string) bool { return strings.Contains(a, "@sha256:") })]
}

// Other networks count at once, whatever holds the containers up: another
// kp, which downloads, or a next image that does not come after a kp update.
// For them, neither the search nor its web server ends.
func TestServeAddressNetworksFirst(t *testing.T) {
	s, f := atAddress(t)
	both := func() bool { return f.runs(apps.SearchContainer) && f.runs(apps.AddressContainer) }
	lets := func(from string) func() bool { return func() bool { return s.letsIn() == from } }

	goOn := s.behind("on", "--from", "192.0.2.0/24")
	until(t, "the network, while another kp is at the apps", lets("192.0.2.0/24"))
	if r := goOn(); r.code != 0 || servers(f) != 1 || searches(f) != 1 || !both() {
		t.Errorf("behind another kp: %d %q %q, made %d and %d", r.code, r.out, r.err, servers(f), searches(f))
	}

	f.updated(apps.SearchContainer)
	if r := s.serve("on", "--from", "198.51.100.7"); r.code == 0 || !strings.Contains(r.err, "others may search here now, but the search did not start: ") || s.letsIn() != "198.51.100.7/32" || !both() {
		t.Errorf("the search's next image does not come: %d %q %q, lets in %s", r.code, r.out, r.err, s.letsIn())
	}
	// the service does the same
	ended := s.keep(often)
	s.change(func(l *serve.List) { l.Address.From = []string{"203.0.113.0/24"} })
	until(t, "the network, at a look of the service", lets("203.0.113.0/24"))
	s.change(func(l *serve.List) { l.On = false })
	if ended(); s.letsIn() != "none" || f.runs(apps.AddressContainer) {
		t.Errorf("off: lets in %s, and the web server runs: %v", s.letsIn(), f.runs(apps.AddressContainer))
	}
	f.comes()
	if r := s.serve("on"); r.code != 0 || !both() || s.letsIn() != "203.0.113.0/24" {
		t.Fatalf("on: %d %q, lets in %s", r.code, r.err, s.letsIn())
	}

	f.updated(apps.AddressContainer)
	if r := s.serve("on", "--from", "all"); !strings.Contains(r.err, "! The search answers at search.example.org, but its web server could not start anew: podman pull -q failed: no network. kingo-pod goes on trying, and kp search serve says how it is.\n") || s.letsIn() != "all" || !both() {
		t.Errorf("the web server's next image does not come: %d %q %q, lets in %s", r.code, r.out, r.err, s.letsIn())
	}

	// the address goes, and its web server cannot end yet: nobody gets in
	goOn = s.behind("remove", "search.example.org")
	until(t, "the end of the address", lets("none"))
	if !f.runs(apps.AddressContainer) {
		t.Error("the web server ended, though another kp is at the apps")
	}
	if r := goOn(); r.code != 0 || f.runs(apps.AddressContainer) || !f.runs(apps.SearchContainer) {
		t.Errorf("remove the address: %d %q %q", r.code, r.out, r.err)
	}
}

// Whatever a student types, whatever fails or ends, and whenever the service
// looks: the list says what the lines asked for, the search lets in whom the
// list says, and the address answers while it should. Here for steps that
// the dice choose.
func TestServeAddressHolds(t *testing.T) {
	s, f := atAddress(t) // so both images were here once
	dice := rand.New(rand.NewPCG(2027, 18))
	dir, key := s.places.ServeAddress(), filepath.Join(s.places.ServeAddress(), "cloudflare-key")
	a, _ := s.app()
	var silent int
	look := func() error { // one of the service
		_, err := a.serveLook(t.Context(), &silent)
		return err
	}
	var port net.Listener // another program at the port of the search
	free := func() {
		if port != nil {
			port.Close()
			port = nil
		}
	}
	defer free()

	want := &serve.Address{Name: "search.example.org"} // what the list should say
	settled := true                                    // since the last thing that ended or changed, kp looked
	stuck := false                                     // the search's own list cannot be written during the next line
	var past []string
	for i := range 300 {
		var r result
		did := ""
		typed := func(in string, args ...string) {
			did = "kp search serve " + strings.Join(args, " ")
			if stuck {
				did += ", and the search's list cannot be written"
				os.Chmod(s.places.SearchAccess(), 0o555)
				defer os.Chmod(s.places.SearchAccess(), 0o755)
			}
			r = s.run(in+"\n", append([]string{"search", "serve"}, args...)...)
		}
		people, before, token := len(a.serving().People), read(t, s.places.ServeFile()), exists(key)
		// the line of this step changed nothing, as it could not
		kept := func() bool {
			if !stuck || !strings.Contains(r.err, "could not write its list") || !strings.HasSuffix(r.err, ". Nothing changed\n") {
				return false
			}
			if r.code == 0 || read(t, s.places.ServeFile()) != before || exists(key) != token {
				t.Errorf("%s: %d %q %q, the token is there: %v, the list:\n%s", did, r.code, r.out, r.err, exists(key), read(t, s.places.ServeFile()))
			}
			if want == nil { // the files of the address that it did not keep go at the next look
				settled = false
			}
			return true
		}
		n := dice.IntN(21)
		if n == 20 {
			stuck, n = os.Getuid() != 0, dice.IntN(12)
		}
		switch n {
		case 0, 1, 2, 3, 4, 5, 6, 7:
			line, in := []string{"on"}, []string{"", cloudflareKey}[dice.IntN(2)]
			name := []string{"", "", "search.example.org", "docs.example.org"}[dice.IntN(4)]
			if name != "" {
				line = append(line, name)
			}
			from := [][]string{nil, nil, {"all"}, {"192.0.2.0/24"}, {"198.51.100.7/32", "203.0.113.0/24"}}[dice.IntN(5)]
			for _, network := range from {
				line = append(line, "--from", network)
			}
			has := exists(key)
			next := &serve.Address{Name: name}
			if want != nil {
				next = &serve.Address{Name: cmp.Or(name, want.Name), From: want.From}
			}
			if from != nil {
				if next.From = from; from[0] == "all" {
					next.From = nil
				}
			}
			switch typed(in, line...); {
			case kept():
			case name == "" && want == nil: // this computer only, or an error
				if fails := from != nil || people == 0; fails != (r.code != 0 && !strings.Contains(r.err, "others may search here now")) {
					t.Errorf("%s: %d %q", did, r.code, r.err)
				} else if !fails {
					settled = true
				}
			case name != "" && in == "" && !has:
				if r.code == 0 || !strings.Contains(r.err, "Nothing changed") {
					t.Errorf("%s without a token: %d %q", did, r.code, r.err)
				}
			case name == "" && !has:
				_, again, said := strings.Cut(r.err, "To enter it again: kp search serve ")
				if did += " (without the token)"; r.code == 0 || !said {
					t.Errorf("%s: %d %q", did, r.code, r.err)
					break
				}
				past = append(past, did)
				if typed(cloudflareKey, strings.Fields(again)...); kept() {
					break
				}
				fallthrough
			default:
				want, settled = next, true
			}
			if want != nil {
				_, silent := s.address(want.Name)
				for said, answers := range map[string]bool{"does not answer at": false, "search answers at": true, "This computer answers at": true} {
					if strings.Contains(r.out+r.err, said) && answers != (silent == nil) {
						t.Errorf("%s said %q, and there: %v", did, said, silent)
					}
				}
			}
		case 8:
			if typed("", "off"); !kept() {
				settled = true
			}
		case 9:
			if typed("", "remove", cmp.Or(want, &serve.Address{Name: "search.example.org"}).Name); r.code == 0 {
				want, settled = nil, true
			}
		case 10:
			typed("", "add", "~/papers", "kim")
		case 11:
			if people > 0 {
				typed("", "remove", "kim")
			}
		case 12, 13, 14, 15:
			did, settled = "a look: "+fmt.Sprint(look()), true
			if l := a.serving(); want != nil && l.On && f.pullFails == nil && port == nil && exists(key) {
				if _, err := s.address(want.Name); err != nil {
					t.Errorf("nothing is in the way, and at the address: %v", err)
				}
			}
		case 16:
			ends := []string{apps.SearchContainer, apps.AddressContainer}[dice.IntN(2)]
			did = ends + " ends"
			if f.runs(ends) {
				f.Run(t.Context(), nil, nil, nil, "stop", "-t", "10", ends)
			}
			if port == nil && !f.runs(apps.SearchContainer) && dice.IntN(2) == 0 {
				var err error
				if port, err = net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(apps.SearchPort)); err != nil {
					t.Fatal(err)
				}
				did += ", and another program has the port of the search"
			}
		case 17:
			next := []string{apps.SearchContainer, apps.AddressContainer}[dice.IntN(2)]
			did = "no next image of " + next
			f.updated(next)
		case 18:
			did = "the images come, the port is free"
			f.comes()
			free()
		case 19: // as after Ctrl-C right behind the list
			did = "the token goes"
			if os.Remove(key); dice.IntN(2) == 0 {
				did, want, settled = "the address goes from the list", nil, false
				s.change(func(l *serve.List) { l.Address, l.On = nil, l.On && len(l.People) > 0 })
			}
		}
		stuck = false
		if past = append(past, did); len(past) > 12 {
			past = past[1:]
		}
		l := a.serving()
		if now := l.Address; (now == nil) != (want == nil) || now != nil && (now.Name != want.Name || !slices.Equal(now.From, want.From)) {
			t.Errorf("the list has %+v, want %+v", now, want)
		}
		// at once, whatever holds the containers up
		if search.IsOpen(s.places.SearchAccess()) {
			var others *search.Outside
			if l.On && want != nil {
				others = &search.Outside{Address: want.Name, From: want.From}
			}
			keys := s.access()
			if delete(keys, "kept"); len(keys) != len(l.Now()) || !reflect.DeepEqual(s.others(), others) {
				t.Errorf("the search knows %d search keys of %d, and lets in %+v, want %+v", len(keys), len(l.Now()), s.others(), others)
			}
			if out := s.keysOutside(); others != nil && !slices.Equal(sorted(out), slices.Sorted(maps.Keys(keys))) {
				t.Errorf("for other computers, these count: %v of %v", out, keys)
			}
		}
		if settled && (!l.On || want == nil) && f.runs(apps.AddressContainer) || settled && want == nil && exists(dir) {
			t.Errorf("on: %v, the address %+v, and the web server runs: %v", l.On, want, f.runs(apps.AddressContainer))
		}
		if t.Failed() {
			t.Fatalf("step %d, the steps before:\n  %s\nthe last one said: %d %q %q", i, strings.Join(past, "\n  "), r.code, r.out, r.err)
		}
	}
}

// The agents of a project on the same computer search with the project's
// token. It counts for them alone: another computer gets in with the search
// key of somebody on the list, and with nobody on it, it does not get in.
func TestServeAddressKeys(t *testing.T) {
	s, _ := atAddress(t)
	dir := practice(t, s.laptop)
	installed(t, s.laptop, "nono", "claude")
	s.must(dir, "search", "add", "documents")
	if r := s.run("", "kpc", dir); r.code != 0 || len(s.opens(s.token())) != 1 {
		t.Fatalf("kpc: %d %q, its token opens %v", r.code, r.err, s.opens(s.token()))
	}
	kim := keyIn(s.serve("show", "kim").out)
	if keys := s.keysOutside(); len(s.access()) != 2 || len(keys) != 1 || keys[0] != fmt.Sprintf("%x", sha256.Sum256([]byte(kim))) {
		t.Errorf("for other computers, these count: %v, of %v", keys, s.access())
	}
	if r := s.serve("remove", "kim"); r.code != 0 || s.keysOutside() == nil || len(s.keysOutside()) != 0 || s.letsIn() != "all" || len(s.opens(s.token())) != 1 {
		t.Errorf("with nobody: %d %q, these count: %v, lets in %s, the project's token opens %v", r.code, r.err, s.keysOutside(), s.letsIn(), s.opens(s.token()))
	}
}

// Another terminal takes the address away while kp asks for the API token
// of another name, which should keep the networks of that one; or it gives
// the address, while kp asks for the first one; or it ends the serving, while
// the menu of a list that serves is open. Then the student did not see what
// the answer would change, and nothing changes.
func TestServeAddressWhileAnother(t *testing.T) {
	s, f := addressLaptop(t)
	try := func(meanwhile func(*serve.List), answers []string, args ...string) (result, *serve.Address) {
		t.Helper()
		r, _ := s.answeringWhile(func(int) { s.change(meanwhile) }, s.places.Home, answers, append([]string{"search", "serve"}, args...)...)
		a, _ := s.app()
		return r, a.serving().Address
	}
	const changed = "kp: your list changed in another terminal while kingo-pod asked. Your command changed nothing. Type it again\n"
	other := &serve.Address{Name: "docs.example.org", From: []string{"198.51.100.7/32"}}
	r, now := try(func(l *serve.List) { l.Address = other }, []string{"search.example.org", cloudflareKey}, "on")
	if r.code == 0 || r.err != changed || now == nil || now.Name != other.Name || servers(f) != 0 {
		t.Errorf("the first address: %d %q %q, now %+v", r.code, r.out, r.err, now)
	}
	if r := s.on(cloudflareKey, "search.example.org", "--from", "192.0.2.0/24"); r.code != 0 {
		t.Fatalf("on: %d %q", r.code, r.err)
	}
	r, now = try(func(l *serve.List) { l.Address = nil }, []string{cloudflareKey}, "on", "docs.example.org")
	if r.code == 0 || r.err != changed || now != nil || servers(f) != 1 {
		t.Errorf("another name: %d %q %q, now %+v, made %d times", r.code, r.out, r.err, now, servers(f))
	}
	r, now = try(func(l *serve.List) { l.On = false }, []string{"Give this computer an address", ""})
	if a, _ := s.app(); r.code == 0 || r.err != changed || now != nil || a.serving().On {
		t.Errorf("the menu: %d %q %q, now %+v, on: %v", r.code, r.out, r.err, now, a.serving().On)
	}
}

// The menu deletes the address that it shows, and not one that another
// terminal put in its place.
func TestServeAddressForgetsItsOwn(t *testing.T) {
	s, _ := atAddress(t)
	s.serve("off")
	r, _ := s.answeringWhile(func(int) {
		s.change(func(l *serve.List) { l.Address.Name = "docs.example.org" })
	}, s.places.Home, []string{"Delete the address and its API token"}, "search", "serve")
	a, _ := s.app()
	if now := a.serving(); r.code == 0 || !strings.Contains(r.err, "your list changed in another terminal") || now.Address == nil || now.Address.Name != "docs.example.org" || !exists(s.places.ServeAddress()) {
		t.Errorf("%d %q %q, the list: %+v", r.code, r.out, r.err, now)
	}
}

// Podman does not take the web server away: kp says so, with the line that
// tries it again, and keeps the API token until then.
func TestServeAddressStays(t *testing.T) {
	s, f := atAddress(t)
	s.podman = failing{f, []string{"rm", "-f", "-t", "10", apps.AddressContainer}}
	if r := s.serve("remove", "search.example.org"); r.code == 0 || !strings.Contains(r.err, "the web server of the address is still there: ") || !strings.Contains(r.err, ". To try again: kp search serve remove search.example.org\n") || strings.Contains(r.out, "✓") || !exists(s.places.ServeAddress()) {
		t.Errorf("remove: %d %q %q", r.code, r.out, r.err)
	}
	// kim searches on, and the list says what is wrong
	if r := s.serve(); r.code != 0 || !strings.Contains(r.err, "! The web server of the address is still there: ") || !strings.Contains(r.out, "  ~/papers   ") {
		t.Errorf("the list: %d %q %q", r.code, r.out, r.err)
	}
	s.podman = f
	if r := s.serve("remove", "search.example.org"); r.code != 0 || !strings.HasPrefix(r.out, "✓ This computer does not answer at search.example.org any more.") || f.runs(apps.AddressContainer) || exists(s.places.ServeAddress()) {
		t.Errorf("again: %d %q %q", r.code, r.out, r.err)
	}
}

// failing is Podman, but the command that begins with words fails.
type failing struct {
	*fakePodman
	words []string
}

func (f failing) Run(ctx context.Context, in io.Reader, out, errOut io.Writer, args ...string) error {
	if begins(args, f.words) {
		return errors.New("exit status 125")
	}
	return f.fakePodman.Run(ctx, in, out, errOut, args...)
}

// The address may come first, before there is anybody on the list; and where
// it goes while nobody is, the serving ends.
func TestServeAddressFirst(t *testing.T) {
	s, f := noAddress(t)
	if r := s.on(cloudflareKey, "search.example.org"); r.code != 0 || !f.runs(apps.SearchContainer) || !f.runs(apps.AddressContainer) ||
		!strings.Contains(r.out, "  Now say who may search what: kp search serve add <folder> <person>\n") || strings.Contains(r.out, "The message") || len(mounts(f)) != 0 {
		t.Fatalf("on: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve("add", "~/papers", "kim"); r.code != 0 || keyIn(r.out) == "" || len(s.opens(keyIn(r.out))) != 1 || servers(f) != 1 {
		t.Errorf("add: %d %q %q, made %d times", r.code, r.out, r.err, servers(f))
	}
	s.serve("remove", "kim")
	if r := s.serve("remove", "search.example.org"); r.code != 0 || f.runs(apps.SearchContainer) || f.runs(apps.AddressContainer) || s.enabled() || exists(s.places.ServeAddress()) {
		t.Errorf("remove the address: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.serve(); !strings.HasPrefix(r.out, "Nobody else can search here. To let a person search a folder: ") {
		t.Errorf("the list: %q", r.out)
	}
}

// In a terminal, the first line asks for the address and the API token too,
// before anything changes, and the menu does all that the lines do.
func TestServeAddressMenus(t *testing.T) {
	s, f := noAddress(t)
	for _, answers := range [][]string{{"search.example.org", "esc"}, {"search.example.org", ""}, {"192.0.2.1"}, {"esc"}} {
		if r, _ := s.answering(s.places.Home, answers, "search", "serve", "add", "~/papers", "kim"); r.code == 0 || exists(s.places.ServeFile()) || servers(f) != 0 {
			t.Errorf("%q: %d %q %q", answers, r.code, r.out, r.err)
		}
	}
	r, saw := s.answering(s.places.Home, []string{"search.example.org", cloudflareKey}, "search", "serve", "add", "~/papers", "kim")
	if r.code != 0 || !f.runs(apps.AddressContainer) || !strings.Contains(r.out, "✓ This computer answers at search.example.org now, also after a restart.\n") || !strings.Contains(r.out, "✓ kim can search ~/papers.\n") || !strings.Contains(r.out, "kp search add search.example.org/papers\n") ||
		!strings.Contains(saw[1], "Paste the API token of Cloudflare for the domain of search.example.org (Zone: Read, DNS: Edit), then press Enter. It stays hidden on the screen.") || strings.Contains(saw[1], "Enter alone") {
		t.Fatalf("add: %d %q %q %q", r.code, r.out, r.err, saw)
	}
	r, saw = s.serving("Stop for now")
	if r.code != 0 || strings.Contains(saw[0], "Give this computer an address") || strings.Contains(saw[0], "Delete the address") || !strings.Contains(saw[0], "Others search here, at search.example.org") {
		t.Errorf("stop: %d %q %q %q", r.code, r.out, r.err, saw)
	}
	// with the address there is, going on asks for nothing
	if r, _ := s.serving("Go on, at search.example.org"); r.code != 0 || !f.runs(apps.AddressContainer) {
		t.Errorf("go on: %d %q %q", r.code, r.out, r.err)
	}
	s.serving("Stop for now")
	if r, _ := s.serving("Delete the address and its API token"); r.code != 0 || exists(s.places.ServeAddress()) || s.enabled() {
		t.Errorf("delete the address: %d %q %q", r.code, r.out, r.err)
	}
	// the people stayed; the address comes again from the menu
	if r, saw := s.serving("Give this computer an address for the others", "docs.example.org", cloudflareKey); r.code != 0 || !strings.Contains(r.out, "✓ This computer answers at docs.example.org now") || !strings.Contains(saw[0], "Go on") || !f.runs(apps.SearchContainer) {
		t.Errorf("the address again: %d %q %q %q", r.code, r.out, r.err, saw)
	}
	// nobody on the list: the menu has the folder to add
	s.serve("remove", "kim")
	if r, saw := s.serving("+ Add a folder", "~/rules", "choi"); r.code != 0 || !strings.Contains(saw[0], "This computer answers at docs.example.org, but nobody may search yet") || strings.Contains(saw[0], "People and their search keys") || !strings.Contains(r.out, "✓ choi can search ~/rules.\n") {
		t.Errorf("with nobody: %d %q %q %q", r.code, r.out, r.err, saw)
	}
}

// What kp search serve on refuses changes nothing.
func TestServeAddressRefuses(t *testing.T) {
	s, f := addressLaptop(t)
	refuses := func(why, key, want string, args ...string) {
		t.Helper()
		r := s.on(key, args...)
		if r.code == 0 || !strings.Contains(r.err, want) {
			t.Errorf("%s: %d %q", why, r.code, r.err)
		}
		if l, err := serve.Load(s.places.ServeFile()); err != nil || l.Address != nil || exists(s.places.ServeAddress()) || servers(f) != 0 {
			t.Errorf("%s: something changed: %+v %v", why, l.Address, err)
		}
	}
	const name, key = "search.example.org", cloudflareKey
	refuses("no name", key, "cannot be the address. Take a name in a domain of yours", "192.0.2.1")
	refuses("no network", key, `"here" is no network`, name, "--from", "here")
	refuses("a network alone", key, "--from goes with an address, for example: kp search serve on search.example.org --from 192.0.2.0/24", "--from", "192.0.2.0/24")
	refuses("no key", "", "the address gets no certificate. Nothing changed", name)
	refuses("a key that Cloudflare does not take", "0"+key, "this API token does not open the DNS of search.example.org. It needs the permissions Zone: Read and DNS: Edit for that domain. Nothing changed", name)
	s.opensPorts(t, "1024")
	refuses("the port is root's", key, "\n  echo 'net.ipv4.ip_unprivileged_port_start=443' | sudo tee "+s.portFile+" && sudo sysctl --system\n", name)
	s.opensPorts(t, "443")
	if l, err := net.Listen("tcp", ":443"); err == nil { // under Linux, only root may
		refuses("the port is taken", key, "is taken by another program on this computer. Stop that program first. Most likely it is a web server. To see which one: sudo ss -ltnp 'sport = :443'", name)
		l.Close()
	} else if !errors.Is(err, syscall.EACCES) {
		t.Error(err)
	}
	s.refuse("systemctl", "--user", "enable")
	refuses("systemd", key, "systemd did not take it (systemctl --user enable "+serve.Service+"): exit status 1. Nothing changed", name)
	s.refuses = nil
	s.goos = "darwin"
	refuses("on a Mac", key, "needs a computer that runs Linux itself", name)
}

// A certificate that does not come, a web server that ends, and a name that
// leads elsewhere: kp says it, and the search runs all the same.
func TestServeAddressTrouble(t *testing.T) {
	s, f := addressLaptop(t)
	const (
		began  = `{"level":"info","ts":1798784702.3,"logger":"tls.obtain","msg":"obtaining certificate","identifier":"search.example.org"}` + "\n"
		failed = `{"level":"error","ts":1798784702.7,"logger":"tls.obtain","msg":"could not get certificate from issuer","identifier":"search.example.org","issuer":"acme-v02.api.letsencrypt.org-directory","error":"HTTP 403 - the token may not read the zone"}` + "\n" +
			`{"level":"error","ts":1798784702.8,"logger":"tls.obtain","msg":"will retry","error":"[search.example.org] Obtain: …","attempt":1,"retrying_in":60}` + "\n"
		came = `{"level":"info","ts":1798784802.7,"logger":"tls.obtain","msg":"certificate obtained successfully","identifier":"search.example.org"}` + "\n"
	)
	good := s.address
	s.address = func(string) (serve.Certificate, error) {
		return serve.Certificate{}, errors.New("remote error: tls: internal error")
	}
	log, run := began+failed, f.onRun
	f.onRun = func(args []string) { // each container has a log of its own
		if run(args); slices.Contains(args, apps.AddressContainer) {
			f.logs = log
		}
	}
	r := s.on(cloudflareKey, "search.example.org")
	if r.code == 0 || !strings.Contains(r.err, "the search does not answer at search.example.org yet: HTTP 403 - the token may not read the zone. kingo-pod goes on trying, and kp search serve says how it is\n") || !f.runs(apps.AddressContainer) {
		t.Errorf("no certificate: %d %q", r.code, r.err)
	}
	if r := s.serve(); r.code != 0 || !strings.Contains(r.out, "! The search does not answer at search.example.org: HTTP 403 - the token may not read the zone\n") || !strings.Contains(r.out, "  ~/papers   ") {
		t.Errorf("the list: %d %q %q", r.code, r.out, r.err)
	}
	// its web server runs, and goes on trying
	if r := s.serve("on"); r.code != 0 || servers(f) != 1 || !strings.Contains(r.err, "! The search does not answer at search.example.org yet: HTTP 403 - the token may not read the zone.") {
		t.Errorf("on: %d %q, made %d times", r.code, r.err, servers(f))
	}
	// later, the log says nothing of trouble
	f.logs += came
	if r := s.serve(); !strings.Contains(r.out, "! The search does not answer at search.example.org: remote error: tls: internal error\n") {
		t.Errorf("after it came: %q", r.out)
	}
	// once the student put it right, the same line makes another container,
	// and waits for that one: what the log of the one before says is old
	f.logs, log = began+failed, began
	asked, made := 0, servers(f)
	s.address = func(name string) (serve.Certificate, error) {
		if asked++; asked < 4 {
			return serve.Certificate{}, errors.New("remote error: tls: internal error")
		}
		return good(name)
	}
	s.leads = []netip.Addr{netip.MustParseAddr("192.0.2.80")}
	if r := s.on("", "search.example.org"); r.code != 0 || servers(f) != made+1 || !strings.Contains(r.err, "! search.example.org leads to 192.0.2.80, not to this computer.") {
		t.Errorf("a name that leads elsewhere: %d %q", r.code, r.err)
	}
	if here := addressesHere(); len(here) > 0 {
		s.leads = append(s.leads, here[len(here)-1])
		if r := s.on("", "search.example.org"); r.code != 0 || strings.Contains(r.err, "!") {
			t.Errorf("a name that leads here: %d %q", r.code, r.err)
		}
	}

	// a certificate that ends soon: no new one came
	soon := func(string) (serve.Certificate, error) {
		return serve.Certificate{Until: time.Date(2027, 3, 5, 0, 0, 0, 0, time.Local), Late: time.Date(2027, 2, 20, 0, 0, 0, 0, time.Local)}, nil
	}
	s.address = soon
	log = strings.ReplaceAll(failed, "tls.obtain", "tls.renew")
	f.logs = log
	if r := s.serve(); !strings.Contains(r.out, "! The certificate of search.example.org is good only until 5 Mar 2027, and no new one came: HTTP 403 - the token may not read the zone\n") {
		t.Errorf("a certificate that ends: %q", r.out)
	}
	made = servers(f)
	if r := s.serve("on"); r.code != 0 || servers(f) != made || strings.Contains(r.err, "!") {
		t.Errorf("on with a certificate that ends: %d %q, made %d times", r.code, r.err, servers(f)-made)
	}
	// the same line makes another container, which tries at once, and waits
	// for what comes of it
	if r := s.on("", "search.example.org"); r.code == 0 || servers(f) != made+1 ||
		!strings.Contains(r.err, "the search answers at search.example.org, but its certificate is good only until 5 Mar 2027, and no new one came: HTTP 403 - the token may not read the zone. kingo-pod goes on trying, and kp search serve says how it is\n") {
		t.Errorf("no new certificate: %d %q, made %d times", r.code, r.err, servers(f)-made)
	}
	asked, log = 0, began
	s.address = func(name string) (serve.Certificate, error) {
		if asked++; asked < 4 {
			return soon(name)
		}
		return good(name)
	}
	if r := s.on("", "search.example.org"); r.code != 0 || servers(f) != made+2 || !strings.Contains(r.out, "Its certificate is good until 21 May 2027, and a new one comes by itself.") {
		t.Errorf("a new certificate: %d %q %q, made %d times", r.code, r.out, r.err, servers(f)-made)
	}

	// the web server ended by itself
	s.address = good
	f.onRun = func(args []string) {
		if run(args); slices.Contains(args, apps.AddressContainer) {
			f.logs, f.stopped = "Error: loading initial config: listening on :443: bind: permission denied\n", map[string]bool{apps.AddressContainer: true}
		}
	}
	if r := s.on(cloudflareKey+"D", "search.example.org"); r.code == 0 || !strings.Contains(r.err, "yet: loading initial config: listening on :443: bind: permission denied. kingo-pod goes on") {
		t.Errorf("it ended: %d %q", r.code, r.err)
	}
}

// A program that took port 443 while the web server was off: others can
// search again all the same, and kp says what to look at.
func TestServeAddressPortTaken(t *testing.T) {
	s, f := atAddress(t)
	s.serve("off")
	l, err := net.Listen("tcp", ":443")
	if err != nil { // under Linux, only root may
		t.Skip(err)
	}
	defer l.Close()
	if r := s.serve("on"); r.code != 0 || !f.runs(apps.SearchContainer) || f.runs(apps.AddressContainer) ||
		!strings.Contains(r.err, "! The search does not answer at search.example.org yet: port 443, which an https address needs, is taken by another program on this computer. Stop that program first. kingo-pod goes on trying") {
		t.Errorf("on: %d %q", r.code, r.err)
	}
	if r := s.on("", "search.example.org"); r.code == 0 || !strings.Contains(r.err, "Nothing changed") {
		t.Errorf("address: %d %q", r.code, r.err)
	}
}

// The service keeps the address too: it starts its web server again, and
// another one once somebody changed what it reads.
func TestServeAddressKeeps(t *testing.T) {
	s, f := atAddress(t)
	ended := s.keep(often)
	f.Run(t.Context(), nil, nil, nil, "stop", "-t", "10", apps.AddressContainer) // as a crash
	until(t, "the web server after a crash", func() bool { return f.runs(apps.AddressContainer) })
	file := filepath.Join(s.places.ServeAddress(), "Caddyfile")
	if err := os.WriteFile(file, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	until(t, "Caddy's file", func() bool { data, _ := os.ReadFile(file); return strings.Contains(string(data), "search.example.org") })
	if servers(f) != 2 {
		t.Errorf("made %d times", servers(f))
	}
	// a kp search serve off that ended after its first step: the service does the
	// others
	s.change(func(l *serve.List) { l.On = false })
	if code := ended(); code != 0 || f.runs(apps.AddressContainer) || f.runs(apps.SearchContainer) {
		t.Errorf("after off: %d, and the web server runs: %v, the search: %v", code, f.runs(apps.AddressContainer), f.runs(apps.SearchContainer))
	}
}

// kp uninstall takes the web server away; its certificate, and the key for
// Cloudflare, go with the data.
func TestServeAddressUninstall(t *testing.T) {
	for _, all := range []bool{false, true} {
		s, f := atAddress(t)
		if err := os.WriteFile(s.portFile, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		args := []string{"uninstall", "--yes"}
		if all {
			args = append(args, "--keys-and-data")
		}
		if r := s.run("", args...); r.code != 0 || f.called("rm", "-f", "-t", "10", apps.AddressContainer) != 1 || (f.called("volume", "rm", apps.AddressContainer) == 1) != all || exists(s.places.ServeAddress()) == all || !strings.Contains(r.out, "sudo rm "+s.portFile) {
			t.Errorf("%v: %d %q %q", args, r.code, r.out, r.err)
		}
	}
}
