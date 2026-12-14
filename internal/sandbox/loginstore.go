package sandbox

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
)

// The names of the Claude login in the profile (Profile, Way Login) and in
// nono's store, where they mark the tokens of this login: nono lets a token
// be used by "oauth.<provider>" at the token endpoint and by
// "proxy.<route>" (with "_<n>" when the provider has more than one api_host)
// on the way to the model (nono 0.83: proxy_runtime.rs, as in 0.82).
const (
	ClaudeProvider = "claude_code"
	ClaudeRoute    = "claude_code_oauth"
)

// The token endpoint of the Claude login, which the profile names to nono
// and where kp's store of the login renews it (internal/login).
const (
	ClaudeTokenHost = "https://platform.claude.com"
	ClaudeTokenPath = "/v1/oauth/token"
)

// AccessField and RefreshField are the fields of the token endpoint's
// answer that hold Claude's tokens.
const (
	AccessField  = "access_token"
	RefreshField = "refresh_token"
)

// AccessHead is how the stand-in for Claude's access token begins, as
// Claude Code expects of a login token.
const AccessHead = "sk-ant-oat01-"

// TokenField is a field of the token endpoint's answer that holds a token,
// with the "format" of its stand-in: "" for nono's own, nono_ and 64 hex
// digits.
type TokenField struct{ Path, Format string }

// ClaudeFields are the profile's response_fields of the Claude login, and
// the stand-ins kp's store of the login makes must fit them: nono takes
// only one of the shape it would make itself, 64 hex digits after the
// beginning of the format (nono 0.83: command_store.rs,
// valid_visible_phantom).
var ClaudeFields = []TokenField{{AccessField, AccessHead + "{}"}, {RefreshField, ""}}

// What the profile's entry in credential_capture gives kp's store of the
// login, kp login store (part M).
//
// LoginCapture is the entry's name; the provider's "store" names it as
// cmd://kingo_login.
//
// LoginTimeoutSeconds: nono kills the command after timeout_secs, 5 if the
// profile says nothing (nono 0.83: oauth_store.rs). A renewal waits for
// Anthropic, and maybe for another session first. Killed after Anthropic
// answered but before kp wrote the answer down, kp would keep a refresh
// token that Anthropic took back, so kp ends 5 seconds earlier
// (login.Deadline).
//
// LoginCacheSeconds: nono keeps a real token for cache_ttl_secs, 900 if the
// profile says nothing, and forgets it only in the nono that renewed. The
// other sessions' nono would send the old access token for up to 15
// minutes after a renewal; with 60 seconds they ask kp again soon.
const (
	LoginCapture        = "kingo_login"
	LoginTimeoutSeconds = 20
	LoginCacheSeconds   = 60
)

// LoginStore is the file where nono keeps the real tokens of every login it
// captured, as plain text, readable by the owner only, for 90 days:
// $XDG_STATE_HOME/nono/oauth-capture/providers.json, else under
// ~/.local/state, on a Mac too (nono 0.83: state_paths.rs, proxy_runtime.rs).
// nono itself has no command to forget them. kingo starts nono with the
// student's XDG_STATE_HOME (agent.environment keeps it). Since part M2 kp
// keeps the Claude login itself (internal/login), and nono leaves this
// file alone in kp's sandboxes; a login of kp 2.0.0-rc.25 and before
// still lies there, until Claude Code's next start with the login moves it
// into kp's file (part M3).
func LoginStore(getenv func(string) string, home string) string {
	base := getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(base) {
		base = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(base, "nono", "oauth-capture", "providers.json")
}

// LoginToken is a real token in nono's store, and when nono captured it,
// in seconds since 1970.
type LoginToken struct {
	Real    string `json:"real"`
	Created int64  `json:"created_at_secs"`
}

// LoginTokens gives the real tokens in nono's store at path that provider
// or route may use, by their stand-ins. nono keeps them for 90 days, also
// after Claude Code's own /logout emptied its stand-ins (code review of
// 6o), so kp login looks here too.
func LoginTokens(path, provider, route string) (map[string]LoginToken, error) {
	_, _, theirs, err := readStore(path, provider, route)
	return theirs, err
}

// ForgetLogin deletes from nono's store at path every token that provider or
// route may use, and reports how many it deleted. The tokens of other logins
// stay as they are, also the fields kingo does not know. No file: nothing to
// do. A store of another format than nono 0.83's (version 1) is an error,
// and ForgetLogin changes nothing then.
//
// nono reads the file when a sandbox starts and writes all it holds when it
// captures a token. A sandbox of kp 2.0.0-rc.25 and before that runs now
// would write the tokens back; kp's own since part M2 do not touch the
// file.
func ForgetLogin(path, provider, route string) (int, error) {
	store, tokens, theirs, err := readStore(path, provider, route)
	if err != nil || len(theirs) == 0 {
		return 0, err
	}
	for stand := range theirs {
		delete(tokens, stand)
	}
	if store["tokens"], err = json.Marshal(tokens); err != nil {
		return 0, err
	}
	out, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return 0, err
	}
	// as nono writes it: whole, in one step, for the owner only
	if err := fsx.WriteFile(path, append(out, '\n'), 0o600, 0o700); err != nil {
		return 0, fmt.Errorf("kingo-pod could not write the sandbox's file of logins, %s: %w", path, err)
	}
	return len(theirs), nil
}

// readStore reads nono's store at path: the whole of it, its tokens, and
// the real tokens that provider or route may use, by their stand-ins. No
// file, or an empty one, as nono reads it (persist.rs): all empty.
func readStore(path, provider, route string) (store, tokens map[string]json.RawMessage, theirs map[string]LoginToken, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(data) == 0 {
		return nil, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, err
	}
	bad := func(err error) error {
		return fmt.Errorf("kingo-pod cannot read the sandbox's file of logins, %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &store); err != nil {
		return nil, nil, nil, bad(err)
	}
	var version int
	if err := json.Unmarshal(store["version"], &version); err != nil || version != 1 {
		return nil, nil, nil, fmt.Errorf("the sandbox's file of logins, %s, has a format kingo-pod does not know (version %s)", path, store["version"])
	}
	if raw, ok := store["tokens"]; ok {
		if err := json.Unmarshal(raw, &tokens); err != nil {
			return nil, nil, nil, bad(err)
		}
	}
	theirs = map[string]LoginToken{}
	for stand, raw := range tokens {
		var t struct {
			LoginToken
			Consumers []string `json:"admitted_consumers"`
		}
		if err := json.Unmarshal(raw, &t); err != nil {
			return nil, nil, nil, bad(err)
		}
		if slices.ContainsFunc(t.Consumers, func(c string) bool { return usedBy(c, provider, route) }) {
			theirs[stand] = t.LoginToken
		}
	}
	return store, tokens, theirs, nil
}

// usedBy reports whether consumer, a name in nono's store, is provider's at
// the token endpoint or route's (route_<n>) on the way to the model.
func usedBy(consumer, provider, route string) bool {
	if consumer == "oauth."+provider || consumer == "proxy."+route {
		return true
	}
	n, ok := strings.CutPrefix(consumer, "proxy."+route+"_")
	_, err := strconv.ParseUint(n, 10, 64)
	return ok && err == nil
}
