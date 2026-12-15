package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// kpp: pi in its own folder of this project, inside nono with nono's route
// for OpenRouter, through kp sandbox-exec --pi, which puts the address of
// nono's proxy into models.json. kingo-pod's extension and briefing lie
// where the agent cannot change them; the extension asks, unless pi
// started with --yolo (part W).
func TestPiStart(t *testing.T) {
	e := testEnv(t)
	e.Program = "/opt/programs/pi/1.10.0/pi"
	h := e.Places.Home
	dir := filepath.Join(h, "practice")
	os.MkdirAll(filepath.Join(dir, "ai-briefing", "team"), 0o755)
	os.MkdirAll(filepath.Join(dir, "ai-memory"), 0o755)
	os.WriteFile(filepath.Join(dir, "ai-briefing", "team", "rules.md"), []byte("The team's rule: BRIEFING-MARK\n"), 0o644)
	os.WriteFile(filepath.Join(dir, project.NotesFile), []byte("We stopped at NOTES-MARK\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "AGENTS.md"), []byte("# This project\n\nAGENTS-MARK\n"), 0o644)
	build := func(r Request) Plan { t.Helper(); return piPlan(t, e, dir, r) }
	p := build(Request{})
	cfg := filepath.Join(e.Places.Share, "agents", "pi", "abcdefghij")
	own := filepath.Join(e.Places.State, "sandbox", "abcdefghij", "pi")
	ext, briefing := filepath.Join(own, "kingo-pod.ts"), filepath.Join(own, "briefing.md")
	argv := strings.Join(p.Argv, " ")
	want := "/opt/kp dir/kp sandbox-exec --pi -- " + e.Program + " --no-approve --no-extensions -e " + ext +
		" --no-context-files --append-system-prompt " + briefing + " --provider kingo-pod --model " + keys.KingoModel
	if !strings.HasSuffix(argv, want) || p.Argv[0] != e.Nono {
		t.Errorf("argv: %q", p.Argv)
	}
	sessions := filepath.Join(dir, "ai-sessions", "pi")
	for _, kv := range []string{"PI_CODING_AGENT_DIR=" + cfg, "PI_CODING_AGENT_SESSION_DIR=" + sessions, "PI_OFFLINE=1", "KINGO_ASK=1"} {
		if !slices.Contains(p.Env, kv) || !slices.Contains(p.Profile.Vars, strings.SplitN(kv, "=", 2)[0]) {
			t.Errorf("%s: %v %v", kv, p.Env, p.Profile.Vars)
		}
	}
	if !slices.Contains(p.Dirs, sessions) || !slices.Contains(p.Dirs, own) {
		t.Errorf("folders: %v", p.Dirs)
	}
	if p.Profile.Name != "kingo-pi-course-key" || p.Profile.Upstream != "https://openrouter.ai/api/v1" || p.Profile.ConfigDir != cfg {
		t.Errorf("profile: %+v", p.Profile)
	}
	// kingo-pod's files: readable, outside every folder the agent writes
	if !slices.Contains(p.Profile.Readable, own) || strings.HasPrefix(own, cfg) || slices.ContainsFunc(p.Profile.Writable, func(w string) bool { return strings.HasPrefix(own, w) }) {
		t.Errorf("kingo-pod's files for pi: %v %v", p.Profile.Readable, p.Profile.Writable)
	}
	if js := string(p.Files[ext]); !strings.Contains(js, `const KINGO = "/opt/kp dir/kp"`) || strings.Contains(js, "%!") || !strings.Contains(js, `process.env.KINGO_ASK !== "0"`) {
		t.Errorf("the extension:\n%s", js)
	}
	for _, mark := range []string{"each start of pi", "AGENTS-MARK", "BRIEFING-MARK", "NOTES-MARK"} {
		if !strings.Contains(string(p.Files[briefing]), mark) {
			t.Errorf("the briefing lacks %s:\n%s", mark, p.Files[briefing])
		}
	}
	var models struct {
		Providers map[string]map[string]any `json:"providers"`
	}
	if err := json.Unmarshal(p.Files[filepath.Join(cfg, "models.json")], &models); err != nil {
		t.Fatal(err)
	}
	kp := models.Providers["kingo-pod"]
	if kp["baseUrl"] != "$OPENROUTER_BASE_URL" || kp["apiKey"] != "$OPENROUTER_API_KEY" || kp["api"] != "openai-completions" {
		t.Errorf("models.json: %v", models)
	}
	if m := kp["models"].([]any)[0].(map[string]any); m["id"] != keys.KingoModel || m["contextWindow"] != float64(keys.KingoContext) {
		t.Errorf("the model: %v", m)
	}
	if s := string(p.Files[filepath.Join(cfg, "settings.json")]); !strings.Contains(s, filepath.Join(dir, "ai-skills", "team")) {
		t.Errorf("settings.json: %s", s)
	}

	// --yolo: no questions; --continue: pi's own, the newest session
	p = build(Request{Yolo: true, Continue: true, Args: []string{"-p", "hi"}})
	if !slices.Contains(p.Env, "KINGO_ASK=0") || !strings.HasSuffix(strings.Join(p.Argv, " "), " --continue -p hi") {
		t.Errorf("yolo: %v %q", p.Env, p.Argv)
	}
	if err := CheckLine(Request{Agent: "pi", Args: []string{"-p", "hi", "--yolo"}}); err == nil {
		t.Error("kp's --yolo after pi's options")
	}

	// an Anthropic key: Anthropic's Messages API with the key in x-api-key
	// only, and Claude's three models, Sonnet 5.5 first (Frank, 16 Dec
	// 2026); the student's --model wins
	p = build(Request{Provider: provider.Anthropic})
	json.Unmarshal(p.Files[filepath.Join(cfg, "models.json")], &models)
	kp = models.Providers["kingo-pod"]
	ids := modelIDs(kp)
	if kp["api"] != "anthropic-messages" || kp["authHeader"] != nil || kp["baseUrl"] != "$OPENROUTER_BASE_URL" || p.Profile.KeyHeader != "x-api-key" ||
		!slices.Equal(ids, []string{"claude-sonnet-5-5", "claude-opus-5-5", "claude-haiku-5-5"}) {
		t.Errorf("Anthropic's models.json: %v", kp)
	}
	if !strings.HasSuffix(strings.Join(p.Argv, " "), "--provider kingo-pod --model claude-sonnet-5-5") || p.Profile.Upstream != "https://api.anthropic.com" {
		t.Errorf("Anthropic: %q %s", p.Argv, p.Profile.Upstream)
	}
	p = build(Request{Provider: provider.Anthropic, Args: []string{"--model", "claude-opus-5-5"}})
	if argv := strings.Join(p.Argv, " "); strings.Count(argv, "--model") != 1 || !strings.HasSuffix(argv, "--provider kingo-pod --model claude-opus-5-5") {
		t.Errorf("the student's model: %q", p.Argv)
	}

	// the apps' MCP servers and the project's browser, as tools of their
	// own; the extension asks before the browser's tool that runs code
	withApps := e
	withApps.BrowserMCP = "/opt/tools/bin/browser-mcp"
	withApps.Apps = &Apps{Env: map[string]string{"KINGO_JUPYTER_TOKEN": "t0ken"}, MCP: map[string]MCP{"jupyter": {URL: "http://127.0.0.1:18888/mcp", TokenVar: "KINGO_JUPYTER_TOKEN"}}}
	pa, err := Build(Request{Agent: "pi", KeyID: "course-key", ID: "abcdefghij", Dir: dir, Provider: provider.OpenRouter}, withApps)
	if err != nil {
		t.Fatal(err)
	}
	var mcp struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}
	json.Unmarshal(pa.Files[filepath.Join(cfg, "mcp.json")], &mcp)
	jup, br := mcp.Servers["jupyter"], mcp.Servers["browser"]
	if jup["url"] != "http://127.0.0.1:18888/mcp" || jup["exposure"] != "direct" || jup["headers"].(map[string]any)["Authorization"] != "Bearer ${KINGO_JUPYTER_TOKEN}" ||
		br["command"] != "/opt/tools/bin/browser-mcp" || br["exposure"] != "direct" || strings.Contains(string(pa.Files[filepath.Join(cfg, "mcp.json")]), "t0ken") {
		t.Errorf("mcp.json: %s", pa.Files[filepath.Join(cfg, "mcp.json")])
	}
	if !strings.Contains(strings.Join(pa.Argv, " "), " -e builtin:mcp") || strings.Contains(strings.Join(p.Argv, " "), "builtin:mcp") {
		t.Errorf("builtin:mcp: %q", pa.Argv)
	}
	if js := string(pa.Files[ext]); !strings.Contains(js, `const RUN_CODE = BROWSER + "browser_run_code_unsafe"`) || !strings.Contains(js, `const BROWSER = "mcp__browser__"`) || !strings.Contains(js, "could not check this command") {
		t.Errorf("the extension's tool that runs code:\n%s", pa.Files[ext])
	}

	// a model on this laptop: its address, no key, no kp sandbox-exec --pi
	ollama, err := provider.Local("ollama", "ollama", map[string]string{"openai-chat": "http://localhost:11434/v1"})
	if err != nil {
		t.Fatal(err)
	}
	p = build(Request{Provider: ollama, Model: keys.Model{ID: "qwen3-coder:30b", Context: keys.MinLocalContext}})
	if strings.Contains(strings.Join(p.Argv, " "), "--pi") {
		t.Errorf("local argv: %q", p.Argv)
	}
	json.Unmarshal(p.Files[filepath.Join(cfg, "models.json")], &models)
	if kp := models.Providers["kingo-pod"]; kp["baseUrl"] != ollama.Base(provider.Chat) || kp["apiKey"] != localToken {
		t.Errorf("local models.json: %v", kp)
	}
}

// kp sandbox-exec --pi starts pi with an agent folder of this start: a copy
// of kingo-pod's files with the address of nono's proxy in models.json, so
// that two starts in one project keep their own (code review of part W). It
// refuses what is no address.
func TestPiSession(t *testing.T) {
	cfg, tmp := t.TempDir(), t.TempDir()
	conf, _ := piModels(Request{Provider: provider.OpenRouter}, provider.Chat)
	data, _ := json.Marshal(conf)
	os.WriteFile(filepath.Join(cfg, "models.json"), data, 0o600)
	os.WriteFile(filepath.Join(cfg, "mcp.json"), []byte(`{"mcpServers":{}}`), 0o600)
	for _, bad := range []string{"", "ftp://x", `http://a"b`} {
		if _, err := piSession(cfg, bad, tmp); err == nil {
			t.Errorf("%q: no error", bad)
		}
	}
	old := filepath.Join(tmp, "pi-old")
	os.Mkdir(old, 0o700)
	week := time.Now().Add(-8 * 24 * time.Hour)
	os.Chtimes(old, week, week)
	a, err := piSession(cfg, "http://127.0.0.1:40123/openrouter", tmp)
	if err != nil {
		t.Fatal(err)
	}
	b, err := piSession(cfg, "http://127.0.0.1:40999/openrouter", tmp)
	if err != nil {
		t.Fatal(err)
	}
	ma, _ := os.ReadFile(filepath.Join(a, "models.json"))
	mb, _ := os.ReadFile(filepath.Join(b, "models.json"))
	shared, _ := os.ReadFile(filepath.Join(cfg, "models.json"))
	if a == b || !strings.Contains(string(ma), "40123") || !strings.Contains(string(mb), "40999") || !strings.Contains(string(shared), piBase) {
		t.Errorf("two starts:\n%s\n%s\n%s", ma, mb, shared)
	}
	if _, err := os.Stat(filepath.Join(a, "mcp.json")); err != nil {
		t.Errorf("mcp.json: %v", err)
	}
	if _, err := os.Stat(old); err == nil {
		t.Error("the folder of a start a week ago is still there")
	}
}

// pi's own commands go to it as they are; the student's model joins the
// list of kingo-pod's provider; a model server on this laptop that offers
// Anthropic's Messages API only takes it there.
func TestPiLine(t *testing.T) {
	e := testEnv(t)
	dir := filepath.Join(e.Places.Home, "practice")
	os.MkdirAll(dir, 0o755)
	build := func(r Request) Plan { t.Helper(); return piPlan(t, e, dir, r) }
	if p := build(Request{Args: []string{"install", "npm:foo"}}); !strings.HasSuffix(strings.Join(p.Argv, " "), e.Program+" install npm:foo") {
		t.Errorf("pi install: %q", p.Argv)
	}
	conf, _ := piModels(Request{Provider: provider.OpenRouter, Args: []string{"--model=a/first", "--model", "openai/gpt-5"}}, provider.Chat)
	if ids := modelIDs(conf["providers"].(map[string]any)["kingo-pod"].(map[string]any)); !slices.Equal(ids, []string{keys.KingoModel, "openai/gpt-5"}) {
		t.Errorf("the student's model, the last --model: %v", ids)
	}
	messages, err := provider.Local("lm", "lm", map[string]string{"anthropic": "http://localhost:1234"})
	if err != nil {
		t.Fatal(err)
	}
	conf, _ = piModels(Request{Provider: messages, Model: keys.Model{ID: "m", Context: keys.MinLocalContext}}, provider.Messages)
	if kp := conf["providers"].(map[string]any)["kingo-pod"].(map[string]any); kp["api"] != "anthropic-messages" || kp["baseUrl"] != messages.Base(provider.Messages) || kp["baseUrl"] == "" {
		t.Errorf("Messages only, on this laptop: %v", kp)
	}
}

// piPlan is pi's plan for r in the project dir, with OpenRouter's key
// unless r names another provider.
func piPlan(t *testing.T, e Env, dir string, r Request) Plan {
	t.Helper()
	r.Agent, r.KeyID, r.ID, r.Dir = "pi", "course-key", "abcdefghij", dir
	if r.Provider.Kind == "" {
		r.Provider = provider.OpenRouter
	}
	p, err := Build(r, e)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// modelIDs are the IDs of the models of kp, kingo-pod's provider in pi's
// models.json.
func modelIDs(kp map[string]any) []string {
	var ids []string
	for _, m := range kp["models"].([]any) {
		ids = append(ids, m.(map[string]any)["id"].(string))
	}
	return ids
}
