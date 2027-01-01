package share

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
	"net/url"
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
// https (kp share address; Frank, 1 Jan 2027: all of it in kp). Caddy, in
// a container of its own (apps.AddressUp), answers there with a
// certificate for the name, and passes each request on to the search,
// which listens on this computer only.
type Address struct {
	Name string `toml:"name"`
	// From are the networks it lets in, such as "192.0.2.0/24"; none:
	// everybody who reaches this computer.
	From []string `toml:"from,omitempty"`
	// Issuer "internal": Caddy makes the certificate itself, which no other
	// computer trusts. Only kingo-pod's own test writes it
	// (test/share/run.sh): a made-up name gets none from Let's Encrypt.
	Issuer string `toml:"issuer,omitempty"`
}

// AddressPort is the port of an https address.
const AddressPort = 443

// URL is the address as a browser takes it, and kp projects search add.
func (a Address) URL() string { return "https://" + a.Name }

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
// address; "all" alone is no list, which lets everybody in.
func CheckNetworks(wants []string) ([]string, error) {
	if slices.Equal(wants, []string{"all"}) {
		return nil, nil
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

// What lies in the folder of the address (places.ShareAddress), which the
// container reads: how Caddy answers, and the key with which it writes into
// the domain's DNS at Cloudflare.
const (
	caddyFile     = "Caddyfile"
	cloudflareKey = "cloudflare-key"
)

// cloudflareKeys is how the keys look that Caddy's module takes
// (caddy-dns/cloudflare v0.2.4, validCloudflareToken). Of another one Caddy
// says that it is wrong, and writes it into its log with that: so none
// other ever gets there.
var cloudflareKeys = regexp.MustCompile(`^([A-Za-z0-9_-]{35,50}|cf(ut|at)_[A-Za-z0-9_-]{32,256})$`)

// KeepKey keeps the key for Cloudflare in the folder dir.
func KeepKey(dir, key string) error {
	if !cloudflareKeys.MatchString(key) {
		return errors.New("this does not look like an API token of Cloudflare. Nothing changed")
	}
	return fsx.WriteFile(filepath.Join(dir, cloudflareKey), []byte(key), 0o600, 0o700)
}

// HasKey reports whether the folder dir has a key for Cloudflare.
func HasKey(dir string) bool {
	key, err := os.ReadFile(filepath.Join(dir, cloudflareKey))
	return err == nil && cloudflareKeys.Match(key)
}

// Write writes Caddy's file for the address into the folder dir, unless it
// is there, for a search at port of this computer, and returns the sum of
// what is in the folder now. It checks again what goes into that file:
// share.toml may be changed by hand.
func (a Address) Write(dir string, port int) (sum string, err error) {
	name, err := CheckAddress(a.Name)
	if err != nil {
		return "", err
	}
	from, err := CheckNetworks(a.From)
	if err != nil {
		return "", err
	}
	cert := "internal"
	if a.Issuer != cert {
		if !HasKey(dir) {
			return "", fmt.Errorf("the API token of Cloudflare for it is gone. Type it again: kp share address %s", name)
		}
		cert = "{\n\t\tdns cloudflare {file./etc/caddy/" + cloudflareKey + "}\n\t}"
	}
	only := ""
	if len(from) > 0 { // and this computer itself, for kingo-pod's own look
		only = "\t@outside not remote_ip 127.0.0.0/8 ::1 " + strings.Join(from, " ") + "\n\trespond @outside 403\n"
	}
	file := filepath.Join(dir, caddyFile)
	text := fmt.Sprintf(caddyText, name, cert, only, port)
	if was, err := os.ReadFile(file); err != nil || string(was) != text {
		if err := fsx.WriteFile(file, []byte(text), 0o600, 0o700); err != nil {
			return "", err
		}
	}
	key, _ := os.ReadFile(filepath.Join(dir, cloudflareKey)) // none with an issuer of its own
	return fmt.Sprintf("%x", sha256.Sum256([]byte(text+string(key)))), nil
}

// caddyText is Caddy's file. It opens port 443 alone: no port to change
// Caddy by (admin), none for http, and none for HTTP/3.
const caddyText = `# kingo-pod writes this file: kp share address
{
	admin off
	persist_config off
	auto_https disable_redirects
	servers {
		protocols h1 h2
	}
}

https://%s {
	tls %s
%s	reverse_proxy 127.0.0.1:%d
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
	var with *url.Error // names the address again
	if errors.As(err, &with) {
		err = with.Err
	}
	if err != nil {
		return Certificate{}, err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Certificate{}, fmt.Errorf("the search does not answer there (HTTP %d)", res.StatusCode)
	}
	c := res.TLS.PeerCertificates[0]
	return Certificate{Until: c.NotAfter, Late: c.NotAfter.Add(-c.NotAfter.Sub(c.NotBefore) / 6)}, nil
}
