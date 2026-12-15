package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// ownKey is a key the fake provider takes (newLaptop: sk-kt-…).
const ownKey = "sk-kt-own-0123456789abcdef"

// A key of one's own at a provider the student names by its addresses
// (plan "Anbieter mit Adresse", part D): kp keys add --address checks
// the key and the model in the provider's list, models.toml keeps where
// it goes, and kpc and kpo go there; kpx, whose API it was given no
// address for, says so.
func TestOwnProvider(t *testing.T) {
	l := newLaptop(t)
	dir := newProject(t, l, "practice")
	add := func(stdin string, args ...string) result {
		t.Helper()
		return l.run(stdin, append([]string{"keys", "add"}, args...)...)
	}
	ds := []string{"my deepseek key", "--kind", "deepseek", "--address", "openai-chat=https://api.deepseek.example.com/v1/chat/completions",
		"--address", "anthropic=https://api.deepseek.example.com/anthropic", "--context", "131072"}

	// refused before the key is asked for
	for _, c := range []struct {
		args []string
		want string
	}{
		{ds, "needs the model the agents take at deepseek, and how many tokens that model holds"},
		{[]string{"x", "--address", "https://openrouter.ai/api/v1", "--model", "m-1", "--context", "131072"}, "kingo-pod knows the address of OpenRouter itself"},
		{[]string{"x", "--address", "http://api.x.example.com/v1", "--model", "m-1", "--context", "131072"}, "is not an address kingo-pod takes"},
		{[]string{"x", "--address", "gemini=https://api.x.example.com/v1", "--model", "m-1", "--context", "131072"}, "kingo-pod knows no API gemini"},
		{[]string{"x", "--address", "https://api.x.example.com/v1", "--address", "openai-chat=https://api.x.example.com/v1", "--model", "m-1", "--context", "131072"}, "--address names the address for openai-chat twice"},
		{[]string{"x", "--address", "https://api.x.example.com/v1", "--model", "m 1", "--context", "131072"}, "is not the ID of a model"},
		{[]string{"x", "--address", "https://api.x.example.com/v1", "--model", "m-1", "--context", "1000"}, "must be between"},
		{[]string{"x", "--address", "https://localhost.example.com/v1", "--model", "m-1", "--context", "131072", "--kind", "1x"}, "cannot name a kind of key"},
	} {
		if r := add(ownKey+"\n", c.args...); r.code != 2 || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: %d %q, want %q", c.args, r.code, r.err, c.want)
		}
	}
	if _, err := os.Stat(l.places.KeysFile()); err == nil {
		t.Error("kp kept a key")
	}

	// a key the provider does not take
	if r := add("other-0123456789abcdef\n", append(ds, "--model", "deepseek-chat")...); r.code != 1 || !strings.Contains(r.err, "deepseek does not accept this key. Nothing changed") {
		t.Errorf("a key it refuses: %d %q", r.code, r.err)
	}
	if _, err := os.Stat(l.places.ModelsFile()); err == nil {
		t.Error("kp wrote models.toml")
	}

	// the key, at its provider's list of models
	l.asked = nil
	r := add(ownKey+"\n", append(ds, "--model", "deepseek-chat")...)
	if r.code != 0 || !strings.Contains(r.out, "✓ kingo-pod saved your deepseek key \"my deepseek key\"") || !strings.Contains(r.out, "  deepseek accepts it.\n") ||
		!strings.Contains(r.out, "  With it, kpc, kpo and kpp take the model deepseek-chat at api.deepseek.example.com.\n") ||
		strings.Join(l.asked, " ") != "/api.deepseek.example.com/v1/models" {
		t.Fatalf("keys add: %d %s %s %v", r.code, r.out, r.err, l.asked)
	}
	f, err := keys.LoadModels(l.places.ModelsFile())
	if o := f.Providers["my-deepseek-key"]; err != nil || o.Model != "deepseek-chat" || o.Context != 131072 || o.Address["anthropic"] != "https://api.deepseek.example.com/anthropic" {
		t.Errorf("models.toml: %+v %v", f, err)
	}
	if r := l.run("", "keys"); !strings.Contains(r.out, "deepseek · sk-kt-own-…cdef · model deepseek-chat at api.deepseek.example.com · deepseek accepts it") {
		t.Errorf("keys:\n%s", r.out)
	}
	if r := l.run("", "keys", "model", "my deepseek key"); r.code != 0 || !strings.Contains(r.out, "Its agents take the model deepseek-chat at api.deepseek.example.com.") {
		t.Errorf("keys model, to show it: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "keys", "model", "my deepseek key", "deepseek-reasoner"); r.code != 1 || !strings.Contains(r.err, `your key "my deepseek key" goes to the provider you gave with it, with the model deepseek-chat at api.deepseek.example.com. To change the model, add the key again with it: kp keys add "my deepseek key" --replace --address anthropic=https://api.deepseek.example.com/anthropic --address openai-chat=`) {
		t.Errorf("keys model: %d %q", r.code, r.err)
	}

	// the agents
	l.env["KINGO_DRY_RUN"] = "1"
	route := func(profile, name string) string {
		t.Helper()
		network := readJSON(t, profileFile(t, l, profile))["network"].(map[string]any)
		r, _ := network["custom_credentials"].(map[string]any)[name].(map[string]any)
		return r["upstream"].(string)
	}
	if r := l.run("", "kpc", dir, "-p", "hello"); r.code != 0 {
		t.Fatalf("kpc: %d %s %s", r.code, r.out, r.err)
	}
	if up := route("kingo-claude-my-deepseek-key", "anthropic"); up != "https://api.deepseek.example.com/anthropic" {
		t.Errorf("kpc's route: %s", up)
	}
	env := readJSON(t, filepath.Join(agentDir(t, l, "claude"), "kingo-settings.json"))["env"].(map[string]any)
	if env["ANTHROPIC_MODEL"] != "deepseek-chat" {
		t.Errorf("kpc's model: %v", env)
	}
	if r := l.run("", "kpo", dir); r.code != 0 {
		t.Fatalf("kpo: %d %s %s", r.code, r.out, r.err)
	}
	if up := route("kingo-opencode-my-deepseek-key", "openrouter"); up != "https://api.deepseek.example.com/v1" {
		t.Errorf("kpo's route: %s", up)
	}
	conf := readJSON(t, filepath.Join(agentDir(t, l, "opencode"), "opencode.json"))
	ours, _ := conf["providers"].(map[string]any)["kingo-pod"].(map[string]any)
	if conf["model"] != "kingo-pod/deepseek-chat" || ours["name"] != "deepseek" {
		t.Errorf("kpo's config: %v", conf)
	}
	if r := l.run("", "kpx", dir); r.code == 0 || !strings.Contains(r.err, `Codex needs OpenAI's Responses API, and you gave your key "my deepseek key" no address for it. That key works with kpc, kpo and kpp. To give it one: kp keys add "my deepseek key" --replace --address openai-responses=<address>`) {
		t.Errorf("kpx: %d %s %s", r.code, r.out, r.err)
	}
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, "  AI         deepseek-chat through deepseek, paid with your key\n") {
		t.Errorf("kp status:\n%s", r.out)
	}
	l.cwd = ""
	delete(l.env, "KINGO_DRY_RUN")

	// a new key under the name keeps where it goes; removed, models.toml
	// forgets it
	if r := add(ownKey+"\n", "my deepseek key", "--replace"); r.code != 0 || !strings.Contains(r.out, "  It keeps its model, deepseek-chat at api.deepseek.example.com.\n") {
		t.Errorf("replace: %d %s %s", r.code, r.out, r.err)
	}
	if r := l.run("", "keys", "remove", "my deepseek key", "--yes"); r.code != 0 || r.err != "" {
		t.Errorf("remove: %d %q", r.code, r.err)
	}
	if f, _ := keys.LoadModels(l.places.ModelsFile()); len(f.Providers) != 0 {
		t.Errorf("models.toml after the removal: %+v", f)
	}

	// one address for all three APIs, and the kind from its server
	r = add(ownKey+"\n", "all of it", "--address", "https://api.all.example.com/v1", "--model", "glm-5", "--context", "200000")
	if r.code != 0 || !strings.Contains(r.out, "saved your example key") || !strings.Contains(r.out, "  With it, kpc, kpo, kpx and kpp take the model glm-5 at api.all.example.com.\n") ||
		!strings.Contains(r.out, "  kingo-pod takes https://api.all.example.com/v1 for all three APIs.") {
		t.Errorf("one address: %d %s %s", r.code, r.out, r.err)
	}

	// a model the provider does not list: kept, with a line
	r = add(ownKey+"\n", "typo", "--kind", "typo", "--address", "openai-chat=https://api.typo.example.com/v1", "--model", "glm-55", "--context", "200000")
	if r.code != 0 || !strings.Contains(r.out, "! typo lists no model glm-55. Did you mean glm-5? kingo-pod keeps the model as you gave it. To change it, add the key again: kp keys add \"typo\" --replace --address openai-chat=https://api.typo.example.com/v1 --model glm-55 --context 200000\n") {
		t.Errorf("a model it does not list: %d %s %s", r.code, r.out, r.err)
	}
	// a provider kp cannot reach: its server shows, so a typo shows
	delete(l.env, "KINGO_PROVIDER_URL")
	r = add(ownKey+"\n", "far", "--kind", "far", "--address", "openai-chat=https://api.far.example.com/v1", "--model", "glm-5", "--context", "200000")
	if r.code != 0 || !strings.Contains(r.out, "! kingo-pod could not reach far at api.far.example.com. If the address is right, it checks the key at your next start.\n") {
		t.Errorf("offline: %d %s %s", r.code, r.out, r.err)
	}
	// a models.toml kp cannot read would not keep where the key goes
	os.WriteFile(l.places.ModelsFile(), []byte("[key.x\n"), 0o600)
	before, _ := os.ReadFile(l.places.KeysFile())
	r = add(ownKey+"\n", "broken", "--kind", "broken", "--address", "openai-chat=https://api.broken.example.com/v1", "--model", "glm-5", "--context", "200000")
	if after, _ := os.ReadFile(l.places.KeysFile()); r.code == 0 || !strings.Contains(r.err, "kingo-pod cannot read the models of your keys") || string(after) != string(before) {
		t.Errorf("a broken models.toml: %d %s %s", r.code, r.out, r.err)
	}
}

// A key of one's own at an address goes there, also where a course names
// a provider of its kind; a key named after that course goes to the
// course's (part D).
func TestOwnProviderBeforeTheCourse(t *testing.T) {
	kt := &course.Spec{Keys: map[string]course.Use{"kt": {For: []string{"agents"}, Name: "KT", Model: "glm-5", Context: 200000,
		Address: map[string]string{"openai-chat": "https://api.kt.example.com/v1"}}}}
	ms := noCourses()
	ms.courses = func() map[string]*course.Spec { return map[string]*course.Spec{"ai-mba-2027": kt} }
	ms.installed = func() []course.Install { return []course.Install{{Name: "ai-mba-2027"}} }
	ms.hasCourse = func(at string) bool { return at == "ai-mba-2027" }
	ms.own = keys.OwnProviders{"my-kt-key": {Model: "kt-mine", Context: 131072, Address: map[string]string{"anthropic": "https://kt.mine.example.com/anthropic"}}}
	mine, theirs := keys.Key{Name: "my KT key", Kind: "kt", Value: ownKey}, keys.Key{Name: "KT ai-mba-2027 key", Kind: "kt", Value: ownKey}
	if km := ms.of(mine, nil); km.From != fromAddress || km.ID != "kt-mine" || km.Provider.Base(provider.Messages) != "https://kt.mine.example.com/anthropic" || ms.kindName(mine, nil) != "kt" {
		t.Errorf("mine: %+v", km)
	}
	if km := ms.of(theirs, nil); km.From != fromCourse || km.Provider.Base(provider.Chat) != "https://api.kt.example.com/v1" || ms.kindName(theirs, nil) != "KT" {
		t.Errorf("the course's: %+v", km)
	}
	p := &project.Project{Course: "ai-mba-2027", Keys: map[string]string{"kt": "my-kt-key"}}
	if !ms.canUse("claude", p)(mine) || ms.canUse("opencode", p)(mine) {
		t.Error("mine: kpc uses it, kpo does not")
	}
	// while models.toml cannot be read, a key not named after the course
	// goes nowhere: it may be one of one's own
	ms.own, ms.err = nil, os.ErrInvalid
	if km := ms.of(mine, nil); km.From != fromBroken || ms.providerOf(mine, p).Kind != "" {
		t.Errorf("mine, with a broken models.toml: %+v", km)
	}
	if ms.providerOf(theirs, nil).Name != "KT" {
		t.Error("the course's key, with a broken models.toml")
	}
}

// The kind of a key by its provider's address (provider.KindOf), as
// kp keys add --address takes it without --kind.
func TestOwnAddresses(t *testing.T) {
	at, all, local, err := ownAddresses([]string{"anthropic=https://api.deepseek.com/anthropic", "openai-chat=https://api.deepseek.com"})
	if err != nil || local || all != "" || len(at) != 2 || at["openai-chat"] != "https://api.deepseek.com" {
		t.Errorf("%v %q %v", at, all, err)
	}
	if at, all, _, err := ownAddresses([]string{"https://api.x.com/v1"}); err != nil || all != "https://api.x.com/v1" || len(at) != 3 {
		t.Errorf("one for all: %v %q %v", at, all, err)
	}
	if at, _, _, err := ownAddresses(nil); at != nil || err != nil {
		t.Errorf("none: %v %v", at, err)
	}
	for _, answer := range []string{"", "https://api.deepseek.com/v1"} {
		if err := addressAnswer(answer); err != nil {
			t.Errorf("%q: %v", answer, err)
		}
	}
	if addressAnswer("api.deepseek.com") == nil || addressAnswer("https://127.0.0.1/v1") == nil {
		t.Error("an address kp does not take")
	}
	if n, err := contextAnswer("m", "131,072", keys.CheckContext); n != 131072 || err != nil {
		t.Errorf("131,072: %d %v", n, err)
	}
	if _, err := contextAnswer("m", "lots", keys.CheckContext); err == nil {
		t.Error("lots")
	}
}

// The apps send a key where the agents would (plan "Anbieter mit
// Adresse", part E): a key of one's own to the provider the student named
// for it, a course's key to the provider its course names, also when the
// course gives that key to n8n alone, and never to the provider of another
// course; while models.toml, which may name the provider of a key, cannot
// be read, only a key named after its course goes anywhere, and kp up says
// so.
func TestAppProvider(t *testing.T) {
	l := newLaptop(t)
	f := &keys.File{}
	for _, k := range []keys.Key{{Name: "my deepseek key", Kind: "deepseek", Value: ownKey}, {Name: "KT kt-2027 key", Kind: "kt", Value: "sk-kt-course-0123456789"},
		{Name: "LG other-2027 key", Kind: "lg", Value: "sk-kt-other-0123456789"}} {
		if err := f.Put(k); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Save(l.places.KeysFile()); err != nil {
		t.Fatal(err)
	}
	own := keys.OwnProvider{Model: "deepseek-chat", Context: 131072, Address: map[string]string{"openai-chat": "https://api.deepseek.example.com/v1"}}
	if err := keys.ChangeModels(l.places.ModelsFile(), l.places.ModelsLock(), func(m *keys.ModelsFile) { m.Providers["my-deepseek-key"] = own }); err != nil {
		t.Fatal(err)
	}
	spec, err := course.Parse([]byte("title = \"x\"\nversion = \"1.0.0\"\nchanges = \"New.\"\nport-offset = 2028\n[keys]\n" +
		"kt = { for = [\"n8n\"], name = \"KT\", address.openai-chat = \"https://api.kt.example.com/v1\" }\n[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	// lg: a key named after another course, whose kind this course does
	// not name; appProvider never looks at another course
	p := &project.Project{Course: "kt-2027", Keys: map[string]string{"deepseek": "my-deepseek-key", "kt": "kt-kt-2027-key", "lg": "lg-other-2027-key"}}
	a, warned := l.app()
	providers := func() map[string]provider.Provider {
		t.Helper()
		ks, err := a.appKeys(p, &spec)
		if err != nil {
			t.Fatal(err)
		}
		a.unreadModelsNote(apps.Course{Keys: ks})
		out := map[string]provider.Provider{}
		for _, k := range ks {
			out[k.Kind] = k.Provider
		}
		return out
	}
	got := providers()
	if ds := got["deepseek"]; ds.Name != "deepseek" || ds.Base(provider.Chat) != "https://api.deepseek.example.com/v1" {
		t.Errorf("a key of one's own: %+v", ds)
	}
	if kt := got["kt"]; kt.Name != "KT" || kt.Base(provider.Chat) != "https://api.kt.example.com/v1" {
		t.Errorf("the course's key for n8n: %+v", kt)
	}
	if lg := got["lg"]; lg.Kind != "" || warned.Len() > 0 {
		t.Errorf("another course's provider: %+v %q", lg, warned)
	}
	os.WriteFile(l.places.ModelsFile(), []byte("[provider.my-deepseek-key\n"), 0o600)
	got = providers()
	if ds := got["deepseek"]; ds.Kind != "" {
		t.Errorf("with models.toml unread: %+v", ds)
	}
	if kt := got["kt"]; kt.Name != "KT" {
		t.Errorf("the course's key, with models.toml unread: %+v", kt)
	}
	if !strings.Contains(warned.String(), "! n8n gets no credential for a key at an address you gave while kingo-pod cannot read") {
		t.Errorf("no word of models.toml: %q", warned)
	}
}
