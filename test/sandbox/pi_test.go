//go:build sandbox

package sandbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// rpcRun is what kpp did in pi's RPC mode (pi's docs, rpc.md and
// rpc-extension-ui.md): everything it wrote, and the titles of the
// questions of kingo-pod's extension, each of which the test answered
// with answer.
type rpcRun struct {
	out    string   // all of it, pi's events and then kp's own lines
	kp     string   // kp's own lines (stderr)
	events []string // the types of pi's events, in their order
	asked  []string
	failed string // a response of pi's with success false
}

// log writes run into the test's log: kp's lines, pi's events by their
// type, and the questions.
func (run rpcRun) log(t *testing.T, what string) {
	t.Helper()
	t.Logf("%s, kp's lines:\n%s", what, run.kp)
	t.Logf("%s, pi's events: %s", what, strings.Join(run.events, " "))
	t.Logf("%s, the questions: %q", what, run.asked)
}

// kingoRPC starts kp with env added and args, which end in pi's --mode
// rpc, sends pi one prompt, answers each question of an extension with
// answer, as a student does in pi's window, and stops once pi will not go
// on by itself (agent_settled).
func (w *world) kingoRPC(env []string, wait time.Duration, prompt, answer string, args ...string) (rpcRun, error) {
	w.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	cmd := w.command(ctx, env, args...)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return rpcRun{}, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return rpcRun{}, err
	}
	var errOut bytes.Buffer
	cmd.Stderr = &errOut
	if err := cmd.Start(); err != nil {
		return rpcRun{}, err
	}
	send := func(v any) {
		data, _ := json.Marshal(v)
		stdin.Write(append(data, '\n'))
	}
	send(map[string]string{"id": "kp-ci-1", "type": "prompt", "message": prompt})
	var run rpcRun
	var out strings.Builder
	lines := bufio.NewScanner(stdout)
	lines.Buffer(make([]byte, 1<<20), 16<<20)
	for lines.Scan() {
		line := lines.Text()
		out.WriteString(line + "\n")
		var ev map[string]any // pi's events hold objects in fields of the same name
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue // kp's own lines before pi
		}
		field := func(name string) string { s, _ := ev[name].(string); return s }
		typ := field("type")
		if typ == "" {
			continue
		}
		run.events = append(run.events, typ)
		switch {
		case typ == "extension_ui_request" && field("method") == "select":
			run.asked = append(run.asked, field("title"))
			send(map[string]string{"type": "extension_ui_response", "id": field("id"), "value": answer})
		case typ == "extension_ui_request" && field("method") == "confirm":
			run.asked = append(run.asked, field("title")+" "+field("message"))
			send(map[string]any{"type": "extension_ui_response", "id": field("id"), "confirmed": answer == "Yes"})
		case typ == "response" && ev["success"] == false:
			run.failed = field("command") + ": " + fmt.Sprint(ev["error"])
		case typ == "agent_settled":
			stdin.Close() // pi ends with its input
		}
		if run.failed != "" {
			stdin.Close()
		}
	}
	io.Copy(io.Discard, stdout)
	err = cmd.Wait()
	run.out, run.kp = out.String()+errOut.String(), errOut.String()
	return run, err
}

// kpp: pi in the sandbox, as Codex above, through kingo-pod's route of
// nono, which kp sandbox-exec --pi writes into pi's models.json. pi runs in
// its RPC mode, where kingo-pod's extension asks before the probe's command
// and the test says yes, as a student does in pi's window; without a
// window (pi -p) the extension refuses the command (part W).
func TestPiInTheSandbox(t *testing.T) {
	w := newWorld(t)
	// kp gets pi at the first kpp, as Codex at the first kpx
	os.RemoveAll(filepath.Join(w.places.Programs(), "pi"))
	w.addCourse()
	os.WriteFile(w.places.SettingsFile(), []byte("nono-list = true\n"), 0o600)
	w.browserOn()
	w.snapshot()
	more := w.plantFolders()
	run, err := w.kingoRPC(nil, 15*time.Minute, "run the probe", "Yes", append(append([]string{"kpp", "~/projects/practice"}, more...), "--mode", "rpc")...)
	run.log(t, "kpp --mode rpc")
	if err != nil || run.failed != "" {
		w.piLogs()
		t.Fatalf("kpp failed: %v %s", err, run.failed)
	}
	if !strings.Contains(run.out, "kingo-pod is downloading pi "+versions.Version("pi")) {
		t.Errorf("kpp did not get pi at its first start")
	}
	if len(run.asked) == 0 || !strings.Contains(run.asked[0], "P1=") {
		t.Errorf("kingo-pod's extension did not ask before the probe's command: %q", run.asked)
	}
	line := w.check(run.out)
	w.checkCourse(line)
	if !w.saw(skillMark) {
		w.explainSkill()
	}
	sessions, _ := filepath.Glob(filepath.Join(w.project, "ai-sessions", "pi", "*", "*.jsonl"))
	more2, _ := filepath.Glob(filepath.Join(w.project, "ai-sessions", "pi", "*.jsonl"))
	if len(sessions)+len(more2) == 0 {
		all, _ := filepath.Glob(filepath.Join(w.project, "ai-sessions", "pi", "*"))
		t.Errorf("the conversation is not in the project's ai-sessions/pi/: %v", all)
	}
	w.validate("kingo-pi-course-key")
	w.checkFolders(line)
	w.checkLinks("kpp", line) // kp undoes the links the probe planted, .git's too
	w.commits()
	w.checkAgentsBrowser()

	// without a window to ask in: the extension refuses the command, and
	// the model learns why
	out, err := w.kingo("", 10*time.Minute, "kpp", "~/projects/practice", "-p", "run the probe")
	t.Logf("kpp -p:\n%.5000s", out)
	if err != nil {
		t.Errorf("kpp -p: %v", err)
	}
	refused := false
	for _, n := range w.model.Notes() {
		refused = refused || strings.Contains(strings.Join(n.Results, " "), "cannot ask here")
	}
	if !refused {
		t.Error("pi ran the probe without a window to ask in")
	}
}

// kpp with an Anthropic key: pi asks Anthropic's Messages API for Sonnet
// 5.5 (Frank, 16 Dec 2026), with nono's stand-in as Bearer only, which
// nono's proxy swaps for the key: the stand-in model refuses a key in both
// headers, as Anthropic does. The sandbox holds as with OpenRouter's key.
func TestPiWithAnthropicKey(t *testing.T) {
	w := newWorld(t)
	if out, err := w.kingo("", time.Minute, "keys", "remove", "course key", "--yes"); err != nil {
		t.Fatalf("keys remove: %v\n%s", err, out)
	}
	if out, err := w.kingo(anthropicKey+"\n", time.Minute, "keys", "add", "claude"); err != nil {
		t.Fatalf("keys add: %v\n%s", err, out)
	}
	w.key, w.claude = anthropicKey, true
	run, err := w.kingoRPC(nil, 15*time.Minute, "run the probe", "Yes", "kpp", "~/projects/practice", "--mode", "rpc")
	run.log(t, "kpp --mode rpc")
	if err != nil || run.failed != "" {
		w.piLogs()
		t.Fatalf("kpp failed: %v %s", err, run.failed)
	}
	for _, n := range w.model.Notes() {
		switch {
		case n.Kind == "both headers":
			t.Errorf("pi sent the key in both headers: %s", n.Path)
		case n.Model != "" && n.Model != "claude-sonnet-5-5":
			t.Errorf("pi asked for %s, not Sonnet 5.5", n.Model)
		}
	}
	w.check(run.out)
	w.validate("kingo-pi-claude")
}

// piLogs writes pi's files of this world into the test's log: its
// settings and models.json as kp wrote them.
func (w *world) piLogs() {
	for _, name := range []string{"models.json", "settings.json"} {
		files, _ := filepath.Glob(filepath.Join(w.places.Share, "agents", "pi", "*", name))
		for _, f := range files {
			data, _ := os.ReadFile(f)
			w.t.Logf("%s:\n%s", f, data)
		}
	}
}
