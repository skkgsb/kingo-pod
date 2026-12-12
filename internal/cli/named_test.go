package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
)

// A course that names its provider (ktLine: Claude Code's and OpenCode's
// APIs): kpc and kpo go to its addresses with the course's model, through
// nono's route; kpx, whose API KT does not offer, says so; kp status names
// the provider; the playground asks before it takes the KT key (plan
// "Anbieter mit Adresse", part C).
func TestStartWithNamedProvider(t *testing.T) {
	l := newLaptop(t)
	srv := tlsServer(t, l)
	if r := l.run("", "course", "new", "~/courses/ai-mba-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	src := filepath.Join(l.places.Home, "courses", "ai-mba-2027")
	setKeyLine(t, src, starterKeyLine, ktLine)
	l.models = "http://127.0.0.1:1/none"
	srv.put("/ai-mba-2027.kp", buildCourse(t, l, "ai-mba-2027", "1.0.0", "First version.", "", nil))
	if r := l.run("sk-kt-0123456789\n", "keys", "add", "KT ai-mba-2027 key", "--kind", "kt"); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := l.run("", "install", l.tls.URL+"/ai-mba-2027.kp"); r.code != 0 {
		t.Fatalf("%d %s %s", r.code, r.out, r.err)
	}
	p := projects(t, l).Projects[0]
	if p.Keys["kt"] != "kt-ai-mba-2027-key" {
		t.Fatalf("the project's keys: %+v", p.Keys)
	}
	l.env["KINGO_DRY_RUN"] = "1"
	route := func(profile, name string) string {
		t.Helper()
		network := readJSON(t, profileFile(t, l, profile))["network"].(map[string]any)
		r, _ := network["custom_credentials"].(map[string]any)[name].(map[string]any)
		return r["upstream"].(string)
	}

	// Claude Code: at the address of KT's Messages API, with the course's model
	if r := l.run("", "kpc", p.Dir, "-p", "hello"); r.code != 0 {
		t.Fatalf("kpc: %d %s %s", r.code, r.out, r.err)
	}
	if up := route("kingo-claude-kt-ai-mba-2027-key", "anthropic"); up != "https://api.kt.example.com/anthropic" {
		t.Errorf("kpc's route: %s", up)
	}
	env := readJSON(t, filepath.Join(agentDir(t, l, "claude"), "kingo-settings.json"))["env"].(map[string]any)
	if env["ANTHROPIC_MODEL"] != "glm-5" {
		t.Errorf("kpc's model: %v", env)
	}

	// OpenCode: kp's provider for the Chat Completions API, named KT
	if r := l.run("", "kpo", p.Dir); r.code != 0 {
		t.Fatalf("kpo: %d %s %s", r.code, r.out, r.err)
	}
	if up := route("kingo-opencode-kt-ai-mba-2027-key", "openrouter"); up != "https://api.kt.example.com/v1" {
		t.Errorf("kpo's route: %s", up)
	}
	conf := readJSON(t, filepath.Join(agentDir(t, l, "opencode"), "opencode.json"))
	ours, _ := conf["providers"].(map[string]any)["kingo-pod"].(map[string]any)
	if conf["model"] != "kingo-pod/glm-5" || ours["name"] != "KT" {
		t.Errorf("kpo's config: %v", conf)
	}

	// Codex: KT does not offer its API
	r := l.run("", "kpx", p.Dir)
	if r.code == 0 || !strings.Contains(r.err, "Codex needs OpenAI's Responses API, which KT does not offer for the course ai-mba-2027. Its key works with kpc and kpo") {
		t.Errorf("kpx: %d %s %s", r.code, r.out, r.err)
	}

	// kp status in the course's project
	l.cwd = p.Dir
	if r := l.run("", "status"); !strings.Contains(r.out, "  AI         glm-5 through KT, paid with your key\n") {
		t.Errorf("kp status:\n%s", r.out)
	}

	// kp keys names the provider and the course's model
	l.cwd = ""
	if r := l.run("sk-kt-9876543210\n", "keys", "add", "KT ai-mba-2027 key 2", "--kind", "kt"); !strings.Contains(r.out, "✓ kingo-pod saved your KT key \"KT ai-mba-2027 key 2\"") ||
		!strings.Contains(r.out, "kingo-pod cannot ask KT whether the key works.") {
		t.Errorf("keys add: %s %s", r.out, r.err)
	}
	if r := l.run("", "keys"); !strings.Contains(r.out, "model glm-5, the course ai-mba-2027's") {
		t.Errorf("keys:\n%s", r.out)
	}
	l.run("", "keys", "remove", "KT ai-mba-2027 key 2", "--yes")

	// the playground asks before it takes the course's KT key
	l.cwd = l.places.Home
	if r := l.run("", "kpc"); r.code == 0 || !strings.Contains(r.err, `the key "KT ai-mba-2027 key" is your course's.`) {
		t.Errorf("the playground: %d %s %s", r.code, r.out, r.err)
	}
	// by its name too, as kp install names it, with the kind the course names
	list := projects(t, l)
	a, _ := l.app()
	for k, want := range map[keys.Key]bool{
		{Name: "KT ai-mba-2027 key 3", Kind: "kt"}:  true,
		{Name: "KT work key", Kind: "kt"}:           false,
		{Name: "KT ai-mba-2027 key", Kind: "naver"}: false,
		{Name: "KT ai-mba-2028 key", Kind: "kt"}:    false,
	} {
		if got := a.coursesKey(list, k); got != want {
			t.Errorf("coursesKey(%q, %s) = %v", k.Name, k.Kind, got)
		}
	}
}

// The key of a provider a course names goes nowhere without that course:
// kpc refuses it rather than send it to another provider.
func TestNamedKeyWithoutCourse(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	if r := l.run("", "keys", "remove", "course key", "--yes"); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := l.run("sk-kt-0123456789\n", "keys", "add", "KT ai-mba-2027 key", "--kind", "kt"); r.code != 0 {
		t.Fatal(r.err)
	}
	l.env["KINGO_DRY_RUN"] = "1"
	r := l.run("", "kpc", dir, "-p", "hello")
	if r.code == 0 || !strings.Contains(r.err, "have no key for the model yet") {
		t.Errorf("kpc: %d %s %s", r.code, r.out, r.err)
	}
}
