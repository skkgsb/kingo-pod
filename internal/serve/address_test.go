package serve

import (
	"cmp"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCheckAddress(t *testing.T) {
	for want, name := range map[string]string{
		"search.example.org":            "search.example.org",
		" HTTPS://Search.Example.org/ ": "search.example.org",
		"a-b.c1.example.co.kr":          "a-b.c1.example.co.kr",
		"xn--9n2bp8q.example.org":       "xn--9n2bp8q.example.org",
	} {
		if got, err := CheckAddress(want); err != nil || got != name {
			t.Errorf("%q: %q %v", want, got, err)
		}
	}
	// no name; no name that another computer's kingo-pod takes; and nothing
	// that would end a line of Caddy's file
	for _, want := range []string{"", "search", "localhost", "192.0.2.1", "http://search.example.org", "search.example.org:8443", "search.example.org/mcp",
		"-a.example.org", "a_b.example.org", "a..example.org", "a b.example.org", "search.example.org {\n", "학교.example.org", strings.Repeat("a", 64) + ".example.org", strings.Repeat("a.", 110) + "org"} {
		if got, err := CheckAddress(want); err == nil {
			t.Errorf("%q is the address %q", want, got)
		}
	}
}

func TestCheckNetworks(t *testing.T) {
	got, err := CheckNetworks([]string{"192.0.2.7/24", "192.0.2.0/24", "198.51.100.7", "2001:db8::/32"})
	if want := []string{"192.0.2.0/24", "198.51.100.7/32", "2001:db8::/32"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("%v %v, want %v", got, err, want)
	}
	if got, err := CheckNetworks([]string{"all"}); err != nil || got == nil || len(got) != 0 {
		t.Errorf("all: %v %v", got, err)
	}
	for _, want := range []string{"", "192.0.2", "192.0.2.0/33", "example.org", "all", "fe80::1%en0", "192.0.2.0/24 ::/0", "::ffff:192.0.2.0/120", "::ffff:192.0.2.7"} {
		if got, err := CheckNetworks([]string{"192.0.2.0/24", want}); err == nil {
			t.Errorf("%q is a network: %v", want, got)
		}
	}
}

// oneKey looks as Cloudflare's API tokens do, and is none.
const oneKey = "abcdefghijklmnopqrstuvwxyz0123456789_-AB"

func TestKeepKey(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "address")
	if err := KeepKey(dir, "{"+oneKey+"}"); err != nil || HasKey(dir) {
		t.Errorf("another one is one: %v", err)
	}
	for _, key := range []string{oneKey, "cfat_" + oneKey + oneKey} {
		if err := KeepKey(dir, key); err != nil || !HasKey(dir) {
			t.Errorf("%q: %v", key, err)
		}
	}
	for path, want := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, cloudflareKey): 0o600} {
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: %v %v", path, fi.Mode(), err)
		}
	}
}

func TestAddressWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "address")
	at := Address{Name: "search.example.org"}
	_, err := at.Write(dir)
	for _, err := range []error{at.Ready(dir), err} {
		if err == nil || !strings.HasSuffix(err.Error(), "To enter it again: kp search serve on search.example.org") {
			t.Errorf("without a key: %v", err)
		}
	}
	if err := (Address{Name: at.Name, Issuer: "internal"}).Ready(dir); err != nil {
		t.Errorf("Caddy makes the certificate itself: %v", err)
	}
	if err := cmp.Or(KeepKey(dir, oneKey), at.Ready(dir)); err != nil {
		t.Fatal(err)
	}
	if name := NameIn(dir); name != "" || Started(dir) {
		t.Errorf("before the first web server: the name %q, and one started: %v", name, Started(dir))
	}
	write := func(at Address) (text, sum string) {
		t.Helper()
		sum, err := at.Write(dir)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, caddyFile))
		if err != nil {
			t.Fatal(err)
		}
		if name := NameIn(dir); name != at.Name || !Started(dir) {
			t.Errorf("the name of what is written: %q, and a web server may have started: %v", name, Started(dir))
		}
		return string(data), sum
	}
	text, sum := write(at)
	if want := `https://search.example.org {
	tls {
		dns cloudflare {file./etc/caddy/cloudflare-key}
	}
	reverse_proxy unix//line/search.sock {
		header_up Kingo-Pod-Client {remote_host}
		lb_try_duration 3s
	}
	header -Server
}
`; !strings.HasSuffix(text, "\n\n"+want) || !strings.Contains(text, "\tadmin off\n") || strings.Contains(text, oneKey) {
		t.Errorf("Caddy's file:\n%s", text)
	}
	// the search listens there, and reads that header
	server, err := os.ReadFile("../../images/document-search-docling-qwen/search/server.py")
	if err != nil || !strings.Contains(string(server), `Path("/line/search.sock")`) || !strings.Contains(string(server), `"kingo-pod-client"`) {
		t.Errorf("the search listens elsewhere, or knows another header: %v", err)
	}
	was, _ := os.Stat(filepath.Join(dir, caddyFile))
	_, again := write(at)
	if now, _ := os.Stat(filepath.Join(dir, caddyFile)); again != sum || !os.SameFile(was, now) {
		t.Error("the same address again is another one")
	}
	// another key: another sum, so a new container. Not for other networks,
	// which the search reads from its own list
	if err := KeepKey(dir, oneKey+"C"); err != nil {
		t.Fatal(err)
	}
	_, key := write(at)
	at.From = []string{"192.0.2.0/24", "2001:db8::/32"}
	if _, from := write(at); key == sum || from != key {
		t.Errorf("the sums: %s, with another key %s, with networks %s", sum, key, from)
	}
	if text, _ := write(Address{Name: at.Name, Issuer: "internal"}); !strings.Contains(text, "\ttls internal\n") {
		t.Errorf("for the test:\n%s", text)
	}
}

// Ask checks the certificate as another computer does, at this one.
func TestAsk(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "example.com" || r.URL.Path != "/health" {
			t.Errorf("asked %s%s", r.Host, r.URL.Path)
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()
	srv.Config.ErrorLog = nil
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	at := srv.Listener.Addr().String()
	c := srv.Certificate()
	if is, err := Ask(t.Context(), "example.com", at, roots); err != nil || !is.Until.Equal(c.NotAfter) || is.Until.Sub(is.Late) != c.NotAfter.Sub(c.NotBefore)/6 {
		t.Errorf("good until %v, late from %v on, %v", is.Until, is.Late, err)
	}
	if _, err := Ask(t.Context(), "example.com", at, x509.NewCertPool()); err == nil || !strings.Contains(err.Error(), "certificate") || strings.Contains(err.Error(), "/health") {
		t.Errorf("a certificate that nobody trusts: %v", err)
	}
	if _, err := Ask(t.Context(), "search.example.org", at, roots); err == nil {
		t.Error("a certificate for another name passes")
	}
	status = http.StatusBadGateway
	if _, err := Ask(t.Context(), "example.com", at, roots); err == nil || !strings.Contains(err.Error(), "the search does not answer there (HTTP 502)") {
		t.Errorf("without the search: %v", err)
	}
}
