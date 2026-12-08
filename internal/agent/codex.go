package agent

// Codex (github.com/openai/codex), the third agent: kpx, and kpxy without
// questions (Frank, 8 Dec 2026: "ja, bitte bauen", after the probe on the
// branch probe/codex). The key's model through OpenRouter, as for OpenCode:
// Codex 0.174 speaks only OpenAI's Responses API (wire_api "responses"),
// which OpenRouter answers at /api/v1/responses. Everything here follows
// Codex 0.174.0's source (codex-rs/); where a line leans on it, the file is
// named.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
	"github.com/skkgsb/kingo-pod/v2/internal/tools"
)

// codexProvider is the name of kingo's provider in Codex's config. nono
// puts the address of its proxy for the route into OPENROUTER_BASE_URL only
// when the agent starts, so the address is not in the file:
// kp sandbox-exec --codex adds it to Codex's command line (CodexArgv).
const codexProvider = "openrouter"

// codexMatcher is the tool name Codex gives its hooks for every tool that
// runs a command (core/src/tools/hook_names.rs: "historically used for
// shell-like tools"), with Claude Code's tool_input.command, which
// kp listen-check reads.
const codexMatcher = "Bash"

// codexBriefingMax is the most of the briefing and the notes that kingo
// copies for Codex, per file and in all: a file that is longer ends with a
// line that says where the rest is.
const (
	codexFileMax  = 64 << 10
	codexTotalMax = 256 << 10
)

func codex(r Request, e Env, f folders, p *Plan, set, inside map[string]string) ([]string, error) {
	// Codex keeps its settings, its login and its state in CODEX_HOME
	// (utils/home-dir): one per project, as for the other agents
	set["CODEX_HOME"] = f.cfg
	inside["XDG_CACHE_HOME"] = f.cache
	// The conversations in the project, as Claude Code's are: Codex writes
	// them to CODEX_HOME/sessions/<year>/<month>/<day>/.
	sessions := filepath.Join(r.Dir, "ai-sessions", "codex")
	p.Dirs = append(p.Dirs, sessions)
	p.Links[filepath.Join(f.cfg, "sessions")] = sessions
	// The project's skills: Codex reads CODEX_HOME/skills and follows links
	// to folders there, six levels down (ext/skills/src/loader: scope User,
	// DirectorySymlinkPolicy::Follow). A folder of kingo's own, as Codex
	// writes its own skills into skills/.system.
	skills := filepath.Join(f.cfg, "skills")
	p.Dirs = append(p.Dirs, skills)
	for _, sub := range []string{"from-kingo-pod", "team"} {
		p.Links[filepath.Join(skills, sub)] = filepath.Join(r.Dir, "ai-skills", sub)
	}
	// Codex reads no AGENTS.md of a project it does not trust, and none
	// of the files one names with @ (core/src/agents_md.rs); kingo marks
	// the project untrusted (codexConfig). CODEX_HOME/AGENTS.md is the
	// student's own guidance, which Codex reads always: there kingo puts
	// the text of the project's AGENTS.md and of those files, as they are
	// at this start.
	p.Files[filepath.Join(f.cfg, "AGENTS.md")] = []byte(codexBriefing(r, e))

	conf, err := codexConfig(r, e, f)
	if err != nil {
		return nil, err
	}
	data, err := toml.Marshal(conf)
	if err != nil {
		return nil, err
	}
	p.Files[filepath.Join(f.cfg, "config.toml")] = append([]byte("# kingo-pod writes this file at each start of Codex; what you change here goes then.\n"), data...)
	p.Profile = sandbox.Spec{
		Name: "kingo-codex-" + r.KeyID, Agent: "codex", Writable: []string{f.cache},
		Upstream: upstream(e, "https://openrouter.ai/api/v1"), UpstreamCA: e.UpstreamCA,
	}
	return r.Args, nil
}

// codexConfig is Codex's config.toml (config/src/config_toml.rs).
func codexConfig(r Request, e Env, f folders) (map[string]any, error) {
	// nono is the sandbox: Codex's own (Seatbelt on a Mac, bubblewrap under
	// Linux) cannot start inside it. kpx asks before each command that is
	// not only reading and before each change of a file, as kpc does:
	// Codex 0.174 does so only in a project marked untrusted and without an
	// approval_policy, and refuses approval_policy "untrusted" in its
	// config (core/src/config/mod.rs; core/src/safety.rs: UnlessTrusted).
	// Untrusted, Codex also reads no config of the project's own
	// (.codex/), where the agent could ease its next session. kpxy asks
	// nothing ("never").
	conf := map[string]any{
		"model":          r.model(),
		"model_provider": codexProvider,
		// where Codex compacts a session (compactAt): it takes the window
		// of a model it does not know from here
		"model_context_window": r.compactAt(),
		"sandbox_mode":         "danger-full-access",
		// A login shell reads the student's ~/.bash_profile or ~/.zprofile,
		// which the sandbox refuses, and every result starts with
		// "Permission denied" (as SHLVL, environment).
		"allow_login_shell":           false,
		"check_for_update_on_startup": false, // a fixed copy
		// Codex's search runs at OpenAI, which OpenRouter's key does not
		// reach; the agent fetches a page with curl, as the others do.
		"web_search": "disabled",
		"model_providers": map[string]any{codexProvider: map[string]any{
			"name": "OpenRouter",
			// nono's stand-in, which its proxy swaps for the key
			"env_key":  "OPENROUTER_API_KEY",
			"wire_api": "responses",
		}},
		// no traffic the student did not ask for (config/src/types.rs: the
		// metrics went to ab.chatgpt.com by default)
		"analytics": map[string]any{"enabled": false},
		"feedback":  map[string]any{"enabled": false},
		"otel":      map[string]any{"metrics_exporter": "none"},
		// A decision about the folder: else Codex asks at its start
		// whether to trust it (tui/src/lib.rs: is_first_run).
		"projects": map[string]any{r.Dir: map[string]any{"trust_level": "untrusted"}},
		// Wait for each MCP server at the start (up to its
		// startup_timeout_sec): else a first prompt goes out before
		// Jupyter's or the browser's tools are there (the probe saw it).
		"mcp_optional_startup_grace_ms": 0,
	}
	if r.Yolo {
		conf["approval_policy"] = "never"
	}
	servers := map[string]any{}
	if e.Apps != nil {
		// the apps' MCP servers by the name of the variable that holds the
		// token (config/src/mcp_types.rs: bearer_token_env_var)
		for name, m := range e.Apps.MCP {
			servers[name] = map[string]any{"url": m.URL, "bearer_token_env_var": m.TokenVar,
				"startup_timeout_sec": 30, "tool_timeout_sec": 600}
		}
	}
	if e.BrowserMCP != "" {
		// The project's browser, started by Codex inside the sandbox. Codex
		// gives a server of its own only a few variables (rmcp-client:
		// DEFAULT_ENV_VARS); browser-mcp needs kingo's and nono's proxy.
		// Its tools go without asking, as with the other agents; the one
		// that runs code asks, as a command does, but with kpxy, which asks
		// nothing ("never" turns a question into a no).
		browser := map[string]any{"command": e.BrowserMCP, "args": []string{}, "startup_timeout_sec": 30,
			"env_vars":                    []string{"KINGO_DEV_PORT", "KINGO_APP_PORTS", "KINGO_OPEN_LAPTOP", "KINGO_BROWSER_MODE", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy"},
			"default_tools_approval_mode": "approve"}
		if !r.Yolo {
			browser["tools"] = map[string]any{tools.RunCode: map[string]any{"approval_mode": "prompt"}}
		}
		servers[tools.MCPServer] = browser
	}
	if len(servers) > 0 {
		conf["mcp_servers"] = servers
	}
	// no server on every network card: kingo checks each command first and
	// refuses one with exit code 2, as Claude Code's hook does
	// (hooks/src/events/pre_tool_use.rs). Codex runs a hook of a config
	// file only once someone trusted it: kingo writes the hash Codex
	// expects (codexHookHash), for this file.
	command := quote(e.Kingo) + " listen-check"
	conf["hooks"] = map[string]any{
		"PreToolUse": []any{map[string]any{"matcher": codexMatcher, "hooks": []any{map[string]any{"type": "command", "command": command}}}},
		"state": map[string]any{
			filepath.Join(realPath(f.cfg), "config.toml") + ":pre_tool_use:0:0": map[string]any{"trusted_hash": codexHookHash(codexMatcher, command)},
		},
	}
	return conf, nil
}

// codexHookHash is the hash under which Codex trusts a hook before tools
// (hooks/src/engine/discovery.rs, hook_hash; config/src/fingerprint.rs,
// version_for_toml): the SHA-256 of the hook as JSON, keys in order, with
// the timeout Codex gives a hook without one (600 seconds).
func codexHookHash(matcher, command string) string {
	identity := map[string]any{
		"event_name": "pre_tool_use",
		"matcher":    matcher,
		"hooks":      []any{map[string]any{"type": "command", "command": command, "timeout": 600, "async": false}},
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false) // serde_json writes <, > and & as they are
	enc.Encode(identity)
	sum := sha256.Sum256(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// realPath is p with its links resolved, as Codex resolves CODEX_HOME
// (utils/home-dir: canonicalize), also before its last folders exist.
func realPath(p string) string {
	var rest []string
	for cur := p; ; {
		if r, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(append([]string{r}, rest...)...)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = append([]string{filepath.Base(cur)}, rest...)
		cur = parent
	}
}

// codexBriefing is CODEX_HOME/AGENTS.md: the project's AGENTS.md, the
// files it names with @ (the briefing, the notes of the last session), and
// what holds for this start only (startNote).
func codexBriefing(r Request, e Env) string {
	var b strings.Builder
	b.WriteString("<!-- kingo-pod writes this file at each start of Codex. -->\n")
	if text, err := readInProject(r.Dir, "AGENTS.md"); err == nil {
		b.WriteString("# The project's AGENTS.md\n\n" + strings.TrimRight(text, "\n") + "\n\n")
	}
	b.WriteString("# The files that AGENTS.md names\n\n")
	b.WriteString("The project's AGENTS.md names files with @. Here is their text, as it was when this session started; the paths are in the project.\n")
	total := 0
	for _, name := range append(project.Briefing(r.Dir), project.NotesFile) {
		text, err := readInProject(r.Dir, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			text = "(kingo-pod did not read this file: " + err.Error() + ". Read it yourself.)"
		case total >= codexTotalMax:
			text = "(kingo-pod gave you enough text already. Read this file yourself.)"
		case len(text) > min(codexFileMax, codexTotalMax-total):
			n := min(codexFileMax, codexTotalMax-total)
			for n > 0 && !isRuneStart(text[n]) {
				n--
			}
			text = text[:n] + "\n\n(kingo-pod stopped here. Read the rest of the file yourself.)"
		}
		total += len(text)
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", name, strings.TrimRight(text, "\n"))
	}
	if note := r.startNote(e); note != "" {
		b.WriteString("\n# This start\n\n" + note + "\n")
	}
	return b.String()
}

func isRuneStart(c byte) bool { return c&0xC0 != 0x80 }

// readInProject reads a file of the project, never through a link: the
// agent may have put one there, so that kingo, outside the sandbox, copies
// for it what lies elsewhere into a file it reads.
func readInProject(dir, name string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	fi, err := root.Lstat(name)
	switch {
	case err != nil:
		return "", err
	case fi.Mode()&fs.ModeSymlink != 0:
		return "", errors.New("it is a link")
	case !fi.Mode().IsRegular():
		return "", errors.New("it is not a file")
	}
	data, err := root.ReadFile(name)
	return string(data), err
}

// CodexArgv is Codex's command line inside the sandbox, with the address of
// nono's proxy, which nono sets only there (OPENROUTER_BASE_URL): kingo's
// provider gets it with -c, which Codex takes before a subcommand too
// (utils/cli/src/config_override.rs: global) and reads as TOML.
func CodexArgv(argv []string, base string) ([]string, error) {
	if len(argv) == 0 {
		return nil, errors.New("there is no program to start")
	}
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") || strings.ContainsAny(base, "\"\\'\n\r\t ") {
		return nil, fmt.Errorf("the sandbox gave no address for the model (OPENROUTER_BASE_URL is %q)", base)
	}
	return append([]string{argv[0], "-c", "model_providers." + codexProvider + `.base_url="` + base + `"`}, argv[1:]...), nil
}
