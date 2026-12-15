package agent

// Codex (github.com/openai/codex), the third agent: kpx, and with --yolo
// without questions (Frank, 8 Dec 2026: "ja, bitte bauen", after the probe on the
// branch probe/codex). The key's model through OpenRouter, as for OpenCode:
// Codex 0.174 speaks only OpenAI's Responses API (wire_api "responses"),
// which OpenRouter answers at /api/v1/responses, and a provider a course
// names at the address of its Responses API. Everything here follows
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
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
	"github.com/skkgsb/kingo-pod/v2/internal/tools"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// codexProvider is the name of kingo's provider in Codex's config, for
// the key of any provider. nono
// puts the address of its proxy for the route into OPENROUTER_BASE_URL only
// when the agent starts, so the address is not in the file:
// kp sandbox-exec --codex adds it to Codex's command line (CodexArgv).
const codexProvider = "openrouter"

// codexMatcher is the tool name Codex gives its hooks for every tool that
// runs a command (core/src/tools/hook_names.rs: "historically used for
// shell-like tools"), with Claude Code's tool_input.command, which
// kp listen-check reads.
const codexMatcher = "Bash"

// codexFileMax and codexTotalMax are the most of the project's files that
// kingo copies for Codex, per file and in all: a file that is longer ends
// with a line that says where the rest is.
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
	// Codex reads CODEX_HOME/AGENTS.override.md in place of AGENTS.md
	// (codex-home/src/instructions): one the agent wrote would hide
	// kingo's at every later start.
	p.Remove = append(p.Remove, filepath.Join(f.cfg, "AGENTS.override.md"))

	data, err := toml.Marshal(codexConfig(r, e, f))
	if err != nil {
		return nil, err
	}
	p.Files[filepath.Join(f.cfg, "config.toml")] = append([]byte("# kingo-pod writes this file at each start of Codex; what you change here goes then.\n"), data...)
	p.Profile = routeProfile("codex", r, e, f)
	if !r.keyProvider().Local {
		// the address of nono's proxy (CodexArgv); a model on this
		// laptop has its own in config.toml (codexConfig)
		p.inner = []string{"--codex"}
	}
	if r.Continue {
		// Codex goes on with "resume --last": the newest session in this
		// folder (cli/src/main.rs of 0.174.0: ResumeCommand, which takes
		// the root's -c, and a prompt after --last)
		return append([]string{"resume", "--last"}, r.Args...), nil
	}
	return r.Args, nil
}

// codexConfig is Codex's config.toml (config/src/config_toml.rs).
func codexConfig(r Request, e Env, f folders) map[string]any {
	// nono is the sandbox: Codex's own (Seatbelt on a Mac, bubblewrap under
	// Linux) cannot start inside it. kpx asks before each command that is
	// not only reading and before each change of a file, as kpc does:
	// Codex 0.174 does so only in a project marked untrusted and without an
	// approval_policy, and refuses approval_policy "untrusted" in its
	// config (core/src/config/mod.rs; core/src/safety.rs: UnlessTrusted).
	// Untrusted, Codex also reads no config of the project's own
	// (.codex/), where the agent could ease its next session. With
	// --yolo it asks nothing ("never").
	untrusted := map[string]any{"trust_level": "untrusted"}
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
		"web_search":      "disabled",
		"model_providers": map[string]any{codexProvider: codexModelProvider(r)},
		// no traffic the student did not ask for (config/src/types.rs: the
		// metrics went to ab.chatgpt.com by default)
		"analytics": map[string]any{"enabled": false},
		"feedback":  map[string]any{"enabled": false},
		"otel":      map[string]any{"metrics_exporter": "none"},
		// A decision about the folder: else Codex asks at its start
		// whether to trust it (tui/src/lib.rs: is_first_run). Under its
		// real path too, which Codex may look it up by
		// (config/src/loader: normalized_project_trust_keys).
		"projects": map[string]any{r.Dir: untrusted, realPath(r.Dir): untrusted},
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
			server := map[string]any{"url": m.URL, "bearer_token_env_var": m.TokenVar,
				"startup_timeout_sec": 30, "tool_timeout_sec": 600}
			if r.Yolo {
				// --yolo asks nothing, and "never" turns a question into a no
				server["default_tools_approval_mode"] = "approve"
			}
			servers[name] = server
		}
	}
	if e.BrowserMCP != "" {
		// The project's browser, started by Codex inside the sandbox. Codex
		// gives a server of its own only a few variables (rmcp-client:
		// DEFAULT_ENV_VARS); browser-mcp needs kingo's and nono's proxy.
		// Its tools go without asking, as with the other agents; the one
		// that runs code asks, as a command does, but with --yolo, which asks
		// nothing ("never" turns a question into a no).
		browser := map[string]any{"command": e.BrowserMCP, "args": []string{}, "startup_timeout_sec": 30,
			"env_vars":                    []string{"KINGO_DEV_PORT", "KINGO_APP_PORTS", "KINGO_MODEL_PORTS", "KINGO_OPEN_LAPTOP", "KINGO_BROWSER_MODE", "HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy"},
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
	command := listenHook(e)
	conf["hooks"] = map[string]any{
		"PreToolUse": []any{map[string]any{"matcher": codexMatcher, "hooks": []any{map[string]any{"type": "command", "command": command}}}},
		"state": map[string]any{
			filepath.Join(realPath(f.cfg), "config.toml") + ":pre_tool_use:0:0": map[string]any{"trusted_hash": codexHookHash(codexMatcher, command)},
		},
	}
	return conf
}

// codexModelProvider is kingo's provider in Codex's config.toml: nono's
// stand-in for the key in OPENROUTER_API_KEY, which its proxy swaps for
// the key, at the address of nono's proxy (CodexArgv); for a model on
// this laptop its own address, past nono's proxy (Build), and no key.
func codexModelProvider(r Request) map[string]any {
	prov := r.keyProvider()
	p := map[string]any{"name": prov.Name, "wire_api": "responses"}
	if prov.Local {
		p["base_url"] = prov.Base(provider.Responses)
	} else {
		p["env_key"] = "OPENROUTER_API_KEY"
	}
	return p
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
// what holds for this start only (startNote). kingo reads the project's
// files outside the sandbox, so never through a link (project.ReadOwn).
func codexBriefing(r Request, e Env) string {
	var b strings.Builder
	fmt.Fprintf(&b, "<!-- kingo-pod writes this file at each start of %s. -->\n", versions.Label(r.Agent))
	root, err := os.OpenRoot(r.Dir)
	if err == nil {
		defer root.Close()
		if data, err := project.ReadOwn(root, "AGENTS.md", codexFileMax); err == nil {
			b.WriteString("# The project's AGENTS.md\n\n" + strings.TrimRight(string(data), "\n") + "\n\n")
		}
	}
	b.WriteString("# The files that AGENTS.md names\n\n")
	b.WriteString("The project's AGENTS.md names files with @. Here is their text, as it was when this session started; the paths are in the project.\n")
	var names []string
	if root != nil {
		names = append(project.BriefingIn(root), project.NotesFile)
	}
	total := 0
	for _, name := range names {
		if _, err := root.Lstat(name); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		limit := min(codexFileMax, codexTotalMax-total)
		var text string
		if limit <= 0 {
			text = "(kingo-pod gave you enough text already. Read this file yourself.)"
		} else if data, err := project.ReadOwn(root, name, int64(limit)+1); err != nil {
			text = "(kingo-pod did not read this file: " + err.Error() + ". Read it yourself.)"
		} else if len(data) > limit {
			n := limit
			for n > 0 && !utf8.RuneStart(data[n]) {
				n--
			}
			text = string(data[:n]) + "\n\n(kingo-pod stopped here. Read the rest of the file yourself.)"
		} else {
			text = string(data)
		}
		total += len(text)
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", name, strings.TrimRight(text, "\n"))
	}
	if note := r.startNote(e); note != "" {
		b.WriteString("\n# This start\n\n" + note + "\n")
	}
	return b.String()
}

// checkProxyBase checks the address of nono's proxy that nono set inside
// the sandbox (OPENROUTER_BASE_URL), before it goes into an agent's
// settings as text (CodexArgv, PiSession).
func checkProxyBase(base string) error {
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") || strings.ContainsAny(base, "\"\\'\n\r\t ") {
		return fmt.Errorf("the sandbox gave no address for the model (OPENROUTER_BASE_URL is %q)", base)
	}
	return nil
}

// CodexArgv is Codex's command line inside the sandbox, with the address of
// nono's proxy, which nono sets only there (OPENROUTER_BASE_URL): kingo's
// provider gets it with -c, which Codex takes before a subcommand too
// (utils/cli/src/config_override.rs: global) and reads as TOML.
func CodexArgv(argv []string, base string) ([]string, error) {
	if len(argv) == 0 {
		return nil, errors.New("there is no program to start")
	}
	if err := checkProxyBase(base); err != nil {
		return nil, err
	}
	return append([]string{argv[0], "-c", "model_providers." + codexProvider + `.base_url="` + base + `"`}, argv[1:]...), nil
}
