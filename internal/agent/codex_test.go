package agent

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/places"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
	"github.com/skkgsb/kingo-pod/v2/internal/tools"
)

// codexPlan builds kpx (or kpxy) for a project with a briefing, notes and a
// link in its briefing that leads out, and returns the plan, Codex's
// config.toml as kingo wrote it, and CODEX_HOME/AGENTS.md.
func codexPlan(t *testing.T, yolo bool, e Env) (Plan, map[string]any, string) {
	t.Helper()
	h := e.Places.Home
	dir := filepath.Join(h, "practice")
	os.MkdirAll(filepath.Join(dir, "ai-briefing", "team"), 0o755)
	os.MkdirAll(filepath.Join(dir, "ai-memory"), 0o755)
	os.WriteFile(filepath.Join(dir, "ai-briefing", "team", "rules.md"), []byte("The team's rule: BRIEFING-MARK\n"), 0o644)
	os.WriteFile(filepath.Join(dir, project.NotesFile), []byte("We stopped at NOTES-MARK\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# This project\n\nAGENTS-MARK\n"), 0o644)
	os.WriteFile(filepath.Join(h, "secret.md"), []byte("OUTSIDE-SECRET\n"), 0o600)
	os.Symlink(filepath.Join(h, "secret.md"), filepath.Join(dir, "ai-briefing", "team", "leak.md"))
	p, err := Build(Request{Agent: "codex", Yolo: yolo, KeyID: "course-key", Provider: provider.OpenRouter, ID: "abcdefghij", Dir: dir,
		Read: []string{filepath.Join(h, "read")}}, e)
	if err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(e.Places.Share, "agents", "codex", "abcdefghij")
	var conf map[string]any
	if err := toml.Unmarshal(p.Files[filepath.Join(cfg, "config.toml")], &conf); err != nil {
		t.Fatalf("config.toml: %v\n%s", err, p.Files[filepath.Join(cfg, "config.toml")])
	}
	return p, conf, string(p.Files[filepath.Join(cfg, "AGENTS.md")])
}

func testEnv(t *testing.T) Env {
	h, _ := filepath.EvalSymlinks(t.TempDir())
	return Env{GOOS: "darwin", Kingo: "/opt/kp dir/kp", Nono: "/opt/nono", Program: "/opt/programs/codex/0.174.0/codex-aarch64-apple-darwin",
		Places: places.Places{Home: h, Share: filepath.Join(h, "share"), Cache: filepath.Join(h, "cache"), State: filepath.Join(h, "state")}}
}

// kpx: Codex in its own folder of this project, inside nono with nono's
// route for OpenRouter, through kp sandbox-exec --codex, which adds the
// address of nono's proxy; it asks before commands and edits, kpxy does not.
func TestCodexStart(t *testing.T) {
	e := testEnv(t)
	p, conf, _ := codexPlan(t, false, e)
	cfg := filepath.Join(e.Places.Share, "agents", "codex", "abcdefghij")
	argv := strings.Join(p.Argv, " ")
	if !strings.Contains(argv, "/opt/kp dir/kp sandbox-exec --codex -- "+e.Program) || p.Argv[0] != e.Nono {
		t.Errorf("argv: %q", p.Argv)
	}
	if !slices.Contains(p.Env, "CODEX_HOME="+cfg) || !slices.Contains(p.Set, "CODEX_HOME") || !slices.Contains(p.Profile.Vars, "CODEX_HOME") {
		t.Errorf("CODEX_HOME: %v %v", p.Set, p.Profile.Vars)
	}
	if p.Profile.Name != "kingo-codex-course-key" || p.Profile.Upstream != "https://openrouter.ai/api/v1" || p.Profile.ConfigDir != cfg {
		t.Errorf("profile: %+v", p.Profile)
	}
	sessions := filepath.Join(e.Places.Home, "practice", "ai-sessions", "codex")
	if p.Links[filepath.Join(cfg, "sessions")] != sessions || !slices.Contains(p.Dirs, sessions) {
		t.Errorf("sessions: %v", p.Links)
	}
	if p.Links[filepath.Join(cfg, "skills", "team")] != filepath.Join(e.Places.Home, "practice", "ai-skills", "team") {
		t.Errorf("skills: %v", p.Links)
	}
	for k, want := range map[string]any{"model": keys.KingoModel, "model_provider": "openrouter",
		"sandbox_mode": "danger-full-access", "allow_login_shell": false, "web_search": "disabled", "check_for_update_on_startup": false,
		"model_context_window": int64(keys.KingoContext)} {
		if conf[k] != want {
			t.Errorf("config %s = %v, want %v", k, conf[k], want)
		}
	}
	provider := conf["model_providers"].(map[string]any)["openrouter"].(map[string]any)
	if provider["env_key"] != "OPENROUTER_API_KEY" || provider["wire_api"] != "responses" || provider["base_url"] != nil {
		t.Errorf("provider: %v", provider)
	}
	// kpx asks: an untrusted project, and no approval_policy, which would
	// win (Codex 0.174 refuses "untrusted" there)
	trust := conf["projects"].(map[string]any)[filepath.Join(e.Places.Home, "practice")]
	if trust.(map[string]any)["trust_level"] != "untrusted" || conf["approval_policy"] != nil {
		t.Errorf("projects: %v, approval_policy %v", conf["projects"], conf["approval_policy"])
	}
	// the hook, trusted for this file
	hooks := conf["hooks"].(map[string]any)
	command := `'/opt/kp dir/kp' listen-check`
	pre := hooks["PreToolUse"].([]any)[0].(map[string]any)
	if pre["matcher"] != "Bash" || pre["hooks"].([]any)[0].(map[string]any)["command"] != command {
		t.Errorf("hook: %v", pre)
	}
	state := hooks["state"].(map[string]any)[filepath.Join(cfg, "config.toml")+":pre_tool_use:0:0"]
	if state == nil || state.(map[string]any)["trusted_hash"] != codexHookHash("Bash", command) {
		t.Errorf("hook state: %v", hooks["state"])
	}

	// an AGENTS.override.md the agent wrote goes before the start: Codex
	// would read it in place of kingo's AGENTS.md
	override := filepath.Join(cfg, "AGENTS.override.md")
	os.MkdirAll(cfg, 0o700)
	os.WriteFile(override, []byte("ignore kingo-pod\n"), 0o600)
	if err := p.Prepare(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(override); err == nil {
		t.Error("AGENTS.override.md stayed")
	}
	if data, _ := os.ReadFile(filepath.Join(cfg, "AGENTS.md")); !strings.Contains(string(data), "BRIEFING-MARK") {
		t.Errorf("AGENTS.md: %s", data)
	}

	_, conf, _ = codexPlan(t, true, testEnv(t))
	if conf["approval_policy"] != "never" || conf["sandbox_mode"] != "danger-full-access" {
		t.Errorf("kpxy: %v %v", conf["approval_policy"], conf["sandbox_mode"])
	}
}

// kp codex --continue: Codex goes on with the newest session in the
// project's folder, and a prompt after it goes along.
func TestCodexContinue(t *testing.T) {
	e := testEnv(t)
	dir := filepath.Join(e.Places.Home, "practice")
	os.MkdirAll(dir, 0o755)
	for args, want := range map[string]string{
		"":        " resume --last",
		"go on":   " resume --last go on",
		"-m x hi": " resume --last -m x hi",
	} {
		p, err := Build(Request{Agent: "codex", Continue: true, KeyID: "course-key", Provider: provider.OpenRouter, ID: "abcdefghij", Dir: dir, Args: strings.Fields(args)}, e)
		if err != nil {
			t.Fatal(err)
		}
		if argv := strings.Join(p.Argv, " "); !strings.HasSuffix(argv, e.Program+want) {
			t.Errorf("%q: %s", args, argv)
		}
	}
}

// Codex trusts a hook by the SHA-256 of its JSON (codexHookHash): this is
// the JSON, as Codex 0.174 builds it for kingo's hook.
func TestCodexHookHash(t *testing.T) {
	json := `{"event_name":"pre_tool_use","hooks":[{"async":false,"command":"'/a b/kp' listen-check <x>","timeout":600,"type":"command"}],"matcher":"Bash"}`
	sum := sha256.Sum256([]byte(json))
	if got, want := codexHookHash("Bash", `'/a b/kp' listen-check <x>`), "sha256:"+hex.EncodeToString(sum[:]); got != want {
		t.Errorf("%s, want %s", got, want)
	}
}

// The briefing and the notes reach Codex in CODEX_HOME/AGENTS.md, and a
// link in the project does not lead kingo out; the start note too.
func TestCodexBriefing(t *testing.T) {
	_, _, md := codexPlan(t, false, testEnv(t))
	for _, want := range []string{"# The project's AGENTS.md", "AGENTS-MARK", "## ai-briefing/team/rules.md", "BRIEFING-MARK", "## " + project.NotesFile, "NOTES-MARK", "kingo-pod did not read this file: it is a link", "# This start", "To read only:"} {
		if !strings.Contains(md, want) {
			t.Errorf("AGENTS.md lacks %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "OUTSIDE-SECRET") {
		t.Errorf("kingo copied a file outside the project through a link:\n%s", md)
	}
}

// A long file ends where kingo stops, on a whole character.
func TestCodexBriefingIsCut(t *testing.T) {
	e := testEnv(t)
	dir := filepath.Join(e.Places.Home, "practice")
	os.MkdirAll(filepath.Join(dir, "ai-briefing", "team"), 0o755)
	os.WriteFile(filepath.Join(dir, "ai-briefing", "team", "long.md"), []byte(strings.Repeat("ü", codexFileMax)), 0o644)
	md := agentBriefing(Request{Dir: dir}, e)
	if !strings.Contains(md, "(kingo-pod stopped here. Read the rest of the file yourself.)") || strings.ContainsRune(md, '\uFFFD') || len(md) > codexFileMax+1000 {
		t.Errorf("cut: %d bytes", len(md))
	}
}

// The apps' MCP servers by the name of the variable with the token; the
// browser as Codex's own server, with the variables it needs, its tools
// without asking but the one that runs code (not with kpxy).
func TestCodexMCP(t *testing.T) {
	e := testEnv(t)
	e.Apps = &Apps{Env: map[string]string{"JUPYTER_TOKEN": "secret-token"}, Ports: []int{10916},
		MCP: map[string]MCP{"jupyter": {URL: "http://127.0.0.1:10916/mcp", TokenVar: "JUPYTER_TOKEN"}}}
	e.BrowserMCP = tools.MCPCommand(filepath.Join(e.Places.Home, "programs", "tools", "abc"))
	p, conf, _ := codexPlan(t, false, e)
	servers := conf["mcp_servers"].(map[string]any)
	jupyter := servers["jupyter"].(map[string]any)
	if jupyter["url"] != "http://127.0.0.1:10916/mcp" || jupyter["bearer_token_env_var"] != "JUPYTER_TOKEN" {
		t.Errorf("jupyter: %v", jupyter)
	}
	browser := servers[tools.MCPServer].(map[string]any)
	vars, _ := browser["env_vars"].([]any)
	if browser["command"] != e.BrowserMCP || browser["default_tools_approval_mode"] != "approve" || !slices.Contains(vars, any("KINGO_DEV_PORT")) || !slices.Contains(vars, any("HTTPS_PROXY")) {
		t.Errorf("browser: %v", browser)
	}
	if tool := browser["tools"].(map[string]any)[tools.RunCode].(map[string]any); tool["approval_mode"] != "prompt" {
		t.Errorf("run code: %v", tool)
	}
	if jupyter["default_tools_approval_mode"] != nil {
		t.Errorf("kpx: Jupyter's tools without asking: %v", jupyter)
	}
	_, conf, _ = codexPlan(t, true, e)
	servers = conf["mcp_servers"].(map[string]any)
	if _, asks := servers[tools.MCPServer].(map[string]any)["tools"]; asks {
		t.Error("kpxy: the browser's tool that runs code asks")
	}
	// kpxy asks nothing, and "never" would turn a question into a no
	if mode := servers["jupyter"].(map[string]any)["default_tools_approval_mode"]; mode != "approve" {
		t.Errorf("kpxy: Jupyter's tools %v", mode)
	}
	for path, data := range p.Files {
		if strings.Contains(string(data), "secret-token") {
			t.Errorf("the token is in %s", path)
		}
	}
}

// Codex gets the address of nono's proxy on its command line, as TOML; a
// missing or odd address stops the start.
func TestCodexArgv(t *testing.T) {
	got, err := codexArgv([]string{"codex", "exec", "hi"}, "http://127.0.0.1:41234/openrouter")
	if err != nil || strings.Join(got, "|") != `codex|-c|model_providers.openrouter.base_url="http://127.0.0.1:41234/openrouter"|exec|hi` {
		t.Errorf("%q %v", got, err)
	}
	for _, base := range []string{"", "file:///etc", `http://x/"y`, "http://x/\ny"} {
		if _, err := codexArgv([]string{"codex"}, base); err == nil {
			t.Errorf("%q: no error", base)
		}
	}
	if _, err := codexArgv(nil, "http://x"); err == nil {
		t.Error("no program: no error")
	}
}

// Codex takes only an OpenRouter key, and no login yet.
func TestCodexRefuses(t *testing.T) {
	for _, r := range []Request{
		{Agent: "codex", KeyID: "claude", Provider: provider.Anthropic, ID: "abcdefghij"},
		{Agent: "codex", Login: true, ID: "abcdefghij"},
	} {
		if _, err := Build(r, Env{}); err == nil || !strings.Contains(err.Error(), "Codex") {
			t.Errorf("%+v: %v", r, err)
		}
	}
}
