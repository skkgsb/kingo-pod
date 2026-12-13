package keys

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// AnthropicURL lists the models a key may use. Asking costs no tokens;
// kingo 1.4 checked Anthropic's keys so (claude_key_check, 19 Nov 2026).
var AnthropicURL = provider.Anthropic.Address + "/v1/models"

// anthropicVersion is the version of Anthropic's API that kp names when
// it asks for a list of models.
const anthropicVersion = "2023-06-01"

// ErrWorkspace means Anthropic wants to know the workspace of the key in
// each request, which Claude Code does not send (kingo 1.4: Anthropic
// answers 400 then).
var ErrWorkspace = errors.New("Anthropic wants the workspace of this key in each request. Make a key for one workspace on platform.claude.com (API keys), and put it in the place of this one")

// CheckAnthropic asks Anthropic whether it accepts a key. It shows no
// credit. The key goes only into the Authorization header of this one
// request, as nono puts it into Claude Code's.
func CheckAnthropic(ctx context.Context, client *http.Client, url, value string) error {
	resp, err := get(ctx, client, url, "Authorization", "Bearer "+value, "anthropic-version", anthropicVersion)
	if err != nil {
		return err
	}
	resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return ErrRejected
	case http.StatusBadRequest:
		return ErrWorkspace
	}
	return fmt.Errorf("Anthropic answered with the error %d", resp.StatusCode)
}
