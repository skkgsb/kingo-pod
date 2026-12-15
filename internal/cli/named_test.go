package cli

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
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
	if r.code == 0 || !strings.Contains(r.err, "Codex needs OpenAI's Responses API, which KT does not offer for the course ai-mba-2027. Its key works with kpc, kpo and kpp") {
		t.Errorf("kpx: %d %s %s", r.code, r.out, r.err)
	}

	// kp status in the course's project
	l.cwd = p.Dir
	if r := l.run("", "status"); !strings.Contains(r.out, "  AI         glm-5 through KT, paid with your key\n") {
		t.Errorf("kp status:\n%s", r.out)
	}

	// kp keys names the provider and the course's model
	l.cwd = ""
	l.asked = nil
	if r := l.run("sk-kt-9876543210\n", "keys", "add", "KT ai-mba-2027 key 2", "--kind", "kt"); !strings.Contains(r.out, "✓ kingo-pod saved your KT key \"KT ai-mba-2027 key 2\"") ||
		!strings.Contains(r.out, "  KT accepts it.\n") || strings.Join(l.asked, " ") != "/api.kt.example.com/v1/models" {
		t.Errorf("keys add: %s %s %v", r.out, r.err, l.asked)
	}
	// a key KT does not take: not kept (part D)
	if r := l.run("not-a-kt-key-0123456789\n", "keys", "add", "KT ai-mba-2027 key 3", "--kind", "kt"); r.code == 0 || !strings.Contains(r.err, "KT does not accept this key. Nothing changed.") {
		t.Errorf("a key KT refuses: %d %s %s", r.code, r.out, r.err)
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
	ms, _ := a.loadModels(list, nil)
	for k, want := range map[keys.Key]bool{
		{Name: "KT ai-mba-2027 key 3", Kind: "kt"}:  true,
		{Name: "KT work key", Kind: "kt"}:           false,
		{Name: "KT ai-mba-2027 key", Kind: "naver"}: false,
		{Name: "KT ai-mba-2028 key", Kind: "kt"}:    false,
	} {
		if got := a.coursesKey(ms, list, k); got != want {
			t.Errorf("coursesKey(%q, %s) = %v", k.Name, k.Kind, got)
		}
	}

	// the playground with the KT key, as after a yes: kpx, whose API KT
	// does not offer, takes the student's own OpenRouter key, and kpc stays
	// with KT's (giveKey: the agents keep the kind they took before)
	pg := filepath.Join(l.places.Home, "projects", "kp-playground")
	for i := range list.Projects {
		if list.Projects[i].Dir == pg {
			list.Projects[i].Keys = map[string]string{"kt": "kt-ai-mba-2027-key"}
		}
	}
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	if r := l.run(goodKey+"\n", "keys", "add", "mine"); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := l.run("", "kpx", pg); r.code != 0 || !strings.Contains(r.out, "/kingo-codex-mine.json") {
		t.Fatalf("kpx in the playground: %d %s %s", r.code, r.out, r.err)
	}
	if r := l.run("", "kpc", pg, "-p", "hello"); r.code != 0 || !strings.Contains(r.out, "/kingo-claude-kt-ai-mba-2027-key.json") {
		t.Errorf("kpc in the playground after kpx: %d %s %s", r.code, r.out, r.err)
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
	// and Claude Code names the subscription, its other way (part N)
	if r.code == 0 || !strings.Contains(r.err, "have no key for the model yet") || !strings.Contains(r.err, "Or start with kp claude --login, for your Claude subscription") {
		t.Errorf("kpc: %d %s %s", r.code, r.out, r.err)
	}
	if r := l.run("", "kpo", dir, "run", "hello"); strings.Contains(r.err, "--login") {
		t.Errorf("kpo names the login: %s", r.err)
	}
}

// A key of a course kp cannot read never goes to another course that
// names the same kind for another server; in that course's project kp
// says why (code review of part C).
func TestNamedKeyOfAnUnreadCourse(t *testing.T) {
	b := &course.Spec{Keys: map[string]course.Use{"kt": {For: []string{"agents"}, Name: "KT", Model: "m-1", Context: 131072,
		Address: map[string]string{"openai-chat": "https://kt-b.example.com/v1"}}}}
	broken := errors.New("broken")
	ms := noCourses()
	ms.courses = func() map[string]*course.Spec { return map[string]*course.Spec{"course-b": b} }
	ms.installed = func() []course.Install { return []course.Install{{Name: "course-a"}, {Name: "course-b"}} }
	ms.hasCourse = func(at string) bool { return at == "course-a" || at == "course-b" }
	ms.readErr = func(at string) error {
		if at == "course-a" {
			return broken
		}
		return nil
	}
	ka := keys.Key{Name: "KT course-a key", Kind: "kt", Value: ownKey}
	if p := ms.providerOf(ka, nil); p.Kind != "" {
		t.Errorf("course-a's key goes to %v", p.Bases)
	}
	pa := &project.Project{Course: "course-a", Keys: map[string]string{"kt": ka.ID()}}
	if km := ms.named(ka, pa); km.CourseErr != broken || km.Provider.Kind != "" {
		t.Errorf("in course-a's project: %+v", km)
	}
	if err := unreadCourse(ka, ms.named(ka, pa)); !strings.Contains(err.Error(), `your key "KT course-a key" is the course course-a's key, and kingo-pod cannot read that course on this laptop (broken), so it does not know where the key goes.`) {
		t.Errorf("unreadCourse: %v", err)
	}
	// course-b's own key goes to course-b's server
	kb := keys.Key{Name: "KT course-b key", Kind: "kt", Value: ownKey}
	if p := ms.providerOf(kb, nil); p.Base(provider.Chat) != "https://kt-b.example.com/v1" {
		t.Errorf("course-b's key: %+v", p)
	}
}
