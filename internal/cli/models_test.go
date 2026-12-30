package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// The model of a key (part 7q): the student chooses one for a key of
// their own; a course key takes the course's.

// starterKeyLine is the OpenRouter key's line in a new course.
const starterKeyLine = `openrouter = { for = ["agents"] }`

// gptLine names gpt-oss-20b for the course's key.
const gptLine = `openrouter = { for = ["agents"], model = "openai/gpt-oss-20b", context = 131072 }`

// presetLine names a preset, without a context.
const presetLine = `openrouter = { for = ["agents"], model = "@preset/my-class" }`

// choices are the models chosen on the laptop.
func choices(t *testing.T, l *laptop) keys.Choices {
	t.Helper()
	f, err := keys.LoadModels(l.places.ModelsFile())
	if err != nil {
		t.Fatal(err)
	}
	return f.Keys
}

func TestKeysAddWithModel(t *testing.T) {
	l := newLaptop(t)
	r := l.run(goodKey+"\n", "keys", "add", "my own", "--model", "openai/gpt-oss-20b")
	if r.code != 0 || !strings.Contains(r.out, "  With it, the agents take the model OpenAI: gpt-oss-20b, in every project.\n") {
		t.Fatalf("%d %q %q", r.code, r.out, r.err)
	}
	if c := choices(t, l); c["my-own"] != (keys.Model{ID: "openai/gpt-oss-20b", Name: "OpenAI: gpt-oss-20b", Context: 131072}) {
		t.Errorf("chosen %v", c)
	}
	// keys.toml stays as an older kp reads it
	if data, _ := os.ReadFile(l.places.KeysFile()); strings.Contains(string(data), "model") {
		t.Error("keys.toml names a model")
	}
	if r := l.run("", "keys"); !strings.Contains(r.out, "openrouter · sk-or-v1-…3f9a · model OpenAI: gpt-oss-20b · ") {
		t.Errorf("the list:\n%s", r.out)
	}
	// a key that replaces it keeps the model
	if r := l.run(goodKey+"\n", "keys", "add", "my own", "--replace"); r.code != 0 || !strings.Contains(r.out, "  It keeps its model, OpenAI: gpt-oss-20b.\n") {
		t.Fatalf("replace: %q %q", r.out, r.err)
	}
	if c := choices(t, l); c["my-own"].ID != "openai/gpt-oss-20b" {
		t.Errorf("the new key lost its model: %v", c)
	}

	// kp keys model shows it, chooses another, and goes back
	if r := l.run("", "keys", "model", "my own"); r.code != 0 || r.out != "With your key \"my own\", the agents take the model OpenAI: gpt-oss-20b.\n  They compact a session at 131072 tokens.\nTo choose a model, run: kp keys model \"my own\" <ID>\n" {
		t.Errorf("show: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "keys", "model", "my own", "anthropic/claude-sonnet-5.5"); r.code != 0 || r.out != "✓ With your key \"my own\", the agents take the model Anthropic: Claude Sonnet 5.5 now, in every project.\n" {
		t.Errorf("choose: %d %q %q", r.code, r.out, r.err)
	}
	if c := choices(t, l); c["my-own"].Context != 1000000 {
		t.Errorf("chosen %v", c)
	}
	if r := l.run("", "keys", "model", "my-own", "default"); r.code != 0 || r.out != "✓ With your key \"my own\", the agents take the course's model in its project, and GLM 5.3 Flash elsewhere.\n" {
		t.Errorf("default: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "keys", "model", "my own"); !strings.Contains(r.out, "the agents take the model GLM 5.3 Flash, or the course's in its project.\n") {
		t.Errorf("show: %q", r.out)
	}
	if len(choices(t, l)) != 0 {
		t.Errorf("chosen %v", choices(t, l))
	}

	// kp keys remove forgets the model; a new key of that name has none
	l.run("", "keys", "model", "my own", "openai/gpt-oss-20b")
	if r := l.run("", "keys", "remove", "my own", "--yes"); r.code != 0 || len(choices(t, l)) != 0 {
		t.Errorf("remove: %q %v", r.err, choices(t, l))
	}
	keys.ChangeChoices(l.places.ModelsFile(), l.places.ModelsLock(), func(c keys.Choices) {
		c["my-own"] = keys.Model{ID: "openai/gpt-oss-20b", Context: 131072} // left behind by hand
	})
	if r := l.run(goodKey+"\n", "keys", "add", "my own"); r.code != 0 || strings.Contains(r.out, "model") || len(choices(t, l)) != 0 {
		t.Errorf("a new key: %q %v", r.out, choices(t, l))
	}
}

// kp install names a course's OpenRouter key after the course,
// "OpenRouter ai-mba-2027 key" (Frank, 12 Dec 2026), with a number when the
// name is taken. Such a key is a course key while the course is on the
// laptop (or its preview), and so are the names from before; a key of
// another kind is "<kind> key". The longest course name fits in a key's.
func TestCourseKeyName(t *testing.T) {
	l := newLaptop(t)
	a, _ := l.app()
	installCourse(t, l, "", "ai-mba-2027", "1.0.0", "First.", nil)
	installCourse(t, l, "", "abp-preview", "1.0.0", "First.", nil) // a teacher's preview
	// a first install that stopped (a wrong password, a no) leaves the
	// folder without a version: no course (third code review); a version
	// that cannot be read still counts
	mkdirs(t, l.places.Course("om-2027"), filepath.Join(l.places.Course("bi-2027"), "1.0.0"))
	f := &keys.File{Keys: []keys.Key{{Name: "OpenRouter ai-mba-2027 key", Kind: "anthropic"}}}
	if got := freeName(f, courseKeyName("ai-mba-2027")); got != "OpenRouter ai-mba-2027 key 2" {
		t.Errorf("taken: %q", got)
	}
	if got := newKeyName(f, "anthropic"); got != "anthropic key" || a.isCourseKey(got) {
		t.Errorf("anthropic: %q", got)
	}
	for name, want := range map[string]string{
		"OpenRouter ai-mba-2027 key": "ai-mba-2027", "OpenRouter ai-mba-2027 key 2": "ai-mba-2027",
		"OpenRouter abp key": "abp-preview", "OpenRouter bi-2027 key": "bi-2027",
		"course key": "", "OpenRouter course key": "", "OpenRouter Course Key 3": "",
	} {
		if c, ok := keyCourse(name, a.hasCourse); !ok || c != want {
			t.Errorf("%q: %q %v", name, c, ok)
		}
	}
	for _, name := range []string{"my own", "OpenRouter course keys", "course", "course key x", "OpenRouter key", "OpenRouter work key", "OpenRouter ai-mba-2028 key", "OpenRouter om-2027 key"} {
		if a.isCourseKey(name) {
			t.Errorf("%q is a course key", name)
		}
	}
	if err := keys.CheckName(courseKeyName(strings.Repeat("a", 28)) + " 99"); err != nil {
		t.Errorf("the longest course name: %v", err)
	}
}

// The name kp proposes for a new OpenRouter key (Frank, 11 and 12 Dec
// 2026): the course key's of the first course kp installed without one,
// else "my own OpenRouter key", which can take any model; numbered when it
// is taken.
func TestKeyNameFor(t *testing.T) {
	l := newLaptop(t)
	a, _ := l.app()
	none := &keys.File{}
	if got := a.keyNameFor(none); got != "my own OpenRouter key" {
		t.Errorf("no course on the laptop: %q", got)
	}
	installCourse(t, l, "", "om-2027-preview", "1.0.0", "First.", nil)
	if got := a.keyNameFor(none); got != "my own OpenRouter key" {
		t.Errorf("a teacher's preview: %q", got)
	}
	installListed(t, l, "ai-mba-2027")
	if got := a.keyNameFor(none); got != "OpenRouter ai-mba-2027 key" {
		t.Errorf("a course on the laptop: %q", got)
	}
	for _, have := range []string{"OpenRouter ai-mba-2027 key", "OpenRouter course key", "course key", "OpenRouter course key 2"} {
		f := &keys.File{Keys: []keys.Key{{Name: have, Kind: "openrouter"}}}
		if got := a.keyNameFor(f); got != "my own OpenRouter key" {
			t.Errorf("a course on the laptop and the course key %q: %q", have, got)
		}
	}
	for have, want := range map[string]string{"course key": "OpenRouter ai-mba-2027 key", "OpenRouter ai-mba-2027 key": "OpenRouter ai-mba-2027 key 2"} {
		f := &keys.File{Keys: []keys.Key{{Name: have, Kind: "anthropic"}}}
		if got := a.keyNameFor(f); got != want {
			t.Errorf("a course on the laptop and an Anthropic key named %q: %q", have, got)
		}
	}
	both := &keys.File{Keys: []keys.Key{{Name: "OpenRouter ai-mba-2027 key", Kind: "openrouter"}, {Name: "my own OpenRouter key", Kind: "openrouter"}}}
	if got := a.keyNameFor(both); got != "my own OpenRouter key 2" {
		t.Errorf("with a course key and a key of one's own: %q", got)
	}
	installListed(t, l, "abp")
	if got := a.keyNameFor(both); got != "OpenRouter abp key" {
		t.Errorf("a second course: %q", got)
	}
	if got := a.keyNameFor(none); got != "OpenRouter ai-mba-2027 key" {
		t.Errorf("two courses: the first kp installed: %q", got)
	}
	// only a course that counts for a course key (hasCourse), so that the
	// name kp proposes is one (third code review): courses.toml lists one
	// whose folder went; a folder that courses.toml does not list (an
	// install stopped at its question), a folder without a version and a
	// preview kp was filling are not installed
	in, err := course.LoadInstalls(l.places.CoursesFile())
	if err != nil {
		t.Fatal(err)
	}
	in.Courses = slices.Insert(in.Courses, 0, course.Install{Name: "aa-gone", Version: "1.0.0"})
	if err := in.Save(l.places.CoursesFile()); err != nil {
		t.Fatal(err)
	}
	installCourse(t, l, "", "aa-stopped", "1.0.0", "First.", nil)
	mkdirs(t, l.places.Course("aa-empty"), filepath.Join(l.places.Courses(), ".aa-preview-123", "1.0.0"))
	if got := a.keyNameFor(none); got != "OpenRouter ai-mba-2027 key" {
		t.Errorf("courses that do not count: %q", got)
	}
	two := &keys.File{Keys: append(both.Keys, keys.Key{Name: "OpenRouter abp key", Kind: "openrouter"})}
	if got := a.keyNameFor(two); got != "my own OpenRouter key 2" {
		t.Errorf("every installed course has its key: %q", got)
	}
	// kp cannot read courses.toml: the courses' folders, by name
	if err := os.Remove(l.places.CoursesFile()); err != nil {
		t.Fatal(err)
	}
	mkdirs(t, l.places.CoursesFile())
	if got := a.keyNameFor(two); got != "OpenRouter aa-stopped key" {
		t.Errorf("kp cannot tell: %q", got)
	}
}

// installListed installs the courses as kp does: listed in courses.toml,
// in this order, and unpacked in their folders.
func installListed(t *testing.T, l *laptop, names ...string) {
	t.Helper()
	in, err := course.LoadInstalls(l.places.CoursesFile())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range names {
		in.Put(course.Install{Name: c, Version: "1.0.0"})
		installCourse(t, l, "", c, "1.0.0", "First.", nil)
	}
	if err := in.Save(l.places.CoursesFile()); err != nil {
		t.Fatal(err)
	}
}

// mkdirs makes the folders.
func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// kp refuses a model the agents cannot work with, and changes nothing.
func TestKeysModelRefuses(t *testing.T) {
	for _, c := range []struct{ id, models, want string }{
		{"anthropic/claude-sonet-5.5", "", "OpenRouter has no model of this ID: anthropic/claude-sonet-5.5. Did you mean anthropic/claude-sonnet-5.5?"},
		{"mistralai/pixtral-large-2502", "", "mistralai/pixtral-large-2502 cannot use tools, and the agents work with tools"},
		{"anthropic/claude-sonnet-5.5:batch", "", "kpc, kpo, kpx and kpp need /api/v1/messages and /api/v1/chat/completions and /api/v1/responses, and it serves only /api/v1/batches"},
		{"tiny/small-8k", "", "tiny/small-8k holds only 8192 tokens, and the agents need at least 100000"},
		{"mid/64k", "", "mid/64k holds only 65536 tokens, and the agents need at least 100000"},
		{"openai/gpt-oss-20b", "http://127.0.0.1:1/none", "kingo-pod could not reach OpenRouter to look up the model openai/gpt-oss-20b. Try again when this laptop is online. Nothing changed"},
	} {
		t.Run(c.id+c.models, func(t *testing.T) {
			l := newLaptop(t)
			l.models = c.models
			r := l.run(goodKey+"\n", "keys", "add", "my own", "--model", c.id)
			if r.code != 1 || !strings.Contains(r.err, c.want) || !strings.Contains(r.err, "Nothing changed") {
				t.Errorf("add: %d %q", r.code, r.err)
			}
			if _, err := os.Stat(l.places.KeysFile()); err == nil {
				t.Error("kp kept the key")
			}
			l.run(goodKey+"\n", "keys", "add", "my own")
			if r = l.run("", "keys", "model", "my own", c.id); r.code != 1 || !strings.Contains(r.err, c.want) {
				t.Errorf("model: %d %q", r.code, r.err)
			}
			if _, err := os.Stat(l.places.ModelsFile()); err == nil {
				t.Error("kp wrote models.toml")
			}
		})
	}
	l := newLaptop(t)
	l.run(goodKey+"\n", "keys", "add", "x")
	l.models = "http://127.0.0.1:1/none" // no refusal here may need OpenRouter
	if r := l.run("", "keys", "model", "x", "claude sonnet"); r.code != 2 || !strings.Contains(r.err, `"claude sonnet" is not the ID of a model`) {
		t.Errorf("letters: %d %q", r.code, r.err)
	}
	l = newLaptop(t)
	l.models = "http://127.0.0.1:1/none"
	// a course key, before the key is asked for; "course key" was its name
	// up to rc.21
	for _, name := range []string{"OpenRouter course key", "openrouter course key 2", "course key", "course key 2"} {
		r := l.run(goodKey+"\n", "keys", "add", name, "--model", "openai/gpt-oss-20b")
		if r.code != 1 || !strings.Contains(r.err, `your key "`+name+`" is your course's OpenRouter key, so its agents take the course's model, GLM 5.3 Flash. Nothing changed. To use another model, add a key of your own with it`) {
			t.Errorf("%s: %d %q", name, r.code, r.err)
		}
	}
	if _, err := os.Stat(l.places.KeysFile()); err == nil {
		t.Error("kp kept a course key")
	}
	r := l.run(anthropicKey+"\n", "keys", "add", "claude", "--kind", "anthropic", "--model", "anthropic/claude-sonnet-5.5")
	if r.code != 2 || !strings.Contains(r.err, "--model is for an OpenRouter key") {
		t.Errorf("an Anthropic key: %d %q", r.code, r.err)
	}
	l.run(anthropicKey+"\n", "keys", "add", "claude")
	if r := l.run("", "keys"); !strings.Contains(r.out, "claude         anthropic · sk-ant-…Ab12 · Anthropic accepts it") {
		t.Errorf("an Anthropic key in the list:\n%s", r.out)
	}
	if r := l.run("", "keys", "model", "claude", "anthropic/claude-sonnet-5.5"); r.code != 1 || !strings.Contains(r.err, `your key "claude" is for Anthropic. Only an OpenRouter key takes a model that you choose`) {
		t.Errorf("model of an Anthropic key: %d %q", r.code, r.err)
	}
	if r := l.run(anthropicKey+"\n", "keys", "add", "claude", "--replace", "--model", "anthropic/claude-sonnet-5.5"); r.code != 2 || !strings.Contains(r.err, "--model is for an OpenRouter key") {
		t.Errorf("replace an Anthropic key with a model: %d %q", r.code, r.err)
	}
	if r := l.run(goodKey+"\n", "keys", "add", "claude", "--model", "openai/gpt-oss-20b"); r.code != 2 {
		t.Errorf("an existing Anthropic key: %d %q", r.code, r.err)
	}
	l.models = ""
	// with --model the key is OpenRouter's: another one is refused at the
	// paste, and kp asks nothing about its kind
	r = l.run(anthropicKey+"\n", "keys", "add", "claude 2", "--model", "anthropic/claude-sonnet-5.5")
	if r.code != 1 || !strings.Contains(r.err, "this looks like a key for Anthropic, not for OpenRouter. Nothing changed") {
		t.Errorf("a pasted Anthropic key: %d %q", r.code, r.err)
	}
	r = l.run("xyz-0123456789abcdef0123456789\n", "keys", "add", "other", "--model", "anthropic/claude-sonnet-5.5")
	if r.code != 1 || !strings.Contains(r.err, "OpenRouter does not accept this key") {
		t.Errorf("a key of no known kind: %d %q", r.code, r.err)
	}
}

// naming is answer with the name of the model that took the request, as
// OpenRouter's answers have it; for a preset, the model behind it.
func naming(model, answer string) string {
	return `{"model":` + strconv.Quote(model) + "," + answer[1:]
}

// A key that replaces one while OpenRouter is out of reach: kp cannot try
// the preset with it, and no longer names the model that the preset took
// with the key that is gone (review of 30 Dec 2026).
func TestPresetWithAKeyReplacedOffline(t *testing.T) {
	const preset = "@preset/my-class"
	l := newLaptop(t)
	if r := l.run(goodKey+"\n", "keys", "add", "my own"); r.code != 0 {
		t.Fatalf("add: %d %s %s", r.code, r.out, r.err)
	}
	keys.ChangeChoices(l.places.ModelsFile(), l.places.ModelsLock(), func(c keys.Choices) {
		c["my-own"] = keys.Model{ID: preset, Context: 120000, Answered: "z-ai/glm-5.3-flash"}
	})
	l.srv.Close()
	r := l.run(goodKey+"\n", "keys", "add", "my own", "--replace")
	if r.code != 0 || !strings.Contains(r.out, "could not reach OpenRouter") || !strings.Contains(r.out, "  It keeps its model, "+preset+".\n") ||
		strings.Contains(r.out, "kingo-pod asks") || choices(t, l)["my-own"] != (keys.Model{ID: preset, Context: 120000}) {
		t.Errorf("%d %s %s %+v", r.code, r.out, r.err, choices(t, l)["my-own"])
	}
}

// atOpenRouter is what OpenRouter's three APIs answer (l.offers, l.status).
func atOpenRouter[T any](messages, chat, responses T) map[string]T {
	const at = "/openrouter.ai/api/v1"
	return map[string]T{at + "/messages": messages, at + "/chat/completions": chat, at + "/responses": responses}
}

// A preset of OpenRouter's (Yanbo, 30 Dec 2026: "the current kp does not
// accept preset models from openrouters"): only its account sees it, so kp
// asks with the key, and has it use a tool before it keeps anything.
func TestPreset(t *testing.T) {
	const preset = "@preset/my-class"
	works := func() map[string]string { return atOpenRouter(usedMessages, usedChat, usedResponses) }
	l := newLaptop(t)
	dir := newProject(t, l, "practice")
	l.offers = works()
	l.listed = `{"data":[{"id":"openai/gpt-oss-20b","context_length":131072},{"id":"` + preset + `","context_length":1048576,"top_provider":{"context_length":262144}}]}`
	l.models = "http://127.0.0.1:1/none" // the public list does not have it
	r := l.run(goodKey+"\n", "keys", "add", "my own", "--model", preset)
	if r.code != 0 || !strings.Contains(r.out, "kingo-pod asks "+preset+" to use a tool, as the agents do. This may take a minute …\n✓ It did.\n") ||
		!strings.Contains(r.out, "  With it, the agents take the model "+preset+", in every project.\n") ||
		!strings.Contains(r.out, "kingo-pod cannot see which models and providers the preset takes") || strings.Contains(r.out, "none of them promises") {
		t.Fatalf("add: %d %s %s", r.code, r.out, r.err)
	}
	if c := choices(t, l)["my-own"]; c != (keys.Model{ID: preset, Context: 262144}) {
		t.Errorf("chosen %+v", c)
	}
	installed(t, l, "nono", "claude", "opencode")
	if env, _ := startEnv(t, l, dir); !strings.Contains(env, "CLAUDE_CODE_MAX_CONTEXT_TOKENS=262144\n") {
		t.Errorf("Claude Code's context:\n%s", env)
	}
	// Claude Code thinks at the level kp tried the preset with
	if s := readJSON(t, filepath.Join(agentDir(t, l, "claude"), "kingo-settings.json")); s["effortLevel"] != keys.ClaudeEffort {
		t.Errorf("effortLevel %v", s["effortLevel"])
	}
	if c := openCodeContext(openCode(t, l, dir), preset); c != 262144.0 {
		t.Errorf("OpenCode's context: %v", c)
	}

	// OpenRouter's list does not name it, or not its context: the least that
	// the agents take, or what the student says
	l.listed = ""
	if r := l.run("", "keys", "model", "my own", preset); r.code != 0 || !strings.Contains(r.out, "OpenRouter does not say how many tokens the preset holds, so the agents compact a session at 100000. If its models hold more, you can give a larger number: --context <tokens>\n") || choices(t, l)["my-own"].Context != keys.MinContext {
		t.Errorf("no context: %d %s %s", r.code, r.out, r.err)
	}
	if r := l.run("", "keys", "model", "my own", preset, "--context", "120000"); r.code != 0 || strings.Contains(r.out, "does not say") ||
		!strings.Contains(r.out, "✓ With your key \"my own\", the agents take the model "+preset+" now, in every project.\n  They compact a session at 120000 tokens.\n") {
		t.Errorf("--context: %d %s %s", r.code, r.out, r.err)
	}
	// the model behind it (Frank's hand test, 30 Dec 2026: "ich kann aber
	// nicht herausfinden, welches model verwendet wird"): OpenRouter names
	// in each answer the one the preset took, and kp says it and keeps it
	// for kp keys; an answer that only repeats the preset, or holds
	// something that is no model's ID, says nothing
	named := func(model string) map[string]string {
		return atOpenRouter(naming(model, usedMessages), naming(model, usedChat), naming(preset, usedResponses))
	}
	l.offers = named("z-ai/glm-5.3-flash")
	if r := l.run("", "keys", "model", "my own", preset, "--context", "120000"); r.code != 0 ||
		!strings.Contains(r.out, "✓ It did.\n  The preset took the model z-ai/glm-5.3-flash this time.\n") ||
		!strings.Contains(r.out, "  kingo-pod cannot read the preset itself: it may take another model the next time, and kingo-pod does not know whether its providers keep what your agent sends.\n") ||
		strings.Contains(r.out, "cannot see which models") {
		t.Errorf("the model that answered: %d %s %s", r.code, r.out, r.err)
	}
	if c := choices(t, l)["my-own"]; c != (keys.Model{ID: preset, Context: 120000, Answered: "z-ai/glm-5.3-flash"}) {
		t.Errorf("chosen %+v", c)
	}
	if r := l.run("", "keys"); !strings.Contains(r.out, "model "+preset+", z-ai/glm-5.3-flash when kingo-pod tried it · ") {
		t.Errorf("kp keys:\n%s", r.out)
	}
	if label := keyActions(keyModel{Model: choices(t, l)["my-own"], From: fromChoice})[1].label; label != "Choose its model (now "+preset+", z-ai/glm-5.3-flash when kingo-pod tried it)" {
		t.Errorf("the menu: %q", label)
	}
	l.offers["/openrouter.ai/api/v1/chat/completions"] = naming("openai/gpt-oss-20b", usedChat)
	if r := l.run("", "keys", "model", "my own", preset, "--context", "120000"); r.code != 0 ||
		!strings.Contains(r.out, "  The preset took the models openai/gpt-oss-20b and z-ai/glm-5.3-flash this time.\n") {
		t.Errorf("two models: %d %s %s", r.code, r.out, r.err)
	}
	l.offers = named("\x1b[31mred\nand a line")
	if r := l.run("", "keys", "model", "my own", preset, "--context", "120000"); r.code != 0 || strings.Contains(r.out, "The preset took") || strings.Contains(r.out, "red") ||
		!strings.Contains(r.out, "cannot see which models and providers the preset takes") || choices(t, l)["my-own"].Answered != "" {
		t.Errorf("an answer that names no model: %d %q %s", r.code, r.out, r.err)
	}
	l.offers = works()
	was := choices(t, l)["my-own"]
	if was.Context != 120000 {
		t.Errorf("chosen %+v", was)
	}

	// an API where it does not work: kp says which agents need it
	l.offers["/openrouter.ai/api/v1/responses"] = `{"error":{"message":"No endpoints found"}}`
	if r := l.run("", "keys", "model", "my own", preset, "--context", "120000"); r.code != 0 ||
		!strings.Contains(r.out, "! It did not work in OpenAI's Responses API: the provider answered with the error 400: No endpoints found. The agents ask like this all the time, so kpx may not work with this key.\n") {
		t.Errorf("two APIs: %d %s %s", r.code, r.out, r.err)
	}

	// a key that replaces it may come from another account: kp tries the
	// preset with the new one, and keeps the key either way
	if r := l.run(goodKey+"\n", "keys", "add", "my own", "--replace"); r.code != 0 || !strings.Contains(r.out, "  It keeps its model, "+preset+".\nkingo-pod asks "+preset+" to use a tool") || strings.Contains(r.out, "Or choose another") {
		t.Errorf("replace: %d %s %s", r.code, r.out, r.err)
	}
	// kp keys names what the new key's try took, and nothing once the try
	// of a new key fails: the name of before came from the key that is gone
	// (code review, 30 Dec 2026)
	before := l.offers
	l.offers = named("openai/gpt-oss-20b")
	if r := l.run(goodKey+"\n", "keys", "add", "my own", "--replace"); r.code != 0 || !strings.Contains(r.out, "✓ It did.\n  The preset took the model openai/gpt-oss-20b this time.\n") ||
		choices(t, l)["my-own"] != (keys.Model{ID: preset, Context: 120000, Answered: "openai/gpt-oss-20b"}) {
		t.Errorf("replace, the model that answered: %d %s %+v", r.code, r.out, choices(t, l)["my-own"])
	}
	l.offers = nil
	if r := l.run(goodKey+"\n", "keys", "add", "my own", "--replace"); r.code != 0 || !strings.Contains(r.out, "! The agents cannot work with "+preset+" and this key: ") ||
		!strings.Contains(r.out, "that keeps the preset. Or choose another model: kp keys model \"my own\" <ID>\n") || strings.Contains(r.out, "Nothing changed") ||
		strings.Contains(r.out, "when kingo-pod tried it") || choices(t, l)["my-own"] != was {
		t.Errorf("replace with another account's: %d %s %s %+v", r.code, r.out, r.err, choices(t, l)["my-own"])
	}
	l.offers = before

	// a preset left behind under a name without a key: a new key of that
	// name has no model, so kp neither tries the preset nor writes it down
	keys.ChangeChoices(l.places.ModelsFile(), l.places.ModelsLock(), func(c keys.Choices) {
		c["left"] = keys.Model{ID: preset, Context: 120000}
	})
	l.offers = named("openai/gpt-oss-20b")
	if r := l.run(goodKey+"\n", "keys", "add", "left"); r.code != 0 || strings.Contains(r.out, "kingo-pod asks") || choices(t, l)["left"] != (keys.Model{}) {
		t.Errorf("a preset left behind: %d %s %+v", r.code, r.out, choices(t, l)["left"])
	}
	if r := l.run("", "keys", "remove", "left", "--yes"); r.code != 0 {
		t.Errorf("remove: %d %s", r.code, r.err)
	}
	l.offers = before

	// what kp refuses, and then keeps nothing
	for _, c := range []struct {
		what, key, want string
		change          func()
	}{
		{"no such preset", goodKey, "the agents cannot work with @preset/other and this key: the provider answered with the error 404", func() { l.offers = nil }},
		{"no tool", goodKey, "the model answered without the tool", func() {
			l.offers = atOpenRouter("{}", "{}", "{}")
		}},
		{"a small one", goodKey, "must be between 100000 and 10000000 tokens, not 8192", func() { l.offers, l.listed = works(), `{"data":[{"id":"@preset/other","context_length":8192}]}` }},
		{"another key", "sk-or-v1-another-0123456789abcdef", "OpenRouter does not accept this key. Nothing changed", func() {}},
		{"offline", goodKey, "could not reach OpenRouter to look up the preset @preset/other", func() { l.env["KINGO_PROVIDER_URL"] = "http://127.0.0.1:1" }},
	} {
		c.change()
		if r := l.run(c.key+"\n", "keys", "add", "second", "--model", "@preset/other"); r.code != 1 || !strings.Contains(r.err, c.want) || !strings.Contains(r.err, "Nothing changed") {
			t.Errorf("%s: %d %s %s", c.what, r.code, r.out, r.err)
		}
		if r := l.run("", "keys"); strings.Contains(r.out, "second") {
			t.Errorf("%s: kp kept the key\n%s", c.what, r.out)
		}
		if c.key == goodKey {
			if r := l.run("", "keys", "model", "my own", "@preset/other"); r.code != 1 || !strings.Contains(r.err, c.want) || choices(t, l)["my-own"] != was {
				t.Errorf("%s, kp keys model: %d %s", c.what, r.code, r.err)
			}
		}
	}
	if r := l.run("", "keys", "model", "my own", "@preset/"); r.code != 2 {
		t.Errorf("no name: %d %s", r.code, r.err)
	}
}

// startEnv starts Claude Code in dir and returns its environment and
// settings.
func startEnv(t *testing.T, l *laptop, dir string) (string, map[string]any) {
	t.Helper()
	if r := l.run("", "kpc", dir); r.code != 0 {
		t.Fatalf("kpc: %d %q", r.code, r.err)
	}
	cfg := "" // the project's own
	for _, kv := range l.execEnv {
		if v, ok := strings.CutPrefix(kv, "CLAUDE_CONFIG_DIR="); ok {
			cfg = v
		}
	}
	return strings.Join(l.execEnv, "\n") + "\n", readJSON(t, filepath.Join(cfg, "kingo-settings.json"))["env"].(map[string]any)
}

// openCode is OpenCode's config after a dry start in dir.
func openCode(t *testing.T, l *laptop, dir string) map[string]any {
	t.Helper()
	l.env["KINGO_DRY_RUN"] = "1"
	defer delete(l.env, "KINGO_DRY_RUN")
	if r := l.run("", "kpo", dir); r.code != 0 {
		t.Fatalf("kpo: %d %q", r.code, r.err)
	}
	return readJSON(t, filepath.Join(agentDir(t, l, "opencode"), "opencode.json"))
}

// openCodeContext is where OpenCode's config conf says the model id
// compacts (limit.context), nil where it names none.
func openCodeContext(conf map[string]any, id string) any {
	models, _ := conf["providers"].(map[string]any)["openrouter"].(map[string]any)["models"].(map[string]any)
	model, _ := models[id].(map[string]any)
	limit, _ := model["limit"].(map[string]any)
	return limit["context"]
}

// A start takes the key's model: in Claude Code with where it compacts,
// in OpenCode with the model named for it. Without one, as before.
func TestKcTakesTheKeysModel(t *testing.T) {
	l := newLaptop(t)
	l.run(goodKey+"\n", "keys", "add", "mine")
	dir := newProject(t, l, "practice")
	installed(t, l, "nono", "claude")
	env, settings := startEnv(t, l, dir)
	if settings["ANTHROPIC_MODEL"] != "z-ai/glm-5.3-flash" || !strings.Contains(env, "\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=1048576\n") || strings.Contains(env, "AUTO_COMPACT") {
		t.Errorf("kingo-pod's model: %v\n%s", settings, env)
	}
	if or := openCode(t, l, dir)["providers"].(map[string]any)["openrouter"].(map[string]any); or["models"] != nil {
		t.Errorf("OpenCode names a model of its own: %v", or)
	}

	l.run("", "keys", "model", "mine", "openai/gpt-oss-20b")
	env, settings = startEnv(t, l, dir)
	for _, k := range []string{"ANTHROPIC_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL", "CLAUDE_CODE_SUBAGENT_MODEL"} {
		if settings[k] != "openai/gpt-oss-20b" {
			t.Errorf("%s: %v", k, settings[k])
		}
	}
	if !strings.Contains(env, "\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=131072\n") || !strings.Contains(env, "\nCLAUDE_CODE_AUTO_COMPACT_WINDOW=131072\n") {
		t.Errorf("where it compacts:\n%s", env)
	}
	// one that holds more compacts at what it holds, with no cap (Frank,
	// 8 Dec: "Deckel 200.000 aufheben"); Claude Code's window for a model
	// it knows at 1000000 at most
	l.run("", "keys", "model", "mine", "z-ai/glm-5.3-flash")
	if env, _ = startEnv(t, l, dir); !strings.Contains(env, "\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=1048576\n") || !strings.Contains(env, "\nCLAUDE_CODE_AUTO_COMPACT_WINDOW=1000000\n") {
		t.Errorf("where it compacts:\n%s", env)
	}
	l.run("", "keys", "model", "mine", "anthropic/claude-sonnet-5.5")
	if env, _ = startEnv(t, l, dir); !strings.Contains(env, "\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=1000000\n") || !strings.Contains(env, "\nCLAUDE_CODE_AUTO_COMPACT_WINDOW=1000000\n") {
		t.Errorf("where it compacts:\n%s", env)
	}
	// OpenCode: the model, the titles' model, and only limit.context of
	// its schema (2.4.3: limit.output keeps OpenCode's 32000)
	conf := openCode(t, l, dir)
	title := conf["agents"].(map[string]any)["title"].(map[string]any)["model"]
	models, _ := conf["providers"].(map[string]any)["openrouter"].(map[string]any)["models"].(map[string]any)
	limit, _ := models["anthropic/claude-sonnet-5.5"].(map[string]any)
	if conf["model"] != "openrouter/anthropic/claude-sonnet-5.5" || title != "openrouter/anthropic/claude-sonnet-5.5" || len(models) != 1 || len(limit) != 1 ||
		limit["limit"].(map[string]any)["context"] != float64(1000000) || len(limit["limit"].(map[string]any)) != 1 {
		t.Errorf("OpenCode: %v", conf)
	}
	if r := l.run("", "status"); !strings.Contains(r.out, "  AI         Anthropic: Claude Sonnet 5.5, paid with your key\n") {
		t.Errorf("status:\n%s", r.out)
	}
}

// --context makes the agents compact a session sooner, with a model the
// student names (part 8c); kp refuses what no model takes before it asks
// OpenRouter, and more than the model holds after.
func TestKeysContext(t *testing.T) {
	l := newLaptop(t)
	l.run(goodKey+"\n", "keys", "add", "mine")
	dir := newProject(t, l, "practice")
	installed(t, l, "nono", "claude")
	if r := l.run("", "keys", "model", "mine", "z-ai/glm-5.3-flash", "--context", "200000"); r.code != 0 || !strings.HasSuffix(r.out, " now, in every project.\n  They compact a session at 200000 tokens.\n") {
		t.Fatalf("model: %d %q %q", r.code, r.out, r.err)
	}
	if env, _ := startEnv(t, l, dir); !strings.Contains(env, "\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=200000\n") || !strings.Contains(env, "\nCLAUDE_CODE_AUTO_COMPACT_WINDOW=200000\n") {
		t.Errorf("Claude Code:\n%s", env)
	}
	if conf := openCode(t, l, dir); openCodeContext(conf, "z-ai/glm-5.3-flash") != float64(200000) {
		t.Errorf("OpenCode: %v", conf)
	}
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"keys", "model", "mine", "--context", "200000"}, 2, "kp: --context goes with a model's ID: kp keys model <name> <ID> --context <tokens>\n"},
		{[]string{"keys", "model", "mine", "default", "--context", "200000"}, 2, "kp: --context goes with a model's ID: kp keys model <name> <ID> --context <tokens>\n"},
		{[]string{"keys", "model", "mine", "openai/gpt-oss-20b", "--context", "99999"}, 2, "kp: the context of the model openai/gpt-oss-20b must be between 100000 and 10000000 tokens, not 99999\n"},
		{[]string{"keys", "model", "mine", "openai/gpt-oss-20b", "--context", "20000000"}, 2, "kp: the context of the model openai/gpt-oss-20b must be between 100000 and 10000000 tokens, not 20000000\n"},
		{[]string{"keys", "model", "mine", "openai/gpt-oss-20b", "--context", "150000"}, 1, "kp: openai/gpt-oss-20b holds 131072 tokens, so --context must be from 100000 to 131072, not 150000. Nothing changed\n"},
		{[]string{"keys", "add", "other", "--context", "150000"}, 2, "kp: --context goes with a model's ID: kp keys add <name> --model <ID> --context <tokens>\n"},
		{[]string{"keys", "add", "other", "--model", "openai/gpt-oss-20b", "--context", "150000"}, 1, "kp: openai/gpt-oss-20b holds 131072 tokens, so --context must be from 100000 to 131072, not 150000. Nothing changed\n"},
	} {
		if r := l.run(goodKey+"\n", c.args...); r.code != c.code || !strings.HasSuffix(r.err, c.want) {
			t.Errorf("%v: %d %q", c.args, r.code, r.err)
		}
	}
	if env, _ := startEnv(t, l, dir); !strings.Contains(env, "\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=200000\n") {
		t.Errorf("a refusal changed the choice:\n%s", env)
	}
	if r := l.run("", "keys"); strings.Contains(r.out, "other") {
		t.Errorf("a refused key was kept:\n%s", r.out)
	}
	if r := l.run(goodKey+"\n", "keys", "add", "other", "--model", "openai/gpt-oss-20b", "--context", "120000"); r.code != 0 || !strings.Contains(r.out, "  With it, the agents take the model OpenAI: gpt-oss-20b, in every project.\n  They compact a session at 120000 tokens.\n") {
		t.Errorf("add: %d %q %q", r.code, r.out, r.err)
	}
	if data, _ := os.ReadFile(l.places.ModelsFile()); !strings.Contains(string(data), "[key.other]\nmodel = 'openai/gpt-oss-20b'\nname = 'OpenAI: gpt-oss-20b'\ncontext = 120000\n") {
		t.Errorf("models.toml:\n%s", data)
	}
}

// A course's context alone is for kingo-pod's model: its agents compact a
// session there (part 8c).
func TestCourseContextAlone(t *testing.T) {
	l := newLaptop(t)
	l.run(goodKey+"\n", "keys", "add", "OpenRouter course key")
	courseDir := installCourseWith(t, l, `openrouter = { for = ["agents"], context = 200000 }`)
	installed(t, l, "nono", "claude")
	env, settings := startEnv(t, l, courseDir)
	if settings["ANTHROPIC_MODEL"] != "z-ai/glm-5.3-flash" || !strings.Contains(env, "\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=200000\n") || !strings.Contains(env, "\nCLAUDE_CODE_AUTO_COMPACT_WINDOW=200000\n") {
		t.Errorf("Claude Code: %v\n%s", settings, env)
	}
	if conf := openCode(t, l, courseDir); conf["model"] != "openrouter/z-ai/glm-5.3-flash" || openCodeContext(conf, "z-ai/glm-5.3-flash") != float64(200000) {
		t.Errorf("OpenCode: %v", conf)
	}
	if r := l.run("", "keys", "model", "OpenRouter course key"); r.code != 0 || r.out != "Your key \"OpenRouter course key\" is your course's OpenRouter key. Its agents take the course's model, GLM 5.3 Flash.\n  They compact a session at 200000 tokens.\n" {
		t.Errorf("show: %d %q %q", r.code, r.out, r.err)
	}
}

// installCourseWith installs a course whose OpenRouter key has the line
// line, through a course package, as a student does; the project of the
// course takes the course key.
func installCourseWith(t *testing.T, l *laptop, line string) string {
	t.Helper()
	if r := l.run("", "install", offerCourseWith(t, l, line)); r.code != 0 {
		t.Fatalf("install: %s %s", r.out, r.err)
	}
	return filepath.Join(l.places.Home, "ai-mba-2027")
}

// offerCourseWith is the address of the course ai-mba-2027 with line for its
// OpenRouter key.
func offerCourseWith(t *testing.T, l *laptop, line string) string {
	t.Helper()
	srv := tlsServer(t, l)
	if r := l.run("", "course", "new", "~/courses/ai-mba-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	setKeyLine(t, filepath.Join(l.places.Home, "courses", "ai-mba-2027"), starterKeyLine, line)
	srv.put("/ai-mba-2027.kp", buildCourse(t, l, "ai-mba-2027", "1.0.0", "First version.", "", nil))
	return l.tls.URL + "/ai-mba-2027.kp"
}

// A course key takes the model the course names, with its context, and
// the student cannot change it; a key of their own takes theirs, also in
// the course's project, as the refusal advises.
func TestCourseKeyTakesTheCoursesModel(t *testing.T) {
	l := newLaptop(t)
	l.run(goodKey+"\n", "keys", "add", "OpenRouter course key")
	courseDir := installCourseWith(t, l, gptLine)
	installed(t, l, "nono", "claude")
	env, settings := startEnv(t, l, courseDir)
	if settings["ANTHROPIC_MODEL"] != "openai/gpt-oss-20b" || !strings.Contains(env, "\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=131072\n") {
		t.Errorf("the course's model: %v\n%s", settings, env)
	}
	// in a project without a course too: the key is the course's
	practice := newProject(t, l, "practice")
	if _, settings := startEnv(t, l, practice); settings["ANTHROPIC_MODEL"] != "openai/gpt-oss-20b" {
		t.Errorf("elsewhere: %v", settings)
	}
	want := `kp: your key "OpenRouter course key" is your course's OpenRouter key, so its agents take the course's model, openai/gpt-oss-20b. Nothing changed. To use another model, add a key of your own with it, then pick that key for your project in kp projects (Choose its keys): kp keys add <name> --model <ID>` + "\n"
	if r := l.run("", "keys", "model", "OpenRouter course key", "openai/gpt-oss-20b"); r.code != 1 || r.err != want {
		t.Errorf("model: %d %q", r.code, r.err)
	}
	if r := l.run(goodKey+"\n", "keys", "add", "OpenRouter course key", "--replace", "--model", "openai/gpt-oss-20b"); r.code != 1 || r.err != want {
		t.Errorf("add: %d %q", r.code, r.err)
	}
	if r := l.run("", "keys", "model", "OpenRouter course key"); r.code != 0 || r.out != "Your key \"OpenRouter course key\" is your course's OpenRouter key. Its agents take the course's model, openai/gpt-oss-20b.\n  They compact a session at 131072 tokens.\n" {
		t.Errorf("show: %d %q %q", r.code, r.out, r.err)
	}
	// a course key that no project takes: the one course kp installed on
	// this laptop, also beside a teacher's preview
	installCourse(t, l, "", "ai-mba-2027-preview", "1.0.0", "First version.", nil)
	l.run(goodKey+"\n", "keys", "add", "OpenRouter course key 2")
	if r := l.run("", "keys"); !strings.Contains(r.out, "OpenRouter course key   openrouter · sk-or-v1-…3f9a · model openai/gpt-oss-20b, the course ai-mba-2027's · ") ||
		!strings.Contains(r.out, "OpenRouter course key 2 openrouter · sk-or-v1-…3f9a · model openai/gpt-oss-20b, the course ai-mba-2027's · ") {
		t.Errorf("the list:\n%s", r.out)
	}

	// the way the refusal names: a key of one's own, picked for the project
	if r := l.run(goodKey+"\n", "keys", "add", "mine", "--model", "anthropic/claude-sonnet-5.5"); r.code != 0 {
		t.Fatalf("add mine: %q", r.err)
	}
	pickKey(t, l, courseDir, "mine")
	if _, settings := startEnv(t, l, courseDir); settings["ANTHROPIC_MODEL"] != "anthropic/claude-sonnet-5.5" {
		t.Errorf("mine in the course: %v", settings["ANTHROPIC_MODEL"])
	}
	// without a choice, a key of one's own takes the course's model in its
	// project, and kingo-pod's elsewhere
	l.run("", "keys", "model", "mine", "default")
	if _, settings := startEnv(t, l, courseDir); settings["ANTHROPIC_MODEL"] != "openai/gpt-oss-20b" {
		t.Errorf("mine without a model, in the course: %v", settings["ANTHROPIC_MODEL"])
	}
	pickKey(t, l, practice, "mine")
	if _, settings := startEnv(t, l, practice); settings["ANTHROPIC_MODEL"] != "z-ai/glm-5.3-flash" {
		t.Errorf("mine without a model, elsewhere: %v", settings["ANTHROPIC_MODEL"])
	}
}

// A course's preset is only for the keys of the course's account: a key of
// one's own without a choice takes kingo-pod's model in the course too.
func TestOwnKeyInACourseWithAPreset(t *testing.T) {
	l := newLaptop(t)
	l.run(goodKey+"\n", "keys", "add", "OpenRouter course key")
	dir := installCourseWith(t, l, presetLine)
	installed(t, l, "nono", "claude")
	// without a context in the course's line: the least that the agents take
	if env, settings := startEnv(t, l, dir); settings["ANTHROPIC_MODEL"] != "@preset/my-class" || !strings.Contains(env, "\nCLAUDE_CODE_MAX_CONTEXT_TOKENS=100000\n") {
		t.Errorf("the course's key: %v\n%s", settings, env)
	}
	const note = "  The model of the course works only with the course's key. With your key \"mine\", the agents take GLM 5.3 Flash. To choose another model: kp keys model \"mine\" <ID>\n"
	if r := l.run(goodKey+"\n", "keys", "add", "mine"); r.code != 0 || strings.Contains(r.out, "@preset") {
		t.Errorf("a key of one's own: %d %s %s", r.code, r.out, r.err)
	}
	if out := pickKey(t, l, dir, "mine"); !strings.HasSuffix(out, note) {
		t.Errorf("kp projects does not say that the preset is not for this key:\n%s", out)
	}
	if _, settings := startEnv(t, l, dir); settings["ANTHROPIC_MODEL"] != "z-ai/glm-5.3-flash" {
		t.Errorf("one's own key: %v", settings["ANTHROPIC_MODEL"])
	}
	a, _ := l.app()
	ms, _ := a.loadModels(nil, nil)
	if note := ms.presetNote(&project.Project{Course: "ai-mba-2027"}, keys.Key{Name: "OpenRouter course key", Kind: "openrouter"}); note != "" {
		t.Errorf("the course's key: %s", note)
	}
	l.run(goodKey+"\n", "keys", "add", "other")
	if r := l.run("", "kpc", dir, "--key", "other"); r.code != 0 || !strings.Contains(r.err, strings.ReplaceAll(note, `"mine"`, `"other"`)) {
		t.Errorf("kpc --key: %d %s", r.code, r.err)
	}
}

// A new key of a course whose model is a preset tries it at once: a key
// from another account shows when the student pastes it, not at the
// agent's start. kp keeps the key either way.
func TestCourseKeyTriesThePreset(t *testing.T) {
	l := newLaptop(t)
	installCourseWith(t, l, presetLine)
	r := l.run(goodKey+"\n", "keys", "add", "OpenRouter ai-mba-2027 key")
	if r.code != 0 || !strings.Contains(r.out, "! The agents cannot work with @preset/my-class and this key: the provider answered with the error 404. ") ||
		!strings.Contains(r.out, "The preset is your course's: ask your teacher for a key from the course's account, then run: kp keys add \"OpenRouter ai-mba-2027 key\" --replace\n") {
		t.Errorf("another account: %d %s %s", r.code, r.out, r.err)
	}
	// OpenRouter is busy, or the preset's model takes no tools: no other key helps
	for status, want := range map[int]string{
		429: "! The preset @preset/my-class could not be tried now: the provider answered with the error 429. Your key may still be right. Try kpc later\n",
		0:   "! The agents cannot work with @preset/my-class: the model answered without the tool. The model of the preset must use tools. The preset is your course's: tell your teacher\n",
	} {
		l.offers, l.status = atOpenRouter("{}", "{}", "{}"), atOpenRouter(status, status, status)
		if r := l.run(goodKey+"\n", "keys", "add", "OpenRouter ai-mba-2027 key", "--replace"); r.code != 0 || !strings.Contains(r.out, want) {
			t.Errorf("%d: %d %s %s", status, r.code, r.out, r.err)
		}
	}
	l.status = nil
	// of the model that answered, kp says nothing for a course's preset: it
	// keeps none, and kp keys shows the course's line (code review, 30 Dec 2026)
	l.offers = atOpenRouter(naming("z-ai/glm-5.3-flash", usedMessages), usedChat, usedResponses)
	if r := l.run(goodKey+"\n", "keys", "add", "OpenRouter ai-mba-2027 key", "--replace"); r.code != 0 || !strings.Contains(r.out, "kingo-pod asks @preset/my-class to use a tool, as the agents do. This may take a minute …\n✓ It did.\n") ||
		strings.Contains(r.out, "The preset took") || len(choices(t, l)) != 0 {
		t.Errorf("the course's: %d %s %s", r.code, r.out, r.err)
	}

	// kp course build tries it with this key too
	dir := filepath.Join(l.places.Home, "courses", "ai-mba-2027")
	setKeyLine(t, dir, presetLine, `openrouter = { for = ["agents"], model = "@preset/my-class", context = 200000 }`)
	setVersion(t, dir, "1.1.0", "A larger context.")
	if r := l.run("", "course", "build", dir); r.code != 0 || !strings.Contains(r.out, "kingo-pod tries the course's preset with your key \"OpenRouter ai-mba-2027 key\".\n") || !strings.Contains(r.out, "✓ It did.\n") ||
		strings.Contains(r.out, "The preset took") {
		t.Errorf("build: %d %s %s", r.code, r.out, r.err)
	}
	l.offers = nil
	setKeyLine(t, dir, `openrouter = { for = ["agents"], model = "@preset/my-class", context = 200000 }`, `openrouter = { for = ["agents"], model = "@preset/other" }`)
	setVersion(t, dir, "1.2.0", "Another preset.")
	if r := l.run("", "course", "build", dir); r.code != 0 || !strings.Contains(r.out, "! The agents cannot work with @preset/other and this key: ") {
		t.Errorf("build with a preset that is not there: %d %s %s", r.code, r.out, r.err)
	}
	// also when the course's line stays: the preset may have changed
	l.offers = atOpenRouter(usedMessages, usedChat, usedResponses)
	setVersion(t, dir, "1.3.0", "The same preset.")
	if r := l.run("", "course", "build", dir); r.code != 0 || !strings.Contains(r.out, "✓ It did.\n") {
		t.Errorf("build with the same preset: %d %s %s", r.code, r.out, r.err)
	}
}

// A student's key from another course may come from another account: kp
// install tries the preset with it, and kp projects says so.
func TestPresetWithAnotherCoursesKey(t *testing.T) {
	l := newLaptop(t)
	old := practice(t, l)
	installCourse(t, l, old, "ai-mba-2026", "1.0.0", "First version.", nil)
	l.run("", "keys", "remove", "course key", "--yes")
	if r := l.run(goodKey+"\n", "keys", "add", "OpenRouter ai-mba-2026 key"); r.code != 0 || strings.Contains(r.out, "@preset") {
		t.Fatalf("the key of 2026: %d %s %s", r.code, r.out, r.err)
	}
	r := l.run("", "install", offerCourseWith(t, l, presetLine))
	if r.code != 0 || !strings.Contains(r.out, "! The agents cannot work with @preset/my-class and this key: the provider answered with the error 404. ") || strings.Contains(r.out, "is named after another course") ||
		!strings.Contains(r.out, "for a key from the course's account, then run: kp keys add \"OpenRouter ai-mba-2027 key\"\n") {
		t.Errorf("install: %d %s %s", r.code, r.out, r.err)
	}
	a, _ := l.app()
	ms, _ := a.loadModels(nil, nil)
	k := keys.Key{Name: "OpenRouter ai-mba-2026 key", Kind: "openrouter"}
	if note := ms.presetNote(&project.Project{Course: "ai-mba-2027"}, k); note != "  Your key \"OpenRouter ai-mba-2026 key\" is named after another course. If the agents get no answer with it here, ask your teacher for a key of this course.\n" {
		t.Errorf("kp projects: %s", note)
	}
	if note := ms.presetNote(&project.Project{Course: "ai-mba-2026"}, k); note != "" {
		t.Errorf("a course without a preset: %s", note)
	}
}

// The model of a key at an address of its own may have the name of a preset:
// kp never tries it at OpenRouter, where this key does not belong.
func TestPresetNameAtAnotherAddress(t *testing.T) {
	l := newLaptop(t)
	l.listed = `{"data":[{"id":"@preset/my-class","context_length":200000}]}`
	l.offers = map[string]string{"/api.x.example.com/v1/messages": usedMessages}
	for _, more := range [][]string{{"--address", "https://api.x.example.com/v1", "--model", "@preset/my-class"}, {"--replace"}} {
		if r := l.run("sk-kt-0123456789abcdef\n", append([]string{"keys", "add", "mine"}, more...)...); r.code != 0 {
			t.Fatalf("%v: %d %s %s", more, r.code, r.out, r.err)
		}
	}
	if len(l.asked) == 0 || slices.ContainsFunc(l.asked, func(p string) bool { return strings.Contains(p, "openrouter.ai") }) {
		t.Errorf("kp asked %v", l.asked)
	}
}

// pickKey gives the project in dir the OpenRouter key name, as kp
// projects → Choose its keys does: Space unticks the course key, Down,
// Space ticks the key, Enter saves. It returns what kp says.
func pickKey(t *testing.T, l *laptop, dir, name string) string {
	t.Helper()
	a, out := l.app()
	list, err := project.Load(l.places.ProjectsFile())
	if err != nil {
		t.Fatal(err)
	}
	f, _ := keys.Load(l.places.KeysFile())
	var p *project.Project
	for i := range list.Projects {
		if list.Projects[i].Dir == dir {
			p = &list.Projects[i]
		}
	}
	var moves strings.Builder
	for _, k := range f.Keys {
		if k.ID() == p.Keys["openrouter"] || k.Name == name {
			moves.WriteString(" ")
		}
		moves.WriteString("\x1b[B")
	}
	a.In = strings.NewReader(moves.String() + "\r")
	if err := a.projectKeys(list, p, f); err != nil || p.Keys["openrouter"] != keys.ID(name) {
		t.Fatalf("pick %s: %v %v\n%s", name, err, p.Keys, out)
	}
	return out.String()
}

// One course key for two courses, as kp install offers: each course's
// project takes its course's model.
func TestTwoCoursesOneKey(t *testing.T) {
	l := newLaptop(t)
	a := practice(t, l)
	b := newProject(t, l, "hw3")
	installed(t, l, "nono", "claude")
	installCourse(t, l, a, "course-a", "1.0.0", "First version.", nil)
	setKeyLine(t, filepath.Join(l.places.Courses(), "course-a", "1.0.0"), starterKeyLine, gptLine)
	installCourse(t, l, b, "course-b", "1.0.0", "First version.", nil)
	if _, s := startEnv(t, l, b); s["ANTHROPIC_MODEL"] != "z-ai/glm-5.3-flash" {
		t.Errorf("course-b: %v", s["ANTHROPIC_MODEL"])
	}
	if _, s := startEnv(t, l, a); s["ANTHROPIC_MODEL"] != "openai/gpt-oss-20b" {
		t.Errorf("course-a: %v", s["ANTHROPIC_MODEL"])
	}
}

// A course key named after its course takes that course's model outside
// a course's project, not the model of the first project that takes it;
// in a course's project that takes it, the project's course's, as one key
// may serve two courses.
func TestCourseKeyByItsName(t *testing.T) {
	l := newLaptop(t)
	installed(t, l, "nono", "claude")
	if r := l.run(goodKey+"\n", "keys", "add", "OpenRouter course-a key"); r.code != 0 {
		t.Fatalf("keys add: %q", r.err)
	}
	b := newProject(t, l, "hw3") // first: the old way would take its course's model
	a := newProject(t, l, "practice")
	own := newProject(t, l, "thesis")
	installCourse(t, l, b, "course-b", "1.0.0", "First version.", nil)
	installCourse(t, l, a, "course-a", "1.0.0", "First version.", nil)
	setKeyLine(t, filepath.Join(l.places.Courses(), "course-a", "1.0.0"), starterKeyLine, gptLine)
	if _, s := startEnv(t, l, b); s["ANTHROPIC_MODEL"] != "z-ai/glm-5.3-flash" {
		t.Errorf("course-b's project: %v", s["ANTHROPIC_MODEL"])
	}
	if _, s := startEnv(t, l, own); s["ANTHROPIC_MODEL"] != "openai/gpt-oss-20b" {
		t.Errorf("a project of one's own: %v", s["ANTHROPIC_MODEL"])
	}
	if r := l.run("", "keys", "model", "OpenRouter course-a key", "z-ai/glm-5.3-flash"); r.code != 1 || !strings.Contains(r.err, "is your course's OpenRouter key") {
		t.Errorf("keys model: %d %q", r.code, r.err)
	}
	// kp cannot read course-a any more: kpc stops, never kingo-pod's model
	// on the course's key unasked (Frank, 12 Dec 2026)
	if err := os.WriteFile(filepath.Join(l.places.Courses(), "course-a", "1.0.0", course.SpecFile), []byte("not = [toml"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := l.run("", "kpc", own); r.code != 1 || !strings.Contains(r.err, `your key "OpenRouter course-a key" is the course course-a's OpenRouter key, and kingo-pod cannot read that course on this laptop`) {
		t.Errorf("kpc with an unreadable course: %d %q", r.code, r.err)
	}
	if r := l.run("", "keys"); !strings.Contains(r.out, "unknown: kingo-pod cannot read the course course-a") {
		t.Errorf("keys with an unreadable course: %q %q", r.out, r.err)
	}
	if r := l.run("", "keys", "model", "OpenRouter course-a key"); r.code != 1 || !strings.Contains(r.err, "The agents do not start with this key until kingo-pod can read the course") {
		t.Errorf("keys model with an unreadable course: %d %q", r.code, r.err)
	}
}

// A key named after a course whose newest version cannot be read stays
// that course's; it never takes the one other course on the laptop
// (third code review).
func TestCourseKeyOfAnUnreadableCourse(t *testing.T) {
	l := newLaptop(t)
	installListed(t, l, "ai-mba-2027")
	mkdirs(t, filepath.Join(l.places.Course("abp-preview"), "1.0.0"))
	a, _ := l.app()
	m, err := a.loadModels(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := m.courseOf("OpenRouter abp key", nil); got != "abp-preview" {
		t.Errorf("the course of the key: %q", got)
	}
	if got := m.courseOf("OpenRouter course key", nil); got != "ai-mba-2027" {
		t.Errorf("a name from before: %q", got)
	}
}

// setKeyLine puts line in place of the line was in the course in dir.
func setKeyLine(t *testing.T, dir, was, line string) {
	t.Helper()
	p := filepath.Join(dir, course.SpecFile)
	data, _ := os.ReadFile(p)
	s := strings.Replace(string(data), "\n"+was+"\n", "\n"+line+"\n", 1)
	if s == string(data) {
		t.Fatalf("no line %s in %s", was, p)
	}
	os.WriteFile(p, []byte(s), 0o644)
}

// kp course build looks the course's model up, and its context; it asks
// again only when they changed since the last build.
func TestCourseBuildChecksTheModel(t *testing.T) {
	l := newLaptop(t)
	dir := filepath.Join(l.places.Home, "courses", "ai-mba-2027")
	if r := l.run("", "course", "new", "~/courses/ai-mba-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	line := starterKeyLine
	for _, c := range []struct{ line, want string }{
		{`openrouter = { for = ["agents"], model = "openai/gpt-oss-20b" }`, "the key openrouter names the model openai/gpt-oss-20b, but not how many tokens it holds"},
		{`openrouter = { for = ["agents"], model = "openai/gpt-oss-20b", context = 150000 }`, "says that openai/gpt-oss-20b holds 150000 tokens, but OpenRouter says it holds 131072. Write context = 131072"},
		{`openrouter = { for = ["agents"], model = "anthropic/claude-sonet-5.5", context = 131072 }`, "Did you mean anthropic/claude-sonnet-5.5?"},
		{`openrouter = { for = ["agents"], model = "tiny/small-8k", context = 100000 }`, "tiny/small-8k holds only 8192 tokens"},
		// a context alone is for kingo-pod's model, checked as any (part 8c)
		{`openrouter = { for = ["agents"], context = 2000000 }`, "says that z-ai/glm-5.3-flash holds 2000000 tokens, but OpenRouter says it holds 1048576. Write context = 1048576"},
	} {
		setKeyLine(t, dir, line, c.line)
		line = c.line
		if r := l.run("", "course", "build", dir); r.code != 1 || !strings.Contains(r.err, c.want) {
			t.Errorf("%s: %d %q", c.line, r.code, r.err)
		}
	}
	setKeyLine(t, dir, line, gptLine)
	l.models = "http://127.0.0.1:1/none"
	if r := l.run("", "course", "build", dir); r.code != 1 || !strings.Contains(r.err, "the model of the key openrouter in kingo-pod-course.toml: kp course build looks it up at OpenRouter, which did not answer. Try again when this computer is online") {
		t.Errorf("offline: %d %q", r.code, r.err)
	}
	l.models = ""
	if r := l.run("", "course", "build", dir); r.code != 0 {
		t.Fatalf("a model that holds enough: %d %q", r.code, r.err)
	}
	// offline, the same model and context build without OpenRouter
	l.models = "http://127.0.0.1:1/none"
	setVersion(t, dir, "1.1.0", "Again.")
	if r := l.run("", "course", "build", dir); r.code != 0 {
		t.Errorf("unchanged, offline: %d %q", r.code, r.err)
	}
	setKeyLine(t, dir, gptLine, strings.Replace(gptLine, "131072", "100000", 1))
	// what this computer can check comes first: the version
	if r := l.run("", "course", "build", dir); r.code != 1 || !strings.Contains(r.err, "Raise the version") {
		t.Errorf("the same version: %d %q", r.code, r.err)
	}
	setVersion(t, dir, "1.2.0", "Less context.")
	if r := l.run("", "course", "build", dir); r.code != 1 || !strings.Contains(r.err, "which did not answer") {
		t.Errorf("changed, offline: %d %q", r.code, r.err)
	}
	// a preset, which only a key of its account sees (TestCourseKeyTriesThePreset)
	l.models = "http://127.0.0.1:1/none"
	setKeyLine(t, dir, strings.Replace(gptLine, "131072", "100000", 1), presetLine)
	if r := l.run("", "course", "build", dir); r.code != 0 || !strings.Contains(r.out, "! kingo-pod did not try the preset @preset/my-class, as only a key from its OpenRouter account can. If you add one, the next build tries it: kp keys add \"OpenRouter ai-mba-2027 key\"\n") {
		t.Errorf("a preset: %d %q %q", r.code, r.out, r.err)
	}
	setKeyLine(t, dir, presetLine, strings.Replace(gptLine, "131072", "100000", 1))
	setVersion(t, dir, "1.3.0", "Back.")
	// whether a provider keeps what it gets is no longer the build's
	// (Frank, 12 Dec 2026: "Auch bei OpenRouter weg")
	l.models = ""
	setKeyLine(t, dir, strings.Replace(gptLine, "131072", "100000", 1), `openrouter = { for = ["agents"], model = "keeps/everything", context = 200000 }`)
	if r := l.run("", "course", "build", dir); r.code != 0 {
		t.Errorf("a model whose providers keep what they get: %d %q", r.code, r.err)
	}
}

// The starter of a course names kingo-pod's model.
func TestStarterNamesTheModel(t *testing.T) {
	if !strings.Contains(course.Starter("ai-mba-2027", 2027)[course.SpecFile], "the agents take "+keys.KingoModelName+".") {
		t.Errorf("the starter does not name %s", keys.KingoModelName)
	}
}

// Keys that came or went while kp asked OpenRouter: kp stops, and asks
// no question for nothing.
func TestKeysAddChangedMeanwhile(t *testing.T) {
	l := newLaptop(t)
	l.lookup = func() { l.run(goodKey+"\n", "keys", "add", "mine") }
	r := l.run(goodKey+"\n", "keys", "add", "mine", "--model", "openai/gpt-oss-20b")
	if r.code != 1 || !strings.Contains(r.err, `your keys changed while kingo-pod asked OpenRouter. Nothing changed. Run it again: kp keys add "mine" --model openai/gpt-oss-20b`) {
		t.Errorf("%d %q", r.code, r.err)
	}
	if len(choices(t, l)) != 0 {
		t.Errorf("chosen %v", choices(t, l))
	}
}

// kp status names the model also where kpc asks which key: the course's
// in its project.
func TestStatusModelWithoutOneKey(t *testing.T) {
	l := newLaptop(t)
	dir := newProject(t, l, "practice") // no key yet: the project has none
	installCourse(t, l, dir, "ai-mba-2027", "1.0.0", "First version.", nil)
	setKeyLine(t, filepath.Join(l.places.Courses(), "ai-mba-2027", "1.0.0"), starterKeyLine, gptLine)
	l.run(goodKey+"\n", "keys", "add", "mine")
	l.run(goodKey+"\n", "keys", "add", "other")
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, "  AI         openai/gpt-oss-20b, paid with your key\n") {
		t.Errorf("status:\n%s", r.out)
	}
}

// A models.toml kp cannot read: every place says so, none takes another
// model.
func TestBrokenModelsFile(t *testing.T) {
	l := newLaptop(t)
	l.run(goodKey+"\n", "keys", "add", "mine")
	dir := newProject(t, l, "practice")
	installed(t, l, "nono", "claude")
	os.WriteFile(l.places.ModelsFile(), []byte("[key.mine\n"), 0o600)
	cannot := "kingo-pod cannot read the models of your keys (~/.config/kingo-pod/models.toml): there is a mistake in it"
	if r := l.run("", "kpc", dir); r.code != 1 || !strings.Contains(r.err, cannot) {
		t.Errorf("kpc: %d %q", r.code, r.err)
	}
	if r := l.run("", "keys", "model", "mine", "openai/gpt-oss-20b"); r.code != 1 || !strings.Contains(r.err, cannot) {
		t.Errorf("keys model: %d %q", r.code, r.err)
	}
	if r := l.run("", "keys"); !strings.Contains(r.err, cannot) || !strings.Contains(r.out, " · model unknown: kingo-pod cannot read models.toml · ") {
		t.Errorf("keys: %q %q", r.out, r.err)
	}
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, cannot) || !strings.Contains(r.out, "  AI         the model that models.toml names, which kingo-pod cannot read, paid with your key\n") {
		t.Errorf("status:\n%s", r.out)
	}
}

// kp keys model's question takes only an ID, default or nothing.
func TestModelAnswer(t *testing.T) {
	for in, ok := range map[string]bool{"": true, " default ": true, "openai/gpt-oss-20b ": true, "gpt oss": false, "claude": false} {
		if err := modelAnswer(in); (err == nil) != ok {
			t.Errorf("%q: %v", in, err)
		}
	}
}

// The model of the course as the start takes the course: a version older
// than the project's does not count, so neither does its model.
func TestKcModelOfTheCourseItTakes(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	installCourse(t, l, dir, "ai-mba-2027", "1.1.0", "Second version.", nil)
	startEnv(t, l, dir)
	os.RemoveAll(filepath.Join(l.places.Courses(), "ai-mba-2027", "1.1.0"))
	installCourse(t, l, dir, "ai-mba-2027", "1.0.0", "First version.", nil)
	setKeyLine(t, filepath.Join(l.places.Courses(), "ai-mba-2027", "1.0.0"), starterKeyLine, gptLine)
	if _, s := startEnv(t, l, dir); s["ANTHROPIC_MODEL"] != "z-ai/glm-5.3-flash" {
		t.Errorf("the model of a version the project is past: %v", s["ANTHROPIC_MODEL"])
	}
}

// For a model that no provider keeps nothing of, kp keys says so, and
// takes it: the student's own key pays.
func TestKeysModelThatKeeps(t *testing.T) {
	l := newLaptop(t)
	r := l.run(goodKey+"\n", "keys", "add", "mine", "--model", "keeps/everything")
	note := "  The providers of Keeps Everything at OpenRouter may keep what your agent sends: none of them promises to keep nothing.\n"
	if r.code != 0 || !strings.Contains(r.out, note) {
		t.Errorf("add: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "keys", "model", "mine", "openai/gpt-oss-20b"); r.code != 0 || strings.Contains(r.out, "may keep") {
		t.Errorf("a model that keeps nothing: %q", r.out)
	}
	if r := l.run("", "keys", "model", "mine", "keeps/everything"); r.code != 0 || !strings.Contains(r.out, note) {
		t.Errorf("model: %q", r.out)
	}
	l.zdr = "http://127.0.0.1:1/none"
	if r := l.run("", "keys", "model", "mine", "openai/gpt-oss-20b"); r.code != 0 || !strings.Contains(r.out, "kingo-pod could not ask OpenRouter whether the providers of OpenAI: gpt-oss-20b keep what your agent sends") {
		t.Errorf("offline: %q", r.out)
	}
}

// A models.toml kp cannot read stops only a start with a key of one's own;
// with a course key or an Anthropic key the agent starts, with one line.
func TestBrokenModelsFileStopsOnlyOwnKeys(t *testing.T) {
	cannot := "! kingo-pod cannot read the models of your keys (~/.config/kingo-pod/models.toml)"
	for _, c := range []struct{ name, key string }{{"course key", goodKey}, {"claude", anthropicKey}} {
		l := newLaptop(t)
		l.run(c.key+"\n", "keys", "add", c.name)
		dir := newProject(t, l, "practice")
		installed(t, l, "nono", "claude")
		os.WriteFile(l.places.ModelsFile(), []byte("[key.mine\n"), 0o600)
		if r := l.run("", "kpc", dir); r.code != 0 || strings.Count(r.err, cannot) != 1 {
			t.Errorf("%s: %d %q", c.name, r.code, r.err)
		}
		// nothing to forget for a key that is not OpenRouter's
		if c.name == "claude" {
			if r := l.run("", "keys", "remove", "claude", "--yes"); r.code != 0 || strings.Contains(r.err, "could not forget") {
				t.Errorf("remove: %d %q", r.code, r.err)
			}
		}
	}
}

// kp keys offers a model to choose only where one can be chosen.
func TestKeyActions(t *testing.T) {
	has := func(km keyModel) bool {
		return slices.ContainsFunc(keyActions(km), func(c choice) bool { return c.value == "model" })
	}
	if has(keyModel{From: fromCourse, Course: "ai-mba-2027"}) || has(keyModel{}) {
		t.Error("a model to choose for a course key or an Anthropic key")
	}
	if !has(keyModel{From: fromKingo}) || !has(keyModel{From: fromChoice}) {
		t.Error("no model to choose for a key of one's own")
	}
}
