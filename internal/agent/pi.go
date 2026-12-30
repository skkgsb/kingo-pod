package agent

// pi (github.com/earendil-works/pi), the fourth agent: kpp (part W; Frank,
// 16 Dec 2026: "Go, Teil W bauen", with "Erweiterung fragt", "kpp" and
// "Alle ohne Login"; Yanbo's idea). pi 1.10 asks the key's model through
// OpenAI's Chat Completions API, as OpenCode does: at OpenRouter, at a
// provider a course names at that address, or on this laptop; with an
// Anthropic key, or a provider that offers no Chat Completions, through
// Anthropic's Messages API, as Claude Code does. It asks
// nothing before a command ("Pi does not include a built-in permission
// system", its README): kingo-pod's extension asks before every tool that
// may change something, unless the student started it with --yolo. Where
// a line leans on pi, its docs of 1.10.0 are named
// (packages/coding-agent/docs/).

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/provider"
	"github.com/skkgsb/kingo-pod/v2/internal/tools"
)

// piProvider is kingo-pod's provider in pi's models.json, for the key of
// any provider: pi's own provider openrouter would need the model in pi's
// list, which pi does not refresh offline (PI_OFFLINE).
const piProvider = "kingo-pod"

// piAnthropicModels are the models of an Anthropic key in pi's
// models.json, between which pi's /model chooses: the first is the one
// kpp starts with (Frank, 16 Dec 2026: "Sonnet 5.5"; kpp --model <ID>
// starts with another).
var piAnthropicModels = []string{"claude-sonnet-5-5", "claude-opus-5-5", "claude-haiku-5-5"}

// piBase stands in models.json for the address of nono's proxy, which nono
// sets only inside the sandbox (OPENROUTER_BASE_URL); pi reads no variable
// in baseUrl, only in apiKey and headers (models.md), so kp sandbox-exec
// --pi puts the address there (piSession).
const piBase = "$OPENROUTER_BASE_URL"

// piCommands are pi's own commands (cli.md), which go to pi as they are,
// without kingo-pod's switches for a session.
var piCommands = []string{"install", "remove", "uninstall", "list", "update", "config", "auth", "mcp"}

// piAsk is pi's extension of kingo-pod's: it asks before each tool that
// may change something (Frank, 16 Dec 2026: "Erweiterung fragt"), unless pi
// started with --yolo (KINGO_ASK=0), and checks each command with kingo-pod
// listen-check, as Claude Code's hook and OpenCode's plugin do. As for
// Claude Code, the browser's tools go without asking, but for the one that
// runs code; the tools of the apps' MCP servers ask, as they run code or
// change workflows (code review of part W), but those of a server that
// only reads (the document search). A tool call that an extension
// blocks does not run (extensions.md, tool_call); without a window to ask
// in (pi -p) it blocks, and so does a command kingo-pod could not check.
// pi() writes the lines of piConsts between piAsk and piAskBody.
const piAsk = `// kingo-pod writes this file at each start of pi (kpp, kp pi).
// pi asks nothing of its own: this asks before each tool that may change something, unless pi started with --yolo,
// and lets no server start on every network card, where the whole Wi-Fi reaches it (kingo-pod listen-check).
import { spawnSync } from "node:child_process"

`

// piConsts are kingo-pod's path, the beginning of the browser's tools,
// its tool that runs code, and the beginnings of the tools of the MCP
// servers that only read, each as JSON.
const piConsts = `// kingo-pod's path, and the browser's tools (mcp__<server>__<tool>, docs/mcp.md) and the one of them that runs code
const KINGO = %s
const BROWSER = %s
const RUN_CODE = BROWSER + %s
// the tools of the MCP servers that only read, such as the document search
const ONLY_READ = %s
`

const piAskBody = `const ASK = process.env.KINGO_ASK !== "0"
// pi's tools that only read (docs/cli.md), the browser's but the one that runs code, and those of ONLY_READ
const READING = ["read", "grep", "find", "ls"]
const quiet = (name) => READING.includes(name) || name.startsWith(BROWSER) && name !== RUN_CODE || ONLY_READ.some((server) => name.startsWith(server))
const YES = "Yes"
const ALL = "Yes, and do not ask again in this session"
const NO = "No"

export default function (pi) {
  let all = false
  pi.on("tool_call", async (event, ctx) => {
    const input = event.input ?? {}
    if (event.toolName === "bash") {
      const command = typeof input.command === "string" ? input.command : ""
      const r = spawnSync(KINGO, ["listen-check"], { input: JSON.stringify({ command }), encoding: "utf8" })
      if (r.status === 2) return { block: true, reason: String(r.stderr).trim() }
      if (r.status !== 0) return { block: true, reason: "kingo-pod could not check this command (" + (r.error ?? "exit " + r.status) + "). Tell the student." }
    }
    if (!ASK || all || quiet(event.toolName)) return undefined
    if (!ctx.hasUI) {
      return { block: true, reason: "kingo-pod's pi asks the student before each command and each change, and cannot ask here. Tell the student: kp pi --yolo starts pi without questions." }
    }
    const what = event.toolName === "bash" ? input.command : event.toolName + " " + (input.path ?? JSON.stringify(input))
    const choice = await ctx.ui.select("pi wants to do this:\n\n  " + what + "\n\nAllow it?", [YES, ALL, NO])
    if (choice === YES) return undefined
    if (choice === ALL) {
      all = true
      return undefined
    }
    return { block: true, reason: "The student said no. Ask them what to do instead." }
  })
}
`

func pi(r Request, e Env, f folders, p *Plan, set, inside map[string]string) ([]string, error) {
	// pi keeps its settings, its models and its login in its agent folder
	// (environment-variables.md): one per project, as for the other agents
	set["PI_CODING_AGENT_DIR"] = f.cfg
	inside["XDG_CACHE_HOME"] = f.cache
	// the conversations in the project, as Claude Code's are
	sessions := filepath.Join(r.Dir, "ai-sessions", "pi")
	p.Dirs = append(p.Dirs, sessions)
	set["PI_CODING_AGENT_SESSION_DIR"] = sessions
	// no question to pi.dev for a newer version or its list of models: a
	// fixed copy, and kingo-pod names the model
	set["PI_OFFLINE"] = "1"
	set["KINGO_ASK"] = "1"
	if r.Yolo {
		set["KINGO_ASK"] = "0"
	}

	// kingo-pod's files for pi lie in kingo-pod's own folder of the
	// project, which the agent reads but cannot change: else it could take
	// the questions out before a /reload or the next start
	own := filepath.Join(p.ProfilesDir, "pi")
	p.Dirs = append(p.Dirs, own)
	kingo, _ := json.Marshal(e.Kingo)
	browser, _ := json.Marshal("mcp__" + tools.MCPServer + "__")
	runCode, _ := json.Marshal(tools.RunCode)
	quiet := []string{} // [] in the file, not null
	for _, name := range e.quietServers() {
		quiet = append(quiet, "mcp__"+name+"__")
	}
	onlyRead, _ := json.Marshal(quiet)
	ext := filepath.Join(own, "kingo-pod.ts")
	p.Files[ext] = []byte(piAsk + fmt.Sprintf(piConsts, kingo, browser, runCode, onlyRead) + "\n" + piAskBody)
	// pi follows no @ in AGENTS.md: kingo-pod gives it the briefing's text,
	// as for Codex, with what holds for this start, and pi looks for no
	// AGENTS.md or CLAUDE.md of its own (--no-context-files)
	briefing := filepath.Join(own, "briefing.md")
	p.Files[briefing] = []byte(agentBriefing(r, e))

	// the key's provider and model (piModels), the project's skills, and
	// no settings of the project's own (.pi/), where the agent could ease
	// its next session (--no-approve)
	api := r.keyProvider().APIFor("pi")
	conf, model := piModels(r, api)
	models, err := json.MarshalIndent(conf, "", "  ")
	if err != nil {
		return nil, err
	}
	p.Files[filepath.Join(f.cfg, "models.json")] = append(models, '\n')
	settings, err := json.MarshalIndent(map[string]any{
		"skills": []string{filepath.Join(r.Dir, "ai-skills", "from-kingo-pod"), filepath.Join(r.Dir, "ai-skills", "team")},
	}, "", "  ")
	if err != nil {
		return nil, err
	}
	p.Files[filepath.Join(f.cfg, "settings.json")] = append(settings, '\n')
	// the apps' MCP servers and the project's browser, as tools of their
	// own (exposure direct, mcp.md), not through Code Mode, which would
	// call them from code the model writes
	direct := map[string]any{"exposure": "direct"}
	servers := mcpServers(e, direct, direct)
	mcp, err := json.MarshalIndent(map[string]any{"mcpServers": servers}, "", "  ")
	if err != nil {
		return nil, err
	}
	p.Files[filepath.Join(f.cfg, "mcp.json")] = append(mcp, '\n')
	p.Profile = routeProfile("pi", r, e, f)
	p.Profile.Readable = append(p.Profile.Readable, own)
	if api == provider.Messages {
		p.Profile.KeyHeader = "x-api-key" // piModels says why
	}
	if !r.keyProvider().Local {
		p.inner = []string{"--pi"} // the address of nono's proxy (piSession)
	}
	if len(r.Args) > 0 && slices.Contains(piCommands, r.Args[0]) {
		return r.Args, nil
	}
	// Only kingo-pod's extension: none that pi finds or that its settings
	// name (--no-extensions; an extension of the student's own comes with
	// -e, which loads also then, cli.md)
	argv := []string{"--no-approve", "--no-extensions", "-e", ext, "--no-context-files",
		"--append-system-prompt", briefing, "--provider", piProvider}
	if _, given := optionValue(r.Args, "--model"); !given {
		argv = append(argv, "--model", model) // else the student's (kpp --model <ID>)
	}
	if len(servers) > 0 {
		argv = append(argv, "-e", "builtin:mcp") // --no-extensions takes pi's own too (cli.md)
	}
	if r.Continue {
		argv = append(argv, "--continue") // the newest session of the project (sessions.md)
	}
	return append(argv, r.Args...), nil
}

// piModels is pi's models.json (models.md) for pi's API api: kingo-pod's
// provider with the key's model, or an Anthropic key's
// (piAnthropicModels), and where to compact (contextWindow); and the
// model kpp starts with. nono's stand-in
// for the key is in OPENROUTER_API_KEY, which pi sends where the API wants
// a key, and nono's proxy puts the key in its place: Authorization: Bearer
// for the Chat Completions API, x-api-key for Anthropic's Messages API
// (pi() tells nono). pi's authHeader, its Bearer for the Messages API,
// still sent x-api-key too, which Anthropic refuses (CI run 49580318880).
// A model on this laptop takes no key, and pi asks it at its port itself.
func piModels(r Request, api provider.API) (conf map[string]any, model string) {
	prov := r.keyProvider()
	ids := []string{r.model()}
	p := map[string]any{"api": "openai-completions", "baseUrl": piBase, "apiKey": "$OPENROUTER_API_KEY"}
	if api == provider.Messages {
		p["api"] = "anthropic-messages"
		if r.anthropic() {
			ids = slices.Clone(piAnthropicModels)
		}
	}
	if prov.Local {
		p["baseUrl"], p["apiKey"] = prov.Base(api), localToken
	}
	// the student's model (kpp --model <ID>): pi takes only one its list
	// of kingo-pod's provider names
	m, _ := optionValue(r.Args, "--model")
	if m = strings.TrimPrefix(m, piProvider+"/"); m != "" && !slices.Contains(ids, m) {
		ids = append(ids, m)
	}
	var models []any
	for _, id := range ids {
		models = append(models, map[string]any{"id": id, "name": id, "contextWindow": r.compactAt()})
	}
	p["models"] = models
	return map[string]any{"providers": map[string]any{piProvider: p}}, ids[0]
}

// optionValue is the value of the option in args before a --, after it
// or after =, the last one's for an option given twice; given also for
// an option without a value.
func optionValue(args []string, option string) (value string, given bool) {
	args = agentOptions(args)
	for i, a := range args {
		if v, eq := strings.CutPrefix(a, option+"="); eq {
			value, given = v, true
		} else if a == option {
			value, given = "", true
			if i+1 < len(args) {
				value = args[i+1]
			}
		}
	}
	return value, given
}

// piSession is the agent folder of this start of pi: a new folder in
// tmp with the files of the project's, cfg, and in its models.json
// the address of nono's proxy (OPENROUTER_BASE_URL, which nono sets only
// inside the sandbox) in place of piBase. Two starts in one project have
// two proxies, and one models.json for both would send one start's
// requests to the other's (code review of part W). Such folders of
// starts a week ago go.
func piSession(cfg, base, tmp string) (string, error) {
	if err := checkProxyBase(base); err != nil {
		return "", err
	}
	if cfg == "" || tmp == "" {
		return "", errors.New("pi has no agent folder (PI_CODING_AGENT_DIR) or no folder for temporary files (TMPDIR)")
	}
	old, _ := filepath.Glob(filepath.Join(tmp, "pi-*"))
	for _, o := range old {
		if fi, err := os.Stat(o); err == nil && fi.IsDir() && time.Since(fi.ModTime()) > 7*24*time.Hour {
			os.RemoveAll(o)
		}
	}
	data, err := os.ReadFile(filepath.Join(cfg, "models.json"))
	if err != nil {
		return "", err
	}
	var conf struct {
		Providers map[string]map[string]any `json:"providers"`
	}
	if err := json.Unmarshal(data, &conf); err != nil {
		return "", fmt.Errorf("pi's models.json: %w", err)
	}
	p, ok := conf.Providers[piProvider]
	if !ok || p["baseUrl"] != piBase {
		return "", errors.New("pi's models.json holds no provider of kingo-pod's for nono's proxy")
	}
	p["baseUrl"] = base
	models, err := json.MarshalIndent(conf, "", "  ")
	if err != nil {
		return "", err
	}
	files, err := os.ReadDir(cfg)
	if err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(tmp, "pi-")
	if err != nil {
		return "", err
	}
	models = append(models, '\n')
	for _, file := range files {
		data := models
		if name := file.Name(); name != "models.json" {
			if !file.Type().IsRegular() {
				continue
			}
			if data, err = os.ReadFile(filepath.Join(cfg, name)); err != nil {
				return "", err
			}
		}
		if err := os.WriteFile(filepath.Join(dir, file.Name()), data, 0o600); err != nil {
			return "", err
		}
	}
	return dir, nil
}
