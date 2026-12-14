package login

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
)

// Capture is the name of kp's store of the login in the profile: its
// entry in credential_capture, which the provider's "store" names as
// cmd://kingo_login.
const Capture = "kingo_login"

// protocol is the one of nono's requests that kp knows (nono 0.83:
// capture.rs, provider_request).
const protocol = "nono.credential-provider.v1"

// maxRequest is the most kp reads of a request: a put holds an answer of
// the token endpoint, which nono reads up to 64 KiB of, escaped as JSON.
const maxRequest = 1 << 20

// request is a request of nono, as much of it as kp needs. nono sends more
// (the route, the host, the session, its cache scope), all of it the same
// for every session with kp's profile.
type request struct {
	Protocol       string          `json:"protocol"`
	CredentialName string          `json:"credential_name"`
	Provider       string          `json:"provider"`
	Operation      string          `json:"operation"`
	Payload        json.RawMessage `json:"payload"`
}

// refreshReply is the payload of the answer to a refresh, as nono reads it:
// it refuses a name it does not know (OAuthRefresh, deny_unknown_fields).
type refreshReply struct {
	Phantoms         map[string]string `json:"phantoms"`
	ExpiresIn        *int64            `json:"expires_in,omitempty"`
	RefreshExpiresIn *int64            `json:"refresh_token_expires_in,omitempty"`
	Scope            string            `json:"scope,omitempty"`
}

// Serve answers one request of nono, read from in, on out. nono starts kp
// login store for each request, with nothing in its environment but HOME
// and without a terminal, and takes a failure (an exit code other than 0)
// without kp's words (nono 0.83: proxy_runtime/oauth_store.rs). path is
// the file of the login.
func Serve(ctx context.Context, in io.Reader, out io.Writer, path string, now time.Time, renew Renewer) error {
	data, err := io.ReadAll(io.LimitReader(in, maxRequest+1))
	if err != nil {
		return err
	}
	if len(data) > maxRequest {
		return errors.New("the request of the sandbox is too long")
	}
	var req request
	if err := json.Unmarshal(data, &req); err != nil {
		return fmt.Errorf("kingo-pod cannot read the request of the sandbox: %w", err)
	}
	if req.Protocol != protocol || req.CredentialName != Capture || req.Provider != sandbox.ClaudeProvider {
		return fmt.Errorf("kingo-pod keeps only the Claude login of its own sandbox, not %q of %q (%s)", req.CredentialName, req.Provider, req.Protocol)
	}
	var payload any
	switch req.Operation {
	case "put":
		var p struct {
			Fields []Field `json:"fields"`
		}
		if err := json.Unmarshal(req.Payload, &p); err != nil {
			return fmt.Errorf("kingo-pod cannot read the login the sandbox gave it: %w", err)
		}
		standIns, err := Put(path, p.Fields)
		if err != nil {
			return err
		}
		payload = map[string][]string{"phantoms": standIns}
	case "resolve":
		var p struct {
			Phantom string `json:"phantom"`
		}
		if err := json.Unmarshal(req.Payload, &p); err != nil {
			return err
		}
		token, err := Resolve(path, p.Phantom)
		if err != nil {
			return err
		}
		var value *string // null: kp knows no such stand-in
		if token != "" {
			value = &token
		}
		payload = map[string]*string{"value": value}
	case "refresh":
		var p struct {
			Phantom string `json:"phantom"`
		}
		if err := json.Unmarshal(req.Payload, &p); err != nil {
			return err
		}
		r, err := Refresh(ctx, path, p.Phantom, now, renew)
		if err != nil {
			return err
		}
		payload = refreshReply{Phantoms: r.StandIns, ExpiresIn: positive(r.ExpiresIn), RefreshExpiresIn: positive(r.RefreshExpiresIn), Scope: r.Scope}
	default:
		return fmt.Errorf("kingo-pod does not know the request %q of the sandbox", req.Operation)
	}
	return json.NewEncoder(out).Encode(map[string]any{"operation": req.Operation, "payload": payload})
}

// positive is n when it says something, else nil.
func positive(n int64) *int64 {
	if n <= 0 {
		return nil
	}
	return &n
}
