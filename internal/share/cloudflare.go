package share

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
)

// CloudflareURL is Cloudflare's API.
const CloudflareURL = "https://api.cloudflare.com/client/v4"

// cloudflareKeys is how the keys look that Caddy's module takes
// (caddy-dns/cloudflare v0.2.4, validCloudflareToken). Of another one Caddy
// says that it is wrong, and writes it into its log with that: so none
// other ever gets there.
var cloudflareKeys = regexp.MustCompile(`^([A-Za-z0-9_-]{35,50}|cf(ut|at)_[A-Za-z0-9_-]{32,256})$`)

// KeepKey keeps the key for Cloudflare, which CheckKey passed, in the
// folder dir.
func KeepKey(dir, key string) error {
	return fsx.WriteFile(filepath.Join(dir, cloudflareKey), []byte(key), 0o600, 0o700)
}

// HasKey reports whether the folder dir has a key for Cloudflare.
func HasKey(dir string) bool {
	key, err := os.ReadFile(filepath.Join(dir, cloudflareKey))
	return err == nil && cloudflareKeys.Match(key)
}

// noRecord is an ID that no record of a DNS has.
var noRecord = strings.Repeat("0", 32)

// CheckKey asks Cloudflare, at api, whether key may do what Caddy does with
// it for the certificate of name: find the domain that name is in, and
// change the domain's DNS. Without this, a wrong key that takes the place of
// a good one would show only when the certificate that is there ends. It
// changes nothing there: what it asks to delete is noRecord.
func CheckKey(ctx context.Context, client *http.Client, api, name, key string) error {
	if !cloudflareKeys.MatchString(key) {
		return errors.New("this does not look like an API token of Cloudflare")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var says struct {
		Result json.RawMessage
		Errors []struct{ Message string }
	}
	ask := func(method, path string) (status int, err error) {
		req, err := http.NewRequestWithContext(ctx, method, api+path, nil)
		if err != nil {
			return 0, err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		res, err := client.Do(req)
		if err != nil {
			return 0, fmt.Errorf("kingo-pod could not ask Cloudflare about this API token: %w", withoutURL(err))
		}
		defer res.Body.Close()
		says.Result, says.Errors = nil, nil
		json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&says) // what is no JSON says nothing
		return res.StatusCode, nil
	}
	refused := func() error {
		why := ""
		if len(says.Errors) > 0 {
			why = " (Cloudflare: " + says.Errors[0].Message + ")"
		}
		return fmt.Errorf("this API token does not open the DNS of %s%s. It needs the permissions Zone: Read and DNS: Edit for that domain", name, why)
	}
	for domain := name; strings.Contains(domain, "."); _, domain, _ = strings.Cut(domain, ".") {
		status, err := ask(http.MethodGet, "/zones?name="+url.QueryEscape(domain))
		switch {
		case err != nil:
			return err
		case status >= 500 || status == http.StatusTooManyRequests:
			return fmt.Errorf("Cloudflare does not answer now whether this API token is good (HTTP %d). Try again later", status)
		case status != http.StatusOK:
			return refused()
		}
		var zones []struct{ ID string }
		if json.Unmarshal(says.Result, &zones) != nil || len(zones) == 0 {
			continue
		}
		status, err = ask(http.MethodDelete, "/zones/"+url.PathEscape(zones[0].ID)+"/dns_records/"+noRecord)
		if status == http.StatusUnauthorized || status == http.StatusForbidden {
			return refused()
		}
		return err
	}
	return refused()
}

// withoutURL is the error of a request without the address it went to.
func withoutURL(err error) error {
	var with *url.Error
	if errors.As(err, &with) {
		return with.Err
	}
	return err
}
