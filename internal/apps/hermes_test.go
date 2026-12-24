package apps

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// hermesCourse is a course with Hermes alone, its folder in a folder of
// the test's.
func hermesCourse(t *testing.T) Course {
	return Course{Name: "om-2027", Offset: freeOffset(t), On: []string{"hermes"}, From: "2.0.0", Dir: t.TempDir(),
		Workspace: filepath.Join(t.TempDir(), "hermes", "om-2027")}
}

// Hermes runs apart (part V): in no network of the course's, with no
// address there, no names of the other apps and none of its own for them,
// no port on the laptop; its volume and its folder; as the student under
// rootless Podman; with its locks.
func TestHermesRunArgs(t *testing.T) {
	c := hermesCourse(t)
	c.On = []string{"n8n", "hermes"}
	m := newManager(t, &fake{})
	hermes, _ := Lookup("hermes")
	ips := map[string]string{"postgres": "10.89.3.10", "n8n": "10.89.3.11", "hermes": "10.89.3.20"}
	args, env := m.runArgs(c, hermes, Secrets{}, true, ips)
	line := strings.Join(args, " ") + " "
	for _, want := range []string{
		"-v kingo-pod-om-2027-hermes:/opt/data ",
		"-v " + c.Workspace + ":/opt/data/workspace ", "--userns keep-id:uid=10000,gid=10000 ",
		"--read-only --cap-drop all --cap-add CHOWN,DAC_OVERRIDE,FOWNER,SETUID,SETGID,KILL --security-opt no-new-privileges --shm-size 1g ",
	} {
		if !strings.Contains(line, want) {
			t.Errorf("no %q in %s", want, line)
		}
	}
	for _, not := range []string{"--network", "--ip", "--add-host", " -p "} {
		if strings.Contains(line, not) {
			t.Errorf("%q in %s", not, line)
		}
	}
	if !slices.Equal(env, []string{"TZ=" + m.TZ}) && !(m.TZ == "" && len(env) == 0) {
		t.Errorf("env: %v", env)
	}
	for _, name := range []string{"postgres", "n8n"} {
		a, _ := Lookup(name)
		if other, _ := m.runArgs(c, a, Secrets{}, true, ips); strings.Contains(strings.Join(other, " "), "hermes") {
			t.Errorf("%s finds Hermes: %v", name, other)
		}
	}
	// without its folder it gets none
	c.Workspace = ""
	if args, _ := m.runArgs(c, hermes, Secrets{}, true, ips); strings.Contains(strings.Join(args, " "), "/opt/data/workspace") {
		t.Errorf("a folder: %v", args)
	}
}

// Up makes Hermes' folder before its start, and runs its gateway; without
// a key for it, it says so.
func TestUpStartsHermes(t *testing.T) {
	c := hermesCourse(t)
	f := &fake{ps: "[]", missing: map[string]bool{}}
	m := newManager(t, f)
	var said []string
	m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
	if err := m.Up(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if got := f.called("network", "create"); len(got) != 1 || got[0][len(got[0])-1] != "kingo-pod-om-2027" {
		t.Errorf("networks: %v", got)
	}
	if fi, err := os.Stat(c.Workspace); err != nil || !fi.IsDir() {
		t.Errorf("its folder: %v", err)
	}
	var run []string
	for _, r := range f.called("run") {
		if runName(r) == "kingo-pod-om-2027-hermes" {
			run = r
		}
	}
	img := sets["2.0.0"]["hermes"].Ref()
	if len(run) < 3 || !slices.Equal(run[len(run)-3:], []string{img, "gateway", "run"}) {
		t.Errorf("run: %v", run)
	}
	if len(f.called("exec", "kingo-pod-om-2027-hermes", hermesBin, "gateway", "ensure")) != 0 || !slices.Contains(said, "✓ Hermes is running") {
		t.Errorf("kp up waits for its container, not its gateway: %q %v", said, f.calls)
	}
	if !slices.ContainsFunc(said, func(s string) bool { return strings.Contains(s, "Hermes got no key for a model") }) {
		t.Errorf("said: %q", said)
	}
	if len(f.called("restart")) != 0 {
		t.Errorf("a restart without a key: %v", f.calls)
	}
}

// The key Hermes takes of the project's (hermesKey): OpenRouter's first,
// with kingo-pod's model when the project names none, then Anthropic's,
// then one at an address that speaks Chat Completions and names a model;
// only a key the course gives Hermes.
func TestHermesKey(t *testing.T) {
	named := provider.Provider{Kind: "deepseek", Name: "DeepSeek",
		Bases: map[provider.API]string{provider.Chat: "https://api.deepseek.example.com/v1"}}
	messagesOnly := provider.Provider{Kind: "claudish", Name: "Claudish",
		Bases: map[provider.API]string{provider.Messages: "https://api.claudish.example.com/anthropic"}}
	or := Key{Kind: "openrouter", Provider: provider.OpenRouter, Apps: []string{"hermes"}}
	an := Key{Kind: "anthropic", Provider: provider.Anthropic, Apps: []string{"hermes"}}
	ds := Key{Kind: "deepseek", Provider: named, Model: "deepseek-chat", Apps: []string{"hermes"}}
	for _, tc := range []struct {
		keys []Key
		want hermesRoute
		ok   bool
	}{
		{[]Key{an, ds, or}, hermesRoute{"openrouter", "https://openrouter.ai/api/v1", keys.KingoModel, "OPENROUTER_API_KEY"}, true},
		{[]Key{ds, an}, hermesRoute{"anthropic", "", hermesAnthropicModel, "ANTHROPIC_API_KEY"}, true},
		{[]Key{ds}, hermesRoute{"custom", "https://api.deepseek.example.com/v1", "deepseek-chat", "KP_MODEL_API_KEY"}, true},
		{[]Key{{Kind: "deepseek", Provider: named, Apps: []string{"hermes"}}}, hermesRoute{}, false},                      // no model
		{[]Key{{Kind: "claudish", Provider: messagesOnly, Model: "c-1", Apps: []string{"hermes"}}}, hermesRoute{}, false}, // no Chat Completions
		{[]Key{{Kind: "openrouter", Provider: provider.OpenRouter, Apps: []string{"n8n"}}}, hermesRoute{}, false},         // not for Hermes
		{[]Key{{Kind: "openrouter", Provider: provider.OpenRouter, Model: "openai/gpt-oss-20b", Apps: []string{"hermes"}}},
			hermesRoute{"openrouter", "https://openrouter.ai/api/v1", "openai/gpt-oss-20b", "OPENROUTER_API_KEY"}, true},
	} {
		_, got, ok := hermesKey(Course{Keys: tc.keys})
		if ok != tc.ok || got != tc.want {
			t.Errorf("%v: %+v %v", tc.keys, got, ok)
		}
	}
	if got := (hermesRoute{"custom", "https://x.example/v1", "m-1", "KP_MODEL_API_KEY"}).settings(); !slices.Equal(got, []string{
		"model.provider", "custom", "model.base_url", "https://x.example/v1", "model.key_env", "KP_MODEL_API_KEY", "model.default", "m-1"}) {
		t.Errorf("settings: %v", got)
	}
}

// setUpHermes puts the key into Hermes' .env through stdin, never on a
// command line, and the model into its config.yaml, then starts it again;
// again only when the key or its model changed, or Hermes lost the key.
func TestSetUpHermes(t *testing.T) {
	const value = "sk-or-v1-0123456789abcdef"
	c := hermesCourse(t)
	k := Key{Kind: "openrouter", Provider: provider.OpenRouter, Sum: "s1", Apps: []string{"n8n", "hermes"},
		Open: func(context.Context) (string, error) { return value, nil }}
	c.Keys = []Key{k}
	m := newManager(t, nil)
	sec := Secrets{}
	save := func() error { return nil }
	box := "kingo-pod-om-2027-hermes"
	run := func(f *fake) {
		t.Helper()
		m.Podman = f
		if err := m.setUpHermes(context.Background(), c, &sec, save); err != nil {
			t.Fatal(err)
		}
		for _, call := range f.calls {
			if strings.Contains(strings.Join(call, " "), value) {
				t.Errorf("the key on a command line: %v", call)
			}
		}
	}
	lost := func() *fake { return &fake{execFail: []string{"grep -q ^OPENROUTER_API_KEY="}} }
	f := lost()
	run(f)
	// the lines of .env (hermesEnv) and of config.yaml, after their start
	envCall := []string{"exec", "-i", "-u", "hermes", box, "/usr/local/bin/python3", "-I", "-c", hermesEnvScript}
	setCall := []string{"exec", box, "sh", "-c", hermesSetScript, "sh"}
	envOf := func(f *fake) [][]string {
		var out [][]string
		for _, call := range f.called(envCall...) {
			out = append(out, call[len(envCall):])
		}
		return out
	}
	if env := envOf(f); len(env) != 1 || !slices.Equal(env[0], []string{"OPENROUTER_API_KEY"}) || !slices.Contains(f.stdin, value) {
		t.Errorf("the key: %v %q", f.calls, f.stdin)
	}
	set := f.called(setCall...)
	if len(set) != 1 || !slices.Equal(set[0][len(setCall):], []string{"model.provider", "openrouter", "model.base_url", "https://openrouter.ai/api/v1", "model.default", keys.KingoModel}) {
		t.Errorf("the model: %v", set)
	}
	if !slices.EqualFunc(f.called("restart"), [][]string{{"restart", "-t", "30", box}}, slices.Equal) {
		t.Errorf("restart: %v", f.calls)
	}
	// it writes once the gateway is up: its start writes the settings too
	waited := slices.IndexFunc(f.calls, func(c []string) bool { return slices.Contains(c, "ensure") })
	if wrote := slices.IndexFunc(f.calls, func(c []string) bool { return slices.Contains(c, hermesEnvScript) }); waited < 0 || waited > wrote {
		t.Errorf("no wait before the key: %v", f.calls)
	}

	// as it was: only the look into .env
	f = &fake{}
	run(f)
	if len(f.calls) != 1 || f.calls[0][0] != "exec" {
		t.Errorf("again: %v", f.calls)
	}
	// another model, or a new volume that lost the key: anew
	c.Keys[0].Model = "openai/gpt-oss-20b"
	f = &fake{}
	run(f)
	if set := f.called(setCall...); len(set) != 1 || set[0][len(set[0])-1] != "openai/gpt-oss-20b" {
		t.Errorf("another model: %v", f.calls)
	}
	f = lost()
	run(f)
	if len(f.called("restart")) != 1 {
		t.Errorf("a new volume: %v", f.calls)
	}

	// a key with a space would break .env: an error, nothing written
	c.Keys[0].Open = func(context.Context) (string, error) { return "sk or", nil }
	c.Keys[0].Sum = "s2"
	f = &fake{}
	m.Podman = f
	if err := m.setUpHermes(context.Background(), c, &sec, save); err == nil || !strings.Contains(err.Error(), "Hermes cannot take your openrouter key") {
		t.Errorf("a space: %v", err)
	}
	if len(f.called("restart")) != 0 {
		t.Errorf("a space: %v", f.calls)
	}
	// Touch ID cancelled: said, kp up goes on, and asks again next time
	c.Keys[0].Open = func(context.Context) (string, error) { return "", keys.ErrCancelled }
	var said []string
	m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
	f = &fake{}
	m.Podman = f
	if err := m.setUpHermes(context.Background(), c, &sec, save); err != nil || len(said) != 1 || !strings.Contains(said[0], "Hermes did not get your openrouter key") {
		t.Errorf("cancelled: %v %q", err, said)
	}

	// another key, at another provider: kp's line of before goes
	c.Keys = []Key{{Kind: "anthropic", Provider: provider.Anthropic, Sum: "a1", Apps: []string{"hermes"},
		Open: func(context.Context) (string, error) { return "sk-ant-api03-abc", nil }}}
	f = lost()
	run(f)
	if env := envOf(f); len(env) != 1 || !slices.Equal(env[0], []string{"ANTHROPIC_API_KEY", "OPENROUTER_API_KEY"}) {
		t.Errorf("another provider: %v", env)
	}
	// the project lost its key: kp's goes out of Hermes, once
	c.Keys = nil
	said = nil
	f = &fake{}
	run(f)
	if env := envOf(f); len(env) != 1 || !slices.Equal(env[0], []string{"", "ANTHROPIC_API_KEY"}) || len(f.called("restart")) != 1 {
		t.Errorf("no key: %v", f.calls)
	}
	if sec.Sums[hermesSlot] != "" || len(said) != 1 || !strings.Contains(said[0], "kingo-pod took its key out of Hermes") {
		t.Errorf("no key: %q %q", sec.Sums, said)
	}
	said = nil
	f = &fake{}
	run(f)
	if len(f.calls) != 0 || len(said) != 1 || !strings.Contains(said[0], "Hermes got no key for a model") {
		t.Errorf("no key again: %v %q", f.calls, said)
	}
}

// hermesSetScript with a stand-in for hermes that keeps each setting in a
// file: it sets each once, sets them again when Hermes' own write took one
// out, and says so when Hermes never keeps one.
func TestHermesSetScript(t *testing.T) {
	for _, tc := range []struct {
		lose, out string
		sets      int
	}{
		{"0", "", 3},
		{"1", "", 6},
		{"9", "lost\n", 9},
	} {
		dir := t.TempDir()
		bin := filepath.Join(dir, "hermes")
		// the first LOSE times, model.default takes model.provider out
		os.WriteFile(bin, []byte(`#!/bin/sh
cd "$(dirname "$0")"
case $2 in
set)
	echo "$3" >>sets
	printf '%s\n' "$4" >"$3"
	if [ "$3" = model.default ] && [ "$(grep -c model.default sets)" -le "$LOSE" ]; then echo auto >model.provider; fi
	echo "Set $3" ;;
get) cat "$3" ;;
esac
`), 0o755)
		cmd := exec.Command("sh", append([]string{"-c", strings.ReplaceAll(hermesSetScript, hermesBin, bin), "sh"},
			hermesRoute{"openrouter", "https://openrouter.ai/api/v1", "z-ai/glm 5", "X"}.settings()...)...)
		cmd.Env = append(os.Environ(), "LOSE="+tc.lose)
		out, err := cmd.CombinedOutput()
		sets, _ := os.ReadFile(filepath.Join(dir, "sets"))
		if n := strings.Count(string(sets), "\n"); err != nil || string(out) != tc.out || n != tc.sets {
			t.Errorf("lost %s times: %v %q, %d settings", tc.lose, err, out, n)
		}
		if got, _ := os.ReadFile(filepath.Join(dir, "model.provider")); tc.out == "" && string(got) != "openrouter\n" {
			t.Errorf("lost %s times: the provider %q", tc.lose, got)
		}
	}
	// Hermes refuses a setting: an error, as before
	if err := exec.Command("sh", "-c", strings.ReplaceAll(hermesSetScript, hermesBin, "false"), "sh", "a", "b").Run(); err == nil {
		t.Error("a refused setting")
	}
}

// Before a chat, kp hermes waits for Hermes' gateway: at once when it is
// ready, else with a note, and with another when it waits in vain, such
// as with a wrong token for Telegram.
func TestWaitForHermes(t *testing.T) {
	wait, every := hermesWait, hermesEvery
	hermesWait, hermesEvery = 300*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { hermesWait, hermesEvery = wait, every })
	ensure := []string{"exec", "box", hermesBin, "gateway", "ensure", "--timeout", "20"}
	for _, ready := range []bool{true, false} {
		f := &fake{}
		if !ready {
			f.execFail = []string{"gateway ensure"}
		}
		m := newManager(t, f)
		var said []string
		m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
		m.WaitForHermes(context.Background(), "box")
		asked := f.called(ensure...)
		switch {
		case ready && (len(asked) != 1 || len(said) != 0):
			t.Errorf("ready: %v %q", f.calls, said)
		case !ready && (len(asked) < 2 || !slices.Equal(said, []string{"Hermes is starting. kingo-pod waits for it, 300ms at most.", "! Hermes' gateway does not run. See why with: kp logs hermes"})):
			t.Errorf("not ready: %v %q", f.calls, said)
		}
	}
	// a container that started long ago: its gateway does not start any
	// more, and kp hermes doctor need not wait for it
	f := &fake{execFail: []string{"gateway ensure"}, started: time.Now().Add(-time.Hour).Unix()}
	m := newManager(t, f)
	var said []string
	m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
	m.WaitForHermes(context.Background(), "box")
	if len(f.called(ensure...)) != 1 || !slices.Equal(said, []string{"! Hermes' gateway does not run. See why with: kp logs hermes"}) {
		t.Errorf("long ago: %v %q", f.calls, said)
	}
}

// Hermes is the running Hermes of the course whose apps run; kp hermes
// runs Hermes' command in it.
func TestHermesContainer(t *testing.T) {
	ps := `[{"Names":["kingo-pod-om-2027-hermes"],"State":%q,"Labels":{"io.kp.course":"om-2027","io.kp.app":"hermes"}},` +
		`{"Names":["kingo-pod-om-2027-postgres"],"State":"running","Labels":{"io.kp.course":"om-2027","io.kp.app":"postgres"}}]`
	for state, want := range map[string]string{"running": "kingo-pod-om-2027-hermes", "exited": ""} {
		m := newManager(t, &fake{ps: fmt.Sprintf(ps, state)})
		if got, err := m.Hermes(context.Background()); err != nil || got != want {
			t.Errorf("%s: %q %v", state, got, err)
		}
	}
	if got := HermesExec("box", true, []string{"cron", "list"}); !slices.Equal(got, []string{"exec", "-i", "-t", "box", hermesBin, "cron", "list"}) {
		t.Errorf("exec: %v", got)
	}
	if got := HermesExec("box", false, nil); !slices.Equal(got, []string{"exec", "-i", "box", hermesBin}) {
		t.Errorf("exec: %v", got)
	}
}
