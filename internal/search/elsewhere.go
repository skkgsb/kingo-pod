package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// A document search on another computer (Frank, 31 Dec 2026: the search on
// an office PC, for a team): the same image as the one on this laptop,
// behind a server with https. A project names its address, and the key
// that opens it lies with the student's other keys, by that address
// (keys.SearchKind). kingo-pod starts nothing for it and mounts nothing:
// the agents ask it as one more MCP server.

// IsAddress reports whether want, as the student typed it for kp projects
// search add, is an address and not a folder.
func IsAddress(want string) bool { return strings.Contains(want, "://") }

// Address is want as kingo-pod keeps the address of a search elsewhere:
// https, the server by its name (provider.CheckBase: no way to this laptop
// or the local network), without the /mcp that kingo-pod adds itself.
func Address(want string) (string, error) {
	at := provider.CleanBase("", strings.TrimSpace(want))
	at = strings.TrimRight(strings.TrimSuffix(at, "/mcp"), "/")
	if !strings.HasPrefix(at, "https://") {
		return "", fmt.Errorf("%q is not an address kingo-pod takes for a document search. It takes an https address, such as https://search.example.org", want)
	}
	if err := provider.CheckBase(at); err != nil {
		return "", err
	}
	return at, nil
}

// Kept reports whether address is one as Address returns it, and not one
// that somebody wrote into kingo-pod's files.
func Kept(address string) bool {
	return provider.CheckBase(address) == nil && provider.CleanBase("", address) == address
}

// MCP is the address of the MCP server of the search at address.
func MCP(address string) string { return address + "/mcp" }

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

// ErrKey is the error of Ask when the search does not take the key.
var ErrKey = errors.New("it does not take this key")

// ErrNoSearch is the error of Ask when something else answers.
var ErrNoSearch = errors.New("no document search of kingo-pod answers there")

// Ask asks the search at address (MCP) with key whether it is there and
// takes the key: the first request of every MCP client. With no key it
// only looks whether a search is there, which then answers ErrKey: one that
// opens without a key is not kingo-pod's. It follows no redirect, so that
// the key goes to no other server. Outside of its network a search never
// answers: Ask waits wait for a connection, and twice as long for the
// answer over a slow one.
func Ask(ctx context.Context, client *http.Client, address, key string, wait time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, 2*wait)
	defer cancel()
	late := time.AfterFunc(wait, cancel)
	defer late.Stop()
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { late.Stop() }})
	err := ask(ctx, client, address, key)
	var with *url.Error // names the address again
	switch {
	case err != nil && ctx.Err() != nil:
		return errors.New("it did not answer in time")
	case errors.As(err, &with):
		return with.Err
	case err == nil && key == "":
		return ErrNoSearch
	}
	return err
}

func ask(ctx context.Context, client *http.Client, address, key string) error {
	const hello = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"kingo-pod","version":"2"}}}`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader([]byte(hello)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := keys.NoRedirect(client).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		return ErrKey
	case res.StatusCode == http.StatusForbidden: // not the search: a server in front of it, for whom it is not open
		return errors.New("its server refuses this laptop (HTTP 403)")
	case res.StatusCode != http.StatusOK:
		return fmt.Errorf("%w (HTTP %d)", ErrNoSearch, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	var said struct {
		Result struct {
			ServerInfo struct {
				Name string `json:"name"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if json.Unmarshal(data, &said) != nil || said.Result.ServerInfo.Name != Server {
		return ErrNoSearch
	}
	return nil
}
