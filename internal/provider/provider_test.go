package provider

import (
	"errors"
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
		{Anthropic, "https://api.anthropic.com", "", "api.anthropic.com"}, // Claude Code only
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
		case p.Name == "" || len(p.Bases) == 0 || p.Check == 0:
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
		var got []string
		for _, p := range Builtins() {
			if p.Speaks(AgentAPI(agent)) {
				got = append(got, p.Kind)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", agent, got, want)
		}
		if a := AgentAPI(agent); a != "" && !AgentSpeaks(agent, a) {
			t.Errorf("%q does not speak its own %s", agent, a)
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

// An address copied from a provider's docs loses what the agent adds
// itself, and a slash at the end.
func TestCleanBase(t *testing.T) {
	for _, c := range []struct {
		api           API
		address, want string
	}{
		{Messages, "https://api.deepseek.com/anthropic", "https://api.deepseek.com/anthropic"},
		{Messages, "https://api.deepseek.com/anthropic/", "https://api.deepseek.com/anthropic"},
		{Messages, "https://gw.example.com/v1", "https://gw.example.com"},
		{Messages, "https://gw.example.com/v1/messages", "https://gw.example.com"},
		{Chat, "https://api.deepseek.com/v1", "https://api.deepseek.com/v1"},
		{Chat, "https://api.z.ai/api/paas/v4/chat/completions", "https://api.z.ai/api/paas/v4"},
		{Chat, "https://api.example.com/v1/", "https://api.example.com/v1"},
		{Responses, "https://api.example.com/v1/responses", "https://api.example.com/v1"},
		{Responses, "https://api.example.com/v1/chat/completions", "https://api.example.com/v1/chat/completions"},
		// the server in small letters, the path as written (part E)
		{Chat, "HTTPS://API.Example.com/V1/chat/completions", "https://api.example.com/V1"},
		{Chat, "https://API.Example.com", "https://api.example.com"},
	} {
		if got := CleanBase(c.api, c.address); got != c.want {
			t.Errorf("%s %s: %s, want %s", c.api, c.address, got, c.want)
		}
	}
}

// A provider a course names: its bases cleaned, its servers, which agents
// can use it; an address kp does not take names its API.
func TestNamed(t *testing.T) {
	p, err := Named("kt", "KT", map[string]string{
		"anthropic":   "https://api.kt.example.com/anthropic/",
		"openai-chat": "https://chat.kt.example.com/v1/chat/completions",
	})
	if err != nil || p.Kind != "kt" || p.Name != "KT" || p.Address != "" || p.Speaks(Responses) || !p.ForAgents() ||
		p.Base(Messages) != "https://api.kt.example.com/anthropic" || p.Base(Chat) != "https://chat.kt.example.com/v1" ||
		!slices.Equal(p.Hosts(), []string{"api.kt.example.com", "chat.kt.example.com"}) || p.Host() != "api.kt.example.com" {
		t.Errorf("%+v %v", p, err)
	}
	var bad *AddressError
	if _, err := Named("kt", "KT", map[string]string{"openai-chat": "https://a.example.com/v1", "openai": "https://a.example.com/v1"}); !errors.As(err, &bad) || bad.API != "openai" ||
		err.Error() != "the address for openai: kingo-pod knows no API openai. It knows anthropic (Claude Code), openai-chat (OpenCode) and openai-responses (Codex)" {
		t.Errorf("an API kp does not know: %v", err)
	}
	if _, err := Named("kt", "KT", map[string]string{"openai-responses": "https://localhost/v1"}); !errors.As(err, &bad) || bad.API != "openai-responses" {
		t.Errorf("a local address: %v", err)
	}
	if Messages.Agent() != "Claude Code" || Chat.Agent() != "OpenCode" || Responses.Agent() != "Codex" || API("x").Agent() != "" {
		t.Error("the agents of the APIs")
	}
	// kp asks it for its list of models, at OpenAI's base first (part D)
	if p.Check != ModelsCheck || p.ModelsURL() != "https://chat.kt.example.com/v1/models" {
		t.Errorf("the check: %v %s", p.Check, p.ModelsURL())
	}
	responses, _ := Named("x", "X", map[string]string{"openai-responses": "https://r.example.com/v1/responses", "anthropic": "https://a.example.com"})
	messages, _ := Named("x", "X", map[string]string{"anthropic": "https://a.example.com/anthropic/v1/messages"})
	if responses.ModelsURL() != "https://r.example.com/v1/models" || messages.ModelsURL() != "https://a.example.com/anthropic/v1/models" || (Provider{}).ModelsURL() != "" {
		t.Errorf("the lists: %s %s", responses.ModelsURL(), messages.ModelsURL())
	}
}

// The kind kp keys add --address gives a key without --kind: the name of
// the server before its ending.
func TestKindOf(t *testing.T) {
	for host, want := range map[string]string{
		"api.deepseek.com":        "deepseek",
		"api.tokenfactory.kt.com": "kt",
		"API.Moonshot.ai":         "moonshot",
		"api.example.co.kr":       "example",
		"openrouter.ai":           "openrouter",
		"co.kr":                   "co",
		"localhost":               "",
		"":                        "",
	} {
		if got := KindOf(host); got != want {
			t.Errorf("KindOf(%s) = %q, want %q", host, got, want)
		}
	}
}

func TestCheckBase(t *testing.T) {
	for _, ok := range []string{
		"https://api.deepseek.com/anthropic",
		"https://api.z.ai/api/paas/v4",
		"https://api.example.com:8443/v1",
		"https://API.Example.COM/v1",
	} {
		if err := CheckBase(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for bad, want := range map[string]string{
		"http://api.example.com/v1":                           "not an address kingo-pod takes",
		"https://api.example.com/v1?x=1":                      "holds a character",
		"https://api.example.com/v1#x":                        "holds a character",
		"https://me@api.example.com/v1":                       "holds a character",
		`https://api.example.com/"v1`:                         "holds a character",
		"https://api.example.com/v 1":                         "holds a character",
		"https://api.example.com/%2e%2e":                      "holds a character",
		"https://127.0.0.1/v1":                                "is no name",
		"https://0x7f.1/v1":                                   "is no name",
		"https://[::1]/v1":                                    "holds a character",
		"https://2130706433/v1":                               "is no name",
		"https://gpu-box/v1":                                  "is no name",
		"https://localhost/v1":                                "is no name",
		"https://ollama.localhost/v1":                         "on this laptop or in the local network",
		"https://gpu.local/v1":                                "on this laptop or in the local network",
		"https://llm.home.arpa/v1":                            "on this laptop or in the local network",
		"https://models.corp.internal/v1":                     "on this laptop or in the local network",
		"https://api..example.com/v1":                         "is no name",
		"https:api.example.com":                               "not an address kingo-pod takes",
		"https://":                                            "not an address kingo-pod takes",
		"https://api.example.com/" + strings.Repeat("a", 200): "longer than 200",
	} {
		if err := CheckBase(bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", bad, err, want)
		}
	}
}

// A model server on this laptop (part L1): its bases at 127.0.0.1, where
// Ollama listens, its ports for the sandbox, no key; a remote provider
// has no ports, and Named still refuses the laptop.
func TestLocal(t *testing.T) {
	p, err := Local("ollama", "ollama", map[string]string{
		"anthropic":        "http://localhost:11434",
		"openai-chat":      "http://LOCALHOST:11434/v1/chat/completions",
		"openai-responses": "http://127.0.0.1:11434/v1/",
	})
	if err != nil || !p.Local || !p.Named() || !p.ForAgents() || p.Check != 0 ||
		p.Base(Messages) != "http://127.0.0.1:11434" || p.Base(Chat) != "http://127.0.0.1:11434/v1" || p.Base(Responses) != "http://127.0.0.1:11434/v1" ||
		!slices.Equal(p.Ports(), []int{11434}) || p.ModelsURL() != "http://127.0.0.1:11434/v1/models" || p.Host() != "127.0.0.1" {
		t.Errorf("%+v %v", p, err)
	}
	two, err := Local("mine", "mine", map[string]string{"anthropic": "http://localhost:8082", "openai-chat": "http://localhost:1234/v1"})
	if err != nil || !slices.Equal(two.Ports(), []int{1234, 8082}) {
		t.Errorf("two ports: %v %v", two.Ports(), err)
	}
	remote, _ := Named("kt", "KT", map[string]string{"openai-chat": "https://api.kt.example.com/v1"})
	if remote.Local || !remote.Named() || remote.Ports() != nil || OpenRouter.Ports() != nil {
		t.Errorf("a provider on the internet: %+v", remote)
	}
	var bad *AddressError
	if _, err := Local("ollama", "ollama", map[string]string{"openai-chat": "https://api.kt.example.com/v1"}); !errors.As(err, &bad) || bad.API != "openai-chat" {
		t.Errorf("an address on the internet: %v", err)
	}
	if _, err := Named("ollama", "ollama", map[string]string{"openai-chat": "http://localhost:11434/v1"}); !errors.As(err, &bad) {
		t.Errorf("Named takes the laptop: %v", err)
	}
}

func TestCheckLocalBase(t *testing.T) {
	for _, ok := range []string{
		"http://localhost:11434",
		"http://127.0.0.1:1234/v1",
		"http://LocalHost:8080/v1/chat/completions",
		"http://localhost:65535",
		"http://localhost:1024/",
	} {
		if err := CheckLocalBase(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for bad, want := range map[string]string{
		"https://localhost:11434":                            "not an address on this laptop",
		"http://localhost":                                   "names no port",
		"http://localhost:":                                  "names no port",
		"http://localhost:80":                                "names no port",
		"http://localhost:1023":                              "names no port",
		"http://localhost:65536":                             "names no port",
		"http://localhost:011434":                            "names no port",
		"http://192.168.1.5:11434":                           "not an address on this laptop",
		"http://gpu.local:11434":                             "not an address on this laptop",
		"http://127.1:11434":                                 "not an address on this laptop",
		"http://0.0.0.0:11434":                               "not an address on this laptop",
		"http://ollama.localhost:11434":                      "not an address on this laptop",
		"http://api.example.com:11434/v1":                    "not an address on this laptop",
		"http://[::1]:11434":                                 "holds a character",
		"http://me@localhost:11434":                          "holds a character",
		"http://localhost:11434/v1?x=1":                      "holds a character",
		"http://localhost:11434/%2e%2e":                      "holds a character",
		"http:localhost:11434":                               "not an address on this laptop",
		"localhost:11434":                                    "not an address on this laptop",
		"http://localhost:11434/" + strings.Repeat("a", 200): "longer than 200",
	} {
		if err := CheckLocalBase(bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", bad, err, want)
		}
	}
	for s, want := range map[string]int{"1024": 1024, "11434": 11434, "65535": 65535, "1023": 0, "65536": 0, "011434": 0, "": 0, "x": 0, "-1": 0} {
		if n, ok := LaptopPort(s); ok != (want != 0) || ok && n != want {
			t.Errorf("LaptopPort(%q) = %d %v", s, n, ok)
		}
	}
}

// OnLaptop sends an address to CheckLocalBase whatever else is wrong with
// it; Path is what each agent adds to its base.
func TestOnLaptopAndPath(t *testing.T) {
	for address, want := range map[string]bool{
		"http://localhost:11434": true, "https://LOCALHOST:11434/v1": true, "http://127.0.0.1": true,
		"localhost:11434": false, "https://api.localhost.example.com/v1": false, "http://192.168.1.5:11434": false, "http://[::1]:11434": false,
	} {
		if got := OnLaptop(address); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
	for a, want := range map[API]string{Messages: "/v1/messages", Chat: "/chat/completions", Responses: "/responses"} {
		if a.Path() != want {
			t.Errorf("%s: %s", a, a.Path())
		}
	}
}

// Where kp looks for each API by one address of a provider's docs: always
// on the same server, and first where the docs' address says.
func TestGuesses(t *testing.T) {
	for address, want := range map[string]map[API]string{
		"https://haneul.example.com/v1":                   {Messages: "https://haneul.example.com https://haneul.example.com/anthropic", Chat: "https://haneul.example.com/v1 https://haneul.example.com"},
		"https://haneul.example.com/v1/chat/completions/": {Messages: "https://haneul.example.com https://haneul.example.com/anthropic", Responses: "https://haneul.example.com/v1 https://haneul.example.com"},
		"https://api.deepseek.com":                        {Messages: "https://api.deepseek.com https://api.deepseek.com/anthropic", Chat: "https://api.deepseek.com https://api.deepseek.com/v1"},
		"https://api.deepseek.com/anthropic":              {Messages: "https://api.deepseek.com/anthropic", Chat: "https://api.deepseek.com/v1 https://api.deepseek.com"},
		"https://api.deepseek.com/anthropic/v1/messages":  {Messages: "https://api.deepseek.com/anthropic", Chat: "https://api.deepseek.com/v1 https://api.deepseek.com"},
		"https://openrouter.example.com/api/v1/models":    {Messages: "https://openrouter.example.com/api https://openrouter.example.com/api/anthropic", Chat: "https://openrouter.example.com/api/v1 https://openrouter.example.com/api"},
		"https://api.z.example.com/api/paas/v4":           {Chat: "https://api.z.example.com/api/paas/v4 https://api.z.example.com/api/paas/v4/v1"},
	} {
		got := Guesses(address)
		for api, bases := range want {
			if s := strings.Join(got[api], " "); s != bases {
				t.Errorf("%s, %s: %s, want %s", address, api, s, bases)
			}
		}
		for api, bases := range got {
			for _, base := range bases {
				if CheckBase(base) != nil || CleanBase(api, base) != base {
					t.Errorf("%s, %s: %s is no base", address, api, base)
				}
			}
		}
	}
	if got := strings.Join(GuessLists("https://api.deepseek.com"), " "); got != "https://api.deepseek.com/models https://api.deepseek.com/v1/models https://api.deepseek.com/anthropic/v1/models" {
		t.Errorf("the lists: %s", got)
	}
}
