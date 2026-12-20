package cli

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/backup"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/places"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakeapps"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

func projects(t *testing.T, l *laptop) *project.List {
	t.Helper()
	list, err := project.Load(l.places.ProjectsFile())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

// subjects are the messages of the commits in dir, the newest first.
func subjects(t *testing.T, dir string) []string {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	iter, err := repo.Log(&git.LogOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	iter.ForEach(func(c *object.Commit) error { out = append(out, strings.TrimSpace(c.Message)); return nil })
	return out
}

func TestProjectsNew(t *testing.T) {
	l := newLaptop(t)
	if r := l.run("", "projects"); r.code != 0 || !strings.Contains(r.out, "You have no projects yet. Type kpc: it makes your playground, ~/projects/kp-playground, and opens it.") {
		t.Errorf("no projects: %d %q", r.code, r.out)
	}
	l.run(goodKey+"\n", "keys", "add", "course key")
	r := l.run("", "projects", "new", "~/projects/practice")
	dir := filepath.Join(l.places.Home, "projects", "practice")
	if r.code != 0 || !strings.Contains(r.out, "✓ practice is a kingo-pod project now (~/projects/practice).") || !strings.Contains(r.out, "Open it with: kpc ~/projects/practice") {
		t.Fatalf("%d %q %q", r.code, r.out, r.err)
	}
	for _, f := range []string{"AGENTS.md", ".gitignore", ".git", project.NotesFile, "ai-briefing/team", "ai-sessions/claude"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Errorf("no %s: %v", f, err)
		}
	}
	list := projects(t, l)
	if len(list.Projects) != 1 {
		t.Fatalf("%+v", list)
	}
	p := list.Projects[0]
	if p.Name != "practice" || p.Dir != dir || project.ReadID(dir) != p.ID || p.Keys["openrouter"] != "course-key" || p.AgentsMD == "" {
		t.Errorf("%+v", p)
	}
	if got := subjects(t, dir); !slices.Equal(got, []string{project.MsgNew}) {
		t.Errorf("commits %v", got)
	}
	if r := l.run("", "projects"); !strings.Contains(r.out, "practice         ~/projects/practice · key: course key · used last") {
		t.Errorf("list:\n%s", r.out)
	}
	if r := l.run("", "projects", "new", dir); r.code != 0 || !strings.Contains(r.out, "is a kingo-pod project already") || len(projects(t, l).Projects) != 1 {
		t.Errorf("again: %d %q", r.code, r.out)
	}
}

func TestProjectsNewRefused(t *testing.T) {
	l := newLaptop(t)
	for _, want := range []string{"~", "~/.ssh/work", "~/Desktop", "-x"} {
		if r := l.run("", "projects", "new", want); r.code == 0 {
			t.Errorf("%s: %q", want, r.out)
		}
	}
	// kingo made ~/.ssh/work to check it, and took it away again
	if _, err := os.Stat(filepath.Join(l.places.Home, ".ssh")); err == nil {
		t.Error("~/.ssh is left behind")
	}
	if len(projects(t, l).Projects) != 0 {
		t.Error("a refused folder is on the list")
	}
}

func TestKcNotAProject(t *testing.T) {
	l := newLaptop(t)
	practice(t, l)
	plain := filepath.Join(l.places.Home, "projects", "plain")
	os.MkdirAll(plain, 0o755)
	r := l.run("", "kpc", plain)
	if r.code != 1 || !strings.Contains(r.err, "~/projects/plain is not a kingo-pod project yet. Make it one: kp projects new ~/projects/plain") {
		t.Errorf("%d %q", r.code, r.err)
	}
	if _, err := os.Stat(filepath.Join(plain, "AGENTS.md")); err == nil {
		t.Error("kingo-pod changed a folder without asking")
	}
}

func TestKcWithoutFolder(t *testing.T) {
	l := newLaptop(t)
	a := practice(t, l)
	b := newProject(t, l, "other")
	l.env["KINGO_DRY_RUN"] = "1"
	// in no project's folder: the one used last
	r := l.run("", "kpc")
	if r.code != 0 || !strings.Contains(r.out, "in "+b+":") || !strings.Contains(r.err, "kingo-pod opens other (~/projects/other), the project without a course that you used last.\n") {
		t.Errorf("last: %d %q\n%s", r.code, r.err, r.out)
	}
	// in a project's folder, also deeper: that one
	os.MkdirAll(filepath.Join(a, "src"), 0o755)
	l.cwd = filepath.Join(a, "src")
	if r := l.run("", "kpc"); r.code != 0 || !strings.Contains(r.out, "in "+a+":") {
		t.Errorf("in a folder of practice: %d %q\n%s", r.code, r.err, r.out)
	}
	l.cwd = l.places.Home
	if r := l.run("", "kpc"); !strings.Contains(r.out, "in "+a+":") {
		t.Errorf("practice is the last one now:\n%s", r.out)
	}
}

// kpc outside a project's folder never opens a course's project, though it
// was used last: the project without a course used last, else the
// playground, which kpc makes (Frank, 11 Dec 2026: "nie der kurs"). The
// course's commands still take the project used last, the course's too.
func TestKcNeverTheCourse(t *testing.T) {
	l := newLaptop(t)
	own := practice(t, l)
	cdir := newProject(t, l, "ai-mba-2027")
	installCourse(t, l, cdir, "ai-mba-2027", "1.0.0", "First.", map[string]string{
		course.SpecFile: withCommand("ai-mba-2027"), "commands/hello.sh": "echo hello\n"})
	l.env["KINGO_DRY_RUN"] = "1"
	for _, dir := range []string{own, cdir} {
		if r := l.run("", "kpc", dir); r.code != 0 {
			t.Fatalf("kpc %s: %d %q", dir, r.code, r.err)
		}
	}
	l.cwd = l.places.Home
	delete(l.env, "KINGO_DRY_RUN")
	if r := l.run("", "hello"); r.code != 0 || len(l.exec) == 0 {
		t.Errorf("the course's command outside its folder: %d %q", r.code, r.err)
	}
	// a project used last that is gone: the next one on the list
	last := filepath.Join(l.places.State, "last-project")
	before := read(t, last)
	os.WriteFile(last, []byte("abcdefghij\n"+before), 0o600)
	l.exec = nil
	if r := l.run("", "hello"); r.code != 0 || len(l.exec) == 0 {
		t.Errorf("past a project that is gone: %d %q", r.code, r.err)
	}
	os.WriteFile(last, []byte(before), 0o600)
	l.env["KINGO_DRY_RUN"] = "1"
	r := l.run("", "status")
	contains(t, "status", r.out, "  kpc opens  practice, because it is the project without a course that you used last\n",
		" 1.0.0, in ~/projects/ai-mba-2027 · ")
	r = l.run("", "kpc")
	if r.code != 0 || !strings.Contains(r.out, "in "+own+":") ||
		!strings.Contains(r.err, "kingo-pod opens practice (~/projects/practice), the project without a course that you used last. Your course opens with: kpc ~/projects/ai-mba-2027\n") {
		t.Errorf("after the course: %d %q\n%s", r.code, r.err, r.out)
	}

	// none without a course used last: the playground, made by kpc
	os.WriteFile(last, []byte(project.ReadID(cdir)+"\n"), 0o600)
	pg := filepath.Join(l.places.Home, "projects", "kp-playground")
	r = l.run("", "kpc")
	// its only key, "course key", is a course's: without a terminal, the
	// playground does not take it (Frank, 12 Dec 2026: "Einmal nachfragen")
	if r.code == 0 || strings.Contains(r.out, "in "+pg+":") ||
		!strings.Contains(r.out, "✓ kingo-pod made your playground, ~/projects/kp-playground: a project of your own, for anything.\n") ||
		!strings.Contains(r.err, "kingo-pod opens your playground, kp-playground (~/projects/kp-playground). Your course opens with: kpc ~/projects/ai-mba-2027\n") ||
		!strings.Contains(r.err, `the key "course key" is your course's. kingo-pod gives it to kp-playground only after it asked you in a terminal, so start there once. Or start with kp claude --login, for your Claude subscription`) {
		t.Errorf("the playground: %d %q\n%s", r.code, r.err, r.out)
	}
	contains(t, "status", l.run("", "status").out, "  kpc opens  kp-playground, because it is your playground\n",
		" · kpc asks before your playground uses it, as it is your course's\n")
	// as after a yes, or Choose its keys: kpc asks no more
	pickKey(t, l, pg, "course key")
	if r := l.run("", "kpc"); r.code != 0 || !strings.Contains(r.out, "in "+pg+":") || strings.Contains(r.out, "made your playground") || len(projects(t, l).Projects) != 3 {
		t.Errorf("the playground again: %d %q\n%s", r.code, r.err, r.out)
	}

	// the list of the projects used last: the playground, then the course;
	// without the playground on it, the next one without a course
	if got := strings.Fields(read(t, last)); len(got) != 2 || got[1] != project.ReadID(cdir) || got[0] != project.ReadID(pg) {
		t.Errorf("used last: %q", got)
	}
	if r := l.run("", "projects", "remove", pg, "--yes"); r.code != 0 {
		t.Fatalf("remove: %d %q", r.code, r.err)
	}
	os.WriteFile(last, []byte(project.ReadID(cdir)+"\n"+project.ReadID(own)+"\n"), 0o600)
	if r := l.run("", "kpc"); !strings.Contains(r.out, "in "+own+":") {
		t.Errorf("the one before: %q\n%s", r.err, r.out)
	}
}

// Only a key's name makes it a course's (Frank, 17 Dec 2026: "Name
// entscheidet"): the playground takes the student's only key, one of
// their own, without a question, also when a course's project uses it.
// The playground's question for a key under a course's name:
// TestKcNeverTheCourse.
func TestPlaygroundTakesAnOwnKeyACourseUses(t *testing.T) {
	l := newLaptop(t)
	if r := l.run(goodKey+"\n", "keys", "add", "teacher"); r.code != 0 {
		t.Fatalf("keys add: %q", r.err)
	}
	cdir := newProject(t, l, "ai-mba-2027")
	installCourse(t, l, cdir, "ai-mba-2027", "1.0.0", "First.", nil)
	l.env["KINGO_DRY_RUN"] = "1"
	l.cwd = l.places.Home
	// the course's project uses "teacher", its only key
	teacher := keys.Key{Name: "teacher", Kind: "openrouter"}
	if p := projects(t, l).ByCourse("ai-mba-2027"); p == nil || !p.Uses(teacher.Kind, teacher.ID()) {
		t.Fatalf("the course's project does not use teacher: %+v", p)
	}
	// before the playground has it: status does not say kpc asks
	r := l.run("", "status")
	contains(t, "status", r.out, "  kpc opens  your playground, ~/projects/kp-playground, which it makes first\n", "  Your key   teacher: ")
	if strings.Contains(r.out, "kpc asks before") {
		t.Errorf("status:\n%s", r.out)
	}
	if r := l.run("", "kpc"); r.code != 0 || !strings.Contains(r.out, "kingo-claude-teacher.json") {
		t.Errorf("kpc: %d %q\n%s", r.code, r.err, r.out)
	}
	thesis := newProject(t, l, "thesis")
	if r := l.run("", "kpc", thesis); r.code != 0 || !strings.Contains(r.out, "in "+thesis+":") {
		t.Errorf("another project: %d %q", r.code, r.err)
	}
	// by its name, only an OpenRouter key: an older Anthropic "course key" is one's own
	list := projects(t, l)
	a, _ := l.app()
	ms, _ := a.loadModels(list, nil)
	for k, want := range map[keys.Key]bool{
		{Name: "OpenRouter course key", Kind: "openrouter"}:      true,
		{Name: "OpenRouter ai-mba-2027 key", Kind: "openrouter"}: true,
		{Name: "OpenRouter work key", Kind: "openrouter"}:        false, // no course of that name
		{Name: "course key", Kind: "anthropic"}:                  false,
		{Name: "mine", Kind: "openrouter"}:                       false,
		teacher:                                                  false, // the course's project uses it
	} {
		if got := a.coursesKey(ms, k); got != want {
			t.Errorf("coursesKey(%q, %s) = %v", k.Name, k.Kind, got)
		}
	}
}

func TestKcCommits(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	os.WriteFile(filepath.Join(dir, "draft.md"), []byte("before\n"), 0o644)
	l.during = func() { os.WriteFile(filepath.Join(dir, "by-agent.md"), []byte("after\n"), 0o644) }
	l.exitCode = 3
	r := l.run("", "kpc", dir)
	if r.code != 3 {
		t.Errorf("the agent's exit code: %d %q", r.code, r.err)
	}
	if l.execDir != dir {
		t.Errorf("nono runs in %q", l.execDir)
	}
	if got := subjects(t, dir); !slices.Equal(got, []string{project.MsgAfter, project.MsgBefore, project.MsgNew}) {
		t.Errorf("commits %v", got)
	}
	// commits off (kingo setup): none
	os.WriteFile(l.places.SettingsFile(), []byte("commits = false\n"), 0o644)
	l.during = func() { os.WriteFile(filepath.Join(dir, "more.md"), []byte("x\n"), 0o644) }
	l.run("", "kpc", dir)
	if got := subjects(t, dir); len(got) != 3 {
		t.Errorf("commits with commits = false: %v", got)
	}
}

func TestSessionsInProject(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	if r := l.run("", "kpc", dir); r.code != 0 {
		t.Fatalf("%d %q", r.code, r.err)
	}
	id := projects(t, l).Projects[0].ID
	cfg := agentDir(t, l, "claude")
	if filepath.Base(cfg) != id {
		t.Errorf("the agent's folder %s is not named after the ID %s", cfg, id)
	}
	if target, err := os.Readlink(filepath.Join(cfg, "projects", id)); err != nil || target != filepath.Join(dir, "ai-sessions", "claude") {
		t.Errorf("sessions link %q %v", target, err)
	}
	if !slices.Contains(l.execEnv, "CLAUDE_CODE_PROJECT_DIR_NAME="+id) {
		t.Errorf("env %v", l.execEnv)
	}
	if s := readJSON(t, filepath.Join(cfg, "kingo-settings.json")); s["autoMemoryDirectory"] != filepath.Join(dir, "ai-memory") {
		t.Errorf("autoMemoryDirectory %v", s["autoMemoryDirectory"])
	}
}

func TestKoReadsBriefingAndSkills(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	os.WriteFile(filepath.Join(dir, "ai-briefing", "team", "rules.md"), []byte("Use English.\n"), 0o644)
	l.env["KINGO_DRY_RUN"] = "1"
	if r := l.run("", "kpo", dir); r.code != 0 {
		t.Fatalf("%d %q", r.code, r.err)
	}
	conf := readJSON(t, filepath.Join(agentDir(t, l, "opencode"), "opencode.json"))
	var got []string
	for _, x := range conf["instructions"].([]any) {
		got = append(got, x.(string))
	}
	want := []string{filepath.Join(dir, "ai-briefing", "from-kingo-pod", "look-at-pages.md"), filepath.Join(dir, "ai-briefing", "from-kingo-pod", "uv-and-pnpm.md"), filepath.Join(dir, "ai-briefing", "team", "rules.md"), filepath.Join(dir, "ai-memory", "notes-for-next-session.md")}
	if !slices.Equal(got, want) {
		t.Errorf("instructions %v", got)
	}
	if skills := conf["skills"].([]any); len(skills) != 1 || skills[0] != filepath.Join(dir, "ai-skills") {
		t.Errorf("skills %v", skills)
	}
	if agents, _ := os.ReadFile(filepath.Join(dir, "AGENTS.md")); !strings.Contains(string(agents), "- @ai-briefing/team/rules.md\n") {
		t.Errorf("AGENTS.md:\n%s", agents)
	}
}

func TestMovedProject(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	l.run("", "kpc", dir)
	cfg := agentDir(t, l, "claude")
	moved := filepath.Join(l.places.Home, "work", "practice")
	os.MkdirAll(filepath.Dir(moved), 0o755)
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	r := l.run("", "kpc", moved)
	if r.code != 0 || !strings.Contains(r.err, "kingo-pod found the project practice in its new folder, ~/work/practice.") {
		t.Fatalf("%d %q", r.code, r.err)
	}
	if agentDir(t, l, "claude") != cfg {
		t.Error("the moved project got new agent folders")
	}
	if p := projects(t, l).Projects[0]; p.Dir != moved {
		t.Errorf("the list did not follow: %+v", p)
	}
	if target, _ := os.Readlink(filepath.Join(cfg, "projects", filepath.Base(cfg))); target != filepath.Join(moved, "ai-sessions", "claude") {
		t.Errorf("the sessions link did not follow: %q", target)
	}
}

// From the first key of a kind on, kp offers a new key to the projects
// (Frank, 13 Dec 2026), and a ticked project whose agents took a key of
// another kind is asked which they take now. The very first key is
// offered to none: the agents of every project take it.
func TestFirstKeyOfAKind(t *testing.T) {
	l := newLaptop(t)
	newProject(t, l, "thesis")
	if r := l.run(goodKey+"\n", "keys", "add", "course key"); r.code != 0 || strings.Contains(r.out, "keep their keys") {
		t.Errorf("the very first key: %d %q", r.code, r.out)
	}
	dir := newProject(t, l, "practice")
	if r := l.run(anthropicKey+"\n", "keys", "add", "claude"); r.code != 0 || !strings.Contains(r.out, "Your projects keep their keys. To give a project this key, run: kp projects") {
		t.Errorf("the first Anthropic key, without a terminal: %d %q", r.code, r.out)
	}
	a, out := l.app()
	list := projects(t, l)
	f, _ := keys.Load(l.places.KeysFile())
	k, _ := f.Find("claude")
	// Space ticks practice and Enter saves; Enter keeps the agents at the
	// kind they take now, where their menu starts (menuKeys: a menu reads
	// once more after its answer)
	var moves strings.Builder
	for _, p := range list.Projects {
		if p.Dir == dir {
			moves.WriteString(" ")
		}
		moves.WriteString("\x1b[B")
	}
	a.In = &menuKeys{first: moves.String() + "\r", n: 3}
	if err := a.giveProjects(list, f, k); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	contains(t, "after the menus", out.String(), "practice has keys for two kinds of model. Which should the agents use?", `✓ 1 of your projects use "claude" now.`)
	ms, _ := a.loadModels(list, nil)
	for _, p := range projects(t, l).Projects {
		switch kind := agentsKind(p, ms.agentKinds(f, &p)); {
		case p.Dir == dir && (p.Keys["anthropic"] != k.ID() || kind != "openrouter"):
			t.Errorf("practice: %+v, its agents take %q", p, kind)
		case p.Dir != dir && p.Keys["anthropic"] != "":
			t.Errorf("thesis got the key: %+v", p)
		}
	}
}

func TestKeyPerProject(t *testing.T) {
	l := newLaptop(t)
	practice(t, l)
	r := l.run(goodKey+"\n", "keys", "add", "my own")
	if r.code != 0 || !strings.Contains(r.out, "Your projects keep their keys. To give a project this key, run: kp projects") {
		t.Errorf("second key: %d %q", r.code, r.out)
	}
	if r := l.run("", "projects", "new", "~/projects/thesis"); r.code != 1 || !strings.Contains(r.err, `2 keys for the model, "course key" and "my own".`) ||
		!strings.HasSuffix(strings.TrimSpace(r.err), `kp projects new ~/projects/thesis --key "course key"`) {
		t.Errorf("two keys, none named: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "new", "~/projects/thesis", "--key", "my own"); r.code != 0 {
		t.Fatalf("%d %q", r.code, r.err)
	}
	l.env["KINGO_DRY_RUN"] = "1"
	if r := l.run("", "kpc", "~/projects/thesis"); !strings.Contains(r.out, "/kingo-claude-my-own.json") {
		t.Errorf("thesis does not use its key:\n%s", r.out)
	}
	if r := l.run("", "kpc", "~/projects/practice"); !strings.Contains(r.out, "/kingo-claude-course-key.json") {
		t.Errorf("practice does not keep its key:\n%s", r.out)
	}
	// its key gone: with two left kingo cannot guess
	if r := l.run(goodKey+"\n", "keys", "add", "spare"); r.code != 0 {
		t.Fatalf("keys add spare: %q", r.err)
	}
	l.run("", "keys", "remove", "course key", "--yes")
	if r := l.run("", "kpc", "~/projects/practice"); r.code != 1 || !strings.Contains(r.err, "Say which one practice should use") {
		t.Errorf("practice without its key: %d %q", r.code, r.err)
	}
}

func TestProjectsRemove(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	l.run("", "kpc", dir)
	cfg := agentDir(t, l, "claude")
	// a conversation in the project, where Claude Code's folder links to
	links, _ := filepath.Glob(filepath.Join(cfg, "projects", "*"))
	if len(links) != 1 {
		t.Fatalf("Claude Code's folder for the project's conversations: %v", links)
	}
	if target, err := os.Readlink(links[0]); err != nil || target != filepath.Join(dir, "ai-sessions", "claude") {
		t.Fatalf("not a link into the project: %q %v", target, err)
	}
	talk := filepath.Join(links[0], "talk.jsonl")
	os.WriteFile(talk, []byte("{}\n"), 0o600)
	// its backups go too: nothing could reach them again (part 7o)
	if r := l.run("", "backup", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	backups := filepath.Dir(momentsOf(t, l, dir)[0].Dir)
	if r := l.run("", "projects", "remove", "~/projects/practice"); r.code != 1 || !strings.Contains(r.err, "--yes") {
		t.Errorf("without --yes: %d %q", r.code, r.err)
	}
	r := l.run("", "projects", "remove", "~/projects/practice", "--yes")
	if r.code != 0 || !strings.Contains(r.out, "✓ kingo-pod forgot practice. The folder ~/projects/practice stays as it is.\n  kingo-pod deleted the moments kp undo saved of it.\n") {
		t.Fatalf("%d %q %q", r.code, r.out, r.err)
	}
	if len(projects(t, l).Projects) != 0 {
		t.Error("still on the list")
	}
	if _, err := os.Stat(cfg); err == nil {
		t.Error("the agent's folder is still there")
	}
	if _, err := os.Stat(backups); err == nil {
		t.Error("the project's backups are still there")
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		t.Errorf("the project's folder lost its files: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "ai-sessions", "claude", "talk.jsonl")); err != nil {
		t.Errorf("the conversation went with the agent's folder: %v", err)
	}

	// a project that has a course now, with moments of its own from before
	// (a move that failed): they go too, and the line says so; one that
	// cannot be deleted gets a line of its own (code review of 7o)
	later := newProject(t, l, "later")
	if r := l.run("", "backup", later); r.code != 0 {
		t.Fatal(r.err)
	}
	list := projects(t, l)
	p, _ := list.Find(later, l.places.Home)
	p.Course = "ai-mba-2027"
	list.Save(l.places.ProjectsFile())
	own := l.places.ProjectBackups(p.ID)
	moments, _ := backup.List(own)
	if len(moments) != 1 {
		t.Fatalf("moments of its own: %+v", moments)
	}
	moment := moments[0].Dir
	if os.Getuid() != 0 { // root deletes in a read-only folder
		os.Chmod(moment, 0o500)
		t.Cleanup(func() { os.Chmod(moment, 0o700) })
	}
	r = l.run("", "projects", "remove", later, "--yes")
	if r.code != 0 || !strings.Contains(r.out, "  kingo-pod deleted the moments kp undo saved of it.\n") {
		t.Errorf("a course's project with moments of its own: %d %q %q", r.code, r.out, r.err)
	}
	if os.Getuid() != 0 && !strings.Contains(r.err, "! kingo-pod could not delete all the moments kp undo saved of this project, in ") {
		t.Errorf("a moment that could not go: %q", r.err)
	}

	// without moments, no word of them
	newProject(t, l, "empty")
	if r := l.run("", "projects", "remove", "~/projects/empty", "--yes"); r.code != 0 || strings.Contains(r.out, "moments") {
		t.Errorf("without moments: %d %q", r.code, r.out)
	}

	// an ID kingo-pod does not make (projects.toml changed by hand) deletes
	// no folder of backups, of an agent or of the sandbox: "" would name
	// those of every project
	others := []string{
		filepath.Join(l.places.BackupsOfProjects(), "abcdefgh23"),
		filepath.Join(l.places.Share, "agents", "claude", "abcdefgh23"),
		filepath.Join(l.places.Cache, "agents", "codex", "abcdefgh23"),
		filepath.Join(l.places.State, "sandbox", "abcdefgh23"),
	}
	for _, d := range others {
		os.MkdirAll(d, 0o700)
	}
	odd := filepath.Join(l.places.Home, "odd")
	os.MkdirAll(odd, 0o755)
	list = projects(t, l)
	list.Add(project.Project{Name: "odd", Dir: odd, ID: ""})
	list.Save(l.places.ProjectsFile())
	if r := l.run("", "projects", "remove", odd, "--yes"); r.code != 0 {
		t.Fatalf("odd: %d %q", r.code, r.err)
	}
	for _, d := range others {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("another project's folder went: %v", err)
		}
	}
	if slices.ContainsFunc(projects(t, l).Projects, func(p project.Project) bool { return p.Dir == odd }) {
		t.Error("odd is still on the list")
	}
}

func TestProjectInsideARepository(t *testing.T) {
	l := newLaptop(t)
	repo := filepath.Join(l.places.Home, "GitHub", "thesis")
	os.MkdirAll(repo, 0o755)
	project.Init(repo)
	r := l.run("", "projects", "new", "~/GitHub/thesis/practice")
	if r.code != 0 || !strings.Contains(r.out, "inside the git repository ~/GitHub/thesis. kingo-pod does not start git here, and it does not commit") {
		t.Fatalf("%d %q %q", r.code, r.out, r.err)
	}
	if _, err := os.Stat(filepath.Join(repo, "practice", ".git")); err == nil {
		t.Error("kingo-pod started git inside a repository")
	}
}

func TestShortThroughALink(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(real, link); err != nil {
		t.Skip(err)
	}
	a := &App{Places: places.Places{Home: link}}
	resolved, _ := filepath.EvalSymlinks(real)
	if got := a.short(filepath.Join(resolved, "projects", "practice")); got != "~/projects/practice" {
		t.Errorf("%s", got)
	}
	if got := a.short("/opt/x"); got != "/opt/x" {
		t.Errorf("%s", got)
	}
}

// kp projects libreoffice on|off (part P): the project's agents get
// LibreOffice's container, the sandbox opens its port, and the start note
// tells the agent; kp names what the laptop lacks beside it (here without
// a terminal, so it names the line instead of asking). Without Podman the
// agent starts without it, and its note says so.
func TestProjectsLibreOffice(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	opens := func() bool {
		return strings.Contains(read(t, profileFile(t, l, "kingo-claude-course-key")), strconv.Itoa(apps.OfficePort))
	}
	const up, down = "This project gives you LibreOffice. It runs in a container", "its container did not start this time"
	note := func(n string) bool { return strings.Contains(strings.Join(l.exec, " "), n) }
	url := func() bool { return slices.Contains(l.execEnv, agent.OfficeVar+"="+apps.OfficeURL()) }

	if r := l.run("", "kpc", dir); r.code != 0 || opens() || note(up) || note(down) || url() {
		t.Fatalf("without it: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "libreoffice", "maybe", dir); r.code == 0 || !strings.Contains(r.err, "kp projects libreoffice takes on or off") {
		t.Errorf("maybe: %d %q", r.code, r.err)
	}
	l.office = []string{"libc6-dev"}
	r := l.run("", "projects", "libreoffice", "on", "~/projects/practice")
	if r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice have LibreOffice from their next start") ||
		!strings.Contains(r.out, "Install them once: sudo apt-get install -y libc6-dev") || !projects(t, l).Projects[0].LibreOffice {
		t.Fatalf("on: %d %q %q", r.code, r.out, r.err)
	}
	if len(l.terminal) > 0 {
		t.Errorf("ran sudo without asking: %v", l.terminal)
	}
	if r := l.run("", "projects", "libreoffice", "on", "~/projects/practice"); !strings.Contains(r.out, "have LibreOffice already") {
		t.Errorf("on again: %q", r.out)
	}
	if r := l.run("", "projects"); !strings.Contains(r.out, "libreoffice") {
		t.Errorf("the list does not say so: %q", r.out)
	}

	// without Podman: the agent starts without it, and knows
	if r := l.run("", "kpc", dir); r.code != 0 || opens() || !note(down) || note(up) || url() ||
		!strings.Contains(r.err, "! LibreOffice for the agents runs in Podman, which is not on this laptop. Get it with sudo apt-get install -y podman. The agent starts without LibreOffice.") ||
		!strings.Contains(r.err, "Install them once: sudo apt-get install -y libc6-dev") {
		t.Errorf("without Podman: %d %q", r.code, r.err)
	}

	// with Podman: its container, in a network with no way out, its port
	// only on 127.0.0.1, without capabilities; the second start finds it
	// running
	f := &fakePodman{live: true, onRun: func(args []string) {
		if slices.Contains(args, apps.OfficeContainer) {
			fakeapps.Serve(t, apps.OfficePort, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/health" {
					w.WriteHeader(http.StatusNotFound)
				}
			}))
		}
	}}
	l.podman = f
	if r := l.run("", "kpc", dir); r.code != 0 || !opens() || !note(up) || note(down) || !url() || !strings.Contains(r.err, "✓ LibreOffice for the agents is running.") {
		t.Fatalf("with Podman: %d %q", r.code, r.err)
	}
	if f.called("network", "create", "--internal", "--label", "io.kp.office=1", apps.OfficeContainer) != 1 ||
		f.called("run", "-d", "--name", apps.OfficeContainer, "--label", "io.kp.office=1", "--network", apps.OfficeContainer,
			"-p", "127.0.0.1:3300:3000", "--memory", "2g", "--cap-drop", "all", "--security-opt", "no-new-privileges") != 1 {
		t.Errorf("its network and container: %v", f.calls)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !note(up) || f.called("run", "-d", "--name", apps.OfficeContainer) != 1 {
		t.Errorf("again: %d %q %v", r.code, r.err, f.calls)
	}
	// kp down stops it with the apps
	if r := l.run("", "down"); r.code != 0 || f.called("stop", "-t", "10", apps.OfficeContainer) != 1 {
		t.Errorf("down: %d %q %v", r.code, r.err, f.calls)
	}

	// on a Mac: brew's line
	l.goos, l.office = "darwin", []string{"poppler"}
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.err, "Install it once: brew install poppler") {
		t.Errorf("on, Mac: %d %q", r.code, r.err)
	}
	// the Mac CI's stand-in: no Podman and no course, and the session's
	// backup still runs (the stand-in has no manager)
	l.env["KINGO_TEST_OFFICE"] = "stand-in"
	if r := l.run("", "kpc", dir); r.code != 0 || !opens() || !note(up) || !url() {
		t.Errorf("stand-in: %d %q", r.code, r.err)
	}
	delete(l.env, "KINGO_TEST_OFFICE")

	l.goos, l.office = "linux", nil
	r = l.run("", "projects", "libreoffice", "off", "~/projects/practice")
	if r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice have no LibreOffice from their next start") || projects(t, l).Projects[0].LibreOffice {
		t.Fatalf("off: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || opens() || note(up) || note(down) || url() || strings.Contains(r.err, "LibreOffice") {
		t.Errorf("off, and the agent still gets it: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "libreoffice", "off", "~/projects/practice"); !strings.Contains(r.out, "have no LibreOffice. Nothing changed") {
		t.Errorf("off again: %q", r.out)
	}
}

// A course gives its agents LibreOffice with [agents] libreoffice = true
// (part P): its project has it without kp projects, and off there keeps it.
func TestCourseGivesLibreOffice(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	srv := tlsServer(t, l)
	l.run(goodKey+"\n", "keys", "add", "course key")
	if r := l.run("", "course", "new", "~/courses/ai-mba-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	spec := filepath.Join(l.places.Home, "courses", "ai-mba-2027", course.SpecFile)
	data, err := os.ReadFile(spec)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(spec, append(data, "\n[agents]\nlibreoffice = true\n"...), 0o644)
	srv.put("/ai-mba-2027.kp", buildCourse(t, l, "ai-mba-2027", "1.0.0", "First version.", "", nil))
	if r := l.run("", "install", l.tls.URL+"/ai-mba-2027.kp"); r.code != 0 {
		t.Fatalf("install: %s %s", r.out, r.err)
	}
	installed(t, l, "nono", "claude")
	dir := filepath.Join(l.places.Home, "ai-mba-2027")
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(strings.Join(l.exec, " "), "This project gives you LibreOffice") ||
		!strings.Contains(r.err, "! LibreOffice for the agents runs in Podman") || strings.Contains(r.err, "LibreOffice for the agents did not start") {
		t.Fatalf("the course's project: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects"); !strings.Contains(r.out, "libreoffice") {
		t.Errorf("the list does not say that the course gives it: %q", r.out)
	}
	if r := l.run("", "projects", "libreoffice", "off", dir); r.code != 0 || !strings.Contains(r.out, "The course ai-mba-2027 gives the agents of ai-mba-2027 LibreOffice. kingo-pod keeps it on there.") {
		t.Errorf("off: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "projects", "libreoffice", "on", dir); !strings.Contains(r.out, "have LibreOffice already") {
		t.Errorf("on: %q", r.out)
	}
}

// kp projects browser on|off: the project's agents get Playwright's MCP
// server from their next start, or no longer; only when its programs are
// there, else the warning and nothing of it (part 7c).
func TestProjectsBrowser(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	if r := l.run("", "projects", "browser", "maybe", dir); r.code == 0 || !strings.Contains(r.err, "takes on or off") {
		t.Errorf("maybe: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "browser", "on", "~/elsewhere"); r.code == 0 || !strings.Contains(r.err, "is not a kingo-pod project") {
		t.Errorf("not a project: %d %q", r.code, r.err)
	}
	r := l.run("", "projects", "browser", "on", "~/projects/practice")
	if r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice have a browser from their next start") || !projects(t, l).Projects[0].Browser {
		t.Fatalf("on: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "projects", "browser", "on", "~/projects/practice"); !strings.Contains(r.out, "have a browser already") {
		t.Errorf("on again: %q", r.out)
	}
	if r := l.run("", "projects"); !strings.Contains(r.out, "browser") {
		t.Errorf("the list does not say so: %q", r.out)
	}
	mcpFile := func() string {
		data, _ := os.ReadFile(filepath.Join(agentDir(t, l, "claude"), "kingo-mcp.json"))
		return string(data)
	}

	// the programs are not there (no download here): no browser, and why
	r = l.run("", "kpc", dir)
	if r.code != 0 || !strings.Contains(r.err, "starts without its browser this time") || strings.Contains(mcpFile(), "browser-mcp") {
		t.Errorf("without the programs: %d %q %s", r.code, r.err, mcpFile())
	}

	// with them, and playwright-core's MCP server
	installed(t, l, "browser", "node", "playwright")
	it, _ := versions.Item("playwright", versions.Platform())
	server := filepath.Join(it.Dir(l.places.Programs()), "node_modules", "playwright-core", "lib", "entry", "mcp.js")
	os.MkdirAll(filepath.Dir(server), 0o755)
	os.WriteFile(server, nil, 0o644)
	if r := l.run("", "kpc", dir); r.code != 0 || strings.Contains(r.err, "without its browser") || !strings.Contains(mcpFile(), "/bin/browser-mcp") {
		t.Errorf("with the programs: %d %q %s", r.code, r.err, mcpFile())
	}

	r = l.run("", "projects", "browser", "off", "~/projects/practice")
	if r.code != 0 || !strings.Contains(r.out, "✓ The agents of practice have no browser from their next start") || projects(t, l).Projects[0].Browser {
		t.Fatalf("off: %d %q %q", r.code, r.out, r.err)
	}
	l.run("", "kpc", dir)
	if strings.Contains(mcpFile(), "browser-mcp") {
		t.Errorf("off, and the agent still gets it: %s", mcpFile())
	}
}

// kp projects agent-permissions-in-apps limited|full: the project's
// choice, over its course's [agents] permissions-in-apps (Frank, 19 Dec
// 2026).
func TestProjectsPermissionsInApps(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	l.run(goodKey+"\n", "keys", "add", "course key")
	dir, _, _ := appsCoursePreview(t, l, "ai-mba-2027")
	permissions := func() string {
		list, _ := project.Load(l.places.ProjectsFile())
		p, _ := list.Find(dir, l.places.Home)
		return p.PermissionsInApps
	}
	if r := l.run("", "projects", "agent-permissions-in-apps", "all"); r.code == 0 || !strings.Contains(r.err, `the agents' permissions in the apps are limited or full, not "all"`) {
		t.Errorf("all: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "agent-permissions-in-apps", "limited"); r.code != 0 || !strings.Contains(r.out, "have limited permissions in the apps already") {
		t.Errorf("limited at first: %d %q %q", r.code, r.out, r.err)
	}
	r := l.run("", "projects", "agent-permissions-in-apps", "full")
	if r.code != 0 || !strings.Contains(r.out, "✓ From their next start, the agents of ai-mba-2027-preview have full permissions in the apps: they may do in the apps what you may do there") || permissions() != "full" {
		t.Fatalf("full: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "projects"); !strings.Contains(r.out, "full permissions in the apps") {
		t.Errorf("the list: %q", r.out)
	}
	if r := l.run("", "projects", "agent-permissions-in-apps", "limited", dir); r.code != 0 || !strings.Contains(r.out, "kingo-pod takes back the logins with full permissions") || permissions() != "limited" {
		t.Errorf("limited: %d %q %q", r.code, r.out, r.err)
	}

	// a course that gives its agents the student's permissions: the
	// student's choice counts over it
	src := filepath.Join(l.places.Home, "courses", "ai-mba-2027")
	spec := filepath.Join(src, course.SpecFile)
	os.WriteFile(spec, append([]byte(read(t, spec)), "\n[agents]\npermissions-in-apps = \"full\"\n"...), 0o644)
	if r := l.run("", "course", "preview", src); r.code != 0 {
		t.Fatalf("preview: %s %s", r.out, r.err)
	}
	if r := l.run("", "projects"); strings.Contains(r.out, "full permissions in the apps") {
		t.Errorf("the course's line over the student's choice: %q", r.out)
	}
	list, _ := project.Load(l.places.ProjectsFile())
	p, _ := list.Find(dir, l.places.Home)
	p.PermissionsInApps = ""
	list.Save(l.places.ProjectsFile())
	if r := l.run("", "projects"); !strings.Contains(r.out, "full permissions in the apps") {
		t.Errorf("the course's line: %q", r.out)
	}

	// what rc.32 wrote in projects.toml: rights-in-apps, with yours for
	// full (course_test has the course's line)
	for old, want := range map[string]string{"yours": "full", "limited": "limited"} {
		list, _ = project.Load(l.places.ProjectsFile())
		p, _ = list.Find(dir, l.places.Home)
		p.PermissionsInApps, p.RightsInApps = "", old
		list.Save(l.places.ProjectsFile())
		if got := permissions(); got != want {
			t.Errorf("rc.32's %s in projects.toml: %q", old, got)
		}
	}
}

// kp projects metabase-ai on|off: the student's choice, over the course's
// [apps] metabase-ai, for every project of the course, which share one
// Metabase (Frank, 20 Dec 2026).
func TestProjectsMetabaseAI(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	l.run(goodKey+"\n", "keys", "add", "course key")
	dir, _, _ := appsCoursePreview(t, l, "ai-mba-2027")
	ai := func() []string {
		list, _ := project.Load(l.places.ProjectsFile())
		var got []string
		for _, p := range list.Projects {
			if p.Course == "ai-mba-2027-preview" {
				got = append(got, p.Name+"="+p.MetabaseAI)
			}
		}
		return got
	}
	if r := l.run("", "projects", "metabase-ai", "on"); r.code == 0 || !strings.Contains(r.err, "the course ai-mba-2027-preview has no Metabase") {
		t.Errorf("without Metabase: %d %q", r.code, r.err)
	}
	src := filepath.Join(l.places.Home, "courses", "ai-mba-2027")
	spec := filepath.Join(src, course.SpecFile)
	preview := func(old, new string) {
		t.Helper()
		text := read(t, spec)
		if !strings.Contains(text, old) {
			t.Fatalf("the course has no %q", old)
		}
		os.WriteFile(spec, []byte(strings.Replace(text, old, new, 1)), 0o644)
		if r := l.run("", "course", "preview", src); r.code != 0 {
			t.Fatalf("preview: %s %s", r.out, r.err)
		}
	}
	preview(`on = ["n8n"]`, `on = ["n8n", "metabase"]`)
	// a second project of the course, which shares its Metabase
	other := filepath.Join(l.places.Home, "projects", "other")
	os.MkdirAll(other, 0o755)
	list, _ := project.Load(l.places.ProjectsFile())
	p, _ := list.Find(dir, l.places.Home)
	q := *p
	q.ID, q.Name, q.Dir = project.NewID(), "other", other
	list.Add(q)
	list.Save(l.places.ProjectsFile())

	if r := l.run("", "projects", "metabase-ai", "maybe"); r.code == 0 || !strings.Contains(r.err, `kp projects metabase-ai takes on or off, not "maybe"`) {
		t.Errorf("maybe: %d %q", r.code, r.err)
	}
	if r := l.run("", "projects", "metabase-ai", "off"); r.code != 0 || !strings.Contains(r.out, "Metabase's AI is off in the apps of ai-mba-2027-preview already") {
		t.Errorf("off at first: %d %q %q", r.code, r.out, r.err)
	}
	if got := strings.Join(ai(), " "); got != "ai-mba-2027-preview=off other=off" {
		t.Errorf("off at first, kept: %s", got)
	}
	// on against the course: no key of the course's goes to Metabase
	r := l.run("", "projects", "metabase-ai", "on", dir)
	if r.code != 0 || !strings.Contains(r.out, "✓ Metabase's AI is on in the apps of ai-mba-2027-preview from their next start") ||
		!strings.Contains(r.out, "It counts for all your projects of the course, which share its Metabase: ai-mba-2027-preview, other.") ||
		!strings.Contains(r.out, "kingo-pod gives Metabase no key here: type one in Metabase under Admin, AI.") {
		t.Fatalf("on: %d %q %q", r.code, r.out, r.err)
	}
	if got := strings.Join(ai(), " "); got != "ai-mba-2027-preview=on other=on" {
		t.Errorf("on, kept: %s", got)
	}
	if r := l.run("", "projects"); strings.Count(r.out, "Metabase's AI") != 2 {
		t.Errorf("the list: %q", r.out)
	}
	// a project without a choice takes another's of the course
	list, _ = project.Load(l.places.ProjectsFile())
	list.ByID(q.ID).MetabaseAI = ""
	list.Save(l.places.ProjectsFile())
	if r := l.run("", "projects"); strings.Count(r.out, "Metabase's AI") != 2 {
		t.Errorf("the other's choice: %q", r.out)
	}

	// a course that turns it on with its key: the student's off counts
	// over it
	preview("from = \"2.0.0\"\n", "from = \"2.0.0\"\nmetabase-ai = true\n")
	preview(`openrouter = { for = ["agents", "n8n"] }`, `openrouter = { for = ["agents", "n8n", "metabase"] }`)
	if r := l.run("", "projects", "metabase-ai", "off"); r.code != 0 || !strings.Contains(r.out, "✓ Metabase's AI is off in the apps of ai-mba-2027-preview from their next start") ||
		!strings.Contains(r.out, "To turn it on again: kp projects metabase-ai on") {
		t.Errorf("off: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "projects"); strings.Contains(r.out, "Metabase's AI") {
		t.Errorf("the course's line over the student's choice: %q", r.out)
	}
	list, _ = project.Load(l.places.ProjectsFile())
	for i := range list.Projects {
		list.Projects[i].MetabaseAI = ""
	}
	list.Save(l.places.ProjectsFile())
	if r := l.run("", "projects"); strings.Count(r.out, "Metabase's AI") != 2 {
		t.Errorf("the course's line: %q", r.out)
	}
	if r := l.run("", "projects", "metabase-ai", "on"); r.code != 0 || !strings.Contains(r.out, "Metabase's AI is on in the apps of ai-mba-2027-preview already") {
		t.Errorf("on with the course's: %d %q %q", r.code, r.out, r.err)
	}
}

func TestMetabaseAIIn(t *testing.T) {
	on, off := &course.Spec{}, &course.Spec{}
	on.Apps.MetabaseAI = true
	for _, c := range []struct {
		mine string
		spec *course.Spec
		want bool
	}{{"", nil, false}, {"", off, false}, {"", on, true}, {"on", off, true}, {"off", on, false}, {"on", nil, true}} {
		if got := metabaseAIIn(c.mine, c.spec); got != c.want {
			t.Errorf("%q with %v: %v", c.mine, c.spec != nil && c.spec.Apps.MetabaseAI, got)
		}
	}
}
