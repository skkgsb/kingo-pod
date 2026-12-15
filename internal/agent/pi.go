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
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/provider"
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
// --pi puts the address there (PiModels).
const piBase = "$OPENROUTER_BASE_URL"

// piAsk is pi's extension of kingo-pod's: it asks before each tool that
// may change something (Frank, 16 Dec 2026: "Erweiterung fragt"), unless pi
// started with --yolo (KINGO_ASK=0), and checks each command with kingo-pod
// listen-check, as Claude Code's hook and OpenCode's plugin do. A tool
// call that an extension blocks does not run (extensions.md, tool_call);
// without a window to ask in (pi -p) it blocks. KINGO_PATH is kingo-pod's
// path, as JSON.
const piAsk = `// kingo-pod writes this file at each start of pi (kpp, kp pi).
// pi asks nothing of its own: this asks before each tool that may change something, unless pi started with --yolo,
// and lets no server start on every network card, where the whole Wi-Fi reaches it (kingo-pod listen-check).
import { spawnSync } from "node:child_process"

const KINGO = KINGO_PATH
const ASK = process.env.KINGO_ASK !== "0"
// pi's tools that only read (docs/cli.md)
const READING = ["read", "grep", "find", "ls"]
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
    }
    if (!ASK || all || READING.includes(event.toolName)) return undefined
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
	ext := filepath.Join(own, "kingo-pod.ts")
	p.Files[ext] = []byte(strings.Replace(piAsk, "KINGO_PATH", string(kingo), 1))
	// pi follows no @ in AGENTS.md: kingo-pod gives it the briefing's text,
	// as for Codex, with what holds for this start, and pi looks for no
	// AGENTS.md or CLAUDE.md of its own (--no-context-files)
	briefing := filepath.Join(own, "briefing.md")
	p.Files[briefing] = []byte(codexBriefing(r, e))

	// the key's provider and model (piModels), the project's skills, and
	// no settings of the project's own (.pi/), where the agent could ease
	// its next session (--no-approve)
	conf, model := piModels(r)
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
	p.Profile = routeProfile("pi", r, e, f)
	p.Profile.Readable = append(p.Profile.Readable, own)
	if !r.keyProvider().Local {
		p.inner = []string{"--pi"} // the address of nono's proxy (PiModels)
	}
	// Only kingo-pod's extension: none that pi finds or that its settings
	// name (--no-extensions; an extension of the student's own comes with
	// -e, which loads also then, cli.md)
	argv := []string{"--no-approve", "--no-extensions", "-e", ext, "--no-context-files",
		"--append-system-prompt", briefing, "--provider", piProvider}
	if !hasOption(r.Args, "--model") {
		argv = append(argv, "--model", model) // else the student's (kpp --model <ID>)
	}
	if r.Continue {
		argv = append(argv, "--continue") // the newest session of the project (sessions.md)
	}
	return append(argv, r.Args...), nil
}

// piModels is pi's models.json (models.md): kingo-pod's provider with the
// key's model, or an Anthropic key's (piAnthropicModels), and where to
// compact (contextWindow); and the model kpp starts with. nono's stand-in
// for the key is in OPENROUTER_API_KEY, which pi sends as Authorization:
// Bearer, and nono's proxy puts the key in its place: the Chat Completions
// API's header, and for Anthropic's Messages API with authHeader, without
// which pi sends it as x-api-key, and Anthropic refuses a request with a
// key in both. A model on this laptop takes no key, and pi asks it at its
// port itself.
func piModels(r Request) (conf map[string]any, model string) {
	prov := r.keyProvider()
	ids := []string{r.model()}
	p := map[string]any{"api": "openai-completions", "baseUrl": piBase, "apiKey": "$OPENROUTER_API_KEY"}
	switch {
	case prov.Local:
		p["baseUrl"], p["apiKey"] = prov.Base(provider.Chat), localToken
	case prov.APIFor("pi") == provider.Messages:
		p["api"], p["authHeader"] = "anthropic-messages", true
		if r.anthropic() {
			ids = piAnthropicModels
		}
	}
	var models []any
	for _, id := range ids {
		models = append(models, map[string]any{"id": id, "name": id, "contextWindow": r.compactAt()})
	}
	p["models"] = models
	return map[string]any{"providers": map[string]any{piProvider: p}}, ids[0]
}

// hasOption reports whether args name the option, as it is or with =,
// before a --.
func hasOption(args []string, option string) bool {
	for _, a := range agentOptions(args) {
		if a == option || strings.HasPrefix(a, option+"=") {
			return true
		}
	}
	return false
}

// PiModels puts the address of nono's proxy (OPENROUTER_BASE_URL, which
// nono sets only inside the sandbox) into the models.json that kingo-pod
// wrote for pi in its agent folder dir, in place of piBase.
func PiModels(dir, base string) error {
	if !strings.HasPrefix(base, "http://") && !strings.HasPrefix(base, "https://") || strings.ContainsAny(base, "\"\\'\n\r\t ") {
		return fmt.Errorf("the sandbox gave no address for the model (OPENROUTER_BASE_URL is %q)", base)
	}
	if dir == "" {
		return errors.New("pi has no agent folder (PI_CODING_AGENT_DIR)")
	}
	path := filepath.Join(dir, "models.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var conf struct {
		Providers map[string]map[string]any `json:"providers"`
	}
	if err := json.Unmarshal(data, &conf); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	p, ok := conf.Providers[piProvider]
	if !ok || p["baseUrl"] != piBase {
		return fmt.Errorf("%s holds no provider of kingo-pod's for nono's proxy", path)
	}
	p["baseUrl"] = base
	out, err := json.MarshalIndent(conf, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(out, '\n'), 0o600)
}
