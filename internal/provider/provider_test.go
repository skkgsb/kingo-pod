package provider

import (
	"slices"
	"strings"
	"testing"
)

// The addresses kp had before the table (rc.22), so that the table changes
// nothing: the agents', n8n's and the checks'.
func TestBuiltinAddresses(t *testing.T) {
	for _, c := range []struct {
		p                   Provider
		claude, other, host string
	}{
		{OpenRouter, "https://openrouter.ai/api", "https://openrouter.ai/api/v1", "openrouter.ai"},
		{Anthropic, "https://api.anthropic.com", "https://api.anthropic.com/v1", "api.anthropic.com"},
	} {
		if got := c.p.Base(Messages); got != c.claude {
			t.Errorf("%s, Claude Code: %s, want %s", c.p.Kind, got, c.claude)
		}
		for _, a := range []API{Chat, Responses} {
			if got := c.p.Base(a); got != c.other {
				t.Errorf("%s, %s: %s, want %s", c.p.Kind, a, got, c.other)
			}
		}
		if got := c.p.Host(); got != c.host {
			t.Errorf("%s, host: %s, want %s", c.p.Kind, got, c.host)
		}
	}
}

func TestBuiltinsWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range Builtins() {
		switch {
		case seen[p.Kind]:
			t.Errorf("%s twice", p.Kind)
		case p.Name == "" || len(p.APIs) == 0 || p.Check == 0:
			t.Errorf("%s: %+v", p.Kind, p)
		case !strings.HasPrefix(p.Address, "https://") || strings.HasSuffix(p.Address, "/") || strings.HasSuffix(p.Address, "/v1") || p.Host() == "":
			t.Errorf("%s: the address %s", p.Kind, p.Address)
		}
		seen[p.Kind] = true
		if q, ok := Builtin(p.Kind); !ok || q.Name != p.Name {
			t.Errorf("Builtin(%s): %+v %v", p.Kind, q, ok)
		}
	}
	if Builtins()[0].Kind != "openrouter" {
		t.Error("OpenRouter is not first")
	}
	if _, ok := Builtin("naver"); ok {
		t.Error("naver is built in")
	}
	if _, ok := Builtin(""); ok {
		t.Error(`"" is built in`)
	}
}

// Claude Code takes both kinds, OpenCode and Codex only OpenRouter's, as
// before the table.
func TestForAgent(t *testing.T) {
	for agent, want := range map[string][]string{
		"claude":   {"openrouter", "anthropic"},
		"opencode": {"openrouter"},
		"codex":    {"openrouter"},
		"gemini":   nil,
		"":         nil,
	} {
		if got := ForAgent(agent); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", agent, got, want)
		}
	}
	if !slices.Equal(ForAgents(), []string{"openrouter", "anthropic"}) {
		t.Errorf("ForAgents: %v", ForAgents())
	}
}

func TestByPrefix(t *testing.T) {
	for value, want := range map[string]string{
		"sk-or-v1-0123":     "openrouter",
		"sk-ant-api03-0123": "anthropic",
		"sk-ant-oat01-0123": "",
		"sk-proj-0123":      "",
		"":                  "",
	} {
		p, ok := ByPrefix(value)
		if p.Kind != want || ok != (want != "") {
			t.Errorf("%q: %q %v, want %q", value, p.Kind, ok, want)
		}
	}
}
