//go:build apps

package apps_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
)

// fakeModel stands in for a provider's Chat Completions API on this
// laptop, which Hermes reaches from its container at
// host.containers.internal: it answers every question with reply, as a
// stream when asked so, and keeps what it was asked.
type fakeModel struct {
	reply string
	mu    sync.Mutex
	asked []string // "<Authorization> <path> <body>"
}

func (f *fakeModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.asked = append(f.asked, r.Header.Get("Authorization")+" "+r.URL.Path+" "+string(body))
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch {
	case strings.HasSuffix(r.URL.Path, "/models"):
		io.WriteString(w, `{"object":"list","data":[{"id":"fake-model","object":"model","context_length":131072}]}`)
	case strings.HasSuffix(r.URL.Path, "/chat/completions"):
		var req struct {
			Stream bool `json:"stream"`
		}
		json.Unmarshal(body, &req)
		usage := map[string]int{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}
		if !req.Stream {
			json.NewEncoder(w).Encode(map[string]any{"id": "c1", "object": "chat.completion", "created": 1, "model": "fake-model",
				"choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": f.reply}, "finish_reason": "stop"}},
				"usage":   usage})
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, choice := range []map[string]any{
			{"index": 0, "delta": map[string]any{"role": "assistant", "content": f.reply}, "finish_reason": nil},
			{"index": 0, "delta": map[string]any{}, "finish_reason": "stop"},
		} {
			data, _ := json.Marshal(map[string]any{"id": "c1", "object": "chat.completion.chunk", "created": 1, "model": "fake-model",
				"choices": []any{choice}, "usage": usage})
			fmt.Fprintf(w, "data: %s\n\n", data)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	default:
		http.NotFound(w, r)
	}
}

// saw reports whether a question to the model held s.
func (f *fakeModel) saw(s string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.asked {
		if strings.Contains(a, s) {
			return true
		}
	}
	return false
}

// reachScript prints the addresses of the laptop at which a container
// reaches the port in its argument: the laptop's name, the container's
// gateway, slirp4netns' address of the laptop and pasta's.
const reachScript = `import socket, struct, sys
port, hosts = int(sys.argv[1]), ["host.containers.internal", "10.0.2.2", "169.254.1.2"]
for line in open("/proc/net/route").read().splitlines()[1:]:
    f = line.split()
    if f[1] == "00000000":
        hosts.append(socket.inet_ntoa(struct.pack("<L", int(f[2], 16))))
reached = []
for host in hosts:
    try:
        socket.create_connection((host, port), 3).close()
        reached.append(host)
    except OSError:
        pass
print(" ".join(reached))
`

// Hermes as an app of a course (part V): kp up starts its gateway apart
// from the course's network, with no port, the course's key in its .env and
// kingo-pod's model; it reaches the internet and its folder, which belongs
// to the student, not PostgreSQL; its file system is read-only. kp hermes
// runs Hermes' command: with a model at an address it answers, and a cron
// job runs within two minutes. After kp down and kp up, what the student
// set and the job are still there. Telegram the CI cannot try.
func TestHermesInPodman(t *testing.T) {
	w := newWorld(t)
	dir := w.course("hermes-2027", "hermes")
	w.giveKey(dir)
	box, pg := box("hermes-2027-preview", "hermes"), box("hermes-2027-preview", "postgres")
	_, errOut := w.up(t, dir)
	t.Cleanup(func() {
		logs, _ := w.podman("", "logs", "--tail", "120", box)
		t.Logf("Hermes' logs:\n%s", logs)
	})
	if !strings.Contains(errOut, "✓ Hermes is running") {
		t.Errorf("up did not say Hermes runs:\n%s", errOut)
	}
	if strings.Contains(errOut, "did not keep") { // hermesHas reads the settings back
		t.Errorf("Hermes lost kp's settings:\n%s", errOut)
	}
	t.Logf("the image: %s", w.podmanOut(t, "images", "--filter", "reference=docker.io/nousresearch/hermes-agent", "--format", "{{.Repository}} {{.Size}}"))

	// apart: no port, no network of the course's, the key not in its
	// settings
	if ports, _ := w.podman("", "port", box); ports != "" {
		t.Errorf("ports: %s", ports)
	}
	if mode := w.podmanOut(t, "inspect", "--format", "{{.HostConfig.NetworkMode}}", box); mode != "slirp4netns" && mode != "pasta" {
		t.Errorf("its network: %s", mode)
	}
	if conf := w.podmanOut(t, "inspect", "--format", "{{.Config.Env}} {{.Config.Cmd}} {{.HostConfig.ReadonlyRootfs}}", box); strings.Contains(conf, fakeKey) || !strings.Contains(conf, "gateway run") || !strings.HasSuffix(conf, "true") {
		t.Errorf("its settings: %s", conf)
	}
	if n, err := w.podman("", "exec", "-u", "hermes", box, "grep", "-c", "^OPENROUTER_API_KEY="+fakeKey+"$", "/opt/data/.env"); err != nil || n != "1" {
		t.Errorf("the key in .env: %s %v", n, err)
	}
	// what Hermes' config.yaml says of its model, as kp hermes config get
	// gives it: provider, model and address ("" for one not set). In one
	// call, as kp itself asks (hermesHas): each takes 7 seconds.
	model := func() string {
		t.Helper()
		_, out, _ := w.kingo(dir, "hermes", "config", "get", "model", "--json", "--raw")
		var has map[string]any
		if err := json.Unmarshal([]byte(out), &has); err != nil {
			t.Fatalf("kp hermes config get model: %v %s", err, out)
		}
		line := func(name string) string { s, _ := has[name].(string); return s }
		return line("provider") + " " + line("default") + " " + line("base_url")
	}
	// set sets each line with kp hermes config set
	set := func(lines ...[2]string) {
		t.Helper()
		for _, kv := range lines {
			if code, _, e := w.kingo(dir, "hermes", "config", "set", kv[0], kv[1]); code != 0 {
				t.Fatalf("kp hermes config set %s: %s", kv[0], e)
			}
		}
	}
	if got := model(); got != "openrouter "+keys.KingoModel+" https://openrouter.ai/api/v1" {
		t.Errorf("the model: %s", got)
	}

	// the internet yes, PostgreSQL no, its folder as the student's, the
	// rest of its file system read-only
	if code, err := w.podman("", "exec", box, "curl", "-sS", "-o", "/dev/null", "-w", "%{http_code}", "--max-time", "20", "https://openrouter.ai/api/v1/models"); err != nil || code != "200" {
		t.Errorf("the internet: %s %v", code, err)
	}
	ip := w.podmanOut(t, "inspect", "--format", "{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}", pg)
	if out, err := w.podman("", "exec", box, "python3", "-c", fmt.Sprintf("import socket; socket.create_connection((%q, 5432), 5)", ip)); err == nil {
		t.Errorf("Hermes reaches PostgreSQL at %s: %s", ip, out)
	}
	// nor what listens on the laptop's loopback, as the apps' ports do:
	// not by the laptop's name, its gateway or the addresses slirp4netns
	// and pasta give the laptop
	lo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lo.Close() })
	go func() {
		for {
			c, err := lo.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if out, err := w.podman("", "exec", box, "python3", "-c", reachScript, fmt.Sprint(lo.Addr().(*net.TCPAddr).Port)); err != nil || out != "" {
		t.Errorf("Hermes reaches the laptop's loopback at: %q %v", out, err)
	}
	if out, err := w.podman("", "exec", "-u", "hermes", box, "sh", "-c", "echo hi > /opt/data/workspace/from-hermes.txt"); err != nil {
		t.Errorf("its folder: %v %s", err, out)
	}
	file := filepath.Join(w.home, "hermes", "hermes-2027-preview", "from-hermes.txt")
	if fi, err := os.Stat(file); err != nil {
		t.Errorf("its folder on the laptop: %v", err)
	} else if uid, ok := statUID(fi); !ok || int(uid) != os.Getuid() {
		t.Errorf("%s belongs to %d, not the student (%d)", file, uid, os.Getuid())
	}
	if _, err := w.podman("", "exec", "-u", "hermes", box, "touch", "/opt/hermes/kp-was-here"); err == nil {
		t.Error("Hermes can write its program")
	}

	// a model at an address, as a student can set it with kp hermes
	fake := &fakeModel{reply: "kp-fake-reply-7"}
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: fake}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	base := fmt.Sprintf("http://host.containers.internal:%d/v1", ln.Addr().(*net.TCPAddr).Port)
	set([2]string{"model.provider", "custom"}, [2]string{"model.base_url", base}, [2]string{"model.default", "fake-model"}, [2]string{"model.api_key", "fake-key-123"})
	// right after a start: kp hermes waits for the gateway, before a chat
	// and before a cron job, which the gateway that runs must notice. Both
	// at once, as the job waits for the next minutes then.
	w.podmanOut(t, "restart", "-t", "30", box)
	var chat sync.WaitGroup
	chat.Go(func() {
		if code, out, e := w.kingo(dir, "hermes", "chat", "-q", "Say the word kingo."); code != 0 || !strings.Contains(out+e, "kp-fake-reply-7") {
			t.Errorf("chat: %d %s %s", code, out, e)
		}
	})
	if code, _, e := w.kingo(dir, "hermes", "cron", "create", "* * * * *", "cron-ping-4711", "--name", "kp-ci"); code != 0 {
		t.Errorf("cron create: %s", e)
	}
	chat.Wait()
	if !fake.saw("Bearer fake-key-123 /v1/chat/completions") {
		t.Errorf("the model was not asked: %q", fake.asked)
	}
	ran := false
	for end := time.Now().Add(3 * time.Minute); !ran && time.Now().Before(end); time.Sleep(time.Second) {
		ran = fake.saw("cron-ping-4711")
	}
	if !ran {
		t.Errorf("the cron job did not ask the model within 3 minutes: %q", fake.asked)
	}

	// kp down stops Hermes, kp up starts it as the student left it
	w.down(t, dir)
	if code, _, e := w.kingo(dir, "hermes", "cron", "list"); code != 1 || !strings.Contains(e, "Hermes is not running") {
		t.Errorf("after down: %d %s", code, e)
	}
	if code, _, e := w.kingo(dir, "up"); code != 0 {
		t.Fatalf("up again: %s", e)
	}
	if code, out, e := w.kingo(dir, "hermes", "cron", "list"); code != 0 || !strings.Contains(out+e, "kp-ci") {
		t.Errorf("the job after up: %d %s %s", code, out, e)
	}
	if got := model(); !strings.HasPrefix(got, "custom fake-model ") {
		t.Errorf("the student's model after up: %s", got)
	}

	// kp's way from OpenRouter to Anthropic: Hermes drops OpenRouter's
	// address with the provider (hermesRoute.settings)
	set([2]string{"model.provider", "openrouter"}, [2]string{"model.base_url", "https://openrouter.ai/api/v1"}, [2]string{"model.provider", "anthropic"})
	if got := model(); strings.Contains(got, "openrouter.ai") || !strings.HasPrefix(got, "anthropic ") {
		t.Errorf("Anthropic with OpenRouter's address: %s", got)
	}
}
