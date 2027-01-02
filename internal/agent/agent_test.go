package agent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/places"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
	"github.com/skkgsb/kingo-pod/v2/internal/shell"
	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
	"github.com/skkgsb/kingo-pod/v2/internal/tools"
)

// The agent can write in its own folder and in the project. A link it put
// where kingo makes folders and links does not lead kingo out.
func TestPrepareReplacesLinks(t *testing.T) {
	h, outside := t.TempDir(), t.TempDir()
	project := filepath.Join(h, "practice")
	cfg := filepath.Join(h, "agents", "claude", "abcdefghij")
	os.MkdirAll(filepath.Join(project, "ai-sessions"), 0o755)
	os.MkdirAll(cfg, 0o700)
	os.Symlink(outside, filepath.Join(cfg, "projects"))
	os.Symlink(outside, filepath.Join(project, "ai-sessions", "claude"))
	sessions := filepath.Join(project, "ai-sessions", "claude")
	p := Plan{
		Dir: project, ProfilesDir: filepath.Join(h, "state"),
		Dirs:    []string{cfg, sessions, filepath.Join(cfg, "projects")},
		Files:   map[string][]byte{filepath.Join(cfg, "kingo-settings.json"): []byte("{}\n")},
		Links:   map[string]string{filepath.Join(cfg, "projects", "abcdefghij"): sessions},
		Profile: sandbox.Spec{Name: "kingo-claude-x", Agent: "claude", ConfigDir: cfg},
	}
	if err := p.Prepare(); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("kingo-pod made something outside: %v", left)
	}
	if target, err := os.Readlink(filepath.Join(cfg, "projects", "abcdefghij")); err != nil || target != sessions {
		t.Errorf("link %q %v", target, err)
	}
	if fi, err := os.Lstat(sessions); err != nil || !fi.IsDir() {
		t.Errorf("sessions: %v %v", fi, err)
	}
	// a link anywhere else: refused
	p.Links = map[string]string{filepath.Join(h, "elsewhere"): sessions}
	if err := p.Prepare(); err == nil {
		t.Error("a link outside the project and the agent's folder: no error")
	}
}

// Every agent kp starts speaks an API of the provider table: else Build
// would give it no key at all.
func TestEveryAgentHasAnAPI(t *testing.T) {
	for _, s := range shortcut.All {
		if provider.AgentAPI(s.Agent) == "" {
			t.Errorf("%s: no API", s.Agent)
		}
	}
}

// An Anthropic key reaches Claude Code only; a kind kingo cannot route
// reaches no agent.
func TestBuildRefusesProviders(t *testing.T) {
	e := Env{ServerPort: 4096}
	gpt := keys.Model{ID: "openai/gpt-oss-20b", Context: 131072}
	for _, r := range []Request{
		{Agent: "opencode", KeyID: "claude", Provider: provider.Anthropic, ID: "abcdefghij"},
		{Agent: "claude", KeyID: "naver", Provider: provider.Provider{Kind: "naver"}, ID: "abcdefghij"},
		// a model of OpenRouter only with an OpenRouter key, and only one
		// whose ID goes into JSON and the environment as it is (part 7q)
		{Agent: "claude", KeyID: "claude", Provider: provider.Anthropic, ID: "abcdefghij", Model: gpt},
		{Agent: "claude", Login: true, ID: "abcdefghij", Model: gpt},
		{Agent: "claude", KeyID: "or", Provider: provider.OpenRouter, ID: "abcdefghij", Model: keys.Model{ID: "openai/gpt\"oss", Context: 131072}},
		{Agent: "opencode", KeyID: "or", Provider: provider.OpenRouter, ID: "abcdefghij", Model: keys.Model{ID: "{env:HOME}/x", Context: 131072}},
		{Agent: "claude", KeyID: "or", Provider: provider.OpenRouter, ID: "abcdefghij", Model: keys.Model{ID: "openai/gpt-oss-20b", Context: 8192}},
	} {
		if _, err := Build(r, e); err == nil {
			t.Errorf("%+v: no error", r)
		}
	}
}

// The apps' MCP servers reach both agents by the name of the variable that
// holds the token, never by the token (plan of step 6, part 6f).
func TestMCPOfTheApps(t *testing.T) {
	h := t.TempDir()
	e := Env{ServerPort: 4096, Places: places.Places{Home: h, Share: filepath.Join(h, "share"), Cache: filepath.Join(h, "cache"), State: filepath.Join(h, "state")},
		Apps: &Apps{Env: map[string]string{"JUPYTER_TOKEN": "secret-token"}, Ports: []int{10916},
			MCP: map[string]MCP{"jupyter": {URL: "http://127.0.0.1:10916/mcp", TokenVar: "JUPYTER_TOKEN"}}}}
	for _, agent := range []string{"claude", "opencode"} {
		p, err := Build(Request{Agent: agent, KeyID: "openrouter", Provider: provider.OpenRouter, ID: "abcdefghij", Dir: filepath.Join(h, "practice")}, e)
		if err != nil {
			t.Fatal(err)
		}
		var file string
		for path, data := range p.Files {
			if strings.HasSuffix(path, "kingo-mcp.json") || strings.HasSuffix(path, "opencode.json") {
				file = string(data)
			}
		}
		want := map[string]string{"claude": `"Authorization": "Bearer ${JUPYTER_TOKEN}"`, "opencode": `"Authorization": "Bearer {env:JUPYTER_TOKEN}"`}[agent]
		if !strings.Contains(file, want) || !strings.Contains(file, "http://127.0.0.1:10916/mcp") || strings.Contains(file, "secret-token") {
			t.Errorf("%s: %s", agent, file)
		}
		if agent == "claude" && !slices.Contains(p.Argv, "--mcp-config") {
			t.Errorf("claude: %v", p.Argv)
		}
		if agent == "opencode" && !strings.Contains(file, `"oauth": false`) {
			t.Errorf("opencode: %s", file)
		}
	}
	// no app with MCP: no file, no flag
	e.Apps.MCP = nil
	p, err := Build(Request{Agent: "claude", KeyID: "openrouter", Provider: provider.OpenRouter, ID: "abcdefghij", Dir: filepath.Join(h, "practice")}, e)
	if err != nil || slices.Contains(p.Argv, "--mcp-config") {
		t.Errorf("without MCP: %v %v", err, p.Argv)
	}
}

// OpenCode runs each command itself, also in the open laptop: its helper
// program for that listens on a Unix socket, which the sandbox closes in
// every mode. The path holds no program and cannot, and a student's own
// helper does not come back.
func TestOpenCodeWithoutItsHelper(t *testing.T) {
	e := testEnv(t)
	e.ServerPort, e.Parent = 4096, []string{"OPENCODE_PTY_BIN=/opt/opencode-pty"}
	for _, yolo := range []bool{false, true} {
		p, err := Build(Request{Agent: "opencode", KeyID: "openrouter", Provider: provider.OpenRouter, ID: "abcdefghij", Dir: filepath.Join(e.Places.Home, "practice"), Yolo: yolo}, e)
		if err != nil {
			t.Fatal(err)
		}
		helper := shell.Getenv(p.Env, "OPENCODE_PTY_BIN")
		if fi, err := os.Stat(filepath.Dir(helper)); err != nil || fi.IsDir() || !slices.Contains(p.Profile.Vars, "OPENCODE_PTY_BIN") {
			t.Errorf("yolo %v: %q, %v, %v", yolo, helper, err, p.Profile.Vars)
		}
		if n := strings.Count(strings.Join(p.Env, "\n"), "OPENCODE_PTY_BIN="); n != 1 {
			t.Errorf("yolo %v: the variable is there %d times", yolo, n)
		}
	}
}

// A project with a browser: both agents start browser-mcp themselves, as a
// server of their own inside the sandbox; its tools go without asking, the
// one that runs code asks; the start note names the dev server's port.
// Without Env.BrowserMCP nothing of it; an app's MCP server by the
// browser's name is refused (part 7c).
func TestTheProjectsBrowser(t *testing.T) {
	h := t.TempDir()
	server := tools.MCPCommand(filepath.Join(h, "programs", "tools", "abc"))
	e := Env{ServerPort: 4096, DevPort: 5173, BrowserMCP: server, Places: places.Places{Home: h, Share: filepath.Join(h, "share"), Cache: filepath.Join(h, "cache"), State: filepath.Join(h, "state")}}
	build := func(agent string, yolo bool, e Env) (mcp, settings string, p Plan) {
		t.Helper()
		p, err := Build(Request{Agent: agent, KeyID: "openrouter", Provider: provider.OpenRouter, ID: "abcdefghij", Dir: filepath.Join(h, "practice"), Yolo: yolo}, e)
		if err != nil {
			t.Fatal(err)
		}
		for path, data := range p.Files {
			if strings.HasSuffix(path, "kingo-mcp.json") || strings.HasSuffix(path, "opencode.json") {
				mcp = string(data)
			}
			if strings.HasSuffix(path, "kingo-settings.json") || strings.HasSuffix(path, "opencode.json") {
				settings = string(data)
			}
		}
		return mcp, settings, p
	}
	noteOf := func(p Plan) string {
		all := strings.Join(p.Argv, " ")
		for _, data := range p.Files {
			all += string(data)
		}
		return all
	}

	mcp, settings, p := build("claude", false, e)
	if !strings.Contains(mcp, `"type": "stdio"`) || !strings.Contains(mcp, `"command": "`+server+`"`) || !slices.Contains(p.Argv, "--mcp-config") {
		t.Errorf("claude, the server: %s %v", mcp, p.Argv)
	}
	if !strings.Contains(settings, `"mcp__browser"`) || !strings.Contains(settings, `"mcp__browser__browser_run_code_unsafe"`) {
		t.Errorf("claude, the rules: %s", settings)
	}
	if note := noteOf(p); !strings.Contains(note, "This project gives you a browser") || !strings.Contains(note, "port 5173 (http://localhost:5173/)") ||
		strings.Contains(note, "$KINGO_DEV_PORT") || strings.Contains(note, "With the open laptop") {
		t.Errorf("claude, the start note: %v", p.Argv)
	}

	mcp, _, p = build("opencode", false, e)
	if !strings.Contains(mcp, `"type": "local"`) || !strings.Contains(mcp, server) || !strings.Contains(mcp, `"codemode": false`) ||
		!strings.Contains(mcp, `"action": "browser_browser_run_code_unsafe"`) || !strings.Contains(noteOf(p), "This project gives you a browser") {
		t.Errorf("opencode: %s", mcp)
	}

	// with y: the note says that this laptop's pages open
	if _, _, p := build("claude", true, e); !strings.Contains(noteOf(p), "With the open laptop, its pages of this laptop open too") {
		t.Errorf("claude y: %v", p.Argv)
	}

	// no browser this start: none of it, and Claude Code's file of servers empty
	e2 := e
	e2.BrowserMCP = ""
	for _, agent := range []string{"claude", "opencode"} {
		mcp, settings, p := build(agent, false, e2)
		if strings.Contains(mcp+settings, "browser-mcp") || strings.Contains(settings, "mcp__browser") || strings.Contains(mcp, "browser_browser") ||
			strings.Contains(noteOf(p), "gives you a browser") {
			t.Errorf("%s without the browser: %s %s", agent, mcp, settings)
		}
		if agent == "claude" && (slices.Contains(p.Argv, "--mcp-config") || !strings.Contains(mcp, `"mcpServers": {}`)) {
			t.Errorf("claude without servers: %v %s", p.Argv, mcp)
		}
	}

	// an app's MCP server named as the browser: refused, not merged
	e3 := e
	e3.Apps = &Apps{MCP: map[string]MCP{tools.MCPServer: {URL: "http://127.0.0.1:1/mcp", TokenVar: "T"}}}
	if _, err := Build(Request{Agent: "claude", KeyID: "openrouter", Provider: provider.OpenRouter, ID: "abcdefghij", Dir: filepath.Join(h, "practice")}, e3); err == nil {
		t.Error("an app's MCP server by the browser's name: no error")
	}
}

// uv, pnpm and npm keep what saves space in one folder for every project,
// the rest in a folder of the project; never in the student's own; npm
// and pnpm read an empty file for logins; pnpm's locks go where the
// sandbox may read them (part T): under Linux, where /tmp is not.
func TestPackagesFolders(t *testing.T) {
	e := testEnv(t)
	e.GOOS, e.Tools = "linux", filepath.Join(e.Places.Share, "programs", "tools", "abc")
	for _, agent := range []string{"claude", "opencode", "codex"} {
		e.ServerPort = 4096
		p, err := Build(Request{Agent: agent, KeyID: "course-key", Provider: provider.OpenRouter, ID: "abcdefghij", Dir: filepath.Join(e.Places.Home, "practice")}, e)
		if err != nil {
			t.Fatal(err)
		}
		shared := filepath.Join(e.Places.Cache, "packages")
		own := e.Places.AgentPackages("abcdefghij")
		for k, want := range map[string]string{
			"UV_CACHE_DIR": shared + "/uv-cache", "UV_PYTHON_INSTALL_DIR": shared + "/uv-python", "PNPM_CONFIG_STORE_DIR": shared + "/pnpm-store",
			"UV_TOOL_DIR": own + "/uv-tools", "UV_TOOL_BIN_DIR": own + "/bin", "PNPM_HOME": own + "/pnpm", "PNPM_CONFIG_HOME": own + "/pnpm-config",
			"PNPM_CONFIG_CACHE_DIR": shared + "/pnpm-cache", "npm_config_cache": own + "/npm-cache",
			"npm_config_userconfig": e.Tools + "/npmrc", "PNPM_CONFIG_NPMRC_AUTH_FILE": e.Tools + "/npmrc",
		} {
			if !slices.Contains(p.Env, k+"="+want) || !slices.Contains(p.Profile.Vars, k) {
				t.Errorf("%s: %s is not %s", agent, k, want)
			}
			if !strings.HasSuffix(k, "_FILE") && k != "npm_config_userconfig" && !slices.Contains(p.Dirs, want) {
				t.Errorf("%s: kp does not make %s", agent, want)
			}
		}
		if !slices.Contains(p.Profile.Writable, shared) || !slices.Contains(p.Profile.Writable, own) {
			t.Errorf("%s: writable %v", agent, p.Profile.Writable)
		}
		if !slices.Contains(p.Argv, "XDG_RUNTIME_DIR="+shared+"/pnpm-locks") || slices.ContainsFunc(p.Env, func(kv string) bool { return strings.HasPrefix(kv, "XDG_RUNTIME_DIR=") }) {
			t.Errorf("%s: pnpm's locks: %v", agent, p.Argv)
		}
		if env := strings.Join(p.Env, "\n"); strings.Contains(env, e.Places.Home+"/.cache/uv") || strings.Contains(env, "Library/pnpm") {
			t.Errorf("%s: the student's own folders:\n%s", agent, env)
		}
	}
}

// On a Mac pnpm's locks stay in /tmp, which the sandbox reads there:
// XDG_RUNTIME_DIR stays the student's (part T, code review).
func TestPackagesLocksOnAMac(t *testing.T) {
	e := testEnv(t)
	p, err := Build(Request{Agent: "claude", KeyID: "course-key", Provider: provider.OpenRouter, ID: "abcdefghij", Dir: filepath.Join(e.Places.Home, "practice")}, e)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(p.Argv, func(a string) bool { return strings.HasPrefix(a, "XDG_RUNTIME_DIR=") }) {
		t.Errorf("argv: %v", p.Argv)
	}
}

// A link or a file that one project's agent put into the shared folder:
// Prepare makes a real folder in place of the link, and names the file,
// without following either (part T, code review).
func TestPrepareSharedFolders(t *testing.T) {
	h, outside := t.TempDir(), t.TempDir()
	shared := filepath.Join(h, "cache", "packages")
	os.MkdirAll(shared, 0o700)
	os.Symlink(outside, filepath.Join(shared, "uv-cache"))
	p := Plan{
		Dir: filepath.Join(h, "practice"), ProfilesDir: filepath.Join(h, "state"),
		Dirs:    []string{filepath.Join(shared, "uv-cache", "x"), filepath.Join(shared, "pnpm-store")},
		Profile: sandbox.Spec{Name: "kingo-claude-x", Agent: "claude", ConfigDir: filepath.Join(h, "agents", "claude", "abcdefghij"), Writable: []string{shared}},
	}
	os.MkdirAll(p.Dir, 0o755)
	if err := p.Prepare(); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(filepath.Join(shared, "uv-cache")); err != nil || !fi.IsDir() {
		t.Errorf("uv-cache: %v %v", fi, err)
	}
	if left, _ := os.ReadDir(outside); len(left) != 0 {
		t.Errorf("kingo-pod made something outside: %v", left)
	}
	os.RemoveAll(filepath.Join(shared, "pnpm-store"))
	os.WriteFile(filepath.Join(shared, "pnpm-store"), nil, 0o644)
	if err := p.Prepare(); err == nil || !strings.Contains(err.Error(), "pnpm-store is a file") {
		t.Errorf("a file for a folder: %v", err)
	}
}
