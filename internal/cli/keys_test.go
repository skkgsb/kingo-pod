package cli

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/fetch"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/logx"
	"github.com/skkgsb/kingo-pod/v2/internal/machine"
	"github.com/skkgsb/kingo-pod/v2/internal/places"
	"github.com/skkgsb/kingo-pod/v2/internal/rightclick"
	"github.com/skkgsb/kingo-pod/v2/internal/serve"
)

const goodKey = "sk-or-v1-0123456789abcdef0123456789abcdef3f9a"

// Anthropic's: one it takes, and one it takes only with a workspace.
const (
	anthropicKey = "sk-ant-api03-0123456789abcdef0123456789abcdefAb12"
	workspaceKey = "sk-ant-api03-ffffffffffffffffffffffffffffffffWs99"
)

// fakeModels is OpenRouter's list of models, as the fake OpenRouter gives
// it (part 7q): models the agents can take, one only for batches, one
// without tools and one too small.
const fakeModels = `{"data":[
{"id":"z-ai/glm-5.3-flash","name":"Z.ai: GLM 5.3 Flash","context_length":1048576,"top_provider":{"context_length":1048576},"supported_parameters":["max_tokens","tools"],"endpoints":["/api/v1/chat/completions","/api/v1/messages","/api/v1/responses"]},
{"id":"openai/gpt-oss-20b","name":"OpenAI: gpt-oss-20b","context_length":131072,"top_provider":{"context_length":131072},"supported_parameters":["tools"],"endpoints":["/api/v1/chat/completions","/api/v1/messages","/api/v1/responses"]},
{"id":"anthropic/claude-sonnet-5.5","name":"Anthropic: Claude Sonnet 5.5","context_length":1000000,"top_provider":{"context_length":1000000},"supported_parameters":["tools"],"endpoints":["/api/v1/chat/completions","/api/v1/messages","/api/v1/responses"]},
{"id":"anthropic/claude-sonnet-5.5:batch","name":"Anthropic: Claude Sonnet 5.5 (batch)","context_length":1000000,"supported_parameters":["tools"],"endpoints":["/api/v1/batches"]},
{"id":"mistralai/pixtral-large-2502","name":"Mistral: Pixtral Large","context_length":131072,"supported_parameters":["max_tokens"],"endpoints":["/api/v1/chat/completions","/api/v1/messages","/api/v1/responses"]},
{"id":"tiny/small-8k","name":"Tiny 8k","context_length":8192,"supported_parameters":["tools"],"endpoints":["/api/v1/chat/completions","/api/v1/messages","/api/v1/responses"]},
{"id":"mid/64k","name":"Mid 64k","context_length":65536,"supported_parameters":["tools"],"endpoints":["/api/v1/chat/completions","/api/v1/messages","/api/v1/responses"]},
{"id":"keeps/everything","name":"Keeps Everything","context_length":200000,"supported_parameters":["tools"],"endpoints":["/api/v1/chat/completions","/api/v1/messages","/api/v1/responses"]}
]}`

// fakeZDR is OpenRouter's list of endpoints without data retention: none
// for keeps/everything.
const fakeZDR = `{"data":[
{"model_id":"z-ai/glm-5.3-flash","safety_retention":false,"supported_parameters":["tools"]},
{"model_id":"openai/gpt-oss-20b","safety_retention":false,"supported_parameters":["tools"]},
{"model_id":"anthropic/claude-sonnet-5.5","safety_retention":false,"supported_parameters":["tools"]},
{"model_id":"keeps/everything","safety_retention":true,"supported_parameters":["tools"]}
]}`

// laptop is one fake laptop: a home folder that lasts across commands,
// and a fake OpenRouter.
type laptop struct {
	t         *testing.T
	places    places.Places
	srv       *httptest.Server
	tls       *httptest.Server // a course's server, with https (tlsServer)
	encrypted bool
	env       map[string]string
	goos      string
	cwd       string
	parent    []string
	exec      []string // argv of the last start of nono
	execEnv   []string
	execDir   string
	during    func() // what the agent does in the session
	exitCode  int    // and how it ends
	opened    string // the folder kingo showed
	browsed   string // the page kp showed in the browser
	commands  [][]string
	refuses   func(command []string) error // a command of the system that fails; nil: none does
	root      bool
	machine   machine.Info
	finder    uint64                                                                 // the room the Finder shows on a Mac; 0: it says none
	restarts  [][]string                                                             // kingo update started another kingo
	terminal  [][]string                                                             // programs run in the terminal (sudo apt-get)
	wsl       bool                                                                   // Linux inside Windows
	output    func(ctx context.Context, name string, args ...string) ([]byte, error) // App.Output; nil: none
	pbs       []string                                                               // the lines of NSServicesStatus kingo wrote (pbsStatus)
	imported  string                                                                 // what kingo gave defaults import for pbs
	needs     []string                                                               // packages the browser lacks (Linux)
	office    []string                                                               // what LibreOffice for the agents lacks
	programs  []string                                                               // programs of the system there are, such as ffmpeg (App.Program)
	brew      string                                                                 // Homebrew's program; "": none
	intel     bool                                                                   // a Mac with an Intel chip, which Homebrew takes no more (App.Homebrew)
	runs      func(command []string) error                                           // what a program in the terminal does; nil: nothing
	podman    apps.Runner                                                            // nil: no Podman on this laptop
	enclave   keys.Enclave                                                           // Touch ID's stand-in (part 7d); nil: the real one
	sockets   string                                                                 // the folder of the sessions' sockets; "": kp's
	models    string                                                                 // OpenRouter's list of models; "": the fake one
	lookup    func()                                                                 // what happens while kp looks up a model
	zdr       string                                                                 // OpenRouter's endpoints without data retention; "": the fake one
	asked     []string                                                               // what kp asked a provider that a course or the student names (KINGO_PROVIDER_URL)
	mu        sync.Mutex                                                             // of asked and status: kp asks a provider's APIs at the same time
	listed    string                                                                 // the list of models of a provider that a course or the student names; "" for the usual one
	offers    map[string]string                                                      // its APIs, by the path of a request, with what the model answers
	status    map[string]int                                                         // its answers that are this error and no more, by the path; -1: none
	team      atomic.Pointer[http.HandlerFunc]                                       // a document search on another computer; nil: none (teamIs)
	address   func(name string) (serve.Certificate, error)                           // the search at its address for other computers
	leads     []netip.Addr                                                           // where a name leads in the DNS
	portStart string                                                                 // App.PortStart
	portFile  string                                                                 // App.PortFile
	form      func(*huh.Form) error                                                  // App.Form; nil: no terminal (answering)
}

func newLaptop(t *testing.T) *laptop {
	home, err := filepath.EvalSymlinks(t.TempDir()) // macOS: /var is a link to /private/var
	if err != nil {
		t.Fatal(err)
	}
	p, err := places.From(home, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	lap := &laptop{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/models" { // OpenRouter's, for anyone: no key in the request
			if r.Header.Get("Authorization") != "" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if l := lap; l.lookup != nil {
				l.lookup()
			}
			fmt.Fprint(w, fakeModels)
			return
		}
		if r.URL.Path == "/api/v1/endpoints/zdr" {
			fmt.Fprint(w, fakeZDR)
			return
		}
		// a provider that a course or the student names, in place of its
		// server (KINGO_PROVIDER_URL): its list of models takes the keys
		// that begin with sk-kt-; and OpenRouter with a key, for a preset
		host, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "/")
		if openRouter := host == "openrouter.ai"; openRouter || strings.HasSuffix(host, ".example.com") {
			lap.mu.Lock()
			lap.asked = append(lap.asked, r.URL.Path)
			status := lap.status[r.URL.Path]
			lap.mu.Unlock()
			if l := lap; l.lookup != nil {
				l.lookup()
			}
			switch c := status; {
			case c < 0:
				panic(http.ErrAbortHandler) // the connection ends
			case c > 0:
				w.WriteHeader(c)
				return
			}
			if key := r.Header.Get("Authorization"); openRouter && key != "Bearer "+goodKey || !openRouter && !strings.HasPrefix(key, "Bearer sk-kt-") {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.Method == http.MethodPost { // an API of it, which wants a model (l.offers)
				body, _ := io.ReadAll(r.Body)
				answer, ok := lap.offers[r.URL.Path]
				switch {
				case !ok:
					w.WriteHeader(http.StatusNotFound)
				case string(body) == "{}":
					w.WriteHeader(http.StatusBadRequest)
				case strings.HasPrefix(answer, "{\"error\""):
					w.WriteHeader(http.StatusBadRequest)
					fmt.Fprint(w, answer)
				default:
					fmt.Fprint(w, answer)
				}
				return
			}
			fmt.Fprint(w, cmp.Or(lap.listed, `{"object":"list","data":[{"id":"glm-5","object":"model"},{"id":"deepseek-chat","object":"model"}]}`))
			return
		}
		if team := lap.team.Load(); team != nil && r.URL.Path == "/search.example.org/folders" { // searchvia_test.go
			(*team)(w, r)
			return
		}
		if r.URL.Path == "/v1/models" { // Anthropic's
			switch {
			case r.Header.Get("anthropic-version") == "":
				w.WriteHeader(http.StatusBadRequest)
			case r.Header.Get("Authorization") == "Bearer "+anthropicKey:
				fmt.Fprint(w, `{"data":[]}`)
			case r.Header.Get("Authorization") == "Bearer "+workspaceKey:
				w.WriteHeader(http.StatusBadRequest)
			default:
				w.WriteHeader(http.StatusUnauthorized)
			}
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+goodKey {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"data":{"usage":2.6,"effective_budget":{"limit_usd":10,"remaining_usd":7.4,"reset_interval":"weekly","spend_usd":2.6}}}`)
	}))
	t.Cleanup(srv.Close)
	// no question to GitHub: nothing answers here (TestStatus… name their own)
	env := map[string]string{"KINGO_UPDATE_FROM": "http://127.0.0.1:1/install.sh", "KINGO_PROVIDER_URL": srv.URL}
	*lap = laptop{t: t, places: p, srv: srv, encrypted: true, env: env, goos: "darwin", cwd: p.Home,
		machine: machine.Info{Kind: "Mac", System: "macOS 27.2.1", Chip: "Apple M3", Cores: 8,
			MemTotal: 16 << 30, MemUsed: 8 << 30, DiskTotal: 500e9, DiskFree: 200e9}}
	return lap
}

// localOnly is a client that reaches this laptop only: no test downloads
// a browser, nor asks GitHub or OpenRouter.
func localOnly(c *http.Client) *http.Client {
	next := c.Transport
	if next == nil {
		next = http.DefaultTransport
	}
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if !onThisLaptop(r.URL.String(), false) && !(r.URL.Scheme == "https" && r.URL.Host == "127.0.0.1:"+r.URL.Port()) {
			return nil, fmt.Errorf("a test may not reach %s", r.URL.Host)
		}
		return next.RoundTrip(r)
	})}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// helper plays the helpers of the system (App.Output): fdesetup says
// FileVault is on, or off (l.encrypted); the others are l.output's.
func (l *laptop) helper(ctx context.Context, name string, args ...string) ([]byte, error) {
	switch {
	case name == "/usr/bin/fdesetup" && l.encrypted:
		return []byte("FileVault is On.\n"), nil
	case name == "/usr/bin/fdesetup":
		return []byte("FileVault is Off.\n"), nil
	case l.output != nil:
		return l.output(ctx, name, args...)
	case name == "/usr/bin/defaults" && slices.Equal(args, []string{"read", "pbs", "NSServicesStatus"}):
		return l.pbsStatus()
	case name == "/usr/bin/defaults" && slices.Equal(args, []string{"export", "pbs", "-"}):
		return []byte(pbsPrefs(append([]string{pbsOther}, l.pbs...))), nil
	}
	return nil, errors.New("exec: " + name + ": not found")
}

// pbsStatus is what defaults read prints of the lines kingo wrote with
// defaults write (l.pbs), or its exit 1 while there are none.
func (l *laptop) pbsStatus() ([]byte, error) {
	var b strings.Builder
	for _, key := range l.pbs {
		fmt.Fprintf(&b, "    %q =     {\n        \"presentation_modes\" =         {\n            ContextMenu = 1;\n        };\n    };\n", key)
	}
	if b.Len() == 0 {
		return nil, exec.Command("false").Run() // defaults: the domain/default pair does not exist
	}
	return []byte("{\n" + b.String() + "}\n"), nil
}

// pbsOther is the line of a Quick Action not kingo's in the preferences of
// pbs.
const pbsOther = "(null) - New Markdown File - runWorkflowAsService"

// pbsPrefs is what defaults export prints of pbs with these lines.
func pbsPrefs(keys []string) string {
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "\t\t<key>%s</key>\n\t\t<dict>\n\t\t\t<key>presentation_modes</key>\n\t\t\t<dict>\n\t\t\t\t<key>ContextMenu</key>\n\t\t\t\t<true/>\n\t\t\t</dict>\n\t\t</dict>\n", k)
	}
	return "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<plist version=\"1.0\">\n<dict>\n\t<key>NSServicesStatus</key>\n\t<dict>\n" + b.String() + "\t</dict>\n</dict>\n</plist>\n"
}

func (l *laptop) run(stdin string, args ...string) result {
	l.t.Helper()
	log, closeLog := logx.Open(l.places.LogFile())
	var out, errb bytes.Buffer
	a := l.newApp(stdin, &out, &errb, log)
	code := a.Run(args)
	closeLog()
	data, _ := os.ReadFile(l.places.LogFile())
	return result{code, out.String(), errb.String(), string(data)}
}

// app is kingo on this laptop, for a test that calls it directly (a menu
// that needs a terminal); what it says goes to out.
func (l *laptop) app() (*App, *bytes.Buffer) {
	log, closeLog := logx.Open(l.places.LogFile())
	l.t.Cleanup(func() { closeLog() })
	var out bytes.Buffer
	return l.newApp("", &out, &out, log), &out
}

func (l *laptop) newApp(stdin string, out, errb *bytes.Buffer, log *slog.Logger) *App {
	a := &App{
		In: strings.NewReader(stdin), Out: out, Err: errb,
		Getenv: func(k string) string { return l.env[k] }, Places: l.places, Log: log,
		HTTP: localOnly(l.client()), OpenRouterURL: l.srv.URL, AnthropicURL: l.srv.URL + "/v1/models", ClaudeTokenURL: l.srv.URL + "/v1/oauth/token",
		ModelsURL: cmp.Or(l.models, l.srv.URL+"/api/v1/models"),
		ZDRURL:    cmp.Or(l.zdr, l.srv.URL+"/api/v1/endpoints/zdr"),
		Now:       func() time.Time { return time.Date(2027, 3, 2, 11, 40, 0, 0, time.Local) },
		GOOS:      l.goos,
		WSL:       l.wsl,
		Cwd:       func() (string, error) { return l.cwd, nil },
		Environ:   func() []string { return l.parent },
		Spawn: func(dir, path string, argv, env []string) (int, error) {
			l.exec, l.execEnv, l.execDir = argv, env, dir
			if l.during != nil {
				l.during()
			}
			return l.exitCode, nil
		},
		Open:   func(dir string) error { l.opened = dir; return nil },
		Browse: func(url string) error { l.browsed = url; return nil },
		Root:   func() bool { return l.root },
		Command: func(name string, args ...string) error {
			l.commands = append(l.commands, append([]string{name}, args...))
			if l.refuses != nil {
				if err := l.refuses(l.commands[len(l.commands)-1]); err != nil {
					return err
				}
			}
			if name == "/usr/bin/defaults" && len(args) == 3 && args[0] == "import" && args[1] == "pbs" {
				data, err := os.ReadFile(args[2])
				if err != nil {
					return err
				}
				l.imported, l.pbs = string(data), nil
			}
			if name == "/usr/bin/defaults" && len(args) > len(pbsWrite) && slices.Equal(args[:len(pbsWrite)], pbsWrite) {
				for i := len(pbsWrite); i+1 < len(args); i += 2 {
					if args[i+1] == rightclick.Status {
						l.pbs = append(l.pbs, args[i])
					}
				}
			}
			return nil
		},
		Output: l.helper,
		WinDir: "/mnt/c/Windows", // never the host's
		Restart: func(path string, argv []string) error {
			l.restarts = append(l.restarts, append([]string{path}, argv...))
			return nil
		},
		Laptop:     func(context.Context) machine.Info { return l.machine },
		FinderFree: func(context.Context) (uint64, bool) { return l.finder, l.finder > 0 },
		Terminal: func(name string, args ...string) error {
			l.terminal = append(l.terminal, append([]string{name}, args...))
			if l.runs != nil {
				return l.runs(append([]string{name}, args...))
			}
			return nil
		},
		BrowserNeeds:     func(context.Context, string) []string { return l.needs },
		LibreOfficeNeeds: func(context.Context, string) []string { return l.office },
		Program: func(_, name, _ string) string {
			if !slices.Contains(l.programs, name) {
				return ""
			}
			return "/usr/bin/" + name
		},
		Brew:       func() string { return l.brew },
		HasApt:     func() bool { return true },
		Homebrew:   l.homebrew,
		Podman:     l.podman,
		FindPodman: func() (string, error) { return "", apps.ErrNoPodman },
		Enclave:    l.enclave,
		KeyPeer:    func(int) error { return nil }, // the test asks from its own process
		KeySockets: l.sockets,
		AskAddress: func(_ context.Context, name string) (serve.Certificate, error) { return l.address(name) },
		LookUp:     func(context.Context, string) ([]netip.Addr, error) { return l.leads, nil },
		PortStart:  l.portStart,
		PortFile:   l.portFile,
		Form:       l.form,
	}
	a.DiskEncrypted = a.diskCheck()
	return a
}

// Without a course, kp proposes a key of one's own, which can take another
// model; once kp installed a course, the course key (Frank, 11 Dec 2026).
func TestKeysWithoutKeys(t *testing.T) {
	l := newLaptop(t)
	r := l.run("", "keys")
	if r.code != 0 || !strings.Contains(r.out, `You have no keys yet. Add one: kp keys add "my own OpenRouter key"`) {
		t.Errorf("%d %q %q", r.code, r.out, r.err)
	}
	installListed(t, l, "ai-mba-2027")
	if r := l.run("", "keys"); r.code != 0 || !strings.Contains(r.out, `You have no keys yet. Add one: kp keys add "OpenRouter ai-mba-2027 key"`) {
		t.Errorf("with a course: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "help"); !strings.Contains(r.out, "kp keys") {
		t.Errorf("help lacks kp keys:\n%s", r.out)
	}
}

func TestKeysAddGetCheckRemove(t *testing.T) {
	l := newLaptop(t)
	l.encrypted = false
	r := l.run(goodKey+"\n", "keys", "add", "course key")
	if r.code != 0 {
		t.Fatalf("add: %d %q %q", r.code, r.out, r.err)
	}
	for _, want := range []string{`✓ kingo-pod saved your OpenRouter key "course key" (sk-or-v1-…3f9a).`, "$7.40 of $10 left this week", "Your disk is not encrypted"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("add output lacks %q:\n%s", want, r.out)
		}
	}
	fi, err := os.Stat(l.places.KeysFile())
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("keys.toml: %v %v", fi, err)
	}

	r = l.run("", "keys", "get", "course-key")
	if r.code != 0 || r.out != goodKey {
		t.Errorf("get: %d %q", r.code, r.out)
	}
	if r := l.run("", "keys", "get", "nope"); r.code != 1 {
		t.Errorf("get nope: %d", r.code)
	}

	r = l.run("", "keys")
	if !strings.Contains(r.out, "course key") || !strings.Contains(r.out, "sk-or-v1-…3f9a") || !strings.Contains(r.out, "checked today 11:40") {
		t.Errorf("list:\n%s", r.out)
	}
	if strings.Contains(r.out, goodKey) {
		t.Errorf("list shows the key:\n%s", r.out)
	}

	r = l.run("", "keys", "check")
	if r.code != 0 || !strings.Contains(r.out, `✓ Your key "course key" has $7.40 of $10 left this week.`) {
		t.Errorf("check: %d %q %q", r.code, r.out, r.err)
	}

	r = l.run("", "keys", "remove", "course key")
	if r.code != 1 || !strings.Contains(r.err, "--yes") {
		t.Errorf("remove without --yes: %d %q", r.code, r.err)
	}
	r = l.run("", "keys", "remove", "course key", "--yes")
	if r.code != 0 || !strings.Contains(r.out, `✓ kingo-pod removed your key "course key".`) {
		t.Errorf("remove: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "keys"); !strings.Contains(r.out, "You have no keys yet") {
		t.Errorf("after remove:\n%s", r.out)
	}

	log, _ := os.ReadFile(l.places.LogFile())
	if strings.Contains(string(log), goodKey) {
		t.Errorf("log holds the key:\n%s", log)
	}
}

func TestKeysAddRejectedKey(t *testing.T) {
	l := newLaptop(t)
	r := l.run("sk-or-v1-wrongwrongwrongwrong\n", "keys", "add", "course key")
	if r.code != 1 || !strings.Contains(r.err, "OpenRouter does not accept this key") {
		t.Errorf("%d %q %q", r.code, r.out, r.err)
	}
	if _, err := os.Stat(l.places.KeysFile()); err == nil {
		t.Error("a rejected key was saved")
	}
}

func TestKeysAddTwice(t *testing.T) {
	l := newLaptop(t)
	l.run(goodKey+"\n", "keys", "add", "course key")
	r := l.run(goodKey+"\n", "keys", "add", "Course Key")
	if r.code != 1 || !strings.Contains(r.err, "--replace") {
		t.Errorf("second add: %d %q", r.code, r.err)
	}
	r = l.run(goodKey+"\n", "keys", "add", "Course Key", "--replace")
	if r.code != 0 {
		t.Errorf("replace: %d %q", r.code, r.err)
	}
	if r := l.run("", "keys"); strings.Count(r.out, "openrouter") != 1 || !strings.Contains(r.out, "Course Key") {
		t.Errorf("after replace:\n%s", r.out)
	}
}

func TestKeysAddOffline(t *testing.T) {
	l := newLaptop(t)
	l.srv.Close()
	r := l.run(goodKey+"\n", "keys", "add", "course key")
	if r.code != 0 || !strings.Contains(r.out, "could not reach OpenRouter") {
		t.Errorf("%d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "keys"); !strings.Contains(r.out, "not checked yet") {
		t.Errorf("list:\n%s", r.out)
	}
}

func TestKeysBadInput(t *testing.T) {
	l := newLaptop(t)
	if r := l.run("", "keys", "add", "a/b"); r.code != 2 {
		t.Errorf("bad name: %d %q", r.code, r.err)
	}
	if r := l.run("", "keys", "add", "course key"); r.code != 1 || !strings.Contains(r.err, "no key") {
		t.Errorf("empty input: %d %q", r.code, r.err)
	}
	if r := l.run("", "keys", "add"); r.code != 2 {
		t.Errorf("no name: %d %q", r.code, r.err)
	}
}

func TestTestURL(t *testing.T) {
	for v, want := range map[string]string{
		"":                           "https://openrouter.ai/api/v1/key",
		"http://127.0.0.1:8080/key":  "http://127.0.0.1:8080/key",
		"https://evil.example/steal": "https://openrouter.ai/api/v1/key",
		// as the HTTP client reads them, these go to example.com
		"http://127.0.0.1:1@example.com/key":   "https://openrouter.ai/api/v1/key",
		"http://127.0.0.1:@example.com/key":    "https://openrouter.ai/api/v1/key",
		"http://127.0.0.1:80.example.com/key":  "https://openrouter.ai/api/v1/key",
		"http://127.0.0.1:8080\\@example.com/": "https://openrouter.ai/api/v1/key",
		"file:///tmp/key":                      "https://openrouter.ai/api/v1/key",
	} {
		if got := testURL(func(string) string { return v }, "KINGO_OPENROUTER_URL", keys.OpenRouterURL); got != want {
			t.Errorf("%q: got %q", v, got)
		}
	}
}

func TestWhen(t *testing.T) {
	now := time.Date(2027, 3, 2, 11, 40, 0, 0, time.Local)
	for at, want := range map[time.Time]string{
		now.Add(-time.Hour):      "today 10:40",
		now.Add(-20 * time.Hour): "yesterday 15:40",
		now.AddDate(0, 0, -5):    "25 Feb",
		now.AddDate(-1, 0, 0):    "2 Mar 2026",
	} {
		if got := when(at, now); got != want {
			t.Errorf("when(%v) = %q, want %q", at, got, want)
		}
	}
}

// A course key is the course's OpenRouter key: kp keeps no other kind
// under its name, and says so before the paste when the kind is given.
func TestCourseKeyOnlyOpenRouter(t *testing.T) {
	l := newLaptop(t)
	r := l.run(anthropicKey+"\n", "keys", "add", "OpenRouter course key")
	if r.code != 1 || !strings.Contains(r.err, `the name "OpenRouter course key" is for the OpenRouter key of your course, and this key is for Anthropic. Nothing changed. Give it a name of its own: kp keys add "anthropic key"`) {
		t.Errorf("pasted: %d %q", r.code, r.err)
	}
	r = l.run("", "keys", "add", "course key", "--kind", "naver")
	if r.code != 1 || !strings.Contains(r.err, `this key is for naver. Nothing changed. Give it a name of its own: kp keys add "naver key"`) {
		t.Errorf("given: %d %q", r.code, r.err)
	}
	if _, err := os.Stat(l.places.KeysFile()); err == nil {
		t.Error("kp kept a key")
	}
	// an Anthropic key that has the name from before keeps it, and can be
	// replaced
	f := &keys.File{}
	f.Put(keys.Key{Name: "course key", Kind: "anthropic", Value: strings.Replace(anthropicKey, "Ab12", "Cd34", 1)})
	if err := f.Save(l.places.KeysFile()); err != nil {
		t.Fatal(err)
	}
	if r = l.run(anthropicKey+"\n", "keys", "add", "course key", "--replace"); r.code != 0 {
		t.Errorf("replace: %d %q", r.code, r.err)
	}
	if f, err := keys.Load(l.places.KeysFile()); err != nil || len(f.Keys) != 1 || f.Keys[0].Kind != "anthropic" || f.Keys[0].Value != anthropicKey {
		t.Errorf("after the replace: %v %+v", err, f)
	}
	// with --kind for another kind, kp refuses before the paste
	r = l.run("", "keys", "add", "course key", "--kind", "naver", "--replace")
	if r.code != 1 || !strings.Contains(r.err, `this key is for naver. Nothing changed. Give it a name of its own: kp keys add "naver key"`) {
		t.Errorf("another kind: %d %q", r.code, r.err)
	}
}

// Without a terminal, kp projects new names all the keys it could take, and
// a line to paste with an OpenRouter key as the example.
func TestPickKeyWithoutTerminal(t *testing.T) {
	l := newLaptop(t)
	for _, k := range []struct{ value, name string }{{anthropicKey, "claude"}, {goodKey, "a"}, {goodKey, "b"}} {
		if r := l.run(k.value+"\n", "keys", "add", k.name); r.code != 0 {
			t.Fatalf("%s: %d %q", k.name, r.code, r.err)
		}
	}
	r := l.run("", "projects", "new", "~/projects/thesis")
	if r.code != 1 || !strings.Contains(r.err, `you have 3 keys for the model, "claude", "a" and "b". Say which one thesis should use: kp projects new ~/projects/thesis --key "a"`) {
		t.Errorf("%d %q", r.code, r.err)
	}
}

// Keys of any kind: OpenRouter's and Anthropic's kingo tells by their
// beginning and checks; any other it keeps as given, once told its kind.
func TestKeysOfAnyKind(t *testing.T) {
	l := newLaptop(t)
	r := l.run(anthropicKey+"\n", "keys", "add", "claude")
	if r.code != 0 || !strings.Contains(r.out, "✓ kingo-pod saved your Anthropic key \"claude\" (sk-ant-…Ab12).\n  Anthropic accepts it.\n  Anthropic keeps what your agent sends with this key for up to 30 days.\n") {
		t.Fatalf("anthropic: %d %s %s", r.code, r.out, r.err)
	}
	r = l.run("naver-0123456789abcdef\n", "keys", "add", "naver")
	if r.code != 1 || !strings.Contains(r.err, `kingo-pod cannot tell what this key is for. Say it: kp keys add "naver" --kind <what>, for example --kind naver`) {
		t.Errorf("unknown: %d %s", r.code, r.err)
	}
	r = l.run("naver-0123456789abcdef\n", "keys", "add", "naver", "--kind", "naver")
	if r.code != 0 || !strings.Contains(r.out, "✓ kingo-pod saved your naver key \"naver\" (naver-…cdef).\n  kingo-pod cannot ask naver whether the key works. It keeps the key as you gave it.\n") || strings.Contains(r.out, "30 days") {
		t.Errorf("naver: %d %s %s", r.code, r.out, r.err)
	}
	r = l.run(workspaceKey+"\n", "keys", "add", "work")
	if r.code != 0 || !strings.Contains(r.out, "! Anthropic wants the workspace of this key in each request.") {
		t.Errorf("workspace: %d %s %s", r.code, r.out, r.err)
	}

	for _, c := range []struct {
		stdin string
		args  []string
		want  string
	}{
		{"sk-ant-api03-0000000000000000000000000000000000\n", []string{"bad"}, "Anthropic does not accept this key. Nothing changed. Copy all of the key and try again"},
		{goodKey + "\n", []string{"x", "--kind", "anthropic"}, "this looks like a key for OpenRouter, not for Anthropic. Nothing changed"},
		{"sk-ant-oat01-0123456789abcdef\n", []string{"x"}, "this is the token of a Claude login, not an API key. To use your Claude subscription, start Claude Code with kp claude --login"},
		{"sk-or-v1-0123 4567\n", []string{"x"}, "a key is one word of letters, digits and signs"},
		{goodKey + "\n", []string{"claude", "--replace"}, `your key "claude" is for Anthropic, and this one is for OpenRouter. Nothing changed. Give the new key a name of its own: kp keys add "my own OpenRouter key"`},
		{goodKey + "\n", []string{"x", "--kind", "Open AI"}, `"Open AI" cannot name a kind of key`},
	} {
		r := l.run(c.stdin, append([]string{"keys", "add"}, c.args...)...)
		if r.code == 0 || !strings.Contains(r.err, c.want) {
			t.Errorf("%v: %d %s", c.args, r.code, r.err)
		}
	}

	r = l.run("", "keys")
	for _, want := range []string{
		"claude         anthropic · sk-ant-…Ab12 · Anthropic accepts it (checked today 11:40)",
		"naver          naver · naver-…cdef · kingo-pod does not check this kind",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("list lacks %q:\n%s", want, r.out)
		}
	}
	r = l.run("", "keys", "check")
	for _, want := range []string{
		"✓ Anthropic accepts your key \"claude\".",
		"· kingo-pod cannot ask naver whether your key \"naver\" works.",
		"✗ kingo-pod found a problem with your key \"work\". Anthropic wants the workspace of this key in each request.",
	} {
		if !strings.Contains(r.out, want) {
			t.Errorf("check lacks %q:\n%s", want, r.out)
		}
	}
	if r = l.run("", "keys", "get", "naver"); r.out != "naver-0123456789abcdef" {
		t.Errorf("get: %q", r.out)
	}
}

// homebrew is the download of Homebrew's package: a small file.
func (l *laptop) homebrew() (fetch.Item, error) {
	if l.intel {
		return fetch.Item{}, errors.New("no Homebrew for darwin-amd64")
	}
	f := filepath.Join(l.places.Home, "..", "Homebrew.pkg")
	if err := os.WriteFile(f, []byte("Homebrew's package"), 0o644); err != nil {
		return fetch.Item{}, err
	}
	return fetch.Item{Name: "homebrew", Version: "7.0.0", URL: "file://" + filepath.Clean(f), SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("Homebrew's package")))}, nil
}

// client reaches the fake OpenRouter, and a course's server with https
// when the test has one: its client trusts that server's certificate.
func (l *laptop) client() *http.Client {
	if l.tls != nil {
		return l.tls.Client()
	}
	return l.srv.Client()
}

// kp keys add checks the disk while it checks the key: the student waits
// once (code review of 7p).
func TestKeysAddChecksDiskAlongside(t *testing.T) {
	l := newLaptop(t)
	a, out := l.app()
	a.In = strings.NewReader(goodKey + "\n")
	diskAsked, keyAsked := make(chan struct{}), make(chan struct{})
	a.DiskEncrypted = func(context.Context) diskState {
		close(diskAsked)
		select {
		case <-keyAsked:
		case <-time.After(5 * time.Second):
			t.Error("the disk's check waited for nothing")
		}
		return diskState{known: true, problem: notEncrypted, advice: "Turn it on."}
	}
	next, keyOnce := l.client().Transport, sync.OnceFunc(func() { close(keyAsked) })
	a.HTTP = localOnly(&http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		select {
		case <-diskAsked:
		case <-time.After(2 * time.Second):
			t.Error("the key's check came before the disk's")
		}
		keyOnce()
		return next.RoundTrip(r)
	})})
	if code := a.Run([]string{"keys", "add", "course key"}); code != 0 || !strings.Contains(out.String(), "It has $7.40") || !strings.Contains(out.String(), "! Your disk is not encrypted.") {
		t.Errorf("%d %s", code, out.String())
	}
}
