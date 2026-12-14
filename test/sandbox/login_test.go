//go:build sandbox

// kpcl's profile names kp as the store of the Claude login (part M2).
package sandbox

import (
	"os/exec"
	"testing"
	"time"
)

// nono checks the store of the login when it starts its proxy: kp must be
// there, and the sandbox must not be able to write it (nono 0.83:
// proxy_runtime/oauth_store.rs). A real login needs Anthropic, which
// part M4 plays; here nono starts with the profile and runs true.
func TestLoginProfileInNono(t *testing.T) {
	w := newWorld(t)
	if out, err := w.kingoEnv([]string{"KINGO_DRY_RUN=1"}, "", time.Minute, "kpcl", "~/projects/practice"); err != nil {
		t.Fatalf("kpcl: %v\n%s", err, out)
	}
	w.validate("kingo-claude-login")
	run := exec.Command(w.nono(), "-s", "run", "--profile", w.profile("kingo-claude-login"), "--allow-cwd", "--", "true")
	run.Dir = w.project
	run.Env = []string{"HOME=" + w.home, "PATH=/usr/bin:/bin"}
	out, err := run.CombinedOutput()
	t.Logf("nono run with the login's profile:\n%s", out)
	if err != nil {
		t.Errorf("nono did not start with kp as the store of the login: %v", err)
	}
}
