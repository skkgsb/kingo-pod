// Package provider describes the providers of models whose keys kingo-pod
// gives the agents: where a provider's APIs are, which of the three APIs it
// speaks, how its keys begin and how kp asks whether a key works. kp knows
// two of them, OpenRouter and Anthropic, and the rest of kp asks this table
// instead of naming them itself (Frank, 12 Dec 2026: "allgemeiner weg,
// bitte planen"; plan "Anbieter mit Adresse", part A). A course names
// any other by the address of each API it offers (part B; Frank, 13 Dec
// 2026: "Je API eine"), and a student a model server on this laptop, such
// as Ollama (Local; plan "Modelle auf dem eigenen Laptop", part L1).
package provider

import (
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// API is a way to ask a provider's models. Each agent speaks one; pi
// two (APIFor).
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

// APIs are the APIs kp knows, in the order it names them.
var APIs = []API{Messages, Chat, Responses}

// agentAPIs: the APIs of each agent, the one it takes first first. pi
// speaks Chat, as OpenCode does, and Messages with a provider that offers
// no Chat, such as Anthropic (part W).
var agentAPIs = map[string][]API{"claude": {Messages}, "opencode": {Chat}, "codex": {Responses}, "pi": {Chat, Messages}}

// AgentAPI is the API the agent speaks first, "" for a name kp does not
// know: the one a sentence names when a provider offers none of them.
func AgentAPI(agent string) API {
	if apis := agentAPIs[agent]; len(apis) > 0 {
		return apis[0]
	}
	return ""
}

// AgentAPITitles names the agent's APIs in a sentence: "OpenAI's Chat
// Completions API or Anthropic's Messages API".
func AgentAPITitles(agent string) string {
	var out []string
	for _, a := range agentAPIs[agent] {
		out = append(out, a.Title())
	}
	return strings.Join(out, " or ")
}

// APIFor is the API the agent speaks with p: the first of the agent's that
// p speaks, "" for none.
func (p Provider) APIFor(agent string) API {
	for _, a := range agentAPIs[agent] {
		if p.Speaks(a) {
			return a
		}
	}
	return ""
}

// AgentSpeaks reports whether the agent speaks a: pi speaks Chat and
// Messages.
func AgentSpeaks(agent string, a API) bool { return slices.Contains(agentAPIs[agent], a) }

// agentNames: the name of the agent that speaks each API.
var agentNames = map[API]string{Messages: "Claude Code", Chat: "OpenCode", Responses: "Codex"}

// Agent is the name of the agent that speaks a: "Claude Code".
func (a API) Agent() string { return agentNames[a] }

// apiTitles: how kp names each API in a sentence.
var apiTitles = map[API]string{Messages: "Anthropic's Messages API", Chat: "OpenAI's Chat Completions API", Responses: "OpenAI's Responses API"}

// Title is how kp names a in a sentence: "OpenAI's Responses API".
func (a API) Title() string { return apiTitles[a] }

// known names the APIs kp knows, with their agents, for a sentence:
// "anthropic (Claude Code), openai-chat (OpenCode) and openai-responses
// (Codex)".
func known() string {
	var names []string
	for _, a := range APIs {
		names = append(names, fmt.Sprintf("%s (%s)", a, a.Agent()))
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// Check is how kp asks a provider whether it accepts a key.
type Check int

const (
	// CreditCheck asks GET /v1/key, which tells the credit too
	// (OpenRouter).
	CreditCheck Check = iota + 1
	// AnthropicCheck asks GET /v1/models with Anthropic's version header,
	// which costs no tokens (kingo 1.4).
	AnthropicCheck
	// ModelsCheck asks the list of models of a provider that a course or a
	// student names (ModelsURL), which costs no tokens either: a list
	// means it accepts the key, 401 that it does not, anything else tells
	// nothing (plan "Anbieter mit Adresse", part D; keys.CheckModels).
	ModelsCheck
)

// Provider is one provider of models.
type Provider struct {
	// Kind is the kind of its keys: a project, n8n and Langflow find a key
	// by it ("openrouter").
	Kind string
	// Name is how kp names it in a sentence ("OpenRouter").
	Name string
	// Address is where the API of a provider kp knows is, before /v1, and
	// its check: https, no slash at the end; its Bases come from it
	// (builtin). "" for one a course names.
	Address string
	// Bases are the addresses of the APIs kp asks it in, each as an agent
	// that speaks the API takes it (Base): they say which agents can use
	// its keys.
	Bases map[API]string
	// Prefix is how its keys begin, "" when they do not tell.
	Prefix string
	Check  Check
	// Local: its server is on this laptop and takes no key (Local).
	Local bool
}

// Named reports whether p is a provider that a course or a student names
// by the addresses of its APIs, not one kp knows; a Local one too, which
// the agents reach in another way (part L3).
func (p Provider) Named() bool { return p.Kind != "" && p.Address == "" }

// Speaks reports whether p speaks a.
func (p Provider) Speaks(a API) bool { _, ok := p.Bases[a]; return ok }

// ForAgents reports whether one agent or another can use p's keys.
func (p Provider) ForAgents() bool {
	return slices.ContainsFunc(APIs, func(a API) bool { return p.Speaks(a) && a.Agent() != "" })
}

// Base is the address an agent that speaks a goes to, which nono's proxy
// takes on to the provider: Claude Code adds /v1/messages to it itself,
// OpenCode /chat/completions and Codex /responses.
func (p Provider) Base(a API) string { return p.Bases[a] }

// HostOf is the server of p's API a ("api.deepseek.com"), "" when p does
// not speak it: the one place n8n may send a key to that it sends there.
func (p Provider) HostOf(a API) string {
	u, err := url.Parse(p.Bases[a])
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// Hosts are the servers of p's APIs, each once, in the order of APIs.
func (p Provider) Hosts() []string {
	var out []string
	for _, a := range APIs {
		if h := p.HostOf(a); h != "" && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}

// Host is the server of p's first API: for a provider kp knows, the one
// place n8n may send its key to ("openrouter.ai").
func (p Provider) Host() string {
	if h := p.Hosts(); len(h) > 0 {
		return h[0]
	}
	return ""
}

// builtin is p, a provider kp knows, with the bases of the APIs it speaks
// at its address: Claude Code's ends before /v1, as Claude Code adds
// /v1/messages; OpenCode's and Codex's end in /v1.
func builtin(p Provider, apis ...API) Provider {
	p.Bases = map[API]string{}
	for _, a := range apis {
		p.Bases[a] = p.Address
		if a != Messages {
			p.Bases[a] += "/v1"
		}
	}
	return p
}

// The providers kp knows. Do not change them: they are shared.
var (
	// OpenRouter speaks all three APIs (openrouter.ai/docs: /api/v1/messages,
	// /api/v1/chat/completions, /api/v1/responses), so every agent can use
	// its keys.
	OpenRouter = builtin(Provider{
		Kind: "openrouter", Name: "OpenRouter", Address: "https://openrouter.ai/api",
		Prefix: "sk-or-", Check: CreditCheck,
	}, Messages, Chat, Responses)
	// Anthropic: kp gives its API keys to the agents that speak its
	// Messages API, Claude Code (kingo 1.4) and pi (part W).
	// sk-ant-api: its API keys; a login's tokens begin sk-ant- too, which
	// keys.KindOf refuses.
	Anthropic = builtin(Provider{
		Kind: "anthropic", Name: "Anthropic", Address: "https://api.anthropic.com",
		Prefix: "sk-ant-api", Check: AnthropicCheck,
	}, Messages)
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

// ForAgents are the kinds of the providers kp knows whose keys one agent
// or another can use, OpenRouter first.
func ForAgents() []string {
	var out []string
	for _, p := range Builtins() {
		if p.ForAgents() {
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

// ends are what an agent adds to the base of each API itself, which an
// address copied from a provider's docs may end in: kp takes it off, as
// kingo 1.x did /v1 and /v1/messages for Claude Code. The first is the
// path of the agent's requests (Path).
var ends = map[API][]string{
	Messages:  {"/v1/messages", "/v1"},
	Chat:      {"/chat/completions"},
	Responses: {"/responses"},
}

// Path is what the agent of a adds to its base for its requests:
// /v1/messages, /chat/completions, /responses.
func (a API) Path() string { return ends[a][0] }

// Named is the provider of the key kind that a course or a student names:
// its name, and the address of each API it offers, by the API's name, as
// the provider's docs give it; CleanBase takes off what the agent adds.
// An *AddressError says which address kp does not take.
func Named(kind, name string, addresses map[string]string) (Provider, error) {
	return named(kind, name, addresses, CheckBase)
}

// OllamaKind is the kind of a model in Ollama on this laptop, which kp
// knows by its answer (keys.AskOllama) and whose APIs it knows (cli).
const OllamaKind = "ollama"

// Local is a model server on this laptop that a student names, such as
// Ollama, LM Studio or llama.cpp: its name, and the address of each API it
// offers, as Named takes them, but each at http://localhost or
// http://127.0.0.1 and a port (CheckLocalBase). It takes no key, so the agents
// need no proxy to reach it: the sandbox opens its ports (Ports) as it
// opens the course's apps', and the agents go there themselves (Frank,
// 12 Dec 2026: "warum kann man nicht direkt den port ansteuern?"; 13 Dec:
// any server on localhost). Its bases name 127.0.0.1, where Ollama
// listens, as the apps' addresses do: a Mac may take localhost for ::1.
func Local(kind, name string, addresses map[string]string) (Provider, error) {
	p, err := named(kind, name, addresses, CheckLocalBase)
	p.Local, p.Check = true, 0 // no key to check; kp asks its list of models itself (cli, checkLocal)
	return p, err
}

// named is the provider of Named and Local, whose addresses check takes.
func named(kind, name string, addresses map[string]string, check func(string) error) (Provider, error) {
	p := Provider{Kind: kind, Name: name, Bases: map[API]string{}, Check: ModelsCheck}
	for _, api := range slices.Sorted(maps.Keys(addresses)) {
		a := API(api)
		switch err := check(addresses[api]); {
		case !slices.Contains(APIs, a):
			return p, &AddressError{api, fmt.Errorf("kingo-pod knows no API %s. It knows %s", api, known())}
		case err != nil:
			return p, &AddressError{api, err}
		}
		base := CleanBase(a, addresses[api])
		if rest, ok := strings.CutPrefix(base, "http://localhost:"); ok {
			base = "http://127.0.0.1:" + rest // only Local's: CheckBase takes https
		}
		p.Bases[a] = base
	}
	return p, nil
}

// Ports are the ports of p's APIs on this laptop, each once, from the
// smallest: those the sandbox opens for a Local provider; none for
// another, which the agents reach through nono's proxy.
func (p Provider) Ports() []int {
	if !p.Local {
		return nil
	}
	var out []int
	for _, base := range p.Bases {
		if u, err := url.Parse(base); err == nil {
			if n, ok := LaptopPort(u.Port()); ok {
				out = append(out, n)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// ModelsURL is where kp asks p for its list of models, with the key
// (ModelsCheck): GET /models at the base of OpenAI's APIs, as OpenAI's
// own clients ask it there; else GET /v1/models at the base of
// Anthropic's, as Anthropic's API lists them. "" for none.
func (p Provider) ModelsURL() string {
	for _, a := range []API{Chat, Responses, Messages} {
		if p.Speaks(a) {
			return a.List(p.Base(a))
		}
	}
	return ""
}

// List is where a server with the API at base lists its models, for an
// agent that speaks a.
func (a API) List(base string) string {
	if a == Messages {
		return base + "/v1/models"
	}
	return base + "/models"
}

// secondLevel are the parts of a server's name before a country's ending
// that are no name of their own: api.example.co.kr is example's.
var secondLevel = []string{"ac", "co", "com", "edu", "go", "gov", "ne", "net", "or", "org"}

// KindOf is the kind kp gives the keys of a provider by the server of its
// APIs (Host): the name before the server's ending, so api.deepseek.com
// is deepseek's and api.tokenfactory.kt.com kt's; "" when there is none.
func KindOf(host string) string {
	labels := strings.Split(strings.ToLower(host), ".")
	if len(labels) < 2 {
		return ""
	}
	kind := labels[len(labels)-2]
	if len(labels) >= 3 && slices.Contains(secondLevel, kind) {
		kind = labels[len(labels)-3]
	}
	return kind
}

// AddressError: kp does not take the address for the API.
type AddressError struct {
	API string
	Err error
}

func (e *AddressError) Error() string { return "the address for " + e.API + ": " + e.Err.Error() }

// CleanBase is address as the base of a: its scheme and server in small
// letters, as DNS reads them, so that one server is written one way (n8n's
// allowed domain, a course update's new address); without a slash at the
// end; and without what the agent adds itself (ends).
func CleanBase(a API, address string) string {
	if i := strings.Index(address, "://"); i >= 0 {
		end := len(address)
		if j := strings.IndexByte(address[i+3:], '/'); j >= 0 {
			end = i + 3 + j
		}
		address = strings.ToLower(address[:end]) + address[end:]
	}
	address = strings.TrimRight(address, "/")
	for _, e := range ends[a] {
		if base, ok := strings.CutSuffix(address, e); ok {
			return strings.TrimRight(base, "/")
		}
	}
	return address
}

// Guesses are the bases where a provider may offer each API whose docs the
// student gave one address of, the likeliest first; kp asks at each
// whether it is there (keys.Offers). All are on the student's server, so
// their key goes nowhere else. OpenAI's APIs and Anthropic's lie side by
// side at vLLM, SGLang, LiteLLM and OpenRouter (/v1/chat/completions,
// /v1/messages); DeepSeek and Moonshot have Anthropic's under /anthropic.
func Guesses(address string) map[API][]string {
	root := strings.TrimRight(address, "/")
	for _, end := range []string{"/models", "/v1/messages", "/chat/completions", "/responses"} {
		if cut, ok := strings.CutSuffix(root, end); ok {
			root = strings.TrimRight(cut, "/")
			break
		}
	}
	bare, v1 := strings.CutSuffix(root, "/v1")
	above, anthropic := strings.CutSuffix(bare, "/anthropic")
	openai := []string{bare, bare + "/v1"}
	if v1 { // as the student gave it
		slices.Reverse(openai)
	}
	messages := []string{bare, bare + "/anthropic"}
	if anthropic {
		messages, openai = []string{bare}, []string{above + "/v1", above}
	}
	return map[API][]string{Messages: messages, Chat: openai, Responses: openai}
}

// GuessLists are where a provider may list its models, by one address of
// its docs: beside each guess of OpenAI's APIs, then of Anthropic's, as
// ModelsURL has them.
func GuessLists(address string) []string {
	var out []string
	at := Guesses(address)
	for _, a := range []API{Chat, Messages} {
		for _, base := range at[a] {
			if u := a.List(base); !slices.Contains(out, u) {
				out = append(out, u)
			}
		}
	}
	return out
}

// CheckBase says whether address can be the address of an API of a
// provider that a course or a student names: https; a server by its name,
// with a dot and a last part of letters, so no number such as 127.0.0.1
// and no name of the local network (Frank, 12 Dec 2026: "Später, eigener
// Teil": a route to the laptop would open its services to the agents; a
// model on this laptop goes by Local instead); and the characters
// checkChars takes. A name that the network leads to the laptop is not
// caught: a course is signed by its teacher, and a student's own address
// is their own.
func CheckBase(address string) error {
	if err := checkChars(address); err != nil {
		return err
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Opaque != "" {
		return fmt.Errorf("%q is not an address kingo-pod takes. It takes an https address, such as https://api.example.com/v1", address)
	}
	return checkHost(u.Hostname())
}

// CheckLocalBase says whether address can be the address of an API of a
// model server on this laptop (Local): http, the server localhost or
// 127.0.0.1, a port LaptopPort takes, and the characters checkChars
// takes. A server in the local network stays out: its port is not on this
// laptop, so a hole in the sandbox would not reach it. Which program
// answers at the port, kp asks before each start (part L3).
func CheckLocalBase(address string) error {
	if err := checkChars(address); err != nil {
		return err
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "http" || u.Opaque != "" || !OnLaptop(address) {
		return fmt.Errorf("%q is not an address on this laptop that kingo-pod takes. It takes http://localhost and a port, such as http://localhost:11434 for Ollama", address)
	}
	if _, ok := LaptopPort(u.Port()); !ok {
		return fmt.Errorf("the address %s names no port from 1024 to 65535. A model server on this laptop listens at one, such as 11434 for Ollama", address)
	}
	return nil
}

// OnLaptop reports whether address names this laptop as CheckLocalBase
// takes it, localhost or 127.0.0.1, whatever else may be wrong with it:
// kp checks such an address as one of a model server here
// (CheckLocalBase), not as one elsewhere (CheckBase), and says what is
// wrong with it for a server here.
func OnLaptop(address string) bool {
	u, err := url.Parse(address)
	return err == nil && slices.Contains([]string{"localhost", "127.0.0.1"}, strings.ToLower(u.Hostname()))
}

// LaptopPort is s as a port on this laptop that the sandbox may open for
// a program the student runs (a model server, a dev server): from 1024 to
// 65535, as the system's own services listen below (a web server, the
// printer's), written without a 0 in front.
func LaptopPort(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	return n, err == nil && n >= 1024 && n <= 65535 && strconv.Itoa(n) == s
}

// checkChars says whether address is short enough and holds only
// characters that are safe in JSON, TOML and a command line, where the
// address goes: so no name before an @ (https://a.edu@b.com goes to
// b.com), no ?, no # and no %.
func checkChars(address string) error {
	switch {
	case len(address) > 200:
		return fmt.Errorf("the address %s is longer than 200 characters", address)
	case strings.ContainsFunc(address, func(r rune) bool { return !safe(r) }):
		return fmt.Errorf("the address %q holds a character that kingo-pod does not take in an address. It takes letters, digits and - . _ ~ / :", address)
	}
	return nil
}

// safe is a character CheckBase takes: no @, %, quote, space or sign that
// a shell or JSON reads.
func safe(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~/:", r)
}

// localNames are names of servers on the laptop or in a local network:
// localhost (RFC 6761), mDNS's .local, home.arpa (RFC 8375), ICANN's
// .internal, and the usual names of a home or office network.
var localNames = []string{"localhost", "local", "home.arpa", "internal", "lan", "home", "corp", "intranet"}

// checkHost says whether host can be the server of a provider (CheckBase).
func checkHost(host string) error {
	host = strings.ToLower(host)
	labels := strings.Split(host, ".")
	last := labels[len(labels)-1]
	switch {
	case len(labels) < 2 || slices.Contains(labels, "") || strings.ContainsFunc(last, func(r rune) bool { return r < 'a' || r > 'z' }) || len(last) < 2:
		return fmt.Errorf("the server %s is no name such as api.example.com. kingo-pod takes a server by its name, which ends in letters, not by a number or a name of the local network", host)
	case slices.ContainsFunc(localNames, func(n string) bool { return host == n || strings.HasSuffix(host, "."+n) }):
		return fmt.Errorf("the server %s is on this laptop or in the local network. kingo-pod does not take such an address yet: a way there would open the laptop's services to the agents", host)
	}
	return nil
}
