package cli

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// kpc --key keeps the key for Claude Code in the project, and kpc --login the
// login (Frank, 13 Dec 2026: "Pro Agent", "wenn ich zuletzt mit kp claude
// --login eingeloggt war, dann sollte kpc auch mit login arbeiten", and
// the plan's rules). The other agents, the other projects and the apps
// keep the project's keys.
func TestAgentKeys(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	thesis := newProject(t, l, "thesis")
	for name, value := range map[string]string{"claude": anthropicKey, "my own": goodKey} {
		if r := l.run(value+"\n", "keys", "add", name); r.code != 0 {
			t.Fatalf("keys add %s: %q", name, r.err)
		}
	}
	l.env["KINGO_DRY_RUN"] = "1"
	// find is the project in dir, in the list as kp keeps it now (list)
	var list *project.List
	find := func(dir string) *project.Project {
		t.Helper()
		list = projects(t, l)
		p, _ := list.Find(dir, l.places.Home)
		if p == nil {
			t.Fatalf("no project %s", dir)
		}
		return p
	}
	start := func(code int, profile, said string, args ...string) {
		t.Helper()
		r := l.run("", args...)
		if r.code != code || profile != "" && !strings.Contains(r.out, "/"+profile+".json") || !strings.Contains(r.err, said) {
			t.Errorf("%q: %d %q\n%s", args, r.code, r.err, r.out)
		}
	}

	// the agent must be able to take the key (rule 3)
	start(1, "", `OpenCode cannot take your key "claude". That key works with kpc`, "kpo", dir, "--key", "claude")
	start(1, "", `no key "nothing"`, "kpc", dir, "--key", "nothing")
	start(2, "", "--key needs the name of one of your keys", "kpc", dir, "--key")
	start(2, "", "--key goes only once in a start", "kpc", dir, "--key", "claude", "--key", "my own")
	start(2, "", "kingo-pod takes --key only before the agent's own options: kp claude --key", "kpc", dir, "-p", "hi", "--key", "claude")
	start(2, "", "kingo-pod takes --key only before the agent's own options: kp opencode --key", "kpo", dir, "run", "hi", "--key=claude")

	// for Claude Code in practice, from now on (rule 1); the rest keep
	// theirs, the apps too (rule 2)
	start(0, "kingo-claude-claude", `✓ Claude Code takes your key "claude" in practice now, and next time too. The other agents and the apps keep theirs.
  To go back to the project's key: kp claude --key 'course key'`, "kpc", dir, "--key", "claude")
	start(0, "kingo-claude-claude", `Claude Code takes your key "claude", as you chose with --key. For the project's key: kp claude --key 'course key'`, "claude", "--yolo", dir)
	start(0, "kingo-opencode-course-key", "", "kpo", dir)
	start(0, "kingo-claude-course-key", "", "kpc", thesis)
	if p := find(dir); p.Keys["anthropic"] != "" || p.AgentKeys["claude"] != "claude" {
		t.Errorf("practice: %+v", p)
	}
	// kp projects and kp status say so (rule 7), kp projects with what kpc
	// takes again (part O)
	if r := l.run("", "projects"); !strings.Contains(r.out, "key: course key · kpc: claude --yolo\n") {
		t.Errorf("kp projects:\n%s", r.out)
	}
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, "  AI         Claude's models through Anthropic, paid with your key\n") ||
		!strings.Contains(r.out, " · kpc takes it here, as you chose with --key\n") {
		t.Errorf("kp status:\n%s", r.out)
	}

	// the login is kept the same way (rule 9), and goes not with --key
	// (rule 8)
	start(0, "kingo-claude-login", "✓ Claude Code takes your Claude login in practice now, and next time too. To use a key again: kp claude --key 'course key'", "kpc", "--login", dir)
	start(0, "kingo-claude-login", "Claude Code takes your Claude login, as you chose with --login. For a key: kp claude --key 'course key'", "kpc", dir)
	start(2, "", "--key and --login do not go together", "kpc", "--login", dir, "--key", "claude")
	if p := find(dir); p.AgentKeys["claude"] != project.Login || len(p.AgentKeys) != 1 {
		t.Errorf("practice: %+v", p)
	}
	if r := l.run("", "projects"); !strings.Contains(r.out, "key: course key · kpc: login --yolo · ") {
		t.Errorf("kp projects:\n%s", r.out)
	}
	if r := l.run("", "status"); !strings.Contains(r.out, "  AI         Claude's models with your own Claude account: kpc takes your login here\n") {
		t.Errorf("kp status:\n%s", r.out)
	}
	// kp login logout: kpc takes a key again (rule 10)
	if r := l.run("", "login", "logout"); r.code != 0 || !strings.Contains(r.out, "Claude Code takes your keys again in the projects where it took your login.") {
		t.Errorf("logout: %d %q %q", r.code, r.out, r.err)
	}
	start(0, "kingo-claude-course-key", "", "kpc", dir)

	// --key ends the login, and --key with the project's key the choice
	l.run("", "kpc", "--login", dir)
	start(0, "kingo-claude-my-own", `✓ Claude Code takes your key "my own" in practice now`, "kpc", dir, "--key", "my own")
	start(0, "kingo-claude-course-key", `✓ Claude Code takes the key of practice again, "course key".`, "kpc", dir, "--key", "course key")
	if p := find(dir); len(p.AgentKeys) != 0 {
		t.Errorf("practice: %+v", p)
	}

	// kp keys remove takes the key out of the choice (rule 6)
	l.run("", "kpc", dir, "--key", "my own")
	if r := l.run("", "keys", "remove", "my own", "--yes"); r.code != 0 {
		t.Fatalf("keys remove: %q", r.err)
	}
	if p := find(dir); len(p.AgentKeys) != 0 {
		t.Errorf("practice after keys remove: %+v", p)
	}

	// Choose its keys is for all the agents: their choices go (rule 5)
	l.run("", "kpc", dir, "--key", "claude")
	l.run("", "kpc", "--login", thesis)
	a, out := l.app()
	a.In = &menuKeys{first: "\r", n: 2}
	f, _ := keys.Load(l.places.KeysFile())
	practice := find(dir) // first: find sets list
	if err := a.projectKeys(list, practice, f); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if p := find(dir); len(p.AgentKeys) != 0 || p.Keys["openrouter"] != "course-key" {
		t.Errorf("practice after Choose its keys: %+v\n%s", p, out)
	}
	if p := find(thesis); p.AgentKeys["claude"] != project.Login {
		t.Errorf("thesis lost its login: %+v", p)
	}

	// a kept key the agent can no longer take says how to go back (here
	// put into the list by hand: OpenCode and an Anthropic key)
	find(dir).Take("opencode", "claude")
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	start(1, "", `OpenCode cannot take your key "claude". That key works with kpc and kpp. You chose that key with --key for this project. For the project's key: kp opencode --key 'course key'`, "kpo", dir)
	if r := l.run("", "projects"); !strings.Contains(r.out, "key: course key · kpc: --yolo · kpo: claude") {
		t.Errorf("kp projects:\n%s", r.out)
	}
	l.run("", "kpo", dir, "--key", "course key")

	// a course's key that the project does not use: kp asks first (rule 4)
	if r := l.run(goodKey+"\n", "keys", "add", "OpenRouter course key"); r.code != 0 {
		t.Fatalf("keys add: %q", r.err)
	}
	start(1, "", `the key "OpenRouter course key" is your course's. kingo-pod gives it to practice only after it asked you in a terminal`, "kpc", dir, "--key", "OpenRouter course key")
}

// Without a key, kpc asks whether Claude Code takes a key or the student's
// Claude subscription, and the start goes on with either. Codex works with a
// key only, so it asks for that.
func TestKeyOrLoginAtStart(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	if r := l.run("", "keys", "remove", "course key", "--yes"); r.code != 0 {
		t.Fatal(r.err)
	}
	installed(t, l, "nono", "claude", "codex")
	const question = "Claude Code needs a key or your Claude login. What should it use in practice?"
	takes := func() string {
		p, _ := projects(t, l).Find(dir, l.places.Home)
		return p.AgentKeys["claude"]
	}

	// left with Esc, nothing starts
	if r, saw := l.answering(dir, []string{"esc"}, "kpc"); r.code == 0 || l.exec != nil || !strings.Contains(saw[0], question) || takes() != "" {
		t.Errorf("esc: %d %v\n%s\n%s", r.code, l.exec, saw, r.err)
	}
	// the key, pasted now
	if r, _ := l.answering(dir, []string{"An OpenRouter key", goodKey}, "kpc"); r.code != 0 || !strings.Contains(strings.Join(l.exec, " "), "/kingo-claude-") || takes() != "" {
		t.Errorf("the key: %d %v\n%s%s", r.code, l.exec, r.out, r.err)
	}
	f, err := keys.Load(l.places.KeysFile())
	if err != nil || len(f.Keys) != 1 {
		t.Fatalf("%v %v", f, err)
	}
	if r := l.run("", "keys", "remove", f.Keys[0].Name, "--yes"); r.code != 0 {
		t.Fatal(r.err)
	}

	// the login: this start goes on with it, and the next ones too
	l.exec = nil
	r, saw := l.answering(dir, []string{"My Claude subscription (Pro or Max)"}, "kpc")
	if r.code != 0 || !strings.Contains(strings.Join(l.exec, " "), "/kingo-claude-login.json") || takes() != project.Login ||
		!strings.Contains(r.err, "✓ Claude Code takes your Claude login in practice now, and next time too.") || len(saw) != 1 {
		t.Errorf("the login: %d %v\n%s\n%s%s", r.code, l.exec, saw, r.out, r.err)
	}
	if r, _ := l.answering(dir, nil, "kpc"); r.code != 0 || !strings.Contains(strings.Join(l.exec, " "), "/kingo-claude-login.json") {
		t.Errorf("the next start: %d %v\n%s", r.code, l.exec, r.err)
	}

	// Codex asks for the key
	if _, saw := l.answering(dir, []string{"esc"}, "kpx"); strings.Contains(saw[0], "login") {
		t.Errorf("Codex was offered the login:\n%s", saw[0])
	}
}

// A laptop with a Claude login offers it first in a project of one's own.
func TestLoginAtStartWithOne(t *testing.T) {
	l := newLaptop(t)
	loggedIn(t, l) // in practice
	dir := filepath.Join(l.places.Home, "projects", "thesis")
	if r := l.run("", "projects", "new", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	installed(t, l, "nono", "claude")
	l.exec = nil
	r, saw := l.answering(dir, []string{"My Claude login on this laptop"}, "kpc")
	if r.code != 0 || !strings.Contains(strings.Join(l.exec, " "), "/kingo-claude-login.json") || !strings.Contains(saw[0], "> My Claude login on this laptop") {
		t.Errorf("%d %v\n%s\n%s", r.code, l.exec, saw, r.err)
	}
}
