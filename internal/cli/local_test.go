package cli

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// fakeServer is a model server on this laptop: Ollama of the version
// it names (none: another server, which has no /api/version), with the
// models it lists.
type fakeServer struct {
	mu      sync.Mutex
	version string
	models  []string
	holds   map[string]int // the tokens of a model, where the server says them (vLLM)
	asked   []string
	srv     *httptest.Server
}

func newFakeServer(t *testing.T, version string, models ...string) *fakeServer {
	t.Helper()
	s := &fakeServer{version: version, models: models}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asked = append(s.asked, r.URL.Path+" "+r.Header.Get("Authorization"))
		switch {
		case r.URL.Path == "/api/version" && s.version != "":
			fmt.Fprintf(w, `{"version":%q}`, s.version)
		case r.URL.Path == "/v1/models":
			var data []string
			for _, m := range s.models {
				said := "null"
				if n := s.holds[m]; n > 0 {
					said = strconv.Itoa(n)
				}
				data = append(data, fmt.Sprintf(`{"id":%q,"object":"model","max_model_len":%s}`, m, said))
			}
			fmt.Fprintf(w, `{"object":"list","data":[%s]}`, strings.Join(data, ","))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.srv.Close)
	return s
}

// setModels changes the models the server lists.
func (s *fakeServer) setModels(models ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.models = models
}

// address is the server's address as a student types it.
func (s *fakeServer) address() string {
	u, _ := url.Parse(s.srv.URL)
	return "http://localhost:" + u.Port()
}

func (s *fakeServer) port() string {
	u, _ := url.Parse(s.srv.URL)
	return u.Port()
}

// deadPort is a port on this laptop where nothing answers.
func deadPort(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(ln.Addr().String())
	ln.Close()
	return port
}

// A model on this laptop (plan "Modelle auf dem eigenen Laptop", part
// L2): kp keys add with its address asks the server what it is and which
// models it has, keeps a key without a value and the server in
// models.toml's [local], and kp keys, kp keys check, kp keys model, kp
// status and kp keys remove know it. The apps get nothing of it. An agent
// starts with it once its server answers and has the model (part L3).
func TestLocalModel(t *testing.T) {
	l := newLaptop(t)
	dir := newProject(t, l, "practice")
	ollama := newFakeServer(t, "0.21.0", "qwen3-coder:30b", "gpt-oss:120b-cloud")
	add := func(stdin string, args ...string) result {
		t.Helper()
		return l.run(stdin, append([]string{"keys", "add"}, args...)...)
	}

	// refused before anything is asked
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"x", "--address", ollama.address()}, "a model on this laptop needs its ID, from the model server's list, and how many tokens a session holds"},
		{[]string{"x", "--address", ollama.address(), "--model", "m 1", "--context", "65536"}, "is not the ID of a model"},
		{[]string{"x", "--address", ollama.address(), "--model", "m", "--context", "32768"}, "must be between 64000 and"},
		{[]string{"x", "--address", "http://localhost", "--model", "m", "--context", "65536"}, "names no port from 1024 to 65535"},
		{[]string{"x", "--address", "https://localhost:11434", "--model", "m", "--context", "65536"}, "is not an address on this laptop that kingo-pod takes"},
		{[]string{"x", "--address", "anthropic=" + ollama.address(), "--address", "openai-chat=https://api.x.example.com/v1", "--model", "m", "--context", "65536"}, "is not an address on this laptop that kingo-pod takes"},
		{[]string{"x", "--address", ollama.address(), "--model", "m", "--context", "65536", "--kind", "openrouter"}, "openrouter is the kind of OpenRouter's keys"},
	} {
		if r := add("", c.args...); r.code != 2 || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: %d %q, want %q", c.args, r.code, r.err, c.want)
		}
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"x", "--address", "http://localhost:" + deadPort(t), "--model", "m", "--context", "65536"}, "nothing answers at http://localhost:"},
		{[]string{"x", "--address", "http://localhost:5678", "--model", "m", "--context", "65536"}, "the port 5678 is one of the course's apps"},
		{[]string{"x", "--address", ollama.address(), "--model", "qwen3-coder:31b", "--context", "65536"}, "Ollama lists no model qwen3-coder:31b. Did you mean qwen3-coder:30b? Nothing changed"},
	} {
		if r := add("", c.args...); r.code != 1 || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: %d %q, want %q", c.args, r.code, r.err, c.want)
		}
	}
	if _, err := os.Stat(l.places.KeysFile()); err == nil {
		t.Error("kp kept a key")
	}

	// the model, at Ollama's address alone: its APIs where Ollama offers
	// them, and no key in any request
	r := add("", "ollama", "--address", ollama.address(), "--model", "qwen3-coder:30b", "--context", "65536")
	port := ollama.port()
	if r.code != 0 {
		t.Fatalf("keys add: %d %s %s", r.code, r.out, r.err)
	}
	contains(t, "keys add", r.out, "✓ ollama: qwen3-coder:30b on this laptop, without a key.\n",
		"  With it, kpc, kpo, kpx and kpp take the model qwen3-coder:30b on this laptop, at port "+port+".\n",
		"  Ollama must hold 65536 tokens too: set it in Ollama's Settings (Context length). kingo-pod cannot set it there.")
	for _, asked := range ollama.asked {
		if strings.HasSuffix(asked, " ") == false {
			t.Errorf("a request with a key: %q", asked)
		}
	}
	f, err := keys.Load(l.places.KeysFile())
	if k, ok := f.Find("ollama"); err != nil || !ok || !k.Keyless() || k.Kind != "ollama" {
		t.Errorf("keys.toml: %+v %v", f, err)
	}
	data, _ := os.ReadFile(l.places.ModelsFile())
	contains(t, "models.toml", string(data), "[local.ollama]", `anthropic = '`+ollama.address()+`'`, `openai-chat = '`+ollama.address()+`/v1'`, `openai-responses = '`+ollama.address()+`/v1'`, "your models on this laptop ([local])")
	if r := l.run("", "keys"); !strings.Contains(r.out, "ollama · no key · model qwen3-coder:30b on this laptop, at port "+port+"\n") {
		t.Errorf("keys:\n%s", r.out)
	}
	if r := l.run("", "keys", "check", "ollama"); r.code != 0 || !strings.Contains(r.out, "✓ Your model \"ollama\" on this laptop: Ollama answers and has qwen3-coder:30b.\n") {
		t.Errorf("keys check: %d %s %s", r.code, r.out, r.err)
	}
	if r := l.run("", "keys", "model", "ollama"); r.code != 0 || !strings.Contains(r.out, "Your key \"ollama\" is a model on this laptop. Its agents take the model qwen3-coder:30b on this laptop, at port "+port+".\n") {
		t.Errorf("keys model: %d %s %s", r.code, r.out, r.err)
	}

	// a key under its name is refused: the model takes none
	if r := add("", "ollama", "--address", ollama.address(), "--model", "qwen3-coder:30b", "--context", "65536"); r.code != 1 || !strings.Contains(r.err, `you already have a key named "ollama"`) {
		t.Errorf("again: %d %q", r.code, r.err)
	}
	if r := add(goodKey+"\n", "ollama", "--replace"); r.code != 1 || !strings.Contains(r.err, `your key "ollama" is a model on this laptop, which takes no key. To replace it, give its address: kp keys add "ollama" --replace --address anthropic=`+ollama.address()+` --address openai-chat=`) {
		t.Errorf("a key for it: %d %q", r.code, r.err)
	}
	if r := add("\n", "my key"); r.code != 1 || !strings.Contains(r.err, `you gave no key. Nothing changed. For a model on this laptop, give its address in place of a key: kp keys add "my key" --address http://localhost:11434`) {
		t.Errorf("no key from a pipe: %d %q", r.code, r.err)
	}

	// the project takes it as its only key; kp status says so, the apps
	// get nothing of it, and the agent starts with it, past nono's proxy
	l.cwd = dir
	contains(t, "status", l.run("", "status").out, "  AI         qwen3-coder:30b on this laptop, at port "+port+", without a key\n",
		"ollama: no key, a model on this laptop; check that it answers: kp keys check")
	l.cwd = ""
	l.env["KINGO_DRY_RUN"] = "1"
	l.env["KINGO_DEV_PORT"] = port
	if r := l.run("", "kpc", dir, "-p", "hello"); r.code != 0 || !strings.Contains(r.err, "! KINGO_DEV_PORT="+port+" is the port of your model on this laptop. The browser never opens that port for a dev server, so the dev server's port is 5173.\n") {
		t.Errorf("kpc: %d %s %s", r.code, r.out, r.err)
	}
	delete(l.env, "KINGO_DEV_PORT")
	delete(l.env, "KINGO_DRY_RUN")
	prof := readJSON(t, profileFile(t, l, "kingo-claude-ollama"))
	if creds := fmt.Sprint(prof["network"].(map[string]any)["credentials"]); creds != "[kingo_local]" || !strings.Contains(fmt.Sprint(prof), "localhost:"+port) {
		t.Errorf("kpc, the profile: %v", prof)
	}
	// a start asks the server first: the model must be there
	ollama.setModels("gpt-oss:120b-cloud")
	if r := l.run("", "kpc", dir, "-p", "hello"); r.code != 1 || !strings.Contains(r.err, "kp: Ollama lists no model qwen3-coder:30b") {
		t.Errorf("kpc without the model: %d %s %s", r.code, r.out, r.err)
	}
	ollama.setModels("qwen3-coder:30b", "gpt-oss:120b-cloud")
	// a port of the course's apps, which models.toml names now (by hand
	// here; a course installed later may take one)
	good, _ := os.ReadFile(l.places.ModelsFile())
	os.WriteFile(l.places.ModelsFile(), []byte(strings.ReplaceAll(string(good), ":"+port, ":8888")), 0o600)
	if r := l.run("", "kpc", dir, "-p", "hello"); r.code != 1 || !strings.Contains(r.err, `kp: your model "ollama" has the port 8888 on this laptop, which is one of the course's apps`) {
		t.Errorf("kpc at an app's port: %d %s %s", r.code, r.out, r.err)
	}
	os.WriteFile(l.places.ModelsFile(), good, 0o600)
	if r := l.run("", "keys", "get", "ollama"); r.code != 1 || r.out != "" || !strings.Contains(r.err, `"ollama" is a model on this laptop, without a key`) {
		t.Errorf("keys get: %d %q %q", r.code, r.out, r.err)
	}
	spec, err := course.Parse([]byte("title = \"x\"\nversion = \"1.0.0\"\nchanges = \"New.\"\nport-offset = 2028\n[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	a, _ := l.app()
	if ks, err := a.appKeys(&project.Project{Course: "kt-2027", Keys: map[string]string{"ollama": "ollama"}}, &spec); err != nil || len(ks) != 0 {
		t.Errorf("the apps' keys: %+v %v", ks, err)
	}

	// one of Ollama's cloud models; a second model of the kind
	r = add("", "cloud", "--address", ollama.address(), "--model", "gpt-oss:120b-cloud", "--context", "131072")
	contains(t, "a cloud model", r.out, "! gpt-oss:120b-cloud runs at ollama.com, not on this laptop: what your agent sends goes there, through your Ollama account.\n",
		"  Your projects keep their keys. To give a project this key, run: kp projects")

	// nothing answers now: kp keys check says so, and fails for no model
	ollama.srv.Close()
	if r := l.run("", "keys", "check", "ollama"); r.code != 0 || !strings.Contains(r.out, "! Your model \"ollama\" on this laptop: nothing answers at http://localhost:"+port+". Start Ollama, then try again.\n") {
		t.Errorf("keys check, nothing there: %d %s %s", r.code, r.out, r.err)
	}
	if r := l.run("", "kpc", dir, "-p", "hello"); r.code != 1 || !strings.Contains(r.err, "kp: nothing answers at http://localhost:"+port+". Start Ollama, then try again\n") {
		t.Errorf("kpc, nothing there: %d %s %s", r.code, r.out, r.err)
	}

	// removed, models.toml forgets it
	if r := l.run("", "keys", "remove", "ollama", "--yes"); r.code != 0 || r.err != "" {
		t.Errorf("remove: %d %q", r.code, r.err)
	}
	if mf, _ := keys.LoadModels(l.places.ModelsFile()); len(mf.Providers) != 1 {
		t.Errorf("models.toml after the removal: %+v", mf)
	}

	// an older kp wrote models.toml without [local]: every command says to
	// add the model again
	os.WriteFile(l.places.ModelsFile(), nil, 0o600)
	lost := `kingo-pod no longer knows where the model of "cloud" is on this laptop (an older kingo-pod may have rewritten models.toml). Add it again: kp keys add "cloud" --replace`
	if r := l.run("", "keys"); !strings.Contains(r.out, "ollama · no key · "+lost) {
		t.Errorf("keys, without [local]:\n%s", r.out)
	}
	if r := l.run("", "keys", "check", "cloud"); r.code != 1 || !strings.Contains(r.out, "✗ "+lost) {
		t.Errorf("keys check, without [local]: %d %s", r.code, r.out)
	}
	if r := l.run("", "keys", "model", "cloud", "x"); r.code != 1 || !strings.Contains(r.err, lost) {
		t.Errorf("keys model, without [local]: %d %s", r.code, r.err)
	}
	if r := l.run("", "kpc", dir, "-p", "hello"); r.code != 1 || !strings.Contains(r.err, lost) {
		t.Errorf("kpc, without [local]: %d %s", r.code, r.err)
	}
	// kp status, and so kp doctor, which reads it unless the server is known
	list, _ := project.Load(l.places.ProjectsFile())
	pr, _ := list.Find(dir, l.places.Home)
	pr.Keys = map[string]string{"ollama": "cloud"}
	list.Save(l.places.ProjectsFile())
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, "✗ "+lost) {
		t.Errorf("status, without [local]:\n%s", r.out)
	}
	l.cwd = ""
}

// An older Ollama offers fewer APIs, which kp leaves out and says; a
// server that is not Ollama is of the kind local, with the APIs where
// Ollama, LM Studio and llama.cpp offer them; a model server that lists
// no model is refused.
func TestLocalServers(t *testing.T) {
	l := newLaptop(t)
	old := newFakeServer(t, "0.13.0", "llama3.2:3b")
	r := l.run("", "keys", "add", "old", "--address", old.address(), "--model", "llama3.2:3b", "--context", "65536")
	if r.code != 0 {
		t.Fatalf("an older Ollama: %d %s %s", r.code, r.out, r.err)
	}
	contains(t, "an older Ollama", r.out, "! Ollama 0.13.0 does not offer Anthropic's Messages API yet, so kpc cannot use it.",
		"! Ollama 0.13.0 does not offer OpenAI's Responses API yet, so kpx cannot use it.", "  With it, kpo and kpp take the model llama3.2:3b on this laptop")

	lms := newFakeServer(t, "", "qwen/qwen3-coder-30b")
	r = l.run("", "keys", "add", "lm studio", "--address", lms.address(), "--model", "qwen/qwen3-coder-30b", "--context", "65536")
	if r.code != 0 {
		t.Fatalf("LM Studio: %d %s %s", r.code, r.out, r.err)
	}
	contains(t, "LM Studio", r.out, "✓ lm studio: qwen/qwen3-coder-30b on this laptop, without a key.\n",
		"  With it, kpc, kpo, kpx and kpp take the model", "  The model server must hold 65536 tokens too.",
		"  kingo-pod takes it that the model server offers all three APIs at "+lms.address()+", as Ollama, LM Studio and llama.cpp do.")
	if f, _ := keys.Load(l.places.KeysFile()); func() string { k, _ := f.Find("lm studio"); return k.Kind }() != "local" {
		t.Errorf("its kind: %+v", f)
	}
	mf, _ := keys.LoadModels(l.places.ModelsFile())
	if o := mf.Providers["lm-studio"]; o.Address["anthropic"] != lms.address() || o.Address["openai-responses"] != lms.address()+"/v1" {
		t.Errorf("its addresses: %+v", o)
	}

	// replaced, at Ollama now, it keeps its kind: projects find it by it
	r = l.run("", "keys", "add", "lm studio", "--replace", "--address", old.address(), "--model", "llama3.2:3b", "--context", "65536")
	if f, _ := keys.Load(l.places.KeysFile()); r.code != 0 || func() string { k, _ := f.Find("lm studio"); return k.Kind }() != "local" {
		t.Errorf("replaced: %d %s %s", r.code, r.out, r.err)
	}

	// vLLM says how many tokens a model holds: another model takes no more
	vllm := newFakeServer(t, "", "big", "small", "tiny")
	vllm.holds = map[string]int{"big": 131072, "small": 65536, "tiny": 32768}
	if r := l.run("", "keys", "add", "vllm", "--address", vllm.address(), "--model", "tiny", "--context", "65536"); r.code != 1 || !strings.Contains(r.err, "tiny holds 32768 tokens at ") {
		t.Errorf("more tokens than it holds: %d %s %s", r.code, r.out, r.err)
	}
	if r := l.run("", "keys", "add", "vllm", "--address", vllm.address(), "--model", "big", "--context", "131072"); r.code != 0 {
		t.Fatalf("vLLM: %d %s %s", r.code, r.out, r.err)
	}
	r = l.run("", "keys", "model", "vllm", "small")
	if mf, _ := keys.LoadModels(l.places.ModelsFile()); r.code != 0 || mf.Providers["vllm"].Model != "small" || mf.Providers["vllm"].Context != 65536 {
		t.Errorf("a smaller model: %d %s %s", r.code, r.out, r.err)
	}

	// a server whose only ID kp does not take
	path := newFakeServer(t, "", "/home/me/glm 5")
	a, _ := l.app()
	p, err := provider.Local("local", "local", serverAPIs(path.address()))
	if err != nil {
		t.Fatal(err)
	}
	if m, err := a.localModel(context.Background(), p, "", 65536, "it"); err == nil || !strings.Contains(err.Error(), "lists no model whose ID kingo-pod takes: /home/me/glm 5. Nothing changed") {
		t.Errorf("an ID kp does not take: %+v %v", m, err)
	}

	empty := newFakeServer(t, "0.21.0")
	if r := l.run("", "keys", "add", "empty", "--address", empty.address(), "--model", "m", "--context", "65536"); r.code != 1 || !strings.Contains(r.err, "Ollama has no model yet. Load one with ollama pull <model>, then try again. Nothing changed") {
		t.Errorf("no model: %d %q", r.code, r.err)
	}
}

// Where a key without a value goes (models.byAddress): to its model
// server on this laptop only; with none in models.toml, or a provider
// elsewhere there, nowhere, which kp keys says; while kp cannot read
// models.toml, nobody knows.
func TestKeylessGoesNowhereElse(t *testing.T) {
	kt := &course.Spec{Keys: map[string]course.Use{"ollama": {For: []string{"agents"}, Name: "KT", Model: "glm-5", Context: 200000,
		Address: map[string]string{"openai-chat": "https://api.kt.example.com/v1"}}}}
	ms := noCourses()
	ms.courses = func() map[string]*course.Spec { return map[string]*course.Spec{"ai-mba-2027": kt} }
	ms.installed = func() []course.Install { return []course.Install{{Name: "ai-mba-2027"}} }
	ms.hasCourse = func(at string) bool { return at == "ai-mba-2027" }
	local := keys.OwnProvider{Model: "qwen3", Context: 65536, Address: map[string]string{"openai-chat": "http://localhost:11434/v1"}}
	far := keys.OwnProvider{Model: "qwen3", Context: 131072, Address: map[string]string{"openai-chat": "https://api.x.example.com/v1"}}
	ms.own = keys.OwnProviders{"here": local, "far": far}
	here, gone, elsewhere := keys.Key{Name: "here", Kind: "ollama"}, keys.Key{Name: "gone", Kind: "ollama"}, keys.Key{Name: "far", Kind: "ollama"}
	if km := ms.of(here, nil); km.From != fromAddress || !km.Provider.Local || km.Provider.Base(provider.Chat) != "http://127.0.0.1:11434/v1" {
		t.Errorf("here: %+v", km)
	}
	for _, k := range []keys.Key{gone, elsewhere} {
		if km := ms.of(k, nil); km.From != fromLost || km.fixed() == false || ms.providerOf(k, nil).Kind != "" || strings.Contains(km.which(), keys.KingoModelName) {
			t.Errorf("%s: %+v", k.Name, km)
		}
	}
	a := &App{}
	if line := a.keyLine(gone, keys.Checks{}, ms); !strings.Contains(line, `ollama · no key · kingo-pod no longer knows where the model of "gone" is on this laptop`) {
		t.Errorf("its line: %s", line)
	}
	ms.own, ms.err = nil, os.ErrInvalid
	if km := ms.of(here, nil); km.From != fromBroken {
		t.Errorf("with models.toml unread: %+v", km)
	}
}

// The addresses of a model server on this laptop: an address alone
// without a path is the server's (serverAPIs); one with a path counts for
// all three APIs.
func TestLocalAddresses(t *testing.T) {
	at, all, local, err := ownAddresses([]string{"http://localhost:11434"})
	if err != nil || !local || all != "http://localhost:11434" || at["anthropic"] != "http://localhost:11434" || at["openai-chat"] != "http://localhost:11434/v1" || at["openai-responses"] != "http://localhost:11434/v1" {
		t.Errorf("the server: %v %q %v", at, all, err)
	}
	if _, _, _, err := ownAddresses([]string{"http://localhost:11434", "antropic=http://localhost:1234"}); err == nil || !strings.Contains(err.Error(), "kingo-pod knows no API antropic") {
		t.Errorf("an unknown API beside the server: %v", err)
	}
	if at, _, _, err := ownAddresses([]string{"http://127.0.0.1:1234/v1"}); err != nil || at["anthropic"] != "http://127.0.0.1:1234/v1" || at["openai-chat"] != "http://127.0.0.1:1234/v1" {
		t.Errorf("with a path: %v %v", at, err)
	}
	if !(keys.OwnProvider{Address: at}).Local() {
		t.Error("not on this laptop")
	}
	for _, answer := range []string{"", "http://localhost:1234", "http://127.0.0.1:8080/v1"} {
		if err := localAnswer(answer); err != nil {
			t.Errorf("%q: %v", answer, err)
		}
	}
	for _, answer := range []string{"localhost:11434", "https://localhost:11434", "http://192.168.1.5:11434"} {
		if localAnswer(answer) == nil {
			t.Errorf("%q taken", answer)
		}
	}
	if n, err := localContextAnswer("m", ""); n != localContext || err != nil {
		t.Errorf("Enter: %d %v", n, err)
	}
	if _, err := localContextAnswer("m", "32768"); err == nil {
		t.Error("32768 taken")
	}
	if !cloudModel("gpt-oss:120b-cloud") || !cloudModel("glm-4.6:cloud") || cloudModel("qwen3-coder:30b") {
		t.Error("cloudModel")
	}
}

// Where kp says to set the context: Ollama's Settings on a Mac, its
// variable under Linux (Ubuntu on Windows), where it has no app.
func TestContextPlace(t *testing.T) {
	ollama := provider.Provider{Kind: ollamaKind}
	for goos, want := range map[string]string{"darwin": "Ollama's Settings (Context length)", "linux": "Ollama's setting OLLAMA_CONTEXT_LENGTH"} {
		if got := (&App{GOOS: goos}).contextPlace(t.Context(), ollama); got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
	if got := (&App{GOOS: "linux"}).contextPlace(t.Context(), provider.Provider{Kind: localKindName}); got != "the model server" {
		t.Errorf("another server: %q", got)
	}

	// Ubuntu on Windows: Ollama in Ubuntu listens at its port, 11434 (2CAA
	// in hex); else the app in Windows answers there, when WSL mirrors
	// Windows' network (wslinfo). Lines as /proc/net/tcp and tcp6 have them.
	at, err := (keys.OwnProvider{Address: map[string]string{"openai-chat": "http://localhost:11434/v1"}}).Provider(ollamaKind)
	if err != nil {
		t.Fatal(err)
	}
	const (
		head      = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"
		listening = "   0: 0100007F:2CAA 00000000:0000 0A 00000000:00000000 00:00000000 00000000   999        0 21345 1 0000000000000000 100 0 0 10 0\n"
		other     = "   1: 0100007F:1F90 00000000:0000 0A 00000000:00000000 00:00000000 00000000  1000        0 21346 1 0000000000000000 100 0 0 10 0\n"
		connected = "   2: 0100007F:2CAA 0100007F:D4C2 01 00000000:00000000 00:00000000 00000000  1000        0 21347 1 0000000000000000 20 4 30 10 -1\n"
		listen6   = "   0: 0000000000000000FFFF00000100007F:2CAA 00000000000000000000000000000000:0000 0A 00000000:00000000 00:00000000 00000000   999        0 21348 1 0000000000000000 100 0 0 10 0\n"
	)
	linux, windows := "Ollama's setting OLLAMA_CONTEXT_LENGTH", "the Settings of Ollama's app in Windows (Context length)"
	tables := func(tcp, tcp6 string) string { // a folder as /proc/net, "": no such table
		dir := t.TempDir()
		for name, table := range map[string]string{"tcp": tcp, "tcp6": tcp6} {
			if table != "" {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(table), 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
		return dir
	}
	wslinfo := func(mode string) func(context.Context, string, ...string) ([]byte, error) { // "": an older WSL
		return func(_ context.Context, name string, args ...string) ([]byte, error) {
			if name != "wslinfo" || !slices.Equal(args, []string{"--networking-mode"}) {
				t.Errorf("ran %s %q", name, args)
			}
			if mode == "" {
				return nil, errors.New("wslinfo: not found")
			}
			return []byte(mode + "\n"), nil
		}
	}
	for _, c := range []struct {
		name, tcp, tcp6, want string
	}{
		{"in Ubuntu", head + other + listening, head, linux},
		{"in Ubuntu, IPv6", head + other, head + listen6, linux},
		{"in Windows", head + other + connected, head, windows},
		{"no tcp6", head + connected, "", windows},
		{"no tcp", "", head + listen6, linux},
		{"no tables", "", "", linux},
	} {
		a := &App{GOOS: "linux", WSL: true, ProcNet: tables(c.tcp, c.tcp6), Output: wslinfo("mirrored")}
		if got := a.contextPlace(t.Context(), at); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// Without the mirrored network, or outside WSL, Ubuntu does not reach
	// the app in Windows.
	inWindows := tables(head+other+connected, head)
	for _, mode := range []string{"nat", "wsl1", ""} {
		if got := (&App{GOOS: "linux", WSL: true, ProcNet: inWindows, Output: wslinfo(mode)}).contextPlace(t.Context(), at); got != linux {
			t.Errorf("wslinfo %q: %q", mode, got)
		}
	}
	if got := (&App{GOOS: "linux", ProcNet: inWindows, Output: wslinfo("mirrored")}).contextPlace(t.Context(), at); got != linux {
		t.Errorf("not in WSL: %q", got)
	}
	if got := (&App{GOOS: "linux", WSL: true, Output: wslinfo("mirrored")}).contextPlace(t.Context(), at); got != linux {
		t.Errorf("without /proc/net: %q", got)
	}
}
