// Package provider describes the providers of models whose keys kingo-pod
// gives the agents: where a provider's API is, which of the three APIs it
// speaks, how its keys begin and how kp asks whether a key works. kp knows
// two of them, OpenRouter and Anthropic, and the rest of kp asks this table
// instead of naming them itself (Frank, 12 Dec 2026: "allgemeiner weg,
// bitte planen"; plan "Anbieter mit Adresse", part A).
package provider

import (
	"net/url"
	"slices"
	"strings"
)

// API is a way to ask a provider's models. Each agent speaks one.
type API string

const (
	// Messages is Anthropic's Messages API (POST /v1/messages): Claude Code.
	Messages API = "anthropic"
	// Chat is OpenAI's Chat Completions API (POST /v1/chat/completions):
	// OpenCode.
	Chat API = "openai-chat"
	// Responses is OpenAI's Responses API (POST /v1/responses): Codex.
	Responses API = "openai-responses"
)

// agentAPIs: the API of each agent.
var agentAPIs = map[string]API{"claude": Messages, "opencode": Chat, "codex": Responses}

// AgentAPI is the API the agent speaks, "" for a name kp does not know.
func AgentAPI(agent string) API { return agentAPIs[agent] }

// Check is how kp asks a provider whether it accepts a key.
type Check int

const (
	// CreditCheck asks GET /v1/key, which tells the credit too
	// (OpenRouter).
	CreditCheck Check = iota + 1
	// AnthropicCheck asks GET /v1/models with Anthropic's version header,
	// which costs no tokens (kingo 1.4).
	AnthropicCheck
)

// Provider is one provider of models.
type Provider struct {
	// Kind is the kind of its keys: a project, n8n and Langflow find a key
	// by it ("openrouter").
	Kind string
	// Name is how kp names it in a sentence ("OpenRouter").
	Name string
	// Address is where its API is, before /v1: https, no slash at the end.
	Address string
	// APIs are the APIs it speaks: they say which agents can use its keys.
	APIs []API
	// Prefix is how its keys begin, "" when they do not tell.
	Prefix string
	Check  Check
}

// Speaks reports whether p speaks a.
func (p Provider) Speaks(a API) bool { return a != "" && slices.Contains(p.APIs, a) }

// Base is the address an agent that speaks a goes to, which nono's proxy
// takes on to the provider: Claude Code adds /v1/messages itself, so its
// address ends before /v1; OpenCode and Codex add only what comes after
// /v1.
func (p Provider) Base(a API) string {
	if a == Messages {
		return p.Address
	}
	return p.Address + "/v1"
}

// Host is the host of p's address, the one place n8n may send its key to
// ("openrouter.ai").
func (p Provider) Host() string {
	u, err := url.Parse(p.Address)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// The addresses of the providers kp knows.
const (
	OpenRouterAddress = "https://openrouter.ai/api"
	AnthropicAddress  = "https://api.anthropic.com"
)

// The providers kp knows. Do not change them: they are shared.
var (
	// OpenRouter speaks all three APIs (openrouter.ai/docs: /api/v1/messages,
	// /api/v1/chat/completions, /api/v1/responses), so every agent can use
	// its keys.
	OpenRouter = Provider{
		Kind: "openrouter", Name: "OpenRouter", Address: OpenRouterAddress,
		APIs: []API{Messages, Chat, Responses}, Prefix: "sk-or-", Check: CreditCheck,
	}
	// Anthropic: kp gives its API keys to Claude Code only (kingo 1.4).
	// sk-ant-api: its API keys; a login's tokens begin sk-ant- too, which
	// keys.KindOf refuses.
	Anthropic = Provider{
		Kind: "anthropic", Name: "Anthropic", Address: AnthropicAddress,
		APIs: []API{Messages}, Prefix: "sk-ant-api", Check: AnthropicCheck,
	}
)

// Builtins are the providers kp knows, OpenRouter first: a project's agents
// take its key when the student chose no other.
func Builtins() []Provider { return []Provider{OpenRouter, Anthropic} }

// Builtin is the provider kp knows of the kind.
func Builtin(kind string) (Provider, bool) {
	for _, p := range Builtins() {
		if p.Kind == kind {
			return p, true
		}
	}
	return Provider{}, false
}

// Kinds are the kinds of the providers kp knows, OpenRouter first.
func Kinds() []string {
	var out []string
	for _, p := range Builtins() {
		out = append(out, p.Kind)
	}
	return out
}

// ForAgent are the kinds of the providers kp knows whose keys the agent
// can use, OpenRouter first: Claude Code takes both, OpenCode and Codex
// only OpenRouter's.
func ForAgent(agent string) []string {
	var out []string
	for _, p := range Builtins() {
		if p.Speaks(AgentAPI(agent)) {
			out = append(out, p.Kind)
		}
	}
	return out
}

// ByPrefix is the provider kp knows whose keys begin as value does.
func ByPrefix(value string) (Provider, bool) {
	for _, p := range Builtins() {
		if p.Prefix != "" && strings.HasPrefix(value, p.Prefix) {
			return p, true
		}
	}
	return Provider{}, false
}
