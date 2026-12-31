//go:build sandbox && ollama

// A real Ollama with a small model (plan "Modelle auf dem eigenen Laptop",
// part L4): each agent asks it with its tools, Ollama answers with a tool
// call, the agent runs the tool inside the sandbox and sends the result
// back, and Ollama takes it. That checks the formats of the three APIs as
// Ollama speaks them (Anthropic's Messages API for Claude Code, Chat
// Completions for OpenCode, the Responses API for Codex), not what the
// model is worth: whether the tool ran the right command is only logged,
// and once Ollama has answered the request with the tool's result, the
// agent gets a minute to end before the test stops it.
// The CI job ollama starts Ollama as a student does, with the context kp
// asks for (test/sandbox/ollama-setup.sh). The test puts a recorder in
// front of it, which kp adds as the model server and the agents ask in
// Ollama's place, at the recorder's port.
package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// ollamaAsk is what each agent is asked: one command, whose answer only
// the file knows (ollamaMark).
const (
	ollamaAsk  = "Run the shell command cat kingo-mark.txt with your tool for commands, once, then say what it printed."
	ollamaMark = "KINGO-OLLAMA-MARK"
)

// asking is args, the switches of an agent and what it is asked (strict,
// strictOC, strictCX), with ollamaAsk in place of the probe.
func asking(args []string) []string {
	return append(slices.Clone(args[:len(args)-1]), ollamaAsk)
}

// toolFormats: for each agent, the path of its API at Ollama, what a tool
// call looks like in Ollama's answer and what its result looks like in the
// agent's next request.
var toolFormats = []struct {
	agent, path  string
	args         []string
	call, result *regexp.Regexp
}{
	{"kpc", "/v1/messages", asking(strict),
		regexp.MustCompile(`"type"\s*:\s*"tool_use"`), regexp.MustCompile(`"type"\s*:\s*"tool_result"`)},
	{"kpo", "/v1/chat/completions", asking(strictOC),
		regexp.MustCompile(`"tool_calls"\s*:\s*\[\s*\{`), regexp.MustCompile(`"role"\s*:\s*"tool"`)},
	{"kpx", "/v1/responses", asking(strictCX),
		regexp.MustCompile(`"type"\s*:\s*"function_call"`), regexp.MustCompile(`"type"\s*:\s*"function_call_output"`)},
}

func TestOllamaInTheSandbox(t *testing.T) {
	model := os.Getenv("KINGO_TEST_OLLAMA_MODEL")
	if model == "" {
		t.Fatal("KINGO_TEST_OLLAMA_MODEL names no model; the CI job ollama sets it")
	}
	w := newWorld(t)
	rec := newOllamaRecorder(t, "http://127.0.0.1:11434")
	u, _ := url.Parse(rec.url)
	out, err := w.kingo("", time.Minute, "keys", "add", "ollama", "--address", "http://localhost:"+u.Port(), "--model", model, "--context", "65536")
	t.Logf("keys add:\n%s", out)
	if err != nil {
		t.Fatalf("keys add: %v", err)
	}
	if !regexp.MustCompile(`Ollama [0-9][0-9.]* answers at`).MatchString(out) {
		t.Errorf("kp did not know Ollama by its answer")
	}
	w.practice(func(p *project.Project) { p.Keys = map[string]string{"ollama": "ollama"} })
	os.WriteFile(filepath.Join(w.project, "kingo-mark.txt"), []byte(ollamaMark+"\n"), 0o644)

	// the small model sometimes calls no tool and makes the command's output
	// up (30 and 31 Dec 2026, Claude Code on Linux; the second time it held
	// up v2.0.0-rc.40). That says nothing about the formats, so the agent
	// asks again, twice in the whole test at most.
	again := 2
	for i := 0; i < len(toolFormats); i++ {
		f := toolFormats[i]
		before := len(rec.notes())
		start := time.Now()
		stop, stopped := rec.stopAfter(f.path, f.call, f.result, time.Minute)
		// 2 to 4 minutes on 13 Dec 2026; 10 at most, so that three
		// agents and the downloads stay inside go test's 45
		out, err := w.kingoUntil(stop, 10*time.Minute, append([]string{f.agent, "~/projects/practice"}, f.args...)...)
		t.Logf("%s, after %s:\n%s", f.agent, time.Since(start).Round(time.Second), out)
		called, returned, ran := false, false, false
		for _, n := range rec.notes()[before:] {
			var asked struct {
				Model string `json:"model"`
				// the Chat Completions API's level of thinking (OpenCode)
				Effort string `json:"reasoning_effort"`
			}
			json.Unmarshal(n.asked, &asked)
			t.Logf("%s: %s, model %q, %d bytes, Ollama answered %d with %d bytes", f.agent, n.path, asked.Model, len(n.asked), n.status, len(n.answer))
			if n.path != f.path {
				continue // the list of models, the version
			}
			switch {
			case n.gone || n.status == 0:
				// the test stopped the agent in the middle of it: the
				// proxy's 502 here made this job fail now and then until
				// 24 Dec 2026
				t.Logf("%s: the agent left before Ollama answered", f.agent)
			case n.status != http.StatusOK:
				t.Errorf("%s: Ollama refused the request at %s with %d: %.2000s\nThe request: %.4000s", f.agent, n.path, n.status, n.answer, n.asked)
			case asked.Model != model:
				t.Errorf("%s asked for %q, not for %q", f.agent, asked.Model, model)
			case asked.Effort != "" && asked.Effort != "none":
				// OpenCode asked for its titles at "low" before kp named
				// none as the only level (internal/agent, openCodeProvider)
				t.Errorf("%s asked Ollama to think at the level %q: %.4000s", f.agent, asked.Effort, n.asked)
			case called && f.result.Match(n.asked):
				returned = true
				ran = ran || bytes.Contains(n.asked, []byte(ollamaMark))
			}
			called = called || f.call.Match(n.answer)
		}
		switch {
		case err != nil && !stopped():
			t.Errorf("%s failed: %v", f.agent, err)
		case err != nil:
			// the small model went on after the tool's result: kpc
			// asked it 16 times in 10 minutes once (13 Dec 2026, after
			// rc.24)
			t.Logf("%s: stopped a minute after Ollama took the tool's result", f.agent)
		}
		switch {
		case !called && err == nil && again > 0:
			again--
			i--
			t.Logf("%s: the model called no tool, so the agent asks it again", f.agent)
			continue
		case !called:
			t.Errorf("%s: Ollama answered no tool call in the format of %s", f.agent, f.path)
		case !returned:
			t.Errorf("%s: no request after Ollama's tool call brought its result in the format of %s, or Ollama refused it", f.agent, f.path)
		}
		t.Logf("%s: the tool ran the command the model was asked for: %v", f.agent, ran)
	}
}

// ollamaNote is one request an agent sent Ollama, with Ollama's answer;
// done: the answer is complete; gone: the agent left before it came, so
// the status is the proxy's and not Ollama's.
type ollamaNote struct {
	path          string
	status        int
	asked, answer []byte
	done, gone    bool
}

// ollamaRecorder passes every request on to Ollama and keeps it with the
// answer, which it streams on as Ollama sends it.
type ollamaRecorder struct {
	url    string
	proxy  *httputil.ReverseProxy
	mu     sync.Mutex
	seen   []*ollamaNote
	onDone func(ollamaNote) // stopAfter's
}

func newOllamaRecorder(t *testing.T, ollama string) *ollamaRecorder {
	target, err := url.Parse(ollama)
	if err != nil {
		t.Fatal(err)
	}
	rec := &ollamaRecorder{proxy: &httputil.ReverseProxy{
		Rewrite:       func(r *httputil.ProxyRequest) { r.SetURL(target) },
		FlushInterval: -1,
		ErrorHandler: func(rw http.ResponseWriter, r *http.Request, err error) {
			if w, ok := rw.(*noted); ok && r.Context().Err() != nil {
				w.rec.mu.Lock()
				w.n.gone = true
				w.rec.mu.Unlock()
			}
			rw.WriteHeader(http.StatusBadGateway)
		},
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
	rec.seen = append(rec.seen, n)
	rec.mu.Unlock()
	rec.proxy.ServeHTTP(&noted{ResponseWriter: rw, rec: rec, n: n}, r)
	rec.mu.Lock()
	n.done = true
	note, onDone := *n, rec.onDone
	rec.mu.Unlock()
	if onDone != nil {
		onDone(note)
	}
}

// stopAfter returns a context that ends grace after Ollama has answered,
// at path, a request that brings a tool's result (result) after an
// answer with a tool call (call): the formats are proved then, and the
// agent may end by itself meanwhile. stopped says whether it ended.
func (rec *ollamaRecorder) stopAfter(path string, call, result *regexp.Regexp, grace time.Duration) (ctx context.Context, stopped func() bool) {
	ctx, cancel := context.WithCancel(context.Background())
	var once sync.Once
	var ended atomic.Bool
	called := false
	rec.mu.Lock()
	defer rec.mu.Unlock()
	rec.onDone = func(n ollamaNote) {
		if n.path != path || n.status != http.StatusOK {
			return
		}
		rec.mu.Lock()
		defer rec.mu.Unlock()
		if called && result.Match(n.asked) {
			once.Do(func() { time.AfterFunc(grace, func() { ended.Store(true); cancel() }) })
		}
		called = called || call.Match(n.answer)
	}
	return ctx, ended.Load
}

// notes are copies of the requests the recorder saw, with the answers.
func (rec *ollamaRecorder) notes() []ollamaNote {
	rec.mu.Lock()
	defer rec.mu.Unlock()
	var out []ollamaNote
	for _, note := range rec.seen {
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
