package search

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestParsePlace(t *testing.T) {
	for want, is := range map[string]Place{
		"search.example.org":                                      {"https://search.example.org", ""},
		"search.example.org/reports":                              {"https://search.example.org", "reports"},
		" https://Search.Example.org/Reports/ ":                   {"https://search.example.org", "Reports"},
		"HTTPS://search.example.org/mcp":                          {"https://search.example.org", ""}, // the address other programs take
		"search.example.org:8443/minutes of May":                  {"https://search.example.org:8443", "minutes of May"},
		"search.example.org/\u1112\u1162\u11bc\u110c\u1165\u11bc": {"https://search.example.org", "\ud589\uc815"}, // as a Mac writes Korean
	} {
		if got, err := ParsePlace(want); err != nil || got != is || !Kept(got.At) {
			t.Errorf("ParsePlace(%q) = %q, %v; want %q", want, got, err, is)
		}
	}
	for _, want := range []string{"http://search.example.org", "ftp://search.example.org", "https://", "https://localhost", "https://127.0.0.1:3301", "https://192.168.1.4",
		"https://office", "office.local/reports", "https://kim:secret@search.example.org", "https://search.example.org?key=1", "https://${HOME}.org", "://",
		"search.example.org/reports/2026", "reports", "", "127.0.0.1/reports", "search.example.org:x"} {
		if got, err := ParsePlace(want); err == nil {
			t.Errorf("ParsePlace(%q) = %q, want an error", want, got)
		}
	}
	for want, is := range map[string]bool{"https://search.example.org": true, "http://x": true, "search.example.org": true, "Search.example.org/a b": true,
		"search.example.org:8443": true, "report.pdf": true, // a file, if it is there: the caller looks
		"~/papers": false, "documents": false, "/mnt/c/a:b": false, "./search.example.org": false, "a/search.example.org": false, "2026.11": false, "..": false, "": false} {
		if IsAddress(want) != is {
			t.Errorf("IsAddress(%q) = %v", want, !is)
		}
	}
	for _, at := range []string{"http://search.example.org", "https://Search.example.org", "https://search.example.org/", "https://10.0.0.7", "search.example.org"} {
		if Kept(at) {
			t.Errorf("Kept(%q): ParsePlace never returns that", at)
		}
	}
}

// The agent's server searches only the folders on the list: each stands in
// its address, which no name of a folder may bend.
func TestMCPOfFolders(t *testing.T) {
	for want, folders := range map[string][]string{
		"https://search.example.org/mcp":                            nil,
		"https://search.example.org/mcp?folder=reports":             {"reports"},
		"https://search.example.org/mcp?folder=a%20b&folder=c%2Bd":  {"a b", "c+d"},
		"https://search.example.org/mcp?folder=x%26folder%3Dsecret": {"x&folder=secret"},
		"https://search.example.org/mcp?folder=%ED%96%89%EC%A0%95":  {"\ud589\uc815"},
	} {
		if got := MCP("https://search.example.org", folders...); got != want {
			t.Errorf("%q: %s, want %s", folders, got, want)
		}
	}
}

func TestFind(t *testing.T) {
	opens := []Opened{{Name: "reports", Read: 27}, {Name: "a b"}, {Name: "\ud589\uc815"}, {Name: "50%"}}
	for typed, is := range map[string]string{"reports": "reports", "a b": "a b", "a%20b": "a b", "50%": "50%", "\u1112\u1162\u11bc\u110c\u1165\u11bc": "\ud589\uc815"} {
		if o, ok := Find(opens, typed); !ok || o.Name != is {
			t.Errorf("Find(%q) = %q, %v", typed, o.Name, ok)
		}
	}
	for _, typed := range []string{"Reports", "report", ""} {
		if o, ok := Find(opens, typed); ok {
			t.Errorf("Find(%q) = %q", typed, o.Name)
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
	says := `{"folders": [{"name": "reports", "looked": true, "closed": false, "read": 27, "waiting": 3}, {"name": "a b", "looked": false, "closed": true, "read": 0, "waiting": 0}]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/moved/folders":
			http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
		case r.URL.Path == "/fence/folders":
			w.WriteHeader(http.StatusForbidden)
		case r.URL.Path == "/page/folders":
			fmt.Fprint(w, "<html>welcome</html>")
		case r.URL.Path == "/other/folders":
			fmt.Fprint(w, `{"files": []}`)
		case r.URL.Path == "/open/folders":
			fmt.Fprint(w, says)
		case r.URL.Path != "/folders" || r.Method != http.MethodGet:
			w.WriteHeader(http.StatusNotFound)
		case r.Header.Get("Authorization") != "Bearer good":
			w.WriteHeader(http.StatusUnauthorized)
		default:
			fmt.Fprint(w, says)
		}
	}))
	defer srv.Close()
	ask := func(path, key string) ([]Opened, error) {
		return Ask(context.Background(), srv.Client(), FoldersAt(srv.URL+path), key, time.Second)
	}
	if got, err := ask("", "good"); err != nil || !slices.Equal(got, []Opened{{Name: "reports", Looked: true, Read: 27, Waiting: 3}, {Name: "a b", Closed: true}}) {
		t.Errorf("a good key: %+v %v", got, err)
	}
	for _, key := range []string{"", "bad"} {
		if _, err := ask("", key); !errors.Is(err, ErrKey) {
			t.Errorf("the key %q: %v", key, err)
		}
	}
	for _, path := range []string{"/moved", "/page", "/other", "/nothing"} {
		if _, err := ask(path, "good"); !errors.Is(err, ErrNoSearch) {
			t.Errorf("%s: %v", path, err)
		}
	}
	// one that opens without a key is not kingo-pod's
	if _, err := ask("/open", ""); !errors.Is(err, ErrNoSearch) {
		t.Errorf("open to everybody: %v", err)
	}
	// a server in front of the search that lets only some networks in says
	// nothing of the key
	if _, err := ask("/fence", "good"); err == nil || errors.Is(err, ErrKey) || !strings.Contains(err.Error(), "refuses this laptop") {
		t.Errorf("403: %v", err)
	}
	if elsewhere != "" {
		t.Errorf("another server got %q", elsewhere)
	}
	// names go to the terminal, and into an address and a path: none that
	// could bend them
	says = `{"folders": [{"name": "\u001b[31mred"}, {"name": ""}, {"name": "."}, {"name": ".."}, {"name": "a/b"}, {"name": "two\nlines"}, {"name": "good"}]}`
	if got, err := ask("", "good"); err != nil || len(got) != 1 || got[0].Name != "good" {
		t.Errorf("names: %+v %v", got, err)
	}
	// a key that opens nothing now is a key all the same
	says = `{"folders": []}`
	if got, err := ask("", "good"); err != nil || len(got) != 0 {
		t.Errorf("no folder: %+v %v", got, err)
	}
	// a name that the network does not know
	none := &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		return nil, &net.OpError{Op: "dial", Err: &net.DNSError{Err: "no such host", Name: "search.example.org", IsNotFound: true}}
	}}}
	if _, err := Ask(context.Background(), none, "http://search.example.org/folders", "good", time.Second); !errors.Is(err, ErrNoHost) {
		t.Errorf("no such computer: %v", err)
	}
}

// Outside of its network a search never answers: Ask gives up on the
// connection soon, and waits longer for a server that is there but slow.
func TestAskWaits(t *testing.T) {
	never := func(ctx context.Context) error { <-ctx.Done(); return ctx.Err() }
	for _, c := range []struct {
		name string
		dial func(context.Context, string, string) (net.Conn, error)
		wait time.Duration
	}{
		{"no connection", func(ctx context.Context, _, _ string) (net.Conn, error) { return nil, never(ctx) }, 2 * time.Second},
		{"no answer", func(context.Context, string, string) (net.Conn, error) {
			here, there := net.Pipe()
			go io.Copy(io.Discard, there) // it reads, and says nothing
			return here, nil
		}, 4 * time.Second},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				way := &http.Transport{DialContext: c.dial}
				defer way.CloseIdleConnections()
				from := time.Now()
				_, err := Ask(t.Context(), &http.Client{Transport: way}, "http://search.example.org/folders", "good", 2*time.Second)
				if took := time.Since(from); err == nil || err.Error() != "it did not answer in time" || took != c.wait {
					t.Errorf("%v after %v, want %v", err, took, c.wait)
				}
			})
		})
	}
}
