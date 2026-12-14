//go:build sandbox

// The profile of the Claude login names kp as the store of the login (part M2).
package sandbox

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/login"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// nono checks the store of the login when it starts its proxy: kp must be
// there, and the sandbox must not be able to write it (nono 0.83:
// proxy_runtime/oauth_store.rs). nono starts with kp's profile and runs
// true; with a program in the project, which the sandbox can write, as
// the store, it must refuse, which shows that it looked at the store. A
// real login needs Anthropic, which part M4 plays (login_flow_test.go).
func TestLoginProfileInNono(t *testing.T) {
	w := newWorld(t)
	if out, err := w.kingoEnv([]string{"KINGO_DRY_RUN=1"}, "", time.Minute, "claude", "--login", "~/projects/practice"); err != nil {
		t.Fatalf("kp claude --login: %v\n%s", err, out)
	}
	w.validate("kingo-claude-login")
	profile := w.profile("kingo-claude-login")
	if out, err := w.nonoRun(profile, "true"); err != nil {
		t.Errorf("nono did not start with kp as the store of the login: %v\n%s", err, out)
	}

	data, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	var p map[string]any
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(w.project, "kp") // nono does not start it
	if err := os.WriteFile(copied, []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	store := p["credential_capture"].(map[string]any)["kingo_login"].(map[string]any)["provider"].(map[string]any)
	store["command"].([]any)[0] = copied
	data, _ = json.MarshalIndent(p, "", "  ")
	writable := filepath.Join(filepath.Dir(profile), "kingo-claude-login-writable.json")
	if err := os.WriteFile(writable, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := w.nonoRun(writable, "true"); err == nil || !strings.Contains(out, "sandbox-writable") {
		t.Errorf("nono took a store that the sandbox can write: %v\n%s", err, out)
	}
}

// kp renews the login itself, as Claude Code would: with its token
// endpoint and its client ID (internal/login). Both must be the ones of
// the Claude Code that kp fixes, on every system. They stand side by side
// in its settings for claude.ai (Claude Code 2.1.326: TOKEN_URL, then
// CLIENT_ID, less than 1 KB apart; the test looks 2 KB to each side). A
// Claude Code that changes either fails here.
func TestClaudeCodeClientID(t *testing.T) {
	w := newWorld(t)
	it, err := versions.Item("claude", versions.Platform())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(it.Program(w.places.Programs()))
	if err != nil {
		t.Fatal(err)
	}
	id := bytes.Index(data, []byte(`CLIENT_ID:"`+login.ClientID+`"`))
	if id < 0 || !bytes.Contains(data[max(id-2048, 0):min(id+2048, len(data))], []byte(`TOKEN_URL:"`+login.TokenURL+`"`)) {
		t.Errorf("Claude Code %s does not name kp's token endpoint and client ID together (the ID at %d): kp would renew the login with another ID than Claude Code's", it.Version, id)
	}
}

// nonoRun starts the fixed nono with profile in the project, as kp does,
// and runs cmd in the sandbox.
func (w *world) nonoRun(profile string, cmd ...string) (string, error) {
	w.t.Helper()
	run := exec.Command(w.nono(), append([]string{"run", "--profile", profile, "--allow-cwd", "--"}, cmd...)...)
	run.Dir = w.project
	run.Env = []string{"HOME=" + w.home, "PATH=/usr/bin:/bin", "NONO_NO_SAVE_PROMPT=1"}
	out, err := run.CombinedOutput()
	w.t.Logf("nono run --profile %s:\n%s", filepath.Base(profile), out)
	return string(out), err
}
