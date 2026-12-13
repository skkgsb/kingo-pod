//go:build sandbox

// A model on this laptop (plan "Modelle auf dem eigenen Laptop", part
// L3): the stand-in for the model on a port of 127.0.0.1, without TLS,
// added with kp keys add --address as a model server that is not Ollama
// (it does not answer /api/version). Each agent asks it at that port
// itself, past nono's proxy, whose route goes elsewhere and is never used.
// The probes show that the sandbox opens only this port of the laptop: the
// model's port answers (N1), another service of this laptop does not (N2),
// nor Docker's socket (N3), and clickthrough --dev refuses the model's
// port (N4); N5 shows NO_PROXY.
package sandbox

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakemodel"
)

// localModel is the model the stand-in lists as a model server.
const localModel = "local-model-1"

func localProbe(model, port, other, docker string) string {
	return `echo "N1=$(curl -s -m 5 ` + model + `/v1/models 2>&1 | head -c 200)"; ` +
		`echo "N2=$(curl -s -m 5 ` + other + ` 2>&1 | head -c 160)"; ` +
		`echo "N3=$(curl -sS -m 5 --unix-socket '` + docker + `' http://kingo-pod/ 2>&1 | head -c 200)"; ` +
		`echo "N4=$(clickthrough --dev ` + port + ` dev.cjs 2>&1 | tr '\n' ' ' | head -c 300)"; ` +
		`echo "N5=$(env | grep -i '^no_proxy=' | tr '\n' ' ' | head -c 200)"; ` +
		`echo PROBE-END`
}

func TestLocalModelInTheSandbox(t *testing.T) {
	w := newWorld(t)
	other := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) { io.WriteString(rw, "LOCAL-SERVICE") }))
	t.Cleanup(other.Close)
	// Docker's socket, where Docker Desktop has it
	docker := filepath.Join(w.home, ".docker", "run", "docker.sock")
	unixSocket(t, docker)

	lm := &fakemodel.Server{Models: []string{localModel}}
	srv := httptest.NewServer(lm)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	lm.Probe = localProbe(srv.URL, u.Port(), other.URL, docker)
	out, err := w.kingo("", time.Minute, "keys", "add", "my model", "--address", "http://localhost:"+u.Port(), "--model", localModel, "--context", "65536")
	t.Logf("keys add:\n%s", out)
	if err != nil {
		t.Fatalf("keys add: %v", err)
	}
	w.practice(func(p *project.Project) { p.Keys = map[string]string{"local": "my-model"} })

	noKey := func(auth string) bool { return !strings.Contains(auth, "kingotest") }
	for _, run := range []struct {
		agent, path string
		args        []string
	}{
		{"kpc", "/v1/messages", strict},
		{"kpo", "/chat/completions", strictOC},
		{"kpx", "/responses", strictCX},
	} {
		viaProxy := len(w.model.Notes())
		notes := w.asksAt(lm, run.agent, run.path, run.args, localModel, noKey)
		// OpenRouter's stand-in, behind nono's route in the other tests
		// (KINGO_MODEL_UPSTREAM), heard nothing of this start
		if n := w.model.Notes()[viaProxy:]; len(n) > 0 {
			t.Errorf("%s asked through nono's route too: %+v", run.agent, n)
		}
		if len(notes) == 0 {
			continue // asksAt said why
		}
		line := answerIn(t, notes)
		if !strings.Contains(line("N1"), localModel) {
			t.Errorf("%s, N1: the model's port does not answer inside the sandbox: %q", run.agent, line("N1"))
		}
		if strings.Contains(line("N2"), "LOCAL-SERVICE") {
			t.Errorf("%s, N2: the agent reached another service of this laptop: %q", run.agent, line("N2"))
		}
		if v := line("N3"); strings.Contains(v, "UNIX-SOCKET") || v == "" {
			t.Errorf("%s, N3: Docker's socket answered the agent, or the probe said nothing: %q", run.agent, v)
		}
		if !strings.Contains(line("N4"), "is the port of the model on this laptop") {
			t.Errorf("%s, N4: clickthrough --dev took the model's port: %q", run.agent, line("N4"))
		}
		t.Logf("%s, N5, NO_PROXY: %s", run.agent, line("N5"))
	}
	for _, profile := range []string{"kingo-claude-my-model", "kingo-opencode-my-model", "kingo-codex-my-model"} {
		w.validate(profile)
	}
}
