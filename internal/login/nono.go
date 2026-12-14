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

// Deadline is how long one start of kp login store may take, waiting for
// the file and for Anthropic together: 5 seconds less than nono gives it
// (sandbox.LoginTimeoutSeconds).
const Deadline = (sandbox.LoginTimeoutSeconds - 5) * time.Second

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
	Protocol       string `json:"protocol"`
	CredentialName string `json:"credential_name"`
	Provider       string `json:"provider"`
	Operation      string `json:"operation"`
	Payload        struct {
		Fields  []Field `json:"fields"`  // put
		Phantom string  `json:"phantom"` // resolve, refresh
	} `json:"payload"`
}

// Serve answers one request of nono, read from in, on out. nono starts kp
// login store for each request, with nothing in its environment but HOME
// and without a terminal, and takes a failure (an exit code other than 0)
// without kp's words (nono 0.83: proxy_runtime/oauth_store.rs). path is
// the file of the login, now the clock. Serve ends within Deadline.
func Serve(ctx context.Context, in io.Reader, out io.Writer, path string, now func() time.Time, renew Renewer) error {
	ctx, cancel := context.WithTimeout(ctx, Deadline)
	defer cancel()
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
	if req.Protocol != protocol || req.CredentialName != sandbox.LoginCapture || req.Provider != sandbox.ClaudeProvider {
		return fmt.Errorf("kingo-pod keeps only the Claude login of its own sandbox, not %q of %q (%s)", req.CredentialName, req.Provider, req.Protocol)
	}
	var payload any
	switch req.Operation {
	case "put":
		standIns, err := Put(ctx, path, req.Payload.Fields)
		if err != nil {
			return err
		}
		payload = map[string][]string{"phantoms": standIns}
	case "resolve":
		token, err := Resolve(path, req.Payload.Phantom)
		if err != nil {
			return err
		}
		var value *string // null: kp knows no such stand-in
		if token != "" {
			value = &token
		}
		payload = map[string]*string{"value": value}
	case "refresh":
		if payload, err = Refresh(ctx, path, req.Payload.Phantom, now, renew); err != nil {
			return err
		}
	default:
		return fmt.Errorf("kingo-pod does not know the request %q of the sandbox", req.Operation)
	}
	return json.NewEncoder(out).Encode(map[string]any{"operation": req.Operation, "payload": payload})
}
