package cli

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// practice adds a key and makes the project ~/projects/practice.
func practice(t *testing.T, l *laptop) string {
	t.Helper()
	if r := l.run(goodKey+"\n", "keys", "add", "course key"); r.code != 0 {
		t.Fatalf("keys add: %q", r.err)
	}
	return newProject(t, l, "practice")
}

// newProject makes the project ~/projects/<name>.
func newProject(t *testing.T, l *laptop, name string) string {
	t.Helper()
	if r := l.run("", "projects", "new", "~/projects/"+name); r.code != 0 {
		t.Fatalf("projects new: %d %q %q", r.code, r.out, r.err)
	}
	return filepath.Join(l.places.Home, "projects", name)
}

// only is the one path that matches the pattern.
func only(t *testing.T, pattern string) string {
	t.Helper()
	m, _ := filepath.Glob(pattern)
	if len(m) != 1 {
		t.Fatalf("%s: %v", pattern, m)
	}
	return m[0]
}

// agentDir is the one folder kingo made for a project under agents/<kind>:
// the project's ID, beside the login's "shared".
func agentDir(t *testing.T, l *laptop, kind string) string {
	t.Helper()
	return only(t, filepath.Join(l.places.Share, "agents", kind, "??????????"))
}

// cacheDir is that project's folder in kingo's cache.
func cacheDir(t *testing.T, l *laptop, kind string) string {
	t.Helper()
	return filepath.Join(l.places.Cache, "agents", kind, filepath.Base(agentDir(t, l, kind)))
}

// profileFile is the profile kingo wrote for the one project.
func profileFile(t *testing.T, l *laptop, name string) string {
	t.Helper()
	return only(t, filepath.Join(l.places.State, "sandbox", "*", name+".json"))
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return m
}

func TestKcDryRun(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	r := l.run("", "kpc", "~/projects/practice", "-p", "hello")
	if r.code != 0 {
		t.Fatalf("%d %q", r.code, r.err)
	}
	for _, want := range []string{
		"dry run: kingo-pod would start claude, in " + dir,
		"nono -s run --profile " + profileFile(t, l, "kingo-claude-course-key") + " --allow-cwd --read-file ",
		" --no-diagnostics -- ",
		"claude/" + versions.Version("claude") + "/claude --settings ",
		" -p hello",
		"CLAUDE_CONFIG_DIR", "CLAUDE_CODE_PROJECT_DIR_NAME", "DISABLE_UPDATES",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("lacks %q:\n%s", want, r.out)
		}
	}
	if strings.Contains(r.out, "sandbox-exec") {
		t.Errorf("the Linux lock on a Mac:\n%s", r.out)
	}
	cfg := agentDir(t, l, "claude")
	s := readJSON(t, filepath.Join(cfg, "kingo-settings.json"))
	if s["autoMemoryDirectory"] != filepath.Join(dir, "ai-memory") {
		t.Errorf("autoMemoryDirectory %v", s["autoMemoryDirectory"])
	}
	if s["effortLevel"] != nil { // Claude Code's own, through OpenRouter
		t.Errorf("effortLevel %v", s["effortLevel"])
	}
	// the mode that asks, in the settings: a mode the student types wins
	if mode := s["permissions"].(map[string]any)["defaultMode"]; mode != "default" || strings.Contains(r.out, "--permission-mode") {
		t.Errorf("permission mode %v:\n%s", mode, r.out)
	}
	if env := s["env"].(map[string]any); env["ANTHROPIC_MODEL"] != "z-ai/glm-5.3-flash" || env["ANTHROPIC_API_KEY"] != "" {
		t.Errorf("model settings %v", env)
	}
	// kingo checks each command first: no server on every network card
	if hook := fmt.Sprint(s["hooks"]); !strings.Contains(hook, "PreToolUse") || !strings.Contains(hook, "matcher:Bash") || !strings.Contains(hook, " listen-check") {
		t.Errorf("hooks %s", hook)
	}
	p := readJSON(t, profileFile(t, l, "kingo-claude-course-key"))
	capture := p["credential_capture"].(map[string]any)["kingo_key"].(map[string]any)["command"].([]any)
	if len(capture) != 4 || capture[1] != "keys" || capture[3] != "course-key" {
		t.Errorf("key command %v", capture)
	}
	if fi, err := os.Stat(cfg); err != nil || !fi.IsDir() {
		t.Errorf("config folder not made: %v", err)
	}
}

// The agents' psql is kp itself, through bin/psql in their tools folder,
// unless the student has a psql of their own (part 7k).
func TestKcGivesTheAgentsPsql(t *testing.T) {
	l := newLaptop(t)
	practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	// the tools folder of the last start: the profile lets the sandbox read it
	tools := regexp.MustCompile(regexp.QuoteMeta(filepath.Join(l.places.Programs(), "tools")) + `/[0-9a-f]{12}`)
	start := func() string {
		t.Helper()
		if r := l.run("", "kpc", "~/projects/practice", "-p", "hello"); r.code != 0 {
			t.Fatalf("%d %q", r.code, r.err)
		}
		data, _ := os.ReadFile(profileFile(t, l, "kingo-claude-course-key"))
		dir := tools.FindString(string(data))
		if dir == "" {
			t.Fatalf("no tools folder in the profile:\n%s", data)
		}
		return filepath.Join(dir, "bin", "psql")
	}
	psql := start()
	self, _ := os.Executable()
	self, _ = filepath.EvalSymlinks(self)
	if target, err := os.Readlink(psql); err != nil || target != self {
		t.Errorf("bin/psql: %q %v, want a link to %s", target, err, self)
	}

	// the student's own psql stays first: no link
	own := t.TempDir()
	os.WriteFile(filepath.Join(own, "psql"), []byte("#!/bin/sh\n"), 0o755)
	l.parent = []string{"PATH=" + own + ":/usr/bin:/bin"}
	if _, err := os.Lstat(start()); err == nil {
		t.Error("kp's psql hides the student's own")
	}
	// the tests of the sandbox take kp's all the same
	l.env["KINGO_TEST_PSQL"] = "kingo-pod"
	if _, err := os.Readlink(start()); err != nil {
		t.Errorf("KINGO_TEST_PSQL: %v", err)
	}
}

func TestYoloAndLinux(t *testing.T) {
	l := newLaptop(t)
	practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	l.goos = "linux"
	r := l.run("", "claude", "--yolo", "~/projects/practice")
	s := readJSON(t, filepath.Join(agentDir(t, l, "claude"), "kingo-settings.json"))
	if !strings.Contains(r.out, "--dangerously-skip-permissions") || strings.Contains(r.out, "--permission-mode") || s["permissions"].(map[string]any)["defaultMode"] != nil {
		t.Errorf("--yolo: %v\n%s", s["permissions"], r.out)
	}
	if !strings.Contains(r.out, "--read-file ") || !strings.Contains(r.out, " sandbox-exec -- ") {
		t.Errorf("no Unix socket lock on Linux:\n%s", r.out)
	}
}

// --yolo opens this laptop to the agent: every port, to connect and to
// listen, and look and clickthrough without their locks (Frank, 2 Dec
// 2026: "1. a"), and kpc opens it again (part O). Without it, the laptop
// stays closed.
func TestYoloOpensTheLaptop(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	l.cwd = dir
	open := func(profile string) bool {
		p := readJSON(t, profileFile(t, l, profile))
		over, _ := p["platform_overrides"].(map[string]any)
		mac := fmt.Sprint(over["macos"])
		linux := fmt.Sprint(over["linux"])
		if (mac == "map[network:map[open_port:[0]]]") != strings.Contains(linux, "open_port_range:[[1 65535]]") {
			t.Errorf("%s: half open: %s %s", profile, mac, linux)
		}
		return mac == "map[network:map[open_port:[0]]]"
	}
	for _, c := range []struct {
		cmd     []string
		profile string
		open    bool
	}{
		{[]string{"kpc"}, "kingo-claude-course-key", false},
		{[]string{"claude", "--yolo"}, "kingo-claude-course-key", true},
		{[]string{"kpc"}, "kingo-claude-course-key", true},
		{[]string{"claude"}, "kingo-claude-course-key", false},
		{[]string{"kpc"}, "kingo-claude-course-key", false},
		{[]string{"opencode"}, "kingo-opencode-course-key", false},
		{[]string{"kpo", "--yolo"}, "kingo-opencode-course-key", true},
		{[]string{"kpo"}, "kingo-opencode-course-key", true},
	} {
		r := l.run("", c.cmd...)
		if r.code != 0 {
			t.Fatalf("%s: %d %s", c.cmd, r.code, r.err)
		}
		if got := open(c.profile); got != c.open {
			t.Errorf("%s: laptop open %v", c.cmd, got)
		}
		if strings.Contains(r.out, "KINGO_OPEN_LAPTOP") != c.open || strings.Contains(r.err, "it can reach every port on this laptop") != c.open {
			t.Errorf("%s:\n%s\n%s", c.cmd, r.out, r.err)
		}
		note := r.out
		if c.cmd[0] == "kpo" || c.cmd[0] == "opencode" {
			data, _ := os.ReadFile(filepath.Join(agentDir(t, l, "opencode"), "kingo-start.md"))
			note = string(data)
			os.Remove(filepath.Join(agentDir(t, l, "opencode"), "kingo-start.md"))
		}
		if strings.Contains(note, "this laptop is open to you") != c.open {
			t.Errorf("%s: the note at its start:\n%s", c.cmd, note)
		}
	}
}

func TestKoAndKoy(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	l.cwd = dir
	r := l.run("", "kpo")
	if r.code != 0 || !strings.Contains(r.out, "/kingo-opencode-course-key.json --allow-cwd") {
		t.Fatalf("kpo: %d %q\n%s", r.code, r.err, r.out)
	}
	// one port, opened by nono, used by kingo's server and by OpenCode
	m := regexp.MustCompile(`--open-port (\d+) .* sandbox-exec --opencode-server (\d+) -- \S+/opencode --server http://127\.0\.0\.1:(\d+)\n`).FindStringSubmatch(r.out)
	if m == nil || m[1] != m[2] || m[2] != m[3] || !strings.Contains(r.out, "--read-file ") {
		t.Fatalf("kpo on a Mac:\n%s", r.out)
	}
	if strings.Contains(r.out, "--auto") {
		t.Errorf("kpo does not ask before commands:\n%s", r.out)
	}
	conf := readJSON(t, filepath.Join(agentDir(t, l, "opencode"), "opencode.json"))
	if conf["model"] != "openrouter/z-ai/glm-5.3-flash" || conf["permissions"] == nil {
		t.Errorf("kpo config %v", conf)
	}
	// kingo's plugin asks kingo before each command (listen-check)
	plugin, _ := os.ReadFile(filepath.Join(agentDir(t, l, "opencode"), "config", "opencode", "plugins", "kingo-listen.js"))
	if !strings.Contains(string(plugin), `"execute.before"`) || !strings.Contains(string(plugin), `["listen-check"]`) || strings.Contains(string(plugin), "KINGO") {
		t.Errorf("plugin:\n%s", plugin)
	}
	if title := conf["agents"].(map[string]any)["title"].(map[string]any)["model"]; title != "openrouter/z-ai/glm-5.3-flash" {
		t.Errorf("the titles go to %v", title)
	}
	if pol, _ := json.Marshal(conf["policies"]); string(pol) != `[{"action":"provider.use","effect":"deny","resource":"*"},{"action":"provider.use","effect":"allow","resource":"openrouter"}]` {
		t.Errorf("providers other than OpenRouter: %s", pol)
	}
	if fi, err := os.Stat(filepath.Join(dir, "ai-sessions", "opencode")); err != nil || !fi.IsDir() {
		t.Errorf("OpenCode's session folder not made: %v", err)
	}
	for args, want := range map[string]string{
		"":                 " --auto\n",
		"run hello":        " run --auto hello\n",
		"run --auto hello": " run --auto hello\n", // once
		"--continue":       " --auto --continue\n",
		"models":           " models\n",
	} {
		r := l.run("", append([]string{"opencode", "--yolo", dir}, strings.Fields(args)...)...)
		if !regexp.MustCompile(`/opencode --server http://127\.0\.0\.1:\d+` + regexp.QuoteMeta(want)).MatchString(r.out) {
			t.Errorf("--yolo %s: want %q in\n%s", args, want, r.out)
		}
	}
	conf = readJSON(t, filepath.Join(agentDir(t, l, "opencode"), "opencode.json"))
	if conf["permissions"] == nil {
		t.Errorf("--yolo changed the config that kpo uses: %v", conf)
	}
}

// --continue at the agent's first start in a project: there is no session to go
// on with, so the agent starts without --continue, and kp says so; the
// next start goes on. Claude Code with the login and with a key count as
// one, as they share the sessions (Frank, 12 Dec 2026).
func TestContinueAtTheFirstStart(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	for _, c := range []struct {
		args  []string
		fresh string // the agent that starts a new session, or "" for --continue
	}{
		{[]string{"claude", "--continue", dir}, "Claude Code"},
		{[]string{"kpc", dir}, ""}, // --continue as last time
		{[]string{"claude", "--continue", "--login", dir}, ""},
		{[]string{"opencode", "--continue", dir}, "OpenCode"},
		{[]string{"opencode", "--continue", dir}, ""},
		{[]string{"codex", "--yolo", "--continue", dir}, "Codex"},
		{[]string{"codex", "--continue", dir}, ""},
	} {
		r := l.run("", c.args...)
		fresh := c.fresh != ""
		line := "kingo-pod starts a new session: "
		if fresh {
			line += c.fresh + " has not run in this project yet."
		}
		goesOn := strings.Contains(r.out, " --continue") || strings.Contains(r.out, " resume --last")
		if r.code != 0 || goesOn == fresh || strings.Contains(r.err, line) != fresh {
			t.Errorf("%q: %d %q\n%s", c.args, r.code, r.err, r.out)
		}
	}
	other := newProject(t, l, "thesis")
	l.run("", "claude", "--login", other)
	if r := l.run("", "claude", "--continue", other); !strings.Contains(r.out, " --continue") {
		t.Errorf("--continue after kp claude --login: %q\n%s", r.err, r.out)
	}
}

// kpc starts as the last start in the project did, with its --yolo and
// --continue, per project and per agent; kp claude with only the switches
// its line names (part O; Frank, 14 Dec 2026: "set kpc to what was picked
// last").
func TestKpcAsLastTime(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	thesis := newProject(t, l, "thesis")
	l.env["KINGO_DRY_RUN"] = "1"
	const yolo, cont = "--dangerously-skip-permissions", " --continue"
	kept := func(dir, agent string) []string {
		p, _ := projects(t, l).Find(dir, l.places.Home)
		return p.AgentSwitches[agent]
	}
	for _, c := range []struct {
		args       []string
		want, lack []string // in the plan
		said       string   // kp's line on what kpc takes again
		keeps      []string // what kpc takes next time
	}{
		{[]string{"kpc", dir}, nil, []string{yolo, cont}, "", nil},
		{[]string{"claude", "--yolo", "--continue", dir}, []string{yolo, cont}, nil, "", []string{"--yolo", "--continue"}},
		{[]string{"kpc", dir, "-p", "hi"}, []string{yolo, cont + " -p hi"}, nil, "kpc starts Claude Code as last time in this project, with --yolo and --continue. To start without them: kp claude ~/projects/practice\n", []string{"--yolo", "--continue"}},
		{[]string{"kpc", thesis}, nil, []string{yolo, cont}, "", nil}, // per project
		{[]string{"claude", dir}, nil, []string{yolo, cont}, "", nil},
		{[]string{"kpc", dir}, nil, []string{yolo, cont}, "", nil},
		{[]string{"kpc", "--yolo", dir}, []string{yolo}, []string{cont}, "", []string{"--yolo"}},
		{[]string{"kpc", dir, "--continue"}, []string{yolo, cont}, nil, "kpc starts Claude Code as last time in this project, with --yolo. To start without it: kp claude ~/projects/practice\n", []string{"--yolo", "--continue"}},
	} {
		r := l.run("", c.args...)
		if r.code != 0 {
			t.Errorf("%q: %d %q", c.args, r.code, r.err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(r.out, w) {
				t.Errorf("%q lacks %q:\n%s", c.args, w, r.out)
			}
		}
		for _, w := range c.lack {
			if strings.Contains(r.out, w) {
				t.Errorf("%q has %q:\n%s", c.args, w, r.out)
			}
		}
		if c.said == "" && strings.Contains(r.err, "as last time") || !strings.Contains(r.err, c.said) {
			t.Errorf("%q said:\n%s", c.args, r.err)
		}
		in := dir
		if slices.Contains(c.args, thesis) {
			in = thesis
		}
		if got := kept(in, "claude"); !slices.Equal(got, c.keeps) {
			t.Errorf("%q keeps %q", c.args, got)
		}
	}
	// per agent; a kept --continue skips a start that cannot go on, and
	// stays (CheckLine)
	if r := l.run("", "kpo", dir); r.code != 0 || strings.Contains(r.out, "--auto") || strings.Contains(r.err, "as last time") {
		t.Errorf("kpo: %d %q\n%s", r.code, r.err, r.out)
	}
	l.run("", "opencode", "--continue", dir)
	if r := l.run("", "kpo", dir, "models"); r.code != 0 || !regexp.MustCompile(`/opencode --server http://127\.0\.0\.1:\d+ models\n`).MatchString(r.out) || strings.Contains(r.err, "as last time") {
		t.Errorf("kpo models: %d %q\n%s", r.code, r.err, r.out)
	}
	if r := l.run("", "kpo", dir); r.code != 0 || !strings.Contains(r.out, " --continue\n") {
		t.Errorf("kpo after kpo models: %d %q\n%s", r.code, r.err, r.out)
	}
	l.run("", "codex", "--continue", dir)
	if r := l.run("", "kpx", dir, "exec", "x"); r.code != 0 || strings.Contains(r.out, "resume --last") || strings.Contains(r.err, "as last time") {
		t.Errorf("kpx exec: %d %q\n%s", r.code, r.err, r.out)
	}
	// no session yet: no --continue, and no line about it
	list := projects(t, l)
	p, _ := list.Find(thesis, l.places.Home)
	p.KeepSwitches("codex", []string{"--continue"})
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	if r := l.run("", "kpx", thesis); r.code != 0 || strings.Contains(r.out, "resume --last") || strings.Contains(r.err, "as last time") || strings.Contains(r.err, "new session") {
		t.Errorf("kpx without a session: %d %q\n%s", r.code, r.err, r.out)
	}
	if got := kept(thesis, "codex"); !slices.Equal(got, []string{"--continue"}) {
		t.Errorf("thesis keeps %q", got)
	}
}

// kp claude --nono '<flags>': nono gets them after kp's own flags, kp warns
// at every start, and kpc takes them again as it takes --yolo (part Q;
// Frank, 15 Dec 2026: "Expertenschalter", "kpc übernimmt sie").
func TestNonoFlags(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	const flags = "--read=/opt/data --open-port=8080"
	const inLine = " --read=/opt/data --open-port=8080 --no-diagnostics -- "
	const warn = "! --nono gives nono flags that kingo-pod does not check: --read=/opt/data --open-port=8080\n  With them, kingo-pod's locks may not hold."
	const again = "kpc starts Claude Code as last time in this project, with --nono '--read=/opt/data --open-port=8080'. To start without it: kp claude ~/projects/practice\n"
	// what kpc takes next time: its switches, and its --nono
	kept := func() ([]string, string) {
		p, _ := projects(t, l).Find(dir, l.places.Home)
		return p.AgentSwitches["claude"], p.AgentNono["claude"]
	}
	r := l.run("", "claude", "--nono", flags, dir)
	if r.code != 0 || !strings.Contains(r.out, inLine) || !strings.Contains(r.err, warn) || strings.Contains(r.err, "as last time") {
		t.Errorf("kp claude --nono: %d %q\n%s", r.code, r.err, r.out)
	}
	if sw, nono := kept(); sw != nil || nono != flags {
		t.Errorf("kept %q %q", sw, nono)
	}
	// the names, not the values, which may hold a password: kp status
	// --all shows the same line, and goes to the teacher
	if r := l.run("", "projects"); !strings.Contains(r.out, "kpc: --nono (--read --open-port)") || strings.Contains(r.out, "/opt/data") {
		t.Errorf("kp projects:\n%s", r.out)
	}
	// kpc: again, with the line that says so, and the warning
	r = l.run("", "kpc", dir)
	if r.code != 0 || !strings.Contains(r.out, inLine) || !strings.Contains(r.err, warn) || !strings.Contains(r.err, again) {
		t.Errorf("kpc: %d %q\n%s", r.code, r.err, r.out)
	}
	// with --yolo; --nono in the line takes the kept one's place
	r = l.run("", "kpc", "--nono=--allow-gpu", dir)
	if r.code != 0 || !strings.Contains(r.out, " --allow-gpu --no-diagnostics -- ") || strings.Contains(r.out, "/opt/data") || strings.Contains(r.err, "as last time") {
		t.Errorf("kpc --nono: %d %q\n%s", r.code, r.err, r.out)
	}
	// with --nono, kp says nothing of what stays closed: the flags may
	// open it
	r = l.run("", "kpc", "--yolo", dir)
	if !strings.Contains(r.err, "With --yolo, the agent asks no questions") || strings.Contains(r.err, "Without --yolo") {
		t.Errorf("kpc --yolo with --nono: %q", r.err)
	}
	if sw, nono := kept(); !slices.Equal(sw, []string{"--yolo"}) || nono != "--allow-gpu" {
		t.Errorf("kept %q %q", sw, nono)
	}
	if r = l.run("", "kpc", dir); !strings.Contains(r.err, "with --yolo and --nono --allow-gpu. To start without them:") {
		t.Errorf("kpc with both: %q", r.err)
	}
	// kp claude without it: no flags, no warning, nothing kept
	r = l.run("", "claude", dir)
	if sw, nono := kept(); r.code != 0 || strings.Contains(r.out, "--allow-gpu") || strings.Contains(r.err, "--nono") || sw != nil || nono != "" {
		t.Errorf("kp claude: %d %q %q %q\n%s", r.code, r.err, sw, nono, r.out)
	}
	// OpenCode and Codex too, each for itself
	for _, agent := range []string{"opencode", "codex"} {
		if r := l.run("", agent, "--nono", "--allow-gpu", dir); r.code != 0 || !strings.Contains(r.out, " --allow-gpu --no-diagnostics -- ") || !strings.Contains(r.err, "! --nono gives") {
			t.Errorf("%s: %d %q\n%s", agent, r.code, r.err, r.out)
		}
	}
	// a kept line that kp's rules refuse now: kpc leaves it out, says so,
	// and keeps the rest
	list := projects(t, l)
	p, _ := list.Find(dir, l.places.Home)
	p.KeepSwitches("claude", []string{"--yolo"})
	p.KeepNono("claude", "--profile=/tmp/p.json")
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	r = l.run("", "kpc", dir)
	if r.code != 0 || !strings.Contains(r.err, "! kingo-pod leaves out the --nono of the last start in this project: kingo-pod sets --profile itself, so --nono cannot take it.\n") ||
		strings.Contains(r.out, "/tmp/p.json") || strings.Contains(r.err, "! --nono gives") || !strings.Contains(r.err, "with --yolo. To start without it:") {
		t.Errorf("kpc with a refused line: %d %q\n%s", r.code, r.err, r.out)
	}
	if sw, nono := kept(); !slices.Equal(sw, []string{"--yolo"}) || nono != "" {
		t.Errorf("kept %q %q", sw, nono)
	}
	// after the agent's own options, kp says where --nono goes
	if r := l.run("", "claude", dir, "--model", "opus", "--nono", "--allow-gpu"); r.code == 0 || !strings.Contains(r.err, "kingo-pod takes --nono only before the agent's own options") {
		t.Errorf("--nono after --model: %d %q", r.code, r.err)
	}
	// a word that is no flag stops before anything starts
	if r := l.run("", "claude", "--nono", "--allow-gpu bash", dir); r.code == 0 || !strings.Contains(r.err, `"bash" in --nono is not a flag`) {
		t.Errorf("a word: %d %q", r.code, r.err)
	}
	// the quotes left out of --nono --read ~/data: --read without its
	// value stops the start, and ~/data does not become the project
	data := filepath.Join(l.places.Home, "data")
	os.MkdirAll(data, 0o755)
	if r := l.run("", "claude", "--nono", "--read", data); r.code == 0 || !strings.Contains(r.err, "--read in --nono needs a value after =") {
		t.Errorf("--nono --read <folder>: %d %q", r.code, r.err)
	}
	if p, _ := projects(t, l).Find(data, l.places.Home); p != nil {
		t.Errorf("%s became a project: %+v", data, p)
	}
	// the agent's own switch for acting without asking, with --nono: no
	// line that the laptop stays closed
	if r := l.run("", "claude", "--nono", "--allow-gpu", dir, "--dangerously-skip-permissions"); r.code != 0 || strings.Contains(r.err, "stays closed") {
		t.Errorf("askless with --nono: %d %q", r.code, r.err)
	}
}

// The agents by name, with kp's --yolo, --login and --continue (Frank,
// 12 Dec 2026). The agents' own switches for acting without asking go on,
// with a line that says so; the laptop stays closed to them.
func TestAgentsByName(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	for _, a := range []string{"kpc", "kpo", "kpx"} {
		l.run("", a, dir) // r goes on from the second start (TestContinueAtTheFirstStart)
	}
	const open = "it can reach every port on this laptop" // the y warning
	for _, c := range []struct {
		args       []string
		want, lack []string // in the plan
		said       string   // the y warning or kp's line on the agent's own switch
	}{
		{[]string{"claude", dir, "-p", "hi"}, []string{"/kingo-claude-course-key.json", " -p hi"}, []string{"--continue", "--dangerously"}, ""},
		{[]string{"claude", "--yolo", dir, "--continue", "-p", "hi"}, []string{"--dangerously-skip-permissions", " --continue -p hi"}, nil, open},
		{[]string{"claude", dir, "--yolo"}, []string{"--dangerously-skip-permissions"}, nil, open},
		{[]string{"claude", dir, "--login"}, []string{"/kingo-claude-login.json"}, []string{"/kingo-claude-course-key.json"}, ""},
		{[]string{"claude", "--login", dir, "--yolo"}, []string{"/kingo-claude-login.json", "--dangerously-skip-permissions"}, nil, open},
		// the login from now on (TestAgentKeys); --key with the project's
		// key goes back to it
		{[]string{"claude", dir, "--key", "course key"}, []string{"/kingo-claude-course-key.json"}, []string{"/kingo-claude-login.json"}, ""},
		{[]string{"opencode", dir, "--continue"}, []string{"/kingo-opencode-course-key.json", " --continue\n"}, []string{"--auto"}, ""},
		{[]string{"opencode", dir, "--yolo", "--continue", "run", "hi"}, []string{" run --auto --continue hi\n"}, nil, open},
		{[]string{"claude", "--continue", dir, "-p", "hi"}, []string{"/kingo-claude-course-key.json", " --continue -p hi"}, []string{"--dangerously"}, ""},
		{[]string{"claude", "--yolo", "--continue", "--login", dir}, []string{"/kingo-claude-login.json", "--dangerously-skip-permissions", " --continue"}, nil, open},
		{[]string{"claude", dir, "--key=course key"}, []string{"/kingo-claude-course-key.json"}, nil, ""},
		{[]string{"opencode", "--continue", dir, "run", "hi"}, []string{" run --continue hi\n"}, []string{"--auto"}, ""},
		{[]string{"codex", "--yolo", "--continue", dir, "hi"}, []string{" resume --last hi\n"}, nil, open},
		// the agents' own switches go on, with kp's line, and no --yolo
		{[]string{"claude", dir, "-p", "--dangerously-skip-permissions", "x"}, []string{"-p --dangerously-skip-permissions x"}, nil,
			"The agent acts without asking (--dangerously-skip-permissions), and this laptop stays closed to it. For the open laptop: kp claude --yolo."},
		{[]string{"claude", dir, "--permission-mode", "bypassPermissions"}, []string{"--permission-mode bypassPermissions"}, nil, "(--permission-mode bypassPermissions)"},
		{[]string{"claude", "--login", dir, "--permission-mode=bypassPermissions"}, nil, nil, "For the open laptop: kp claude --yolo."},
		{[]string{"claude", dir, "--key", "course key"}, nil, nil, ""},
		{[]string{"claude", "--continue", dir, "--dangerously-skip-permissions"}, nil, nil, "For the open laptop: kp claude --yolo --continue."},
		{[]string{"claude", dir, "--permission-mode", "auto"}, []string{"--permission-mode auto"}, nil, "(--permission-mode auto)"},
		{[]string{"opencode", "--continue", dir, "--auto"}, nil, nil, "For the open laptop: kp opencode --yolo --continue."},
		{[]string{"opencode", dir, "run", "--auto", "x"}, []string{" run --auto x\n"}, nil, "(--auto), and this laptop stays closed to it. For the open laptop: kp opencode --yolo."},
		{[]string{"codex", dir, "exec", "--dangerously-bypass-approvals-and-sandbox", "x"}, nil, nil, "For the open laptop: kp codex --yolo."},
		{[]string{"codex", dir, "-m", "x", "--yolo"}, nil, nil, "(--yolo)"},
		{[]string{"codex", dir, "-a", "never"}, nil, nil, "(-a never)"},
		{[]string{"codex", dir, "--ask-for-approval=never"}, nil, nil, "(--ask-for-approval never)"},
		{[]string{"codex", dir, "-c", `approval_policy = "never"`}, nil, nil, "(-c approval_policy=never)"},
		// another mode of the student's own goes on, without a line
		{[]string{"claude", dir, "--permission-mode", "plan"}, []string{"--permission-mode plan"}, nil, ""},
		{[]string{"claude", dir, "--auto"}, nil, nil, ""},
		// after --, what the agent hands on: kp's switches are no mistake there
		{[]string{"claude", dir, "mcp", "add", "s", "--", "t", "--login"}, []string{" mcp add s -- t --login"}, nil, ""},
		{[]string{"codex", dir, "mcp", "add", "s", "--", "t", "--yolo"}, nil, nil, ""},
		// with it, Claude Code still starts in the mode that asks
		{[]string{"claude", dir, "--allow-dangerously-skip-permissions"}, nil, nil, ""},
	} {
		r := l.run("", c.args...)
		if r.code != 0 {
			t.Errorf("%q: %d %q", c.args, r.code, r.err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(r.out, w) {
				t.Errorf("%q lacks %q:\n%s", c.args, w, r.out)
			}
		}
		for _, w := range c.lack {
			if strings.Contains(r.out, w) {
				t.Errorf("%q has %q:\n%s", c.args, w, r.out)
			}
		}
		said := strings.Contains(r.err, open) || strings.Contains(r.err, "acts without asking")
		if c.said == "" && said || c.said != "" && !strings.Contains(r.err, c.said) || c.said != open && strings.Contains(r.err, open) {
			t.Errorf("%q said:\n%s", c.args, r.err)
		}
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"claude", dir, "--model", "opus", "--yolo"}, "kingo-pod takes --yolo only before the agent's own options: kp claude --yolo, then the agent's"},
		{[]string{"claude", dir, "--model", "opus", "--login"}, "kingo-pod takes --login only before the agent's own options: kp claude --login"},
		{[]string{"codex", dir, "-m", "x", "--continue"}, "kingo-pod takes --continue only before the agent's own options: kp codex --continue"},
		{[]string{"opencode", dir, "--login"}, "OpenCode with your own login (--login) comes in a later version"},
		{[]string{"codex", "--yolo", dir, "--login"}, "Codex with your own login (--login) comes in a later version"},
		{[]string{"opencode", dir, "--continue", "models"}, "--continue goes only with OpenCode itself or its run, not with opencode models. For run, name the folder first"},
	} {
		if r := l.run("", c.args...); r.code != 2 || !strings.Contains(r.err, c.want) {
			t.Errorf("%q: %d %q", c.args, r.code, r.err)
		}
	}
}

func TestKclWithoutKey(t *testing.T) {
	l := newLaptop(t)
	dir := newProject(t, l, "practice")
	l.env["KINGO_DRY_RUN"] = "1"
	r := l.run("", "kpc", "--login", dir)
	if r.code != 0 || !strings.Contains(r.out, "/kingo-claude-login.json --allow-cwd") {
		t.Fatalf("kpc --login: %d %q\n%s", r.code, r.err, r.out)
	}
	s := readJSON(t, filepath.Join(agentDir(t, l, "claude-login"), "kingo-settings.json"))
	if s["env"].(map[string]any)["ANTHROPIC_MODEL"] != "" {
		t.Errorf("login settings pick a model: %v", s["env"])
	}
	// kpc takes the login from now on (TestAgentKeys)
	if r := l.run("", "kpc", dir); r.code != 0 || !strings.Contains(r.out, "/kingo-claude-login.json") || !strings.Contains(r.err, "as you chose with --login. For a key: kp claude --key <name>") {
		t.Errorf("kpc after kpc --login: %d %q", r.code, r.err)
	}
	if r := l.run("", "kpc", dir, "--key", "mine"); r.code != 1 || !strings.Contains(r.err, `no key "mine"`) {
		t.Errorf("kpc --key without key: %d %q", r.code, r.err)
	}
	if r := l.run("", "kpc", "--login", "~"); r.code != 1 || !strings.Contains(r.err, "home folder") {
		t.Errorf("kpc --login ~: %d %q", r.code, r.err)
	}
}

// installed pretends the fixed copies are there, so no test downloads 400 MB.
func installed(t *testing.T, l *laptop, names ...string) {
	for _, n := range names {
		it, err := versions.Item(n, versions.Platform())
		if err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(filepath.Dir(it.Program(l.places.Programs())), 0o755)
		os.WriteFile(it.Program(l.places.Programs()), []byte("#!/bin/sh\n"), 0o755)
		os.WriteFile(filepath.Join(it.Dir(l.places.Programs()), ".sha256"), []byte(it.SHA256+"\n"), 0o644)
	}
}

func TestKcStarts(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	l.parent = []string{"PATH=/usr/bin", "HOME=" + l.places.Home, "ANTHROPIC_API_KEY=sk-ant-secret", "CLAUDE_CONFIG_DIR=/elsewhere"}
	r := l.run("", "kpc", dir)
	if r.code != 0 {
		t.Fatalf("%d %q", r.code, r.err)
	}
	if len(l.exec) == 0 || !strings.HasSuffix(l.exec[0], "/nono") {
		t.Fatalf("exec %v", l.exec)
	}
	env := strings.Join(l.execEnv, "\n")
	if strings.Contains(env, "sk-ant-secret") || strings.Contains(env, "/elsewhere") {
		t.Errorf("the parent's agent variables reach the agent:\n%s", env)
	}
	// look and clickthrough first on the PATH, then the student's
	if !strings.Contains(env, "CLAUDE_CONFIG_DIR="+agentDir(t, l, "claude")+"\n") || !strings.Contains(env, "PATH="+filepath.Join(l.places.Programs(), "tools")+"/") || !strings.Contains(env, "/bin:/usr/bin\n") {
		t.Errorf("environment:\n%s", env)
	}
	if strings.Contains(env, goodKey) {
		t.Error("the key is in the environment")
	}
	if !strings.Contains(env, "SHLVL=1") {
		t.Errorf("no SHLVL without a terminal: the agent's bash would read /etc/bash.bashrc:\n%s", env)
	}
	if checks, _ := os.ReadFile(filepath.Join(l.places.State, "checks.toml")); !strings.Contains(string(checks), "course-key") {
		t.Errorf("the key was not checked at the start:\n%s", checks)
	}
}

// kpo starts OpenCode once more, on a new port, when another program took
// the port of its server (agent.PortTaken), and only once. For another
// agent, the exit code is its own.
func TestKoWhenThePortIsTaken(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "opencode", "claude")
	server := regexp.MustCompile(`sandbox-exec --opencode-server (\d+) `)
	var ports []string
	l.during = func() {
		m := server.FindStringSubmatch(strings.Join(l.exec, " "))
		if m == nil {
			m = []string{"", "none"}
		}
		if ports = append(ports, m[1]); len(ports) == 2 {
			l.exitCode = 0
		}
	}
	l.exitCode = agent.PortTaken
	if r := l.run("", "kpo", dir); r.code != 0 || len(ports) != 2 || slices.Contains(ports, "none") || ports[0] == ports[1] ||
		!strings.Contains(r.err, "Another program took the port of OpenCode's server just now. kingo-pod starts OpenCode once more, on another port.") {
		t.Fatalf("%d %v %q", r.code, ports, r.err)
	}
	ports, l.during, l.exitCode = nil, func() { ports = append(ports, "start") }, agent.PortTaken
	if r := l.run("", "kpo", dir); r.code != 1 || len(ports) != 2 || !strings.Contains(r.err, "another program took the port of its server twice") {
		t.Errorf("taken twice: %d %v %q", r.code, ports, r.err)
	}
	ports = nil
	if r := l.run("", "kpc", dir); r.code != agent.PortTaken || len(ports) != 1 || strings.Contains(r.err, "once more") {
		t.Errorf("kpc: %d %v %q", r.code, ports, r.err)
	}
}

// kp sandbox-exec ends with agent.PortTaken only when another program
// holds the port of OpenCode's server: one that listens there, on
// 127.0.0.1 or on every address. What the server said stays.
func TestSandboxExecPortTaken(t *testing.T) {
	l := newLaptop(t)
	fake := filepath.Join(t.TempDir(), "opencode")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	held, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := strconv.Itoa(held.Addr().(*net.TCPAddr).Port)
	said := "kp: OpenCode did not start: the server of " + fake + " ended before it was ready"
	if r := l.run("", "sandbox-exec", "--opencode-server", port, "--", fake); r.code != agent.PortTaken || !strings.Contains(r.err, said) {
		t.Errorf("port held: %d %q", r.code, r.err)
	}
	held.Close()
	if every, err := net.Listen("tcp", ":"+port); err == nil {
		if r := l.run("", "sandbox-exec", "--opencode-server", port, "--", fake); r.code != agent.PortTaken {
			t.Errorf("port held on every address: %d %q", r.code, r.err)
		}
		every.Close()
	}
	if r := l.run("", "sandbox-exec", "--opencode-server", port, "--", fake); r.code != 1 || !strings.Contains(r.err, "OpenCode did not start: the server of "+fake+" ended before it was ready") {
		t.Errorf("port free: %d %q", r.code, r.err)
	}
}

// freePort takes a port below the systems' ranges for "any port", never
// one of those to avoid.
func TestFreePort(t *testing.T) {
	for range 20 {
		port, err := freePort([]int{20000, 20001})
		if err != nil || port < 20000 || port >= 32768 || port == 20000 || port == 20001 {
			t.Fatalf("%d %v", port, err)
		}
	}
}

// listen-check, as the agents' hook and plugin run it: a server on every
// network card ends in exit code 2 and the words for the model; anything
// else passes.
func TestListenCheck(t *testing.T) {
	l := newLaptop(t)
	for in, code := range map[string]int{
		`{"tool_name":"Bash","tool_input":{"command":"python3 -m http.server 8000"}}`:                  2,
		`{"command":"npx vite --host"}`:                                                                2,
		`{"tool_name":"Bash","tool_input":{"command":"python3 -m http.server --bind 127.0.0.1 8000"}}`: 0,
		`{"command":"ls"}`: 0,
		`not json`:         0,
		``:                 0,
	} {
		r := l.run(in, "listen-check")
		if r.code != code || (code == 2) != strings.Contains(r.err, "every network card") {
			t.Errorf("%s: %d %q", in, r.code, r.err)
		}
	}
}

func TestModelUpstream(t *testing.T) {
	cases := map[string]string{"": "", "http://127.0.0.1:18765": "http://127.0.0.1:18765", "https://evil.example": "",
		"http://127.0.0.1:18765@evil.example": "", "https://192.0.2.1:18765": "", "http://127.0.0.1": ""}
	// an address of this laptop's own network cards, as in the CI's probes
	// of the apps: https only, which nono asks for there
	addrs, _ := net.InterfaceAddrs()
	own := ""
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
			own = "https://" + n.IP.String() + ":18765"
			cases[own], cases[own+"@evil.example"], cases["http://"+n.IP.String()+":18765"] = own, "", ""
			break
		}
	}
	// a private address that is not this laptop's
	for _, ip := range []string{"10.255.255.254", "172.31.255.254", "192.168.255.254"} {
		if !slices.ContainsFunc(addrs, func(a net.Addr) bool { n, ok := a.(*net.IPNet); return ok && n.IP.String() == ip }) {
			cases["https://"+ip+":18765"] = ""
			break
		}
	}
	for v, want := range cases {
		env := map[string]string{"KINGO_MODEL_UPSTREAM": v, "KINGO_MODEL_CA": "/ca.pem"}
		got, ca := modelUpstream(func(k string) string { return env[k] })
		if got != want || ca != map[bool]string{true: "/ca.pem"}[want != "" && want == own] {
			t.Errorf("%q: %q %q", v, got, ca)
		}
	}
	// the CA as a path only
	if _, ca := modelUpstream(func(k string) string {
		return map[string]string{"KINGO_MODEL_UPSTREAM": own, "KINGO_MODEL_CA": "ca.pem"}[k]
	}); ca != "" {
		t.Errorf("a relative CA: %q", ca)
	}
}

// OpenCode's XDG folders are set inside the sandbox only: nono reads its
// profiles and keeps its state where XDG says (CI, 29 Nov).
func TestKoXDGInsideOnly(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "opencode")
	l.parent = []string{"PATH=/usr/bin", "HOME=" + l.places.Home, "SHLVL=2", "XDG_CONFIG_HOME=" + filepath.Join(l.places.Home, "mine")}
	if r := l.run("", "opencode", "--yolo", dir); r.code != 0 {
		t.Fatalf("%d %q", r.code, r.err)
	}
	argv := strings.Join(l.exec, " ")
	cfg := agentDir(t, l, "opencode")
	if !strings.Contains(argv, " -- /usr/bin/env ") || !strings.Contains(argv, "XDG_CONFIG_HOME="+filepath.Join(cfg, "config")+" ") {
		t.Errorf("argv %s", argv)
	}
	env := strings.Join(l.execEnv, "\n")
	if strings.Contains(env, cfg+"/config") || !strings.Contains(env, "XDG_CONFIG_HOME="+filepath.Join(l.places.Home, "mine")) {
		t.Errorf("nono's XDG changed:\n%s", env)
	}
	if strings.Count(env, "SHLVL=") != 1 || !strings.Contains(env, "SHLVL=2") {
		t.Errorf("SHLVL:\n%s", env)
	}
}

// Two projects, two sets of folders: an agent sees only its own project's
// config, conversations, temp files and profile (Frank, 30 Nov: "mach kingo
// 2 sauber"; docs/sandbox.md).
func TestProjectsApart(t *testing.T) {
	l := newLaptop(t)
	a := practice(t, l)
	b := newProject(t, l, "other")
	l.env["KINGO_DRY_RUN"] = "1"
	for _, dir := range []string{a, b} {
		if r := l.run("", "kpc", dir); r.code != 0 {
			t.Fatalf("kpc %s: %d %q", dir, r.code, r.err)
		}
	}
	cfgs, _ := filepath.Glob(filepath.Join(l.places.Share, "agents", "claude", "*", "kingo-settings.json"))
	profiles, _ := filepath.Glob(filepath.Join(l.places.State, "sandbox", "*", "kingo-claude-course-key.json"))
	if len(cfgs) != 2 || len(profiles) != 2 {
		t.Fatalf("configs %v, profiles %v", cfgs, profiles)
	}
	for _, pf := range profiles {
		fs := readJSON(t, pf)["filesystem"].(map[string]any)
		var allow []string
		for _, x := range fs["allow"].([]any) {
			allow = append(allow, x.(string))
		}
		mine := 0
		for _, c := range cfgs {
			if slices.Contains(allow, filepath.Dir(c)) {
				mine++
			}
		}
		if mine != 1 || slices.Contains(allow, filepath.Join(l.places.Share, "agents", "claude")) {
			t.Errorf("%s grants %v", pf, allow)
		}
		// temp files and caches in kingo's cache folder, this project's only (Frank, 30 Nov: "1. A")
		key := filepath.Base(filepath.Dir(pf))
		if !slices.Contains(allow, filepath.Join(l.places.Cache, "agents", "claude", key)) {
			t.Errorf("%s: not the project's cache folder %v", pf, allow)
		}
		for _, all := range []string{l.places.Cache, filepath.Join(l.places.Cache, "agents"), filepath.Join(l.places.Cache, "agents", "claude")} {
			if slices.Contains(allow, all) {
				t.Errorf("%s grants %s, the temp files of every project", pf, all)
			}
		}
		if slices.Contains(allow, filepath.Join(l.places.Home, "Library", "Caches", "claude-cli-nodejs")) {
			t.Errorf("the whole cache of Claude Code: %v", allow)
		}
		if deny, _ := json.Marshal(fs["deny"]); string(deny) != `["/private/tmp/claude-*","/tmp/claude-*"]` {
			t.Errorf("deny on a Mac: %s", deny)
		}
	}
}

func TestProjectsApartOnLinux(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	l.goos = "linux"
	r := l.run("", "kpc", dir)
	if r.code != 0 {
		t.Fatalf("%d %q", r.code, r.err)
	}
	if !strings.Contains(r.out, "/usr/bin/env XDG_CACHE_HOME="+cacheDir(t, l, "claude")+" ") {
		t.Errorf("Claude Code's cache is not the project's:\n%s", r.out)
	}
	p := readJSON(t, profileFile(t, l, "kingo-claude-course-key"))
	if fs := p["filesystem"].(map[string]any); fs["deny"] != nil {
		t.Errorf("a deny under Linux stops nono: %v", fs["deny"])
	}
	if g, _ := json.Marshal(p["groups"]); strings.Contains(string(g), "claude_cache_linux") {
		t.Errorf("the cache of every project: %s", g)
	}
}

// The real tokens of the Claude login are kp's, for every session (part M).
func TestLoginStoreCommand(t *testing.T) {
	l := newLaptop(t)
	dir := newProject(t, l, "practice")
	l.env["KINGO_DRY_RUN"] = "1"
	if r := l.run("", "kpc", "--login", dir); r.code != 0 {
		t.Fatalf("%d %q", r.code, r.err)
	}
	capture := readJSON(t, profileFile(t, l, "kingo-claude-login"))["credential_capture"].(map[string]any)[sandbox.LoginCapture].(map[string]any)
	cmd := capture["provider"].(map[string]any)["command"].([]any)
	if len(cmd) != 5 || !filepath.IsAbs(cmd[0].(string)) || fmt.Sprint(cmd[1:]) != fmt.Sprint([]any{"login", "store", "--state", l.places.State}) {
		t.Errorf("the store of the login: %v", cmd)
	}
}

func TestTempInCache(t *testing.T) {
	for _, c := range []struct{ cmd, kind, profile string }{
		{"kpc", "claude", "kingo-claude-course-key"},
		{"kpo", "opencode", "kingo-opencode-course-key"},
	} {
		l := newLaptop(t)
		dir := practice(t, l)
		installed(t, l, "nono", c.kind)
		if r := l.run("", c.cmd, dir); r.code != 0 {
			t.Fatalf("%s: %d %q", c.cmd, r.code, r.err)
		}
		cache := cacheDir(t, l, c.kind)
		tmp := filepath.Join(cache, "tmp")
		env := strings.Join(l.execEnv, "\n") + "\n"
		vars := []string{"TMPDIR="}
		if c.kind == "claude" {
			vars = append(vars, "CLAUDE_CODE_TMPDIR=")
		}
		for _, v := range vars {
			if !strings.Contains(env, "\n"+v+tmp+"\n") {
				t.Errorf("%s: %s not %s:\n%s", c.cmd, v, tmp, env)
			}
		}
		if fi, err := os.Stat(tmp); err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
			t.Errorf("%s: temp folder: %v %v", c.cmd, fi, err)
		}
		if allow := readJSON(t, profileFile(t, l, c.profile))["filesystem"].(map[string]any)["allow"].([]any); !slices.Contains(allow, any(cache)) {
			t.Errorf("%s: the profile does not grant %s: %v", c.cmd, cache, allow)
		}
		if c.kind == "opencode" && !slices.Contains(l.exec, "XDG_CACHE_HOME="+cache) {
			t.Errorf("kpo: OpenCode's cache is not the project's: %v", l.exec)
		}
	}
}

// kingo's cache holds every project's temp files: no project there, also
// when XDG_CACHE_HOME is a folder that is not hidden.
func TestNoProjectInKingosCache(t *testing.T) {
	l := newLaptop(t)
	practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	l.places.Cache = filepath.Join(l.places.Home, "caches", "kingo")
	os.MkdirAll(l.places.Cache, 0o700)
	if r := l.run("", "kpc", l.places.Cache); r.code == 0 {
		t.Errorf("kpc in kingo-pod's cache:\n%s", r.out)
	}
}

// The dev server's port is never one of the course's apps: the sandbox would
// open n8n to every program in it (kingo 1.4; /code-review, 30 Nov).
func TestDevPortNeverAnAppPort(t *testing.T) {
	l := newLaptop(t)
	practice(t, l)
	l.env["KINGO_DRY_RUN"] = "1"
	l.env["KINGO_DEV_PORT"] = "5678"
	r := l.run("", "kpc")
	if r.code != 0 {
		t.Fatalf("%d %q", r.code, r.err)
	}
	if !strings.Contains(r.err, "! KINGO_DEV_PORT=5678 is a port of the course's apps") {
		t.Errorf("no word about it:\n%s", r.err)
	}
	p := readJSON(t, profileFile(t, l, "kingo-claude-course-key"))
	rules := fmt.Sprint(p["unsafe_macos_seatbelt_rules"])
	if !strings.Contains(rules, `"localhost:5173"`) || strings.Contains(rules, "5678") {
		t.Errorf("rules %s", rules)
	}
	if !strings.Contains(r.out, "KINGO_APP_PORTS") {
		t.Errorf("clickthrough is not told the apps' ports:\n%s", r.out)
	}

	// the port of an app of a course on this laptop, with its port-offset
	_, n8nPort, _ := appsCoursePreview(t, l, "ai-mba-2027")
	l.cwd = ""
	l.env["KINGO_DEV_PORT"] = strconv.Itoa(n8nPort)
	r = l.run("", "kpc", "~/projects/practice")
	if r.code != 0 || !strings.Contains(r.err, "! KINGO_DEV_PORT="+strconv.Itoa(n8nPort)+" is a port of the course's apps") {
		t.Fatalf("%d %q", r.code, r.err)
	}
	p = readJSON(t, profileFile(t, l, "kingo-claude-course-key"))
	if rules := fmt.Sprint(p["unsafe_macos_seatbelt_rules"]); strings.Contains(rules, strconv.Itoa(n8nPort)) {
		t.Errorf("the sandbox opens n8n's port %d: %s", n8nPort, rules)
	}
}

// How an agent's session ended: said when the student may not have seen
// why, and always in the log (hand test of rc.36).
func TestEndNote(t *testing.T) {
	for _, c := range []struct {
		code int
		took time.Duration
		want string
	}{
		{0, 5700 * time.Millisecond, "  Claude Code ended 5 seconds after its start. If you did not close it yourself, start it again."},
		{0, 100 * time.Millisecond, "  Claude Code ended 1 second after its start. If you did not close it yourself, start it again."},
		{1, 2 * time.Second, "! Claude Code ended 2 seconds after its start, with the error code 1."},
		{1, time.Hour, "! Claude Code ended with the error code 1."},
		{0, time.Hour, ""},
		{129, time.Hour, ""}, // the window closed
		{129, time.Second, ""},
	} {
		if got := endNote("Claude Code", c.code, c.took); got != c.want {
			t.Errorf("%d after %s: %q, not %q", c.code, c.took, got, c.want)
		}
	}
}
