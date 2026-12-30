//go:build sandbox

// A course that names its provider by the addresses of its APIs (plan
// "Anbieter mit Adresse", parts C and G), and a key of one's own at an
// address (part D): a made-up KT, which the stand-in for the model answers
// in place of its servers (KINGO_MODEL_UPSTREAM, KINGO_PROVIDER_URL). No
// real KT: there is no key for it (Frank, 12 Dec 2026), so kingo-pod is
// untested with KT itself.
package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakemodel"
)

// ktKey is the key of the provider the course names; "kingotest" in it,
// as in testKey, is what the probes look for.
const ktKey = "kt-kingotest-0123456789abcdef0123456789abcdef"

// ktModel is the course's model at KT: its own ID, without a maker in front.
const ktModel = "kt-model-1"

// ktLine is the course's line for KT, with the address of each of the
// three APIs, as a provider's docs give them.
const ktLine = `kt = { for = ["agents"], name = "KT", model = "` + ktModel + `", context = 131072, address = { anthropic = "https://api.kt.example.com/anthropic", openai-chat = "https://api.kt.example.com/v1/chat/completions", openai-responses = "https://api.kt.example.com/v1" } }`

// Each agent asks the stand-in at the path of its API, for the course's
// model, with KT's key, which nono puts into the request; OpenCode through
// its own package for the Chat Completions API. Then OpenCode with a key
// of one's own at an address, which models.toml keeps.
func TestNamedProviderInTheSandbox(t *testing.T) {
	w := newWorld(t)
	w.addNamedCourse()
	for _, run := range []struct {
		agent, path string
		args        []string
	}{
		{"kpo", "/chat/completions", strictOC},
		{"kpx", "/responses", strictCX},
		{"kpc", "/v1/messages", strict},
	} {
		notes := w.asks(run.agent, run.path, run.args, ktModel, ktKey)
		if run.agent != "kpc" {
			continue
		}
		// Claude Code has the model think at kp's level, not at its own,
		// high, which not every server takes (keys.ClaudeEffort)
		turn := false
		for _, n := range notes {
			if n.Kind != "tool call" { // not a title
				continue
			}
			if turn = true; n.Effort != keys.ClaudeEffort {
				t.Errorf("kpc asked for the effort %q, not for %s", n.Effort, keys.ClaudeEffort)
			}
		}
		if !turn {
			t.Error("kpc: no request with a tool call to see its effort in")
		}
	}
	if out, err := w.kingo(ownKey+"\n", time.Minute, "keys", "add", "my KT key", "--kind", "kt", "--address", "openai-chat=https://own.kt.example.com/v1", "--model", ownModel, "--context", "131072"); err != nil {
		t.Fatalf("keys add --address: %v\n%s", err, out)
	} else if !strings.Contains(out, "kt accepts it") {
		t.Errorf("keys add --address checked nothing:\n%s", out)
	}
	w.practice(func(p *project.Project) { p.Keys = map[string]string{"kt": "my-kt-key"} })
	w.key = ownKey
	w.asks("kpo", "/chat/completions", strictOC, ownModel, ownKey)
	// OpenCode's package for the Chat Completions API comes with OpenCode
	// (core/src/provider.ts of 2.4.3: builtins); what it downloaded, if
	// anything, shows here
	downloaded, _ := filepath.Glob(filepath.Join(w.places.Cache, "agents", "opencode", "*", "*", "node_modules", "*"))
	t.Logf("OpenCode's node_modules in its cache: %v", downloaded)
	for _, profile := range []string{"kingo-opencode-kt-ci-course-key", "kingo-codex-kt-ci-course-key", "kingo-claude-kt-ci-course-key", "kingo-opencode-my-kt-key"} {
		w.validate(profile)
	}
}

// A preset of OpenRouter's as the model of a key of one's own: kp has the
// stand-in use a tool before it keeps the preset, and each agent sends the
// preset's name as it is, with its @ and /, at the path of its API. No real
// OpenRouter: only the account that made a preset can use it.
func TestPresetInTheSandbox(t *testing.T) {
	const preset, key = "@preset/my-class", "sk-or-v1-kingotest-preset-0123456789abcdef0123456789"
	w := newWorld(t)
	out, err := w.kingo(key+"\n", time.Minute, "keys", "add", "my own", "--model", preset, "--context", "131072")
	t.Logf("keys add:\n%s", out)
	if err != nil || !strings.Contains(out, "✓ It did.") {
		t.Fatalf("keys add: %v", err)
	}
	w.practice(func(p *project.Project) { p.Keys = map[string]string{"openrouter": "my-own"} })
	w.key = key
	w.asks("kpc", "/v1/messages", strict, preset, key)
	w.asks("kpo", "/chat/completions", strictOC, preset, key)
	w.asks("kpx", "/responses", strictCX, preset, key)

	before := len(w.model.Notes())
	run, err := w.kingoRPC(nil, 15*time.Minute, "run the probe", "Yes", "kpp", "~/projects/practice", "--mode", "rpc")
	run.log(t, "kpp")
	if err != nil {
		t.Errorf("kpp: %v", err)
	}
	w.askedFor("kpp", "/chat/completions", w.model.Notes()[before:], preset, func(auth string) bool { return auth == "Bearer "+key })
}

// ownKey and ownModel: a key of one's own at an address, and its model.
const (
	ownKey   = "kt-kingotest-own-0123456789abcdef0123456789abcd"
	ownModel = "own-model-1"
)

// asks runs the agent (kpo, kpx, kpc) in the practice project with args,
// and checks that it asked the stand-in at the path of its API for the
// model, with the key. It returns the requests, as asksAt does.
func (w *world) asks(agent, path string, args []string, model, key string) []fakemodel.Note {
	w.t.Helper()
	return w.asksAt(w.model, agent, path, args, model, func(auth string) bool { return auth == "Bearer "+key })
}

// asksAt is asks of the stand-in srv, with an Authorization header that
// auth accepts. It returns the requests srv saw of this start.
func (w *world) asksAt(srv *fakemodel.Server, agent, path string, args []string, model string, auth func(string) bool) []fakemodel.Note {
	w.t.Helper()
	before := len(srv.Notes())
	out, err := w.kingo("", 15*time.Minute, append([]string{agent, "~/projects/practice"}, args...)...)
	w.t.Logf("%s:\n%s", agent, out)
	if err != nil {
		w.t.Errorf("%s failed: %v", agent, err)
		return nil
	}
	if !strings.Contains(out, fakemodel.Done) {
		w.t.Errorf("%s did not finish its turn", agent)
	}
	notes := srv.Notes()[before:]
	w.askedFor(agent, path, notes, model, auth)
	return notes
}

// askedFor checks that the agent's requests, notes, ask for the model at the
// path of its API, with an Authorization header that auth accepts.
func (w *world) askedFor(agent, path string, notes []fakemodel.Note, model string, auth func(string) bool) {
	w.t.Helper()
	asked := false
	for _, n := range notes {
		w.t.Logf("%s: the model saw %s %s model=%s auth=%.16s…", agent, n.Kind, n.Path, n.Model, n.Auth)
		if n.Model == "" { // a key check, a count of tokens
			continue
		}
		asked = true
		if n.Model != model || !strings.HasSuffix(n.Path, path) || !auth(n.Auth) {
			w.t.Errorf("%s asked for %s at %s with %.16s…, not for %s at %s with its key", agent, n.Model, n.Path, n.Auth, model, path)
		}
	}
	if !asked {
		w.t.Errorf("%s asked no model", agent)
	}
}

// addNamedCourse makes the course with KT's key (ktLine) and installs it
// (addCourse), adds the course's KT key, and gives the practice project
// that key.
func (w *world) addNamedCourse() {
	w.t.Helper()
	w.addCourse(func(src string) {
		spec := filepath.Join(src, course.SpecFile)
		data, _ := os.ReadFile(spec)
		s := strings.Replace(string(data), "\nopenrouter = { for = [\"agents\"] }\n", "\n"+ktLine+"\n", 1)
		if s == string(data) {
			w.t.Fatalf("no line for OpenRouter's key in %s:\n%s", spec, data)
		}
		os.WriteFile(spec, []byte(s), 0o644)
	})
	if out, err := w.kingo(ktKey+"\n", time.Minute, "keys", "add", "KT ci-course key", "--kind", "kt"); err != nil {
		w.t.Fatalf("keys add: %v\n%s", err, out)
	}
	w.practice(func(p *project.Project) { p.Keys = map[string]string{"kt": "kt-ci-course-key"} })
	w.key = ktKey
}
