package serve

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// CheckKey asks for the domain, from the whole name up, and whether the key
// may change its DNS; it deletes no record that can be there.
func TestCheckKey(t *testing.T) {
	var asked []string
	zones, change := 200, 404
	found := `{"result":[{"id":"z/1","name":"example.co.kr"}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+oneKey {
			t.Errorf("the key: %q", r.Header)
		}
		asked = append(asked, r.Method+" "+r.URL.RequestURI())
		switch {
		case r.Method != http.MethodGet:
			w.WriteHeader(change)
			io.WriteString(w, `{"errors":[{"message":"Authentication\u0007\nerror."}],"result":null}`)
		case zones != 200:
			w.WriteHeader(zones)
			fmt.Fprintf(w, `{"errors":[{"message":"error %d"}],"result":null}`, zones)
		case r.URL.Query().Get("name") == "example.co.kr":
			io.WriteString(w, found)
		default:
			io.WriteString(w, `{"result":[]}`)
		}
	}))
	defer srv.Close()
	check := func(name, key string) string {
		asked = nil
		if err := CheckKey(t.Context(), srv.Client(), srv.URL, name, key); err != nil {
			return err.Error()
		}
		return ""
	}
	if why := check("a.search.example.co.kr", oneKey); why != "" {
		t.Error(why)
	}
	if want := []string{"GET /zones?name=a.search.example.co.kr", "GET /zones?name=search.example.co.kr", "GET /zones?name=example.co.kr",
		"DELETE /zones/z%2F1/dns_records/00000000000000000000000000000000"}; !slices.Equal(asked, want) {
		t.Errorf("asked\n%q, want\n%q", asked, want)
	}

	const needs = ". It needs the permissions Zone: Read and DNS: Edit for that domain"
	no := func(what, why, want string) {
		t.Helper()
		if why != want {
			t.Errorf("%s: %q, want %q", what, why, want)
		}
	}
	no("another domain", check("search.example.org", oneKey), "this API token does not open the DNS of search.example.org"+needs)
	change = 403
	no("it may not change the DNS", check("search.example.co.kr", oneKey), "this API token does not open the DNS of search.example.co.kr (Cloudflare: Authentication error)"+needs)
	change = 503
	no("Cloudflare is down halfway", check("search.example.co.kr", oneKey), "Cloudflare does not answer now whether this API token is good (HTTP 503). Try again later")
	change = 429
	no("too many questions halfway", check("search.example.co.kr", oneKey), "Cloudflare does not answer now whether this API token is good (HTTP 429). Try again later")
	zones = 400
	no("no key of Cloudflare's", check("search.example.co.kr", oneKey), "this API token does not open the DNS of search.example.co.kr (Cloudflare: error 400)"+needs)
	zones = 503
	no("Cloudflare is down", check("search.example.co.kr", oneKey), "Cloudflare does not answer now whether this API token is good (HTTP 503). Try again later")
	for _, key := range []string{"", "short", oneKey + " x", "{" + oneKey + "}", "cfut_short", oneKey + "\n"} {
		if why := check("search.example.co.kr", key); why != "this does not look like an API token of Cloudflare" || asked != nil {
			t.Errorf("%q: %q, asked %q", key, why, asked)
		}
	}
	srv.Close()
	if why := check("search.example.co.kr", oneKey); !strings.HasPrefix(why, "kingo-pod could not ask Cloudflare about this API token: dial tcp") || strings.Contains(why, "zones") {
		t.Errorf("without a network: %q", why)
	}
}
