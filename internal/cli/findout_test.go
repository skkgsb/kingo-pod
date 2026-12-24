package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// What a model answers when it uses the tool, by the API's path.
const (
	usedMessages  = `{"content":[{"type":"tool_use","name":"weather"}]}`
	usedChat      = `{"choices":[{"message":{"tool_calls":[{"id":"1"}]}}]}`
	usedResponses = `{"output":[{"type":"function_call"}]}`
)

// One address and the key are enough (Frank, 23 Dec 2026): kp reads the
// model and its tokens from the provider's list, finds which APIs are there
// and has the model use a tool.
func TestKeyFindsOut(t *testing.T) {
	l := newLaptop(t)
	dir := newProject(t, l, "practice")
	l.listed = `{"object":"list","data":[{"id":"qwen3.8-flash-next","object":"model","max_model_len":262144}]}`
	l.offers = map[string]string{"/haneul.uni.example.com/v1/messages": usedMessages, "/haneul.uni.example.com/v1/chat/completions": usedChat}
	r := l.run(ownKey+"\n", "keys", "add", "spark", "--address", "https://haneul.uni.example.com/v1")
	if r.code != 0 {
		t.Fatalf("%d %s %s", r.code, r.out, r.err)
	}
	for _, want := range []string{
		"kingo-pod asks haneul.uni.example.com what it offers …\n",
		"  Its model: qwen3.8-flash-next (262144 tokens).\n",
		"✓ kingo-pod saved your example key \"spark\"",
		"  With it, kpc, kpo and kpp take the model qwen3.8-flash-next at haneul.uni.example.com.\n",
		"  kingo-pod did not find OpenAI's Responses API at haneul.uni.example.com, so kpx does not work with it.\n",
		"kingo-pod asks qwen3.8-flash-next to use a tool, as the agents do. This may take a minute …\n✓ It did.\n",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("no %q in\n%s", want, r.out)
		}
	}
	own := func(id string) keys.OwnProvider {
		t.Helper()
		f, err := keys.LoadModels(l.places.ModelsFile())
		if err != nil {
			t.Fatal(err)
		}
		return f.Providers[id]
	}
	if o := own("spark"); o.Model != "qwen3.8-flash-next" || o.Context != 262144 || len(o.Address) != 2 ||
		o.Address["anthropic"] != "https://haneul.uni.example.com" || o.Address["openai-chat"] != "https://haneul.uni.example.com/v1" {
		t.Errorf("models.toml: %+v", o)
	}

	// the school changes its models: the check, the start and kp keys model
	l.listed = `{"data":[{"id":"glm-6","max_model_len":131072},{"id":"embed-1"},{"id":"tiny","max_model_len":8192}]}`
	if r := l.run("", "keys", "check", "spark"); r.code != 1 || !strings.Contains(r.out, "✗ example lists no model qwen3.8-flash-next. Copy its ID from example's list of models. Choose another for your key \"spark\": kp keys model \"spark\"") {
		t.Errorf("check: %d %s %s", r.code, r.out, r.err)
	}
	installed(t, l, "nono", "claude")
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "! example lists no model qwen3.8-flash-next.") || !strings.Contains(r.err, "The agent starts anyway.") {
		t.Errorf("kpc: %d %s", r.code, r.err)
	}
	if r := l.run("", "keys", "model", "spark"); r.code != 0 || !strings.Contains(r.out, "Its agents take the model qwen3.8-flash-next at haneul.uni.example.com.\nTo choose another model there, run: kp keys model \"spark\" <ID>\n") {
		t.Errorf("keys model: %d %s %s", r.code, r.out, r.err)
	}
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"glm-7"}, 1, "example lists no model glm-7. Did you mean glm-6? Nothing changed"},
		{[]string{"default"}, 2, "default is for an OpenRouter key"},
		{[]string{"glm 6"}, 2, "is not the ID of a model"},
		{[]string{"embed-1"}, 2, "example does not say how many tokens embed-1 holds. Give them too, from its docs: --context <tokens>"},
		{[]string{"tiny"}, 1, "the context of the model tiny must be between 100000 and 10000000 tokens, not 8192. Nothing changed"},
		{[]string{"glm-6", "--context", "200000"}, 1, "glm-6 holds 131072 tokens at example, so --context must not be 200000. Nothing changed"},
	} {
		if r := l.run("", append([]string{"keys", "model", "spark"}, c.args...)...); r.code != c.code || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: %d %q, want %q", c.args, r.code, r.err, c.want)
		}
	}
	if o := own("spark"); o.Model != "qwen3.8-flash-next" {
		t.Errorf("a refused model counts: %+v", o)
	}
	l.offers["/haneul.uni.example.com/v1/chat/completions"] = `{"error":{"message":"\"auto\" tool choice requires --enable-auto-tool-choice"}}`
	r = l.run("", "keys", "model", "spark", "glm-6")
	if r.code != 0 || !strings.Contains(r.out, "✓ With your key \"spark\", the agents take the model glm-6 at haneul.uni.example.com now, in every project.\n") ||
		!strings.Contains(r.out, "! It did not work in OpenAI's Chat Completions API: the provider answered with the error 400: \"auto\" tool choice requires --enable-auto-tool-choice. The agents need tools, so kpo and kpp may not work with this key.\n") ||
		strings.Contains(r.out, "Messages API") {
		t.Errorf("another model: %d %s %s", r.code, r.out, r.err)
	}
	if o := own("spark"); o.Model != "glm-6" || o.Context != 131072 || len(o.Address) != 2 {
		t.Errorf("after the choice: %+v", o)
	}
	if r := l.run("", "keys", "model", "spark", "glm-6"); r.code != 0 || !strings.Contains(r.out, "Nothing changed: with your key \"spark\", the agents take glm-6 at haneul.uni.example.com already.") {
		t.Errorf("the same model: %d %s %s", r.code, r.out, r.err)
	}
}

// What kp cannot find out without a terminal, it says, with the switch that
// gives it; and it keeps no key then.
func TestKeyFindsOutLess(t *testing.T) {
	l := newLaptop(t)
	add := func(key string, args ...string) result {
		return l.run(key+"\n", append([]string{"keys", "add", "x", "--address"}, args...)...)
	}
	l.offers = map[string]string{"/api.x.example.com/v1/responses": usedResponses}
	const at = "https://api.x.example.com/v1"
	r := add(ownKey, at)
	if r.code != 1 || !strings.Contains(r.err, "example has 2 models: glm-5 and deepseek-chat. Nothing changed. Say which one the agents should take: --model <ID>") {
		t.Errorf("two models: %d %s %s", r.code, r.out, r.err)
	}
	if r = add(ownKey, at, "--model", "glm-5"); r.code != 2 || !strings.Contains(r.err, "example does not say how many tokens glm-5 holds") {
		t.Errorf("no tokens: %d %s %s", r.code, r.out, r.err)
	}
	l.listed = `{"data":[{"id":"small","max_model_len":32768}]}`
	if r = add(ownKey, at); r.code != 1 || !strings.Contains(r.err, "no model of example holds the 100000 tokens that the agents need: small (32768 tokens). Nothing changed") {
		t.Errorf("a small model: %d %s %s", r.code, r.out, r.err)
	}
	l.listed = `<html>`
	if r = add(ownKey, at); r.code != 2 || !strings.Contains(r.err, "kingo-pod found no list of the models of example. Say which one the agents should take") {
		t.Errorf("no list: %d %s %s", r.code, r.out, r.err)
	}
	l.listed = ""
	if r = add("not-the-providers-0123456789", at); r.code != 1 || !strings.Contains(r.err, "example does not accept this key. Nothing changed") {
		t.Errorf("a wrong key: %d %s %s", r.code, r.out, r.err)
	}
	if f, _ := keys.Load(l.places.KeysFile()); len(f.Keys) != 0 {
		t.Errorf("kp kept a key: %+v", f.Keys)
	}
	r = add(ownKey, at, "--model", "glm-5", "--context", "131072")
	if r.code != 0 || !strings.Contains(r.out, "  With it, kpx takes the model glm-5 at api.x.example.com.\n") || !strings.Contains(r.out, "✓ It did.\n") ||
		!strings.Contains(r.out, "  kingo-pod did not find Anthropic's Messages API or OpenAI's Chat Completions API at api.x.example.com, so kpc, kpo and kpp do not work with it.\n") {
		t.Errorf("one API: %d %s %s", r.code, r.out, r.err)
	}
	// offline: with the model in the line it is kept as given, else not
	delete(l.env, "KINGO_PROVIDER_URL")
	if r = add(ownKey, at, "--replace"); r.code != 1 || !strings.Contains(r.err, "kingo-pod could not reach api.x.example.com, so it does not know its models. Nothing changed") {
		t.Errorf("offline: %d %s %s", r.code, r.out, r.err)
	}
	r = add(ownKey, at, "--replace", "--model", "glm-5", "--context", "131072")
	if r.code != 0 || !strings.Contains(r.out, "! kingo-pod could not reach api.x.example.com.") || !strings.Contains(r.out, "kingo-pod takes "+at+" for all three APIs.") || strings.Contains(r.out, "to use a tool") {
		t.Errorf("offline, with the model: %d %s %s", r.code, r.out, r.err)
	}
}

// Anthropic's API under /anthropic, as DeepSeek has it, by the address of
// OpenAI's, and the other way round; and never at another server.
func TestFindAPIs(t *testing.T) {
	l := newLaptop(t)
	l.offers = map[string]string{"/api.ds.example.com/anthropic/v1/messages": usedMessages, "/api.ds.example.com/chat/completions": usedChat}
	a, _ := l.app()
	for _, address := range []string{"https://api.ds.example.com", "https://api.ds.example.com/v1", "https://api.ds.example.com/anthropic"} {
		l.asked = nil
		got := a.findAPIs(context.Background(), ownKey, provider.Guesses(address), a.providerURL)
		if len(got) != 2 || got["anthropic"] != "https://api.ds.example.com/anthropic" || got["openai-chat"] != "https://api.ds.example.com" {
			t.Errorf("%s: %v", address, got)
		}
		for _, path := range l.asked {
			if !strings.HasPrefix(path, "/api.ds.example.com/") {
				t.Errorf("%s asked %s", address, path)
			}
		}
	}
	if got := a.findAPIs(context.Background(), "wrong", provider.Guesses("https://api.ds.example.com"), a.providerURL); len(got) != 0 {
		t.Errorf("with a wrong key: %v", got)
	}
}
