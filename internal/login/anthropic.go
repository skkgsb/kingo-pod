package login

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
	"github.com/skkgsb/kingo-pod/v2/internal/version"
)

// TokenURL and ClientID are Claude Code's own: its token endpoint and the
// ID it logs in with (Claude Code 2.1.322, its OAuth settings: TOKEN_URL,
// CLIENT_ID). With a store of the login outside, nono 0.83 never sends a
// refresh to Anthropic itself: it asks the store (rewrite.rs,
// command_refresh). So kp sends the request that Claude Code would.
const (
	TokenURL = sandbox.ClaudeTokenHost + sandbox.ClaudeTokenPath
	ClientID = "9d1c250a-e61b-44d9-88ed-5944d1962f5e"
)

// ErrLoggedOut: Anthropic no longer takes the refresh token (invalid_grant),
// say after the student logged out on claude.ai.
var ErrLoggedOut = errors.New("Anthropic no longer takes your Claude login. Start Claude Code again and log in")

// Answer is what Anthropic's token endpoint answers to a refresh.
type Answer struct {
	AccessToken      string `json:"access_token"`
	RefreshToken     string `json:"refresh_token"`
	ExpiresIn        int64  `json:"expires_in"`
	RefreshExpiresIn int64  `json:"refresh_token_expires_in"`
	Scope            string `json:"scope"`
}

// maxAnswer is the most kp reads of an answer: nono reads 64 KiB of one.
const maxAnswer = 64 << 10

// Renew renews at url, Anthropic's token endpoint (TokenURL; the tests
// have their own), with what Claude Code sends: grant_type, refresh_token
// and client_id, as JSON. Claude Code also names the scope it wants; kp
// does not know which scopes the login got (nono passes the scope of the
// login's answer on to Claude Code, not to kp), and a refresh without
// one asks for the scope of the login again (RFC 6749, section 6).
// Whether Anthropic's answer then still names it shows the first real
// login with part M (Refresh keeps the last scope it heard). The token
// goes only into the body of this one request, never into an error.
func Renew(client *http.Client, url string) Renewer {
	return func(ctx context.Context, refresh string) (Answer, error) {
		body, _ := json.Marshal(map[string]string{"grant_type": "refresh_token", "refresh_token": refresh, "client_id": ClientID}) // strings only: never fails
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return Answer{}, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "kingo-pod/"+version.Version)
		resp, err := client.Do(req)
		if err != nil {
			return Answer{}, fmt.Errorf("kingo-pod could not reach Anthropic to renew your Claude login: %w", err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
		if err != nil {
			return Answer{}, fmt.Errorf("kingo-pod could not read Anthropic's answer to the renewal of your Claude login: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			var e struct {
				Error string `json:"error"`
			}
			if json.Unmarshal(data, &e) == nil && e.Error == "invalid_grant" {
				return Answer{}, ErrLoggedOut
			}
			return Answer{}, fmt.Errorf("Anthropic answered %q to the renewal of your Claude login", resp.Status)
		}
		var a Answer
		if err := json.Unmarshal(data, &a); err != nil || a.AccessToken == "" {
			return Answer{}, errors.New("Anthropic's answer to the renewal of your Claude login holds no token")
		}
		return a, nil
	}
}
