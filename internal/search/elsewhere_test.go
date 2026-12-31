package search

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestAddress(t *testing.T) {
	for want, is := range map[string]string{
		"https://search.example.org":           "https://search.example.org",
		" https://Search.Example.org/ ":        "https://search.example.org",
		"HTTPS://search.example.org/mcp":       "https://search.example.org",
		"https://search.example.org/mcp/":      "https://search.example.org",
		"https://search.example.org:8443/team": "https://search.example.org:8443/team",
	} {
		if at, err := Address(want); err != nil || at != is {
			t.Errorf("Address(%q) = %q, %v; want %q", want, at, err, is)
		}
	}
	for _, want := range []string{"http://search.example.org", "ftp://search.example.org", "https://", "https://localhost", "https://127.0.0.1:3301", "https://192.168.1.4",
		"https://office", "https://office.local", "https://kim:secret@search.example.org", "https://search.example.org/?key=1", "https://search.example.org/${HOME}", "https://search.example.org/a b", "://"} {
		if at, err := Address(want); err == nil {
			t.Errorf("Address(%q) = %q, want an error", want, at)
		}
	}
	for want, is := range map[string]bool{"https://search.example.org": true, "http://x": true, "~/papers": false, "documents": false, "/mnt/c/a:b": false} {
		if IsAddress(want) != is {
			t.Errorf("IsAddress(%q) = %v", want, !is)
		}
	}
}

func TestServers(t *testing.T) {
	long := "https://" + strings.Repeat("a", 60) + ".example.org"
	got := Servers([]string{"https://search.example.org", "https://search.example.com/team", long, "https://team-2.example.org"})
	if want := []string{"documents-search", "documents-search-2", "documents-" + strings.Repeat("a", maxLabel), "documents-team-2"}; !slices.Equal(got, want) {
		t.Errorf("Servers: %q, want %q", got, want)
	}
	if TokenVarAt(0) == TokenVar || TokenVarAt(0) == TokenVarAt(1) {
		t.Errorf("the variables of the keys: %s, %s, %s", TokenVar, TokenVarAt(0), TokenVarAt(1))
	}
}

// Ask takes only kingo-pod's search for one, and gives its key to no
// server it is sent on to.
func TestAsk(t *testing.T) {
	elsewhere := ""
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { elsewhere = r.Header.Get("Authorization") }))
	defer other.Close()
	name := Server
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/moved/mcp":
			http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
		case r.URL.Path == "/fence/mcp":
			w.WriteHeader(http.StatusForbidden)
		case r.URL.Path == "/page/mcp":
			fmt.Fprint(w, "<html>welcome</html>")
		case r.URL.Path != "/mcp" || r.Method != http.MethodPost:
			w.WriteHeader(http.StatusNotFound)
		case r.Header.Get("Authorization") != "Bearer good":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":1,"result":{"serverInfo":{"name":%q,"version":"1.0.0"}}}`, name)
		}
	}))
	defer srv.Close()
	ask := func(path, key string) error {
		return Ask(context.Background(), srv.Client(), MCP(srv.URL+path), key)
	}
	if err := ask("", "good"); err != nil {
		t.Errorf("a good key: %v", err)
	}
	for _, key := range []string{"", "bad"} {
		if err := ask("", key); !errors.Is(err, ErrKey) {
			t.Errorf("the key %q: %v", key, err)
		}
	}
	for _, path := range []string{"/moved", "/page", "/nothing"} {
		if err := ask(path, "good"); !errors.Is(err, ErrNoSearch) {
			t.Errorf("%s: %v", path, err)
		}
	}
	// a server in front of the search that lets only some networks in says
	// nothing of the key
	if err := ask("/fence", "good"); err == nil || errors.Is(err, ErrKey) || !strings.Contains(err.Error(), "refuses this laptop") {
		t.Errorf("403: %v", err)
	}
	if elsewhere != "" {
		t.Errorf("another server got %q", elsewhere)
	}
	name = "someone-else"
	if err := ask("", "good"); !errors.Is(err, ErrNoSearch) {
		t.Errorf("another MCP server: %v", err)
	}
}
