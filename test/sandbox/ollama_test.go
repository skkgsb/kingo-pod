//go:build sandbox && ollama

// A real Ollama with a small model (plan "Modelle auf dem eigenen Laptop",
// part L4): each agent asks it with its tools, Ollama answers with a tool
// call, the agent runs the tool inside the sandbox and sends the result
// back, and Ollama takes it. That checks the formats of the three APIs as
// Ollama speaks them (Anthropic's Messages API for Claude Code, Chat
// Completions for OpenCode, the Responses API for Codex), not what the
// model is worth: whether the tool ran the right command is only logged.
// The CI job ollama starts Ollama as a student does, with the context kp
// asks for (test/sandbox/ollama-setup.sh). The test puts a recorder in
// front of it, which kp adds as the model server and the agents ask in
// Ollama's place, at the recorder's port.
package sandbox

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// ollamaAsk is what each agent is asked: one command, whose answer only
// the file knows.
const ollamaAsk = "Run the shell command cat kingo-mark.txt with your tool for commands, once, then say what it printed."

// toolFormats: for each agent, the path of its API at Ollama, what a tool
// call looks like in Ollama's answer and what its result looks like in the
// agent's next request.
var toolFormats = []struct {
	agent, path  string
	args         []string
	call, result *regexp.Regexp
}{
	{"kpc", "/v1/messages", []string{"-p", "--permission-mode", "bypassPermissions", ollamaAsk},
		regexp.MustCompile(`"type"\s*:\s*"tool_use"`), regexp.MustCompile(`"type"\s*:\s*"tool_result"`)},
	{"kpo", "/v1/chat/completions", []string{"run", "--auto", ollamaAsk},
		regexp.MustCompile(`"tool_calls"\s*:\s*\[\s*\{`), regexp.MustCompile(`"role"\s*:\s*"tool"`)},
	{"kpx", "/v1/responses", []string{"exec", "--dangerously-bypass-approvals-and-sandbox", ollamaAsk},
		regexp.MustCompile(`"type"\s*:\s*"function_call"`), regexp.MustCompile(`"type"\s*:\s*"function_call_output"`)},
}

// thinkLevel is a level of thinking in a request of the Chat Completions
// API other than none: OpenCode asked for the titles of its sessions at
// "low" before kp named none as the only level (internal/agent,
// openCodeProvider).
var thinkLevel = regexp.MustCompile(`"reasoning_effort"\s*:\s*"(low|medium|high|minimal|xhigh|max)"`)

func TestOllamaInTheSandbox(t *testing.T) {
	model := os.Getenv("KINGO_TEST_OLLAMA_MODEL")
	if model == "" {
		t.Fatal("KINGO_TEST_OLLAMA_MODEL names no model; the CI job ollama sets it")
	}
	w := newWorld(t)
	rec := newOllamaRecorder(t, "http://127.0.0.1:11434")
	port := rec.url[strings.LastIndex(rec.url, ":")+1:]
	out, err := w.kingo("", time.Minute, "keys", "add", "ollama", "--address", "http://localhost:"+port, "--model", model, "--context", "65536")
	t.Logf("keys add:\n%s", out)
	if err != nil {
		t.Fatalf("keys add: %v", err)
	}
	if !regexp.MustCompile(`Ollama [0-9][0-9.]* answers at`).MatchString(out) {
		t.Errorf("kp did not know Ollama by its answer")
	}
	w.practice(func(p *project.Project) { p.Keys = map[string]string{"ollama": "ollama"} })
	b := make([]byte, 8)
	rand.Read(b)
	mark := "KINGO-OLLAMA-" + hex.EncodeToString(b)
	os.WriteFile(filepath.Join(w.project, "kingo-mark.txt"), []byte(mark+"\n"), 0o644)

	for _, f := range toolFormats {
		before := rec.count()
		start := time.Now()
		// 2 to 4 minutes on 13 Dec 2026; 10 at most, so that three
		// agents and the downloads stay inside go test's 45
		out, err := w.kingo("", 10*time.Minute, append([]string{f.agent, "~/projects/practice"}, f.args...)...)
		t.Logf("%s, after %s:\n%s", f.agent, time.Since(start).Round(time.Second), out)
		if err != nil {
			t.Errorf("%s failed: %v", f.agent, err)
		}
		called, returned, ran := false, false, false
		for _, n := range rec.since(before) {
			var asked struct {
				Model string `json:"model"`
			}
			json.Unmarshal(n.asked, &asked)
			t.Logf("%s: %s, model %q, %d bytes, Ollama answered %d with %d bytes", f.agent, n.path, asked.Model, len(n.asked), n.status, len(n.answer))
			if n.path != f.path {
				continue // the list of models, the version
			}
			switch {
			case n.status != http.StatusOK:
				t.Errorf("%s: Ollama refused the request at %s with %d: %.2000s\nThe request: %.4000s", f.agent, n.path, n.status, n.answer, n.asked)
			case asked.Model != model:
				t.Errorf("%s asked for %q, not for %q", f.agent, asked.Model, model)
			case thinkLevel.Match(n.asked):
				t.Errorf("%s asked Ollama to think, at a level other than none: %.4000s", f.agent, n.asked)
			case called && f.result.Match(n.asked):
				returned = true
				ran = ran || bytes.Contains(n.asked, []byte(mark))
			}
			if f.call.Match(n.answer) {
				called = true
			}
		}
		switch {
		case !called:
			t.Errorf("%s: Ollama answered no tool call in the format of %s", f.agent, f.path)
		case !returned:
			t.Errorf("%s: no request after Ollama's tool call brought its result in the format of %s, or Ollama refused it", f.agent, f.path)
		}
		t.Logf("%s: the tool ran the command the model was asked for: %v", f.agent, ran)
	}
}

// ollamaNote is one request an agent sent Ollama, with Ollama's answer.
type ollamaNote struct {
	path          string
	status        int
	asked, answer []byte
}

// ollamaRecorder passes every request on to Ollama and keeps it with the
// answer, which it streams on as Ollama sends it.
type ollamaRecorder struct {
	url   string
	proxy *httputil.ReverseProxy
	mu    sync.Mutex
	notes []*ollamaNote
}

func newOllamaRecorder(t *testing.T, ollama string) *ollamaRecorder {
	target, err := url.Parse(ollama)
	if err != nil {
		t.Fatal(err)
	}
	rec := &ollamaRecorder{proxy: &httputil.ReverseProxy{
		Rewrite:       func(r *httputil.ProxyRequest) { r.SetURL(target) },
		FlushInterval: -1,
	}}
	srv := httptest.NewServer(rec)
	t.Cleanup(srv.Close)
	rec.url = srv.URL
	return rec
}

func (rec *ollamaRecorder) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	n := &ollamaNote{path: r.URL.Path, asked: body}
	rec.mu.Lock()
	rec.notes = append(rec.notes, n)
	rec.mu.Unlock()
	rec.proxy.ServeHTTP(&noted{ResponseWriter: rw, rec: rec, n: n}, r)
}

// count is how many requests the recorder saw.
func (rec *ollamaRecorder) count() int {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	return len(rec.notes)
}

// since are copies of the notes after the first n.
func (rec *ollamaRecorder) since(n int) []ollamaNote {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var out []ollamaNote
	for _, note := range rec.notes[n:] {
		out = append(out, *note)
	}
	return out
}

// noted is the answer to one request, kept in n as it goes out.
type noted struct {
	http.ResponseWriter
	rec *ollamaRecorder
	n   *ollamaNote
}

func (w *noted) WriteHeader(code int) {
	w.rec.mu.Lock()
	w.n.status = code
	w.rec.mu.Unlock()
	w.ResponseWriter.WriteHeader(code)
}

func (w *noted) Write(b []byte) (int, error) {
	w.rec.mu.Lock()
	w.n.answer = append(w.n.answer, b...)
	w.rec.mu.Unlock()
	return w.ResponseWriter.Write(b)
}

// Unwrap lets the proxy flush the stream (http.ResponseController).
func (w *noted) Unwrap() http.ResponseWriter { return w.ResponseWriter }
