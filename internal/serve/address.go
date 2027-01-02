package serve

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

// Address is the name under which other computers reach the search, by
// https (kp search serve on; Frank, 1 Jan 2027: all of it in kp). Caddy, in
// a container of its own (apps.AddressUp), answers there with a
// certificate for the name, and passes each request on to the search,
// which listens on this computer only. Whom the address lets in is in the
// search's own list, the networks too (List.Networks): a change counts for
// the next request, and the web server goes on.
type Address struct {
	Name string `toml:"name"`
	// From are the networks it lets in, such as "192.0.2.0/24"; none:
	// everybody who reaches this computer.
	From []string `toml:"from,omitempty"`
	// Issuer "internal": Caddy makes the certificate itself, which no other
	// computer trusts. Only kingo-pod's own test writes it
	// (test/serve/run.sh): a made-up name gets none from Let's Encrypt.
	Issuer string `toml:"issuer,omitempty"`
}

// hostName is a server's name as it stands in the DNS: parts of small
// letters, digits and hyphens, with dots between them.
var hostName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// CheckAddress is want as the name of an address, also typed with https://
// in front, or why it cannot be one: kingo-pod on another computer must
// take it too (search.Kept).
func CheckAddress(want string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(want))
	name = strings.TrimSuffix(strings.TrimPrefix(name, "https://"), "/")
	if !hostName.MatchString(name) || !search.Kept("https://"+name) {
		return "", fmt.Errorf("%q cannot be the address. Take a name in a domain of yours, for example: search.example.org", want)
	}
	return name, nil
}

// CheckNetworks are the networks wants, each such as 192.0.2.0/24 or one
// address: nil for no wants, and an empty list, which lets everybody in, for
// "all" alone.
func CheckNetworks(wants []string) ([]string, error) {
	if slices.Equal(wants, []string{"all"}) {
		return []string{}, nil
	}
	var out []string
	for _, want := range wants {
		n, err := netip.ParsePrefix(want)
		if one, oerr := netip.ParseAddr(want); oerr == nil && one.Zone() == "" {
			n, err = netip.PrefixFrom(one, one.BitLen()), nil
		}
		if err != nil {
			return nil, fmt.Errorf("%q is no network. Take one such as 192.0.2.0/24, or one address such as 192.0.2.7", want)
		}
		if s := n.Masked().String(); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out, nil
}

// What lies in the folder of the address (places.ServeAddress), which the
// container reads: how Caddy answers, and the key with which it writes into
// the domain's DNS at Cloudflare (cloudflare.go).
const (
	caddyFile     = "Caddyfile"
	cloudflareKey = "cloudflare-key"
)

// Write writes Caddy's file for the address into the folder dir, unless it
// is there, for a search at port of this computer, and returns the sum of
// what is in the folder now. It checks again what goes into that file:
// search-serve.toml may be changed by hand.
func (a Address) Write(dir string, port int) (sum string, err error) {
	name, err := CheckAddress(a.Name)
	if err != nil {
		return "", err
	}
	if _, err := CheckNetworks(a.From); err != nil {
		return "", err // nobody gets in with it (List.Networks)
	}
	key, _ := os.ReadFile(filepath.Join(dir, cloudflareKey)) // none with an issuer of its own
	cert := "internal"
	if a.Issuer != cert {
		if !cloudflareKeys.Match(key) {
			return "", &NoKeyError{Name: name}
		}
		cert = "{\n\t\tdns cloudflare {file./etc/caddy/" + cloudflareKey + "}\n\t}"
	}
	file := filepath.Join(dir, caddyFile)
	text := fmt.Sprintf(caddyText, name, cert, port)
	if err := fsx.WriteChanged(file, []byte(text), 0o600, 0o700); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text+string(key)))), nil
}

// NoKeyError is Write's error when the API token of Cloudflare is gone. It
// gives the line that enters it again, at whose end stand the Flags of a
// line that changed more, such as " --from all".
type NoKeyError struct{ Name, Flags string }

func (e *NoKeyError) Error() string {
	return fmt.Sprintf("the API token of Cloudflare for %[1]s is gone. To enter it again: kp search serve on %[1]s%[2]s", e.Name, e.Flags)
}

// site is the line of Caddy's file (caddyText) with the name.
var site = regexp.MustCompile(`(?m)^https://(\S+) \{$`)

// NameIn is the name of the address whose files are in the folder dir; ""
// for none.
func NameIn(dir string) string {
	text, _ := os.ReadFile(filepath.Join(dir, caddyFile))
	if m := site.FindSubmatch(text); m != nil {
		return string(m[1])
	}
	return ""
}

// caddyText is Caddy's file. It opens port 443 alone: no port to change
// Caddy by (admin), none for http, and none for HTTP/3.
//
//   - It tells the search which computer asks (header_up): the search lets it
//     in, or not. It puts that in the place of whatever the computer sent.
//   - It asks every 2 seconds whether the search itself is behind the port
//     (health_…), and passes nothing on to another program there. A search that
//     has much to do may take 30 seconds for its answer. While it starts anew, a
//     request waits for it for 3 seconds (lb_try_duration). These looks stay out
//     of the log, in which kp finds what is wrong with the certificate.
const caddyText = `# kingo-pod writes this file: kp search serve on
{
	admin off
	persist_config off
	auto_https disable_redirects
	servers {
		protocols h1 h2
	}
	log {
		exclude http.handlers.reverse_proxy.health_checker.active
	}
}

https://%s {
	tls %s
	reverse_proxy 127.0.0.1:%d {
		header_up Kingo-Pod-Client {remote_host}
		health_uri /health
		health_body kingo-pod-document-search
		health_interval 2s
		health_timeout 30s
		lb_try_duration 3s
	}
	header -Server
}
`

// Certificate is until when the certificate of the address is good, and from
// when on it is late for a new one: Caddy gets one with a third of the time
// left, so with a sixth left it could not. (A share, not days: Let's Encrypt
// makes them shorter and shorter.)
type Certificate struct{ Until, Late time.Time }

// Ask asks the search for its health under the address name, at the server
// at (this computer's), and checks the certificate as any other computer
// does: against roots, nil for those this computer trusts.
func Ask(ctx context.Context, name, at string, roots *x509.CertPool) (Certificate, error) {
	var dial net.Dialer
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dial.DialContext(ctx, network, at)
		},
		TLSClientConfig:   &tls.Config{RootCAs: roots},
		ForceAttemptHTTP2: true, DisableKeepAlives: true,
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+name+"/health", nil)
	if err != nil {
		return Certificate{}, err
	}
	res, err := client.Do(req)
	if err != nil {
		return Certificate{}, errors.Unwrap(err) // without the address
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Certificate{}, fmt.Errorf("the search does not answer there (HTTP %d)", res.StatusCode)
	}
	c := res.TLS.PeerCertificates[0]
	return Certificate{Until: c.NotAfter, Late: c.NotAfter.Add(-c.NotAfter.Sub(c.NotBefore) / 6)}, nil
}
