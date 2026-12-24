package agent

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
)

// A model on this laptop (part L3): each agent asks it at its address
// itself, past nono's proxy, whose route stays under a name no agent
// reads and goes to no address of this laptop; the sandbox opens the
// model's port, and the tools learn it, so that no page reaches it.
func TestLocalModel(t *testing.T) {
	e := testEnv(t)
	e.ServerPort = 4096
	e.Tools = filepath.Join(e.Places.Home, "tools")
	e.DevPort = 5173
	e.Upstream, e.UpstreamCA = "http://127.0.0.1:9", "/ca.pem" // a test's fake model, which a local model never takes
	ollama, err := provider.Local("ollama", "ollama", map[string]string{
		"anthropic": "http://localhost:11434", "openai-chat": "http://localhost:11434/v1", "openai-responses": "http://localhost:11434/v1",
	})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(e.Places.Home, "practice")
	model := keys.Model{ID: "qwen3-coder:30b", Context: keys.MinLocalContext}
	build := func(agent string) Plan {
		t.Helper()
		p, err := Build(Request{Agent: agent, KeyID: "ollama", Provider: ollama, Model: model, ID: "abcdefghij", Dir: dir}, e)
		if err != nil {
			t.Fatalf("%s: %v", agent, err)
		}
		if !p.Profile.Direct || !slices.Contains(p.Profile.Ports, 11434) || !slices.Contains(p.Profile.Ports, 5173) {
			t.Errorf("%s, the profile: %+v", agent, p.Profile)
		}
		network, _ := sandbox.Profile(p.Profile)["network"].(map[string]any)
		route, _ := network["custom_credentials"].(map[string]any)["kingo_local"].(map[string]string)
		if creds, _ := network["credentials"].([]string); strings.Join(creds, " ") != "kingo_local" || route["upstream"] != provider.OpenRouter.Address || route["tls_ca"] != "" {
			t.Errorf("%s, the route: %v", agent, network)
		}
		env := strings.Join(p.Env, "\n") + "\n"
		if !strings.Contains(env, "KINGO_MODEL_PORTS=11434\n") {
			t.Errorf("%s, the model's port for the tools: %v", agent, p.Env)
		}
		return p
	}
	file := func(p Plan, agent, name string) []byte {
		return p.Files[filepath.Join(e.Places.Share, "agents", agent, "abcdefghij", name)]
	}

	// Claude Code: the server's address and a word for the key; it
	// compacts at the context, which is below what Claude Code takes as
	// its window
	p := build("claude")
	env := strings.Join(p.Env, "\n") + "\n"
	for _, want := range []string{"ANTHROPIC_BASE_URL=http://127.0.0.1:11434\n", "ANTHROPIC_AUTH_TOKEN=" + localToken + "\n", "CLAUDE_CODE_MAX_CONTEXT_TOKENS=64000\n"} {
		if !strings.Contains(env, want) {
			t.Errorf("claude: no %q in %v", want, p.Env)
		}
	}
	if s := string(file(p, "claude", "kingo-settings.json")); !strings.Contains(s, `"effortLevel": "medium"`) {
		t.Errorf("claude, the effort: %s", s)
	}
	if strings.Contains(env, "CLAUDE_CODE_AUTO_COMPACT_WINDOW") {
		t.Errorf("claude: a window below %d: %v", claudeWindowMin, p.Env)
	}

	// OpenCode: its package for the Chat Completions API at the server's
	// address, with no key, and the titles without thinking
	p = build("opencode")
	var conf struct {
		Model     string
		Providers map[string]struct {
			Package  string
			Env      []string
			Settings map[string]string
			Models   map[string]struct {
				Capabilities struct {
					Reasoning struct {
						Supported bool
						Effort    []string
					}
				}
			}
		}
	}
	if err := json.Unmarshal(file(p, "opencode", "opencode.json"), &conf); err != nil {
		t.Fatal(err)
	}
	ours := conf.Providers[openCodeNamed]
	if conf.Model != "kingo-pod/qwen3-coder:30b" || ours.Settings["baseURL"] != "http://127.0.0.1:11434/v1" || ours.Env != nil || ours.Package == "" {
		t.Errorf("opencode: %+v", conf)
	}
	if r := ours.Models["qwen3-coder:30b"].Capabilities.Reasoning; !r.Supported || !slices.Equal(r.Effort, []string{"none"}) {
		t.Errorf("opencode: the model's levels of thinking: %+v", ours.Models)
	}

	// Codex: the server's address in its config, no key, and no address of
	// nono's proxy to fetch inside the sandbox (codexArgv)
	p = build("codex")
	var codex map[string]any
	if err := toml.Unmarshal(file(p, "codex", "config.toml"), &codex); err != nil {
		t.Fatal(err)
	}
	ourCodex, _ := codex["model_providers"].(map[string]any)[codexProvider].(map[string]any)
	if ourCodex["base_url"] != "http://127.0.0.1:11434/v1" || ourCodex["env_key"] != nil || ourCodex["wire_api"] != "responses" {
		t.Errorf("codex: %v", ourCodex)
	}
	if slices.Contains(p.Argv, "--codex") {
		t.Errorf("codex asks for the address of nono's proxy: %v", p.Argv)
	}
}

// OpenCode's levels of thinking for the key's model (openCodeProvider):
// none alone at Ollama, no level at another server on this laptop, and
// what OpenCode makes up at a provider elsewhere.
func TestOpenCodeLevels(t *testing.T) {
	local := func(kind string) provider.Provider {
		p, err := provider.Local(kind, kind, map[string]string{"openai-chat": "http://localhost:1234/v1"})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct {
		prov provider.Provider
		want string
	}{
		{local(provider.OllamaKind), `{"effort":["none"],"supported":true}`},
		{local("local"), `{"supported":false}`},
		{kt(t), `null`},
	} {
		_, p := openCodeProvider(Request{Provider: c.prov, Model: keys.Model{ID: "m-1", Context: keys.MinLocalContext}})
		m, _ := p["models"].(map[string]any)["m-1"].(map[string]any)
		caps, _ := m["capabilities"].(map[string]any)
		if got, _ := json.Marshal(caps["reasoning"]); string(got) != c.want {
			t.Errorf("%s: %s, not %s", c.prov.Kind, got, c.want)
		}
	}
}

// A chosen model that holds 100000 tokens or more still gets Claude
// Code's window; one of a provider elsewhere goes on through nono's
// route by its usual name.
func TestClaudeWindowFrom(t *testing.T) {
	e := testEnv(t)
	p, err := Build(Request{Agent: "claude", KeyID: "kt-key", Provider: kt(t), Model: keys.Model{ID: "deepseek-chat", Context: claudeWindowMin}, ID: "abcdefghij", Dir: filepath.Join(e.Places.Home, "practice")}, e)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(p.Env, "\n")+"\n", "CLAUDE_CODE_AUTO_COMPACT_WINDOW=100000\n") || p.Profile.Direct {
		t.Errorf("%v %+v", p.Env, p.Profile)
	}
	network, _ := sandbox.Profile(p.Profile)["network"].(map[string]any)
	if creds, _ := network["credentials"].([]string); strings.Join(creds, " ") != "anthropic" {
		t.Errorf("the route: %v", network)
	}
}
