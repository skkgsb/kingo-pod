package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

func someKeys() *keys.File {
	return &keys.File{Keys: []keys.Key{
		{Name: "course key", Kind: "openrouter", Value: "sk-or-v1-a"},
		{Name: "my own", Kind: "openrouter", Value: "sk-or-v1-b"},
		{Name: "claude", Kind: "anthropic", Value: "sk-ant-api03-c"},
		{Name: "naver", Kind: "naver", Value: "n"},
	}}
}

func keyName(k *keys.Key) string {
	if k == nil {
		return "-"
	}
	return k.Name
}

// Which key an agent takes in a project, without asking.
func TestAgentKey(t *testing.T) {
	f := someKeys()
	for _, c := range []struct {
		p      *project.Project
		agent  string
		want   string
		choose bool
	}{
		{&project.Project{Keys: map[string]string{"openrouter": "my-own"}}, "claude", "my own", false},
		{&project.Project{Keys: map[string]string{"anthropic": "claude"}}, "claude", "claude", false},
		{&project.Project{Keys: map[string]string{"anthropic": "claude", "openrouter": "course-key"}}, "claude", "course key", false},
		{&project.Project{Keys: map[string]string{"anthropic": "claude", "openrouter": "course-key"}, Agents: "anthropic"}, "claude", "claude", false},
		{&project.Project{Keys: map[string]string{"anthropic": "claude", "openrouter": "course-key"}, Agents: "anthropic"}, "opencode", "course key", false},
		// ko in a project with only Anthropic's: it asks among OpenRouter's
		{&project.Project{Keys: map[string]string{"anthropic": "claude"}}, "opencode", "-", true},
		// a key that is gone, or of another kind under the kind's name, counts not
		{&project.Project{Keys: map[string]string{"openrouter": "gone"}}, "claude", "-", true},
		{&project.Project{Keys: map[string]string{"openrouter": "claude"}}, "claude", "-", true},
		{nil, "claude", "-", true},
		{&project.Project{Keys: map[string]string{"naver": "naver"}}, "claude", "-", true},
	} {
		k, choose := agentKey(f, c.p, nil, builtinFor(c.agent))
		if keyName(k) != c.want || choose != c.choose {
			t.Errorf("%+v %s: %s %v, want %s %v", c.p, c.agent, keyName(k), choose, c.want, c.choose)
		}
	}
	// only one key the agent can use: that one
	one := &keys.File{Keys: []keys.Key{{Name: "claude", Kind: "anthropic", Value: "x"}, {Name: "naver", Kind: "naver", Value: "n"}}}
	if k, choose := agentKey(one, &project.Project{}, nil, builtinFor("claude")); keyName(k) != "claude" || choose {
		t.Errorf("only one: %s %v", keyName(k), choose)
	}
	if k, choose := agentKey(one, &project.Project{}, nil, builtinFor("opencode")); k != nil || choose {
		t.Errorf("opencode, only Anthropic's: %s %v", keyName(k), choose)
	}
}

// builtinFor says whether the agent can use a key of a provider kp knows.
func builtinFor(agent string) func(keys.Key) bool {
	return func(k keys.Key) bool {
		p, ok := provider.Builtin(k.Kind)
		return ok && p.Speaks(provider.AgentAPI(agent))
	}
}

// A course that names its provider for the agents: its key comes before
// OpenRouter's, unless the student chose OpenRouter's; an agent whose API
// it does not offer takes OpenRouter's (plan "Anbieter mit Adresse", part
// C).
func TestAgentKeyNamed(t *testing.T) {
	f := &keys.File{Keys: []keys.Key{
		{Name: "OpenRouter ai-mba-2027 key", Kind: "openrouter", Value: "sk-or-v1-a"},
		{Name: "KT ai-mba-2027 key", Kind: "kt", Value: "kt-a"},
	}}
	// KT offers Claude Code's and OpenCode's APIs, not Codex's
	usable := func(agent string) func(keys.Key) bool {
		return func(k keys.Key) bool { return k.Kind == "kt" && agent != "codex" || builtinFor(agent)(k) }
	}
	both := map[string]string{"openrouter": "openrouter-ai-mba-2027-key", "kt": "kt-ai-mba-2027-key"}
	for _, c := range []struct {
		p     *project.Project
		agent string
		want  string
	}{
		{&project.Project{Keys: both, Course: "ai-mba-2027"}, "claude", "KT ai-mba-2027 key"},
		{&project.Project{Keys: both, Course: "ai-mba-2027"}, "opencode", "KT ai-mba-2027 key"},
		{&project.Project{Keys: both, Course: "ai-mba-2027"}, "codex", "OpenRouter ai-mba-2027 key"},
		{&project.Project{Keys: both, Course: "ai-mba-2027", Agents: "openrouter"}, "claude", "OpenRouter ai-mba-2027 key"},
	} {
		if k, choose := agentKey(f, c.p, []string{"kt"}, usable(c.agent)); keyName(k) != c.want || choose {
			t.Errorf("%+v %s: %s %v, want %s", c.p, c.agent, keyName(k), choose, c.want)
		}
	}
	// a project without a course's word: KT's key only as one more kind
	if k, _ := agentKey(f, &project.Project{Keys: both}, nil, usable("claude")); keyName(k) != "OpenRouter ai-mba-2027 key" {
		t.Errorf("without the course: %s", keyName(k))
	}
	if got := agentsKind(project.Project{Keys: both}, []string{"kt", "openrouter"}); got != "kt" {
		t.Errorf("agentsKind: %q", got)
	}
	if got := agentsKind(project.Project{Keys: both, Agents: "openrouter"}, []string{"kt", "openrouter"}); got != "openrouter" {
		t.Errorf("agentsKind, chosen: %q", got)
	}
}

// noCourses tells the models of keys on a laptop without courses.
func noCourses() *models {
	return &models{
		projects:  func() *project.List { return nil },
		courses:   func() map[string]*course.Spec { return nil },
		installed: func() []course.Install { return nil },
		hasCourse: func(string) bool { return false },
		readErr:   func(string) error { return nil },
	}
}

func TestKeysByKind(t *testing.T) {
	f := someKeys()
	got, err := keysByKind(f, []string{"course-key", "claude", "naver"})
	if err != nil || len(got) != 3 || got["openrouter"] != "course-key" || got["anthropic"] != "claude" || got["naver"] != "naver" {
		t.Errorf("%v %v", got, err)
	}
	if _, err := keysByKind(f, []string{"course-key", "my-own"}); err == nil || !strings.Contains(err.Error(), `"course key" and "my own" are both for OpenRouter`) {
		t.Errorf("two of a kind: %v", err)
	}
	if got, err := keysByKind(f, nil); got != nil || err != nil {
		t.Errorf("none: %v %v", got, err)
	}
}

// A second kind of key changes nothing for the agents.
func TestGiveKey(t *testing.T) {
	f, ms := someKeys(), noCourses()
	key := func(name string) keys.Key { k, _ := f.Find(name); return k }
	p := &project.Project{Keys: map[string]string{"anthropic": "claude"}}
	ms.giveKey(f, p, key("course key"))
	if p.Agents != "anthropic" || p.Keys["openrouter"] != "course-key" {
		t.Errorf("%+v", p)
	}
	p = &project.Project{Keys: map[string]string{"openrouter": "course-key"}}
	ms.giveKey(f, p, key("claude"))
	if p.Agents != "" {
		t.Errorf("OpenRouter's stays without a word: %+v", p)
	}
	p = &project.Project{Keys: map[string]string{"anthropic": "claude"}}
	ms.giveKey(f, p, key("naver"))
	if p.Agents != "" {
		t.Errorf("a key the agents cannot use: %+v", p)
	}
}

func TestProjectKeysLine(t *testing.T) {
	f := someKeys()
	for _, c := range []struct {
		p    project.Project
		want string
	}{
		{project.Project{}, "no key yet"},
		{project.Project{Keys: map[string]string{"openrouter": "course-key"}}, "key: course key"},
		{project.Project{Keys: map[string]string{"openrouter": "course-key", "naver": "naver"}}, "keys: naver, course key"},
		{project.Project{Keys: map[string]string{"openrouter": "course-key", "anthropic": "claude"}}, "keys: claude, course key · agents: OpenRouter's"},
		{project.Project{Keys: map[string]string{"openrouter": "course-key", "anthropic": "claude"}, Agents: "anthropic"}, "keys: claude, course key · agents: Anthropic's"},
	} {
		if got := projectKeysLine(c.p, f, noCourses()); got != c.want {
			t.Errorf("%+v: %q, want %q", c.p, got, c.want)
		}
	}
}

// kc with an Anthropic key: Claude's models through Anthropic's API, the
// key through nono's proxy as for OpenRouter's; ko cannot take it.
func TestKcWithAnthropicKey(t *testing.T) {
	l := newLaptop(t)
	if r := l.run(anthropicKey+"\n", "keys", "add", "claude"); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := l.run("", "projects", "new", "~/projects/practice"); r.code != 0 {
		t.Fatal(r.err)
	}
	dir := filepath.Join(l.places.Home, "projects", "practice")
	if p := projects(t, l).Projects[0]; p.Keys["anthropic"] != "claude" {
		t.Fatalf("the project's keys: %v", p.Keys)
	}
	l.env["KINGO_DRY_RUN"] = "1"
	r := l.run("", "kpc", dir)
	if r.code != 0 || strings.Contains(r.out, "CLAUDE_CODE_MAX_CONTEXT_TOKENS") {
		t.Fatalf("kpc: %d %s\n%s", r.code, r.err, r.out)
	}
	p := readJSON(t, profileFile(t, l, "kingo-claude-claude"))
	route := p["network"].(map[string]any)["custom_credentials"].(map[string]any)["anthropic"].(map[string]any)
	if route["upstream"] != "https://api.anthropic.com" || route["inject_header"] != "Authorization" ||
		route["credential_format"] != "Bearer {}" || route["env_var"] != "ANTHROPIC_AUTH_TOKEN" {
		t.Errorf("route %v", route)
	}
	s := readJSON(t, filepath.Join(agentDir(t, l, "claude"), "kingo-settings.json"))
	if env := s["env"].(map[string]any); env["ANTHROPIC_MODEL"] != "" || env["CLAUDE_CODE_SUBAGENT_MODEL"] != "" || env["ANTHROPIC_API_KEY"] != "" {
		t.Errorf("model settings %v", env)
	}

	r = l.run("", "kpo", dir)
	if r.code != 1 || !strings.Contains(r.err, "OpenCode takes only an OpenRouter key, and you have none yet") {
		t.Errorf("kpo: %d %s", r.code, r.err)
	}

	// an OpenRouter key too: ko takes it, and kc stays with Claude
	if r := l.run(goodKey+"\n", "keys", "add", "course key"); r.code != 0 {
		t.Fatal(r.err)
	}
	if r = l.run("", "kpo", dir); r.code != 0 || !strings.Contains(r.out, "/kingo-opencode-course-key.json") {
		t.Fatalf("kpo: %d %s\n%s", r.code, r.err, r.out)
	}
	if r = l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.out, "/kingo-claude-claude.json") {
		t.Errorf("kpc after kpo: %d %s\n%s", r.code, r.err, r.out)
	}
	if got := l.run("", "projects").out; !strings.Contains(got, "keys: claude, course key · agents: Anthropic's") {
		t.Errorf("projects:\n%s", got)
	}

	// status and the start check the key with Anthropic
	delete(l.env, "KINGO_DRY_RUN")
	l.cwd = dir
	if got := l.run("", "status").out; !strings.Contains(got, "Claude's models through Anthropic, paid with your key") {
		t.Errorf("status:\n%s", got)
	}
	installed(t, l, "nono", "claude")
	os.Remove(l.places.KeysFile())
	l.run(workspaceKey+"\n", "keys", "add", "claude")
	if r = l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "! kingo-pod could not check your key: Anthropic wants the workspace of this key") {
		t.Errorf("kpc, a key without workspace: %d %s", r.code, r.err)
	}
}

// TestAskCourseKeyFreeName: when the course's key bears the name kp
// proposes for one's own (the hand test of rc.28: kp install took the one
// key there was), the advice without a terminal names a free one and says
// to start in a terminal; it never names the key that it refuses.
func TestAskCourseKeyFreeName(t *testing.T) {
	a := &App{In: strings.NewReader(""), Out: io.Discard}
	k := keys.Key{Name: ownKeyName, Kind: "openrouter"}
	f := &keys.File{Keys: []keys.Key{k}}
	err := a.askCourseKey(f, k, &project.Project{Name: "kp-playground"}, "claude")
	want := `the key "my own OpenRouter key" is your course's. kingo-pod gives it to kp-playground only after it asked you in a terminal, so start there once. Or add a key of your own: kp keys add "my own OpenRouter key 2". Or start with kp claude --login, for your Claude subscription`
	if err == nil || err.Error() != want {
		t.Errorf("got %v", err)
	}
}
