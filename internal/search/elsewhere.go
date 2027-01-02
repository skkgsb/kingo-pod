package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// A document search on another computer (Frank, 31 Dec 2026: the search on
// an office PC, for a team): the same image as the one on this laptop,
// behind a server with https. The student names it with a folder that it
// searches, search.example.org/reports (Place; Frank, 2 Jan 2027). The key
// that opens it lies with the student's other keys, by the address
// (keys.SearchKind). kingo-pod starts nothing for it and mounts nothing:
// the agents ask it as one more MCP server.

// Place is a folder that another computer searches.
type Place struct {
	At     string // that computer's address: https://search.example.org
	Folder string // the folder's name there; "" when the student named none
}

// name matches the name of a computer on the internet, with a port or
// without. Its last part is letters (provider.CheckBase takes no other):
// 2026.11 and notes.v2 are none.
var name = regexp.MustCompile(`(?i)^([a-z0-9-]+\.)+[a-z]{2,}(:[0-9]+)?$`)

// IsAddress reports whether want, as the student typed it, can be a folder
// on another computer: it begins with the name of one, as
// search.example.org/reports does. report.pdf does too: the caller looks
// first whether there is such a folder here.
func IsAddress(want string) bool {
	first, _, _ := strings.Cut(want, "/")
	return strings.Contains(want, "://") || name.MatchString(first)
}

// ParsePlace is want, as the student typed it, as a Place: the computer by
// its name (provider.CheckBase: no way to this laptop or the local
// network), with https:// in front or without, and the folder. The /mcp
// that other programs need at the end of the address names no folder.
func ParsePlace(want string) (Place, error) {
	want = strings.TrimSpace(want)
	if !IsAddress(want) {
		return Place{}, fmt.Errorf("%q is not the address of another computer. One looks like this: search.example.org", want)
	}
	scheme, rest, ok := strings.Cut(want, "://")
	if !ok {
		scheme, rest = "https", scheme
	}
	if !strings.EqualFold(scheme, "https") {
		return Place{}, fmt.Errorf("%q is not an address kingo-pod takes for a document search. It takes an https address, such as https://search.example.org", want)
	}
	host, folder, _ := strings.Cut(rest, "/")
	at := provider.CleanBase("", "https://"+host)
	if err := provider.CheckBase(at); err != nil {
		return Place{}, err
	}
	folder = strings.Trim(folder, "/")
	switch {
	case folder == "mcp":
		folder = ""
	case strings.Contains(folder, "/"):
		return Place{}, fmt.Errorf("%s names no folder of %s: its folders have one name each, for example %s/reports", want, host, host)
	}
	return Place{at, norm.NFC.String(folder)}, nil
}

// Kept reports whether address is one as ParsePlace returns it, and not one
// that somebody wrote into kingo-pod's files.
func Kept(address string) bool {
	return provider.CheckBase(address) == nil && provider.CleanBase("", address) == address
}

// Show is address as the student reads it: search.example.org.
func Show(address string) string { return strings.TrimPrefix(address, "https://") }

// MCP is the address of the MCP server of the search at address, which
// then searches only the folders named, of all that the key opens.
func MCP(address string, folders ...string) string {
	at, sep := address+"/mcp", "?"
	for _, name := range folders {
		at += sep + "folder=" + strings.ReplaceAll(url.QueryEscape(name), "+", "%20")
		sep = "&"
	}
	return at
}

// maxLabel cuts a server's name in the names of MCP servers: some models
// take names of tools up to 64 characters, and Claude Code's hold the
// server's.
const maxLabel = 24

// Servers are the names of the MCP servers of the searches at addresses,
// for the agents: Server and the first part of each server's name, with a
// number when it is taken ("documents-search", "documents-search-2").
func Servers(addresses []string) []string {
	taken := map[string]bool{Server: true}
	var out []string
	for _, at := range addresses {
		base := Server + "-" + Label(at)
		name := base
		for n := 2; taken[name]; n++ {
			name = fmt.Sprintf("%s-%d", base, n)
		}
		taken[name] = true
		out = append(out, name)
	}
	return out
}

// Label is the first part of the name of the server at address, of small
// letters, digits and hyphens: "search" for https://search.example.org.
func Label(address string) string {
	host := address
	if u, err := url.Parse(address); err == nil {
		host = u.Hostname()
	}
	label, _, _ := strings.Cut(strings.ToLower(host), ".")
	label = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return -1
	}, label)
	return strings.Trim(label[:min(len(label), maxLabel)], "-")
}

// TokenVarAt holds the key of the i-th search elsewhere of a project in
// the agent's environment, as TokenVar holds the token of the one here.
func TokenVarAt(i int) string { return fmt.Sprintf("%s_%d", TokenVar, i+1) }

// Opened is a folder that a key opens at a search elsewhere, as that search
// says (opened_by in the image's search/server.py).
type Opened struct {
	Name    string `json:"name"`
	Looked  bool   `json:"looked"`  // it looked at all of the folder since its start
	Closed  bool   `json:"closed"`  // its computer cannot open the folder now
	Read    int    `json:"read"`    // documents
	Waiting int    `json:"waiting"` // and those it has not read yet
}

// Names reports whether typed is name, that of a folder at a search
// elsewhere: as the student typed it, or as a browser writes it (%20 for a
// space). A Mac may write a letter of Korean in parts.
func Names(typed, name string) bool {
	plain, err := url.PathUnescape(typed)
	name = norm.NFC.String(name)
	return norm.NFC.String(typed) == name || err == nil && norm.NFC.String(plain) == name
}

// Find is the folder that typed names among opens.
func Find(opens []Opened, typed string) (Opened, bool) {
	i := slices.IndexFunc(opens, func(o Opened) bool { return Names(typed, o.Name) })
	if i < 0 {
		return Opened{}, false
	}
	return opens[i], true
}

// ErrKey is the error of Ask when the search does not take the key.
var ErrKey = errors.New("it does not take this key")

// ErrNoSearch is the error of Ask when something else answers.
var ErrNoSearch = errors.New("no document search of kingo-pod answers there")

// ErrNoHost is the error of Ask when this network knows no computer of that
// name.
var ErrNoHost = errors.New("no computer of this name is known here")

// FoldersAt is where the search at address says which folders a key opens.
func FoldersAt(address string) string { return address + "/folders" }

// Ask asks a search elsewhere, at its FoldersAt, which folders key opens.
// With no key it only looks whether a search is there, which then answers
// ErrKey: one that opens without a key is not kingo-pod's. It follows no
// redirect, so that the key goes to no other server. Outside of its network
// a search never answers: Ask waits wait for a connection, and twice as
// long for the answer over a slow one.
func Ask(ctx context.Context, client *http.Client, address, key string, wait time.Duration) ([]Opened, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*wait)
	defer cancel()
	late := time.AfterFunc(wait, cancel)
	defer late.Stop()
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { late.Stop() }})
	opens, err := ask(ctx, client, address, key)
	var with *url.Error // names the address again
	var none *net.DNSError
	switch {
	case err != nil && ctx.Err() != nil:
		return nil, errors.New("it did not answer in time")
	case errors.As(err, &none) && none.IsNotFound:
		return nil, ErrNoHost
	case errors.As(err, &with):
		return nil, with.Err
	case err == nil && key == "":
		return nil, ErrNoSearch
	}
	return opens, err
}

func ask(ctx context.Context, client *http.Client, address, key string) ([]Opened, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := keys.NoRedirect(client).Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return nil, ErrKey
	case res.StatusCode == http.StatusForbidden: // not the search: a server in front of it, for whom it is not open
		return nil, errors.New("its server refuses this laptop (HTTP 403)")
	case res.StatusCode != http.StatusOK:
		return nil, fmt.Errorf("%w (HTTP %d)", ErrNoSearch, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var said struct {
		Folders *[]Opened `json:"folders"`
	}
	if json.Unmarshal(data, &said) != nil || said.Folders == nil {
		return nil, ErrNoSearch
	}
	// the names go to the student's terminal and to the agent, and one
	// finds the same folder on this laptop (folder.InCloud)
	return slices.DeleteFunc(*said.Folders, func(o Opened) bool {
		return o.Name == "" || o.Name == "." || o.Name == ".." || len(o.Name) > 300 || strings.ContainsFunc(o.Name, func(r rune) bool { return unicode.IsControl(r) || r == '/' })
	}), nil
}
