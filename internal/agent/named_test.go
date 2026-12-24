package agent

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// kt is a provider a course names by its addresses, with all three APIs.
func kt(t *testing.T, apis ...string) provider.Provider {
	t.Helper()
	all := map[string]string{
		"anthropic":        "https://api.kt.example.com/anthropic",
		"openai-chat":      "https://api.kt.example.com/v1",
		"openai-responses": "https://api.kt.example.com/v1",
	}
	addresses := all
	if len(apis) > 0 {
		addresses = map[string]string{}
		for _, a := range apis {
			addresses[a] = all[a]
		}
	}
	p, err := provider.Named("kt", "KT", addresses)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// deepseek is the course's model at KT: its own ID, without a maker in
// front, which only a provider a course names takes.
var deepseek = keys.Model{ID: "deepseek-chat", Context: 131072}

// A key of a provider the course names: each agent goes to the address of
// its API there, through nono's route, with the course's model and its
// context (plan "Anbieter mit Adresse", part C).
func TestNamedProvider(t *testing.T) {
	e := testEnv(t)
	e.ServerPort = 4096
	dir := filepath.Join(e.Places.Home, "practice")
	build := func(agent string) Plan {
		t.Helper()
		p, err := Build(Request{Agent: agent, KeyID: "kt-ai-mba-2027-key", Provider: kt(t), Model: deepseek, ID: "abcdefghij", Dir: dir}, e)
		if err != nil {
			t.Fatalf("%s: %v", agent, err)
		}
		return p
	}
	file := func(p Plan, agent, name string) []byte {
		return p.Files[filepath.Join(e.Places.Share, "agents", agent, "abcdefghij", name)]
	}

	// Claude Code: at the address of the Messages API, with the model in
	// its settings and where to compact
	p := build("claude")
	if p.Profile.Upstream != "https://api.kt.example.com/anthropic" || p.Profile.Name != "kingo-claude-kt-ai-mba-2027-key" {
		t.Errorf("claude, the profile: %+v", p.Profile)
	}
	var settings struct {
		Env         map[string]string
		EffortLevel string
	}
	if err := json.Unmarshal(file(p, "claude", "kingo-settings.json"), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.EffortLevel != "medium" {
		t.Errorf("claude, the effort: %q", settings.EffortLevel)
	}
	if settings.Env["ANTHROPIC_MODEL"] != "deepseek-chat" || settings.Env["CLAUDE_CODE_SUBAGENT_MODEL"] != "deepseek-chat" {
		t.Errorf("claude, the model: %v", settings.Env)
	}
	if !strings.Contains(strings.Join(p.Env, "\n"), "CLAUDE_CODE_MAX_CONTEXT_TOKENS=131072\n") {
		t.Errorf("claude, the context: %v", p.Env)
	}

	// OpenCode: a provider of its own package for the Chat Completions API,
	// under kp's name, the only one it may use
	p = build("opencode")
	if p.Profile.Upstream != "https://api.kt.example.com/v1" {
		t.Errorf("opencode, the profile: %+v", p.Profile)
	}
	var conf struct {
		Model     string
		Agents    map[string]map[string]string
		Providers map[string]struct {
			Name     string
			Package  string
			Env      []string
			Settings map[string]string
			Models   map[string]struct{ Limit struct{ Context int } }
		}
		Policies []map[string]string
	}
	if err := json.Unmarshal(file(p, "opencode", "opencode.json"), &conf); err != nil {
		t.Fatal(err)
	}
	ours, ok := conf.Providers["kingo-pod"]
	switch {
	case conf.Model != "kingo-pod/deepseek-chat" || conf.Agents["title"]["model"] != "kingo-pod/deepseek-chat":
		t.Errorf("opencode, the model: %+v", conf)
	case !ok || len(conf.Providers) != 1 || ours.Name != "KT" || ours.Package != "@opencode/ai/providers/openai-compatible":
		t.Errorf("opencode, the provider: %+v", conf.Providers)
	case strings.Join(ours.Env, " ") != "OPENROUTER_API_KEY" || ours.Settings["baseURL"] != "{env:OPENROUTER_BASE_URL}":
		t.Errorf("opencode, the key and the address: %+v", ours)
	case ours.Models["deepseek-chat"].Limit.Context != 131072:
		t.Errorf("opencode, the context: %+v", ours.Models)
	case len(conf.Policies) != 2 || conf.Policies[1]["resource"] != "kingo-pod" || conf.Policies[1]["effect"] != "allow":
		t.Errorf("opencode, the policies: %v", conf.Policies)
	}

	// Codex: kp's provider, named after KT, at the address of the
	// Responses API
	p = build("codex")
	if p.Profile.Upstream != "https://api.kt.example.com/v1" {
		t.Errorf("codex, the profile: %+v", p.Profile)
	}
	var codex map[string]any
	if err := toml.Unmarshal(file(p, "codex", "config.toml"), &codex); err != nil {
		t.Fatal(err)
	}
	ourCodex, _ := codex["model_providers"].(map[string]any)[codexProvider].(map[string]any)
	if codex["model"] != "deepseek-chat" || codex["model_context_window"] != int64(131072) || ourCodex["name"] != "KT" || ourCodex["wire_api"] != "responses" {
		t.Errorf("codex: %v", codex)
	}
}

// What a provider the course names does not have, kp does not make up:
// an agent whose API it does not offer, a model it would need to look up,
// a model whose ID would break the agents' files.
func TestNamedProviderRefuses(t *testing.T) {
	e := testEnv(t)
	e.ServerPort = 4096
	ollama, err := provider.Local("ollama", "ollama", map[string]string{"openai-chat": "http://localhost:11434/v1"})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		r    Request
		want string
	}{
		{Request{Agent: "codex", Provider: kt(t, "anthropic", "openai-chat"), Model: deepseek}, "Codex needs OpenAI's Responses API, which KT does not offer"},
		{Request{Agent: "claude", Provider: kt(t, "openai-chat"), Model: deepseek}, "Claude Code needs Anthropic's Messages API, which KT does not offer"},
		{Request{Agent: "opencode", Provider: kt(t)}, "kingo-pod knows no model of KT for the agents"},
		{Request{Agent: "opencode", Provider: kt(t), Model: keys.Model{ID: "deep seek", Context: 131072}}, "is not the ID of a model"},
		{Request{Agent: "opencode", Provider: kt(t), Model: keys.Model{ID: "deepseek-chat", Context: 8192}}, "must be between"},
		// the same model ID with an OpenRouter key: there it needs a maker
		{Request{Agent: "claude", Provider: provider.OpenRouter, Model: deepseek}, "openrouter.ai/models"},
		// a model on this laptop: the APIs its server offers, and from
		// keys.MinLocalContext
		{Request{Agent: "claude", Provider: ollama, Model: keys.Model{ID: "qwen3", Context: keys.MinLocalContext}}, "Claude Code needs Anthropic's Messages API, which ollama does not offer"},
		{Request{Agent: "opencode", Provider: ollama, Model: keys.Model{ID: "qwen3", Context: 32768}}, "must be between"},
	} {
		c.r.KeyID, c.r.ID = "kt-key", "abcdefghij"
		if _, err := Build(c.r, e); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s with %s: %v, want %q", c.r.Agent, c.r.Provider.Name, err, c.want)
		}
	}
}
