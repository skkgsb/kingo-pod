package cli

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/share"
)

// cloudflareKey looks as an API token of Cloudflare does, and is none.
const cloudflareKey = "abcdefghijklmnopqrstuvwxyz0123456789_-AB"

// addressLaptop is sharingLaptop, where kim searches ~/papers. The web
// server of the address answers there while its container runs, with a
// certificate for 80 days. Cloudflare takes cloudflareKey, also with one
// more letter (what it refuses: TestCheckKey of package share).
func addressLaptop(t *testing.T) (s searchLaptop, f *fakePodman) {
	s, f, _, _ = sharingLaptop(t)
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
	s.address = func(name string) (share.Certificate, error) {
		if !strings.HasSuffix(name, ".example.org") {
			t.Errorf("asked %s", name)
		}
		if !f.runs(apps.AddressContainer) {
			return share.Certificate{}, errors.New("connection refused")
		}
		return share.Certificate{Until: time.Date(2027, 5, 21, 0, 0, 0, 0, time.Local), Late: time.Date(2027, 5, 6, 0, 0, 0, 0, time.Local)}, nil
	}
	if r := s.run("", "share", "add", "kim", "~/papers"); r.code != 0 {
		t.Fatalf("add: %d %q", r.code, r.err)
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

// servers counts the containers made for the address.
func servers(f *fakePodman) int { return f.called("run", "-d", "--name", apps.AddressContainer) }

// kp share address: the search at a name for other computers, as long as it
// is shared.
func TestShareAddress(t *testing.T) {
	s, f := addressLaptop(t)
	if r := s.run("", "share", "address"); r.code != 0 || !strings.Contains(r.out, "has no address for other computers. To give it one: kp share address <name>") {
		t.Errorf("none: %d %q %q", r.code, r.out, r.err)
	}
	r := s.run(cloudflareKey+"\n", "share", "address", "Search.example.org")
	if r.code != 0 || !strings.Contains(r.out, "✓ The document search has an address for other computers: https://search.example.org\n") ||
		!strings.Contains(r.out, "It lets in every computer that reaches this one, with a search key. Its certificate is good until 21 May 2027, and a new one comes by itself.") ||
		!strings.Contains(r.err, "! search.example.org does not lead to any computer yet. In the DNS of its domain, make a record of type A with this name") {
		t.Fatalf("address: %d %q %q", r.code, r.out, r.err)
	}
	dir := s.places.ShareAddress()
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
		"-v", dir + ":/etc/caddy:ro", "-v", "kingo-pod-address:/data", "--label", "io.kp.address.files=" + sum}
	if len(sum) != 64 || len(line) != len(want)+3 || !slices.Equal(line[:len(want)], want) || !strings.HasPrefix(line[len(line)-1], "ghcr.io/skkgsb/kingo-pod-address-caddy-cloudflare@sha256:") {
		t.Errorf("the run line:\n%q, want\n%q", line, want)
	}
	if strings.Contains(r.out+r.err, cloudflareKey) || read(t, filepath.Join(dir, "cloudflare-key")) != cloudflareKey || !strings.Contains(read(t, filepath.Join(dir, "Caddyfile")), "\nhttps://search.example.org {\n") {
		t.Errorf("the files, or what kp said: %q %q", r.out, r.err)
	}

	// what a person gets, and where kp names the address
	if r := s.run("", "share", "show", "kim"); !strings.Contains(r.out, "\n  Address     https://search.example.org/mcp\n") || !strings.Contains(r.out, "• With kingo-pod: kp projects search add https://search.example.org. It asks for the search key.") {
		t.Errorf("show: %q", r.out)
	}
	if r := s.run("", "share"); r.code != 0 || !strings.Contains(r.out, "\nAddress: https://search.example.org, for every computer that reaches this one\n") || strings.Contains(r.out, "!") {
		t.Errorf("list: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "status"); !strings.Contains(r.out, "the document search, with kim, at https://search.example.org ·") {
		t.Errorf("status: %q", r.out)
	}

	// again, with Enter for the key: the same container. Other networks or
	// another key: another one
	set := func(key string, args ...string) result {
		t.Helper()
		r := s.run(key+"\n", append([]string{"share", "address", "search.example.org"}, args...)...)
		if r.code != 0 {
			t.Errorf("address %v: %d %q", args, r.code, r.err)
		}
		return r
	}
	if set(""); servers(f) != 1 || read(t, filepath.Join(dir, "cloudflare-key")) != cloudflareKey {
		t.Errorf("again: made %d times", servers(f))
	}
	if r := set("", "--from", "192.0.2.0/24", "--from", "198.51.100.7"); servers(f) != 2 || !strings.Contains(r.out, "It lets in only computers of 192.0.2.0/24 and 198.51.100.7/32, with a search key.") {
		t.Errorf("two networks: made %d times, %q", servers(f), r.out)
	}
	if r := set(""); servers(f) != 2 || !strings.Contains(r.out, "only computers of 192.0.2.0/24") {
		t.Errorf("without --from, the networks stay: made %d times, %q", servers(f), r.out)
	}
	if r := s.run("", "share", "address"); !strings.Contains(r.out, "Address: https://search.example.org, for only computers of 192.0.2.0/24 and 198.51.100.7/32\n") {
		t.Errorf("the address alone: %q", r.out)
	}
	if r := set("", "--from", "all"); servers(f) != 3 || !strings.Contains(r.out, "every computer") {
		t.Errorf("all again: made %d times, %q", servers(f), r.out)
	}
	if set(cloudflareKey + "C"); servers(f) != 4 {
		t.Errorf("another key: made %d times", servers(f))
	}

	// it goes with the sharing, and comes back with it, each time as a
	// container of its own
	if s.run("", "down"); !f.runs(apps.AddressContainer) {
		t.Error("kp down stopped it")
	}
	for i, off := range [][]string{{"down", "--all"}, {"share", "off"}} {
		if r := s.run("", off...); r.code != 0 || f.runs(apps.AddressContainer) {
			t.Errorf("%v: %d %q, and it runs on", off, r.code, r.err)
		}
		// one line says that the search does not run; none more on its address
		if r := s.run("", "share"); strings.Count(r.out, "!") != strings.Count(r.out, "! The search does not run now.") {
			t.Errorf("the list after %v: %q", off, r.out)
		}
		// a start of the service that comes behind kp share off finds nothing
		a, _ := s.app()
		if _, _, err := a.addressFiles(); (err != nil) != (off[0] == "share") {
			t.Errorf("the files after %v: %v", off, err)
		}
		if r := s.run("", "share", "on"); r.code != 0 || !f.runs(apps.AddressContainer) || servers(f) != 5+i || strings.Contains(r.err, "!") {
			t.Errorf("on after %v: %d %q, made %d times", off, r.code, r.err, servers(f))
		}
	}
	// kp share address after kp down --all starts all of it
	s.run("", "down", "--all")
	starts := s.ran("systemctl", "--user", "start", share.Service)
	if set(""); !f.runs(apps.SearchContainer) || !f.runs(apps.AddressContainer) || s.ran("systemctl", "--user", "start", share.Service) != starts+1 {
		t.Errorf("address after down --all: the search runs %v, the web server %v, %v", f.runs(apps.SearchContainer), f.runs(apps.AddressContainer), s.commands)
	}
	// the same with the last person; the next one finds the address there
	const stays = "  Its address https://search.example.org and the API token of Cloudflare stay for the next person. To delete them: kp share address off\n"
	if r := s.run("", "share", "remove", "kim"); !strings.Contains(r.out, stays) || f.runs(apps.AddressContainer) {
		t.Errorf("the last person: %q, and it runs: %v", r.out, f.runs(apps.AddressContainer))
	}
	if r := s.run("", "share"); !strings.Contains(r.out, stays) {
		t.Errorf("the list with nobody: %q", r.out)
	}
	if r := s.run("", "share", "add", "park", "~/papers"); r.code != 0 || !f.runs(apps.AddressContainer) || !strings.Contains(r.out, "https://search.example.org/mcp") {
		t.Errorf("add: %d %q %q", r.code, r.out, r.err)
	}

	// the networks stay with another name
	set("", "--from", "192.0.2.0/24")
	if r := s.run("\n", "share", "address", "docs.example.org"); r.code != 0 || !strings.Contains(r.out, "https://docs.example.org\n  It lets in only computers of 192.0.2.0/24,") {
		t.Errorf("another name: %d %q %q", r.code, r.out, r.err)
	}
	set("")

	if err := os.WriteFile(s.portFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if r := s.run("", "share", "address", "off"); r.code != 0 || !strings.Contains(r.out, "✓ The search does not answer at https://search.example.org any more.") ||
		!strings.Contains(r.out, "If nothing else does: sudo rm "+s.portFile+" && sudo sysctl net.ipv4.ip_unprivileged_port_start=1024\n") ||
		f.called("rm", "-f", "-t", "10", apps.AddressContainer) == 0 || f.called("volume", "rm", apps.AddressContainer) != 1 || exists(dir) || !f.runs(apps.SearchContainer) {
		t.Errorf("address off: %d %q %q", r.code, r.out, r.err)
	}
	if r := s.run("", "share", "show", "park"); !strings.Contains(r.out, "  Address     http://127.0.0.1:3301/mcp\n") {
		t.Errorf("show without it: %q", r.out)
	}
	os.Remove(s.portFile)
	if r := s.run("", "share", "address", "off"); r.code != 0 || r.out != "The document search has no address for other computers.\n" {
		t.Errorf("off again: %d %q %q", r.code, r.out, r.err)
	}
}

// What kp share address refuses changes nothing.
func TestShareAddressRefuses(t *testing.T) {
	s, f := addressLaptop(t)
	refuses := func(why, key, want string, args ...string) {
		t.Helper()
		r := s.run(key, append([]string{"share", "address"}, args...)...)
		if r.code == 0 || !strings.Contains(r.err, want) {
			t.Errorf("%s: %d %q", why, r.code, r.err)
		}
		if l, err := share.Load(s.places.ShareFile()); err != nil || l.Address != nil || exists(s.places.ShareAddress()) || servers(f) != 0 {
			t.Errorf("%s: something changed: %+v %v", why, l.Address, err)
		}
	}
	const name, key = "search.example.org", cloudflareKey + "\n"
	refuses("no name", key, "cannot be the address. Take a name in a domain of yours", "192.0.2.1")
	refuses("no network", key, `"here" is no network`, name, "--from", "here")
	refuses("a network alone", key, "--from needs the name of the address too", "--from", "192.0.2.0/24")
	refuses("no key", "\n", "the address gets no certificate. Nothing changed", name)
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
	s.run("", "share", "off")
	refuses("not shared now", key, "Share it first: kp share on", name)
	s.run("", "share", "remove", "kim")
	refuses("with nobody", key, "kp share add <person> <documents>", name)
	s.goos = "darwin"
	refuses("on a Mac", key, "needs a computer that runs Linux itself", name)
}

// A certificate that does not come, a web server that ends, and a name that
// leads elsewhere: kp says it, and the search runs all the same.
func TestShareAddressTrouble(t *testing.T) {
	s, f := addressLaptop(t)
	const (
		began  = `{"level":"info","ts":1798784702.3,"logger":"tls.obtain","msg":"obtaining certificate","identifier":"search.example.org"}` + "\n"
		failed = `{"level":"error","ts":1798784702.7,"logger":"tls.obtain","msg":"could not get certificate from issuer","identifier":"search.example.org","issuer":"acme-v02.api.letsencrypt.org-directory","error":"HTTP 403 - the token may not read the zone"}` + "\n" +
			`{"level":"error","ts":1798784702.8,"logger":"tls.obtain","msg":"will retry","error":"[search.example.org] Obtain: …","attempt":1,"retrying_in":60}` + "\n"
		came = `{"level":"info","ts":1798784802.7,"logger":"tls.obtain","msg":"certificate obtained successfully","identifier":"search.example.org"}` + "\n"
	)
	good := s.address
	s.address = func(string) (share.Certificate, error) {
		return share.Certificate{}, errors.New("remote error: tls: internal error")
	}
	log := began + failed
	f.onRun = func(args []string) { // each container has a log of its own
		if slices.Contains(args, apps.AddressContainer) {
			f.logs = log
		}
	}
	r := s.run(cloudflareKey+"\n", "share", "address", "search.example.org")
	if r.code == 0 || !strings.Contains(r.err, "the search does not answer at https://search.example.org yet: HTTP 403 - the token may not read the zone. kingo-pod goes on trying, and kp share says how it is\n") || !f.runs(apps.AddressContainer) {
		t.Errorf("no certificate: %d %q", r.code, r.err)
	}
	if r := s.run("", "share"); r.code != 0 || !strings.Contains(r.out, "! The search does not answer there: HTTP 403 - the token may not read the zone\n") || !strings.Contains(r.out, "Documents: ") {
		t.Errorf("the list: %d %q %q", r.code, r.out, r.err)
	}
	// its web server runs, and goes on trying
	if r := s.run("", "share", "on"); r.code != 0 || servers(f) != 1 || !strings.Contains(r.err, "! The search does not answer at https://search.example.org yet: HTTP 403 - the token may not read the zone.") {
		t.Errorf("on: %d %q, made %d times", r.code, r.err, servers(f))
	}
	// later, the log says nothing of trouble
	f.logs += came
	if r := s.run("", "share"); !strings.Contains(r.out, "! The search does not answer there: remote error: tls: internal error\n") {
		t.Errorf("after it came: %q", r.out)
	}
	// once the student put it right, the same line makes another container,
	// and waits for that one: what the log of the one before says is old
	f.logs, log = began+failed, began
	asked, made := 0, servers(f)
	s.address = func(name string) (share.Certificate, error) {
		if asked++; asked < 4 {
			return share.Certificate{}, errors.New("remote error: tls: internal error")
		}
		return good(name)
	}
	s.leads = []netip.Addr{netip.MustParseAddr("192.0.2.80")}
	if r := s.run("\n", "share", "address", "search.example.org"); r.code != 0 || servers(f) != made+1 || !strings.Contains(r.err, "! search.example.org leads to 192.0.2.80, not to this computer.") {
		t.Errorf("a name that leads elsewhere: %d %q", r.code, r.err)
	}
	if here := addressesHere(); len(here) > 0 {
		s.leads = append(s.leads, here[len(here)-1])
		if r := s.run("\n", "share", "address", "search.example.org"); r.code != 0 || strings.Contains(r.err, "!") {
			t.Errorf("a name that leads here: %d %q", r.code, r.err)
		}
	}

	// a certificate that ends soon: no new one came
	soon := func(string) (share.Certificate, error) {
		return share.Certificate{Until: time.Date(2027, 3, 5, 0, 0, 0, 0, time.Local), Late: time.Date(2027, 2, 20, 0, 0, 0, 0, time.Local)}, nil
	}
	s.address = soon
	log = strings.ReplaceAll(failed, "tls.obtain", "tls.renew")
	f.logs = log
	if r := s.run("", "share"); !strings.Contains(r.out, "! Its certificate is good only until 5 Mar 2027, and no new one came: HTTP 403 - the token may not read the zone\n") {
		t.Errorf("a certificate that ends: %q", r.out)
	}
	made = servers(f)
	if r := s.run("", "share", "on"); r.code != 0 || servers(f) != made || strings.Contains(r.err, "!") {
		t.Errorf("on with a certificate that ends: %d %q, made %d times", r.code, r.err, servers(f)-made)
	}
	// the same line makes another container, which tries at once, and waits
	// for what comes of it
	if r := s.run("\n", "share", "address", "search.example.org"); r.code == 0 || servers(f) != made+1 ||
		!strings.Contains(r.err, "the search answers at https://search.example.org, but its certificate is good only until 5 Mar 2027, and no new one came: HTTP 403 - the token may not read the zone. kingo-pod goes on trying, and kp share says how it is\n") {
		t.Errorf("no new certificate: %d %q, made %d times", r.code, r.err, servers(f)-made)
	}
	asked, log = 0, began
	s.address = func(name string) (share.Certificate, error) {
		if asked++; asked < 4 {
			return soon(name)
		}
		return good(name)
	}
	if r := s.run("\n", "share", "address", "search.example.org"); r.code != 0 || servers(f) != made+2 || !strings.Contains(r.out, "Its certificate is good until 21 May 2027, and a new one comes by itself.") {
		t.Errorf("a new certificate: %d %q %q, made %d times", r.code, r.out, r.err, servers(f)-made)
	}

	// the web server ended by itself
	s.address = good
	f.onRun = func(args []string) {
		if slices.Contains(args, apps.AddressContainer) {
			f.logs, f.stopped = "Error: loading initial config: listening on :443: bind: permission denied\n", map[string]bool{apps.AddressContainer: true}
		}
	}
	if r := s.run(cloudflareKey+"D\n", "share", "address", "search.example.org"); r.code == 0 || !strings.Contains(r.err, "yet: loading initial config: listening on :443: bind: permission denied. kingo-pod goes on") {
		t.Errorf("it ended: %d %q", r.code, r.err)
	}
}

// A program that took port 443 while the web server was off: the search is
// shared again all the same, and kp says what to look at.
func TestShareAddressPortTaken(t *testing.T) {
	s, f := addressLaptop(t)
	s.run(cloudflareKey+"\n", "share", "address", "search.example.org")
	s.run("", "share", "off")
	l, err := net.Listen("tcp", ":443")
	if err != nil { // under Linux, only root may
		t.Skip(err)
	}
	defer l.Close()
	if r := s.run("", "share", "on"); r.code != 0 || !f.runs(apps.SearchContainer) || f.runs(apps.AddressContainer) ||
		!strings.Contains(r.err, "! The search does not answer at https://search.example.org yet: port 443, which an https address needs, is taken by another program on this computer. Stop that program first. kingo-pod goes on trying") {
		t.Errorf("on: %d %q", r.code, r.err)
	}
	if r := s.run("\n", "share", "address", "search.example.org"); r.code == 0 || !strings.Contains(r.err, "Nothing changed") {
		t.Errorf("address: %d %q", r.code, r.err)
	}
}

// The service keeps the address too: it starts its web server again, and
// another one once somebody changed what it reads.
func TestShareAddressKeeps(t *testing.T) {
	s, f := addressLaptop(t)
	if r := s.run(cloudflareKey+"\n", "share", "address", "search.example.org"); r.code != 0 {
		t.Fatalf("address: %d %q", r.code, r.err)
	}
	ended := s.keep(often)
	f.Run(t.Context(), nil, nil, nil, "stop", "-t", "10", apps.AddressContainer) // as a crash
	until(t, "the web server after a crash", func() bool { return f.runs(apps.AddressContainer) })
	file := filepath.Join(s.places.ShareAddress(), "Caddyfile")
	if err := os.WriteFile(file, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	until(t, "Caddy's file", func() bool { data, _ := os.ReadFile(file); return strings.Contains(string(data), "search.example.org") })
	if servers(f) != 2 {
		t.Errorf("made %d times", servers(f))
	}
	// a kp share off that ended after its first step: the service does the
	// others
	a, _ := s.app()
	if _, err := a.changeShare(func(l *share.List) error { l.On = false; return nil }); err != nil {
		t.Fatal(err)
	}
	if code := ended(); code != 0 || f.runs(apps.AddressContainer) || f.runs(apps.SearchContainer) {
		t.Errorf("after off: %d, and the web server runs: %v, the search: %v", code, f.runs(apps.AddressContainer), f.runs(apps.SearchContainer))
	}
}

// kp uninstall takes the web server away; its certificate, and the key for
// Cloudflare, go with the data.
func TestShareAddressUninstall(t *testing.T) {
	for _, all := range []bool{false, true} {
		s, f := addressLaptop(t)
		s.run(cloudflareKey+"\n", "share", "address", "search.example.org")
		if err := os.WriteFile(s.portFile, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		args := []string{"uninstall", "--yes"}
		if all {
			args = append(args, "--keys-and-data")
		}
		if r := s.run("", args...); r.code != 0 || f.called("rm", "-f", "-t", "10", apps.AddressContainer) != 1 || (f.called("volume", "rm", apps.AddressContainer) == 1) != all || exists(s.places.ShareAddress()) == all || !strings.Contains(r.out, "sudo rm "+s.portFile) {
			t.Errorf("%v: %d %q %q", args, r.code, r.out, r.err)
		}
	}
}
