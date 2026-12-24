package apps

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// Hermes Agent by Nous Research as an app of a course (part V; Frank, 15
// Dec 2026: "Pro Kurs, wie n8n"; the key "Aus kps Schlüsseln"; Telegram
// through "Hermes' Assistent"; "Dazu einen Ordner"). Yanbo's sixth
// session wants an agent that answers in Telegram and runs a job at 8:00
// each day. It cannot run in kp's sandbox: Hermes' gateway binds a Unix
// socket, which kp's lock refuses under Linux. So it runs in a container
// of its own, from Nous's own image, which Hermes' SECURITY.md calls "the
// supported posture", while the course's apps run:
//
//   - its gateway (gateway run): s6 in the image keeps it running and
//     starts it again after a crash; the cron jobs run inside it, which
//     looks each minute for one that is due, at the laptop's time (TZ);
//   - apart from the course's network, with Podman's own way out for a
//     container alone (App.Apart): Telegram, the model's provider and the
//     web, none of the course's apps (on a Mac it still reaches their
//     ports, through Podman's machine: docs/sandbox.md);
//   - no port on the laptop: Telegram needs none (long polling), and its
//     API on 8642 stays on the container's own loopback;
//   - a file system it can only read, beside its volume and its folder,
//     and of root's capabilities only those its start needs to hand
//     everything to its user, UID 10000 (hermesArgs);
//   - its folder ~/hermes/<course> at /opt/data/workspace, outside every
//     project, which no agent of kp's sandbox reaches; under rootless
//     Podman its user is the student there (App.KeepID).
//
// kp puts the project's key into Hermes' .env in its volume, through
// stdin, never on a command line (setUpHermes). Hermes runs all the time,
// so the key stays there, also one that kp keeps behind Touch ID; the
// guides say so. kp hermes runs Hermes' own command in the container
// (HermesExec), so that Hermes' docs hold as they are, the setup of
// Telegram too (hermes gateway setup).

func init() {
	appHooks["hermes"] = hooks{
		args:    hermesArgs,
		command: []string{"gateway", "run"},
		setUp: func(ctx context.Context, m *Manager, c Course, sec *Secrets, save func() error) error {
			return m.setUpHermes(ctx, c, sec, save)
		},
	}
}

// hermesArgs are Hermes' locks. Its image starts as root: s6-overlay's
// init, and Hermes' hook, which hands its folders to its user and then
// drops to it (docker/stage2-hook.sh, main-wrapper.sh of v1.0.4). Those
// need CHOWN, DAC_OVERRIDE, FOWNER, SETUID, SETGID, and KILL to stop
// what runs as that user. Podman puts a folder in memory on /run and /tmp
// (--read-only-tmpfs, on by default), where s6 and the gateway's socket
// live. Its browser wants 1 GB of shared memory (Hermes' docker.md).
var hermesArgs = []string{"--read-only", "--cap-drop", "all", "--cap-add", "CHOWN,DAC_OVERRIDE,FOWNER,SETUID,SETGID,KILL",
	"--security-opt", "no-new-privileges", "--shm-size", "1g"}

// hermesBin is Hermes' command in its image: as root it drops to Hermes'
// user itself (docker/hermes-exec-shim.sh).
const hermesBin = "/opt/hermes/bin/hermes"

// HermesWaits reports whether kp hermes waits for Hermes' gateway
// (WaitForHermes) before Hermes' command with args: a chat needs it, and
// a change of its settings while it starts may be lost, as its start
// writes them too (CI run 49578463436: the model the test had set was
// gone after kp down and kp up). Not hermes gateway …, which sets the
// gateway up or looks at it, also when it does not start, nor --help.
func HermesWaits(args []string) bool {
	return len(args) == 0 || args[0] != "gateway" && !strings.HasPrefix(args[0], "-")
}

// HermesExec is the podman command line that runs Hermes' command with
// args in the container name: with a terminal when tty, as kp hermes
// does in one.
func HermesExec(name string, tty bool, args []string) []string {
	out := []string{"exec", "-i"}
	if tty {
		out = append(out, "-t")
	}
	return slices.Concat(out, []string{name, hermesBin}, args)
}

// Hermes is the container of the Hermes that runs: the course's whose apps
// run, as only one course's run at a time; "" when none runs.
func (m *Manager) Hermes(ctx context.Context) (string, error) {
	list, err := containers(ctx, m.Podman)
	if err != nil {
		return "", err
	}
	for _, k := range list {
		if a, ok := appOf(k.Name); ok && a.Name == "hermes" && k.State == "running" {
			return k.Name, nil
		}
	}
	return "", nil
}

// hermesRoute is where Hermes sends the key and which model it asks: the
// lines of model in its config.yaml (Hermes' providers.md of v1.0.4).
type hermesRoute struct {
	Provider string // "openrouter", "anthropic", "custom"
	Base     string // the address of the API Hermes asks; "" for Anthropic's, which Hermes knows
	Model    string
	Env      string // the variable of Hermes' .env that holds the key
}

// hermesAnthropicModel is the model Hermes asks with an Anthropic key for
// which the project names none: the one Hermes' docs name for it
// (providers.md of v1.0.4, "Anthropic (Native)").
const hermesAnthropicModel = "claude-sonnet-4-6"

// hermesRouteOf is the route of a key at the provider p, for the model
// the project names ("" for none), and its rank among the project's keys:
// OpenRouter's first, then Anthropic's, then one at the address of a
// provider that speaks OpenAI's Chat Completions API and names a model
// (Hermes' provider custom). ok is false for a key Hermes cannot take.
func hermesRouteOf(p provider.Provider, model string) (r hermesRoute, rank int, ok bool) {
	r.Model = model
	switch {
	case p.Named() && p.Speaks(provider.Chat) && model != "":
		r.Provider, r.Base, r.Env = "custom", p.Base(provider.Chat), "KP_MODEL_API_KEY"
		return r, 2, true
	case p.Named():
		return r, 0, false
	case p.Kind == provider.OpenRouter.Kind:
		r.Provider, r.Base, r.Env, r.Model = "openrouter", p.Base(provider.Chat), "OPENROUTER_API_KEY", cmp.Or(model, keys.KingoModel)
		return r, 0, true
	case p.Kind == provider.Anthropic.Kind:
		r.Provider, r.Env, r.Model = "anthropic", "ANTHROPIC_API_KEY", cmp.Or(model, hermesAnthropicModel)
		return r, 1, true
	}
	return r, 0, false
}

// HermesTakes reports whether Hermes can take a key at the provider p,
// with the model a course's line names for it (hermesRouteOf); kp course
// build asks it.
func HermesTakes(p provider.Provider, model string) bool {
	_, _, ok := hermesRouteOf(p, model)
	return ok
}

// hermesKey is the project's key Hermes takes, of those the course gives
// it, and its route: the first by hermesRouteOf's rank; ok is false for
// none.
func hermesKey(c Course) (k Key, r hermesRoute, ok bool) {
	k, ok = bestKey(c, "hermes", func(k Key) (int, bool) {
		_, rank, ok := hermesRouteOf(k.Provider, k.Model)
		return rank, ok
	})
	if ok {
		r, _, _ = hermesRouteOf(k.Provider, k.Model)
	}
	return k, r, ok
}

// bestKey is the project's key that the course gives app with the lowest
// rank, of those rank takes; ok is false for none.
func bestKey(c Course, app string, rank func(Key) (int, bool)) (k Key, ok bool) {
	best := 0
	for _, each := range c.Keys {
		if !slices.Contains(each.Apps, app) {
			continue
		}
		if r, can := rank(each); can && (!ok || r < best) {
			best, k, ok = r, each, true
		}
	}
	return k, ok
}

// settings are r's lines for hermes config set, the provider first: then
// Hermes drops the address of the provider before, which the new one does
// not own (hermes_cli/config_route_guard.py).
func (r hermesRoute) settings() []string {
	out := []string{"model.provider", r.Provider}
	if r.Base != "" {
		out = append(out, "model.base_url", r.Base)
	}
	if r.Provider == "custom" {
		out = append(out, "model.key_env", r.Env)
	}
	return append(out, "model.default", r.Model)
}

// hermesKeyText is what a key may hold to go into Hermes' .env as it is:
// python-dotenv takes such a line without quotes.
var hermesKeyText = regexp.MustCompile(`^[A-Za-z0-9._~+/=:-]+$`)

// hermesEnvScript puts the line NAME=key into Hermes' .env, the key from
// stdin, in place of the line it had, and takes out the lines of the
// names after it; for NAME "" no line goes in. It writes a new file,
// readable by Hermes' user alone, as Hermes keeps it, and runs as that
// user.
const hermesEnvScript = `import os, sys
name, drop, key = sys.argv[1], sys.argv[2:], sys.stdin.read().strip()
path = "/opt/data/.env"
try:
    lines = open(path).read().splitlines()
except FileNotFoundError:
    lines = []
lines = [l for l in lines if not any(l.startswith(n + "=") for n in [name] + drop if n)]
if name:
    lines.append(name + "=" + key)
fd = os.open(path + ".kp", os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
with os.fdopen(fd, "w") as f:
    f.write("\n".join(lines) + "\n")
os.replace(path + ".kp", path)
`

// hermesSetScript runs hermes config set for each pair of its arguments.
const hermesSetScript = `set -e
while [ $# -gt 1 ]; do ` + hermesBin + ` config set "$1" "$2" >/dev/null; shift 2; done`

// hermesTries is how often kp gives Hermes its model when a line of it is
// gone after. After its first start Hermes goes on installing its default
// plugins and notes each in config.yaml, and config set takes no lock
// against that (hermes_cli/default_plugins.py and config.py of v1.0.4):
// kp's model.provider was gone once (CI run 51583570748, 24 Dec 2026).
const hermesTries = 3

// errHermesLost: Hermes has the key, but did not keep the model's lines.
var errHermesLost = errors.New("Hermes did not keep the model")

// hermesSlot is where kp notes the key it gave Hermes: "NAME sum", the
// variable of Hermes' .env that holds it, and a sum of the key and its
// route, so that kp can take the key out again.
var hermesSlot = slot("hermes", "model")

// setUpHermes gives Hermes the project's key and its model (hermesKey),
// when they changed since kp gave them, or its .env lost the key: kp's
// lines go into Hermes' .env and config.yaml, and Hermes starts again to
// read them. A model the student chose in Hermes since stays, until the
// key or its model changes. Without a key Hermes can use, it says so, and
// the key kp gave Hermes before goes out of it: the student took it from
// the project, or the course from Hermes.
func (m *Manager) setUpHermes(ctx context.Context, c Course, sec *Secrets, save func() error) error {
	name := c.Container("hermes")
	gave, _, _ := strings.Cut(sec.Sums[hermesSlot], " ")
	k, r, ok := hermesKey(c)
	if !ok {
		const how = " kp projects gives the project a key; a course gives Hermes its key when its line for the key names hermes."
		if gave == "" {
			m.say("! Hermes got no key for a model from kingo-pod: the project has none that Hermes can use." + how)
			return nil
		}
		if err := m.hermesEnv(ctx, name, "", "", gave); err != nil {
			return err
		}
		delete(sec.Sums, hermesSlot)
		if err := save(); err != nil {
			return err
		}
		m.say("! kingo-pod took its key out of Hermes: the project has none that Hermes can use any more." + how)
		return m.hermesRestart(ctx, c)
	}
	_, err := output(ctx, m.Podman, nil, "exec", "-u", "hermes", name, "grep", "-q", "^"+r.Env+"=", "/opt/data/.env")
	put := func() error { return m.hermesPut(ctx, c, k, r, gave) }
	err = sec.put(hermesSlot, r.Env+" "+sumOf(r, k.Sum), err == nil, put, put, save)
	if errors.Is(err, errHermesLost) {
		m.say("! Hermes did not keep the model kingo-pod gave it. The next kp up tries again.")
		// the variable without its sum: kp can take the key out, and does
		// not take the model for given
		return sec.note(hermesSlot, r.Env, save)
	}
	if m.skipKey(ctx, "Hermes", err) {
		return nil
	}
	return err
}

// hermesPut writes the key k and the route r into the course c's Hermes,
// in place of the key in the variable gave that kp gave it before, and
// starts it again; errHermesLost when it has the key without the model.
func (m *Manager) hermesPut(ctx context.Context, c Course, k Key, r hermesRoute, gave string) error {
	name := c.Container("hermes")
	v, err := k.open(ctx)
	if err != nil {
		return err
	}
	if !hermesKeyText.MatchString(v) {
		return fmt.Errorf("Hermes cannot take your %s key: it holds a character other than letters, digits and . _ ~ + / = : -", k.Kind)
	}
	drop := slices.DeleteFunc([]string{gave}, func(n string) bool { return n == "" || n == r.Env })
	if err := m.hermesEnv(ctx, name, r.Env, v, drop...); err != nil {
		return err
	}
	kept := false
	for try := 0; try < hermesTries && !kept; try++ {
		if _, err := output(ctx, m.Podman, nil, slices.Concat([]string{"exec", name, "sh", "-c", hermesSetScript, "sh"}, r.settings())...); err != nil {
			return err
		}
		kept = m.hermesHas(ctx, name, r)
	}
	if err := m.hermesRestart(ctx, c); err != nil {
		return err
	}
	if !kept {
		return errHermesLost
	}
	return nil
}

// hermesHas reports whether the config.yaml of the Hermes in the container
// name has r's lines: all read at once, for each call of hermes takes
// seconds, and --raw, as Hermes masks what looks like a key. Without a
// model in it, hermes config get fails.
func (m *Manager) hermesHas(ctx context.Context, name string, r hermesRoute) bool {
	out, err := output(ctx, m.Podman, nil, "exec", name, hermesBin, "config", "get", "model", "--json", "--raw")
	var has map[string]any
	if err != nil || json.Unmarshal(out, &has) != nil {
		return false
	}
	for i, want := 0, r.settings(); i < len(want); i += 2 {
		if has[strings.TrimPrefix(want[i], "model.")] != want[i+1] {
			return false
		}
	}
	return true
}

// hermesEnv runs hermesEnvScript in the container name: the line set=key
// into Hermes' .env, the key through stdin, and the lines of drop out.
// kp's every change of Hermes begins here, once Hermes' gateway is up:
// its start writes the settings too, and a line kp wrote meanwhile may be
// gone (CI run 49578463436, with the test's own lines).
func (m *Manager) hermesEnv(ctx context.Context, name, set, key string, drop ...string) error {
	m.WaitForHermes(ctx, name)
	_, err := output(ctx, m.Podman, strings.NewReader(key), slices.Concat([]string{"exec", "-i", "-u", "hermes", name, "/usr/local/bin/python3", "-I", "-c", hermesEnvScript, set}, drop)...)
	return err
}

// hermesRestart starts the course c's Hermes again, so that it reads its
// .env anew.
func (m *Manager) hermesRestart(ctx context.Context, c Course) error {
	hermes, _ := Lookup("hermes")
	_, err := output(ctx, m.Podman, nil, "restart", "-t", hermes.wait(), c.Container("hermes"))
	return err
}

// hermesWait is how long WaitForHermes waits at most, and hermesEvery
// how often it asks.
var hermesWait, hermesEvery = 2 * time.Minute, 2 * time.Second

// WaitForHermes waits until the gateway of the Hermes in the container
// name is ready, and says so when it waits, and when in vain: right after
// a start, Hermes' chat finds no gateway yet ("service_manager_unavailable",
// CI run 49558237166), and its start writes its settings, so that a line
// set meanwhile may be gone (CI run 49578463436). kp hermes waits before
// Hermes' commands, and kp up before it writes Hermes' key, at the first
// start and at a change of the key; the agents wait for none. It waits
// until hermesWait after the container's start at most: a gateway that
// is not ready then does not start any more, as with a wrong token for
// Telegram (Hermes' docs, "Gateway internals": exit 78), and kp hermes
// doctor or logs, which show why, should not wait for it.
func (m *Manager) WaitForHermes(ctx context.Context, name string) {
	deadline := time.Now().Add(hermesWait)
	out, _ := output(ctx, m.Podman, nil, "container", "inspect", "--format", "{{.State.StartedAt.Unix}}", name)
	if started, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64); err == nil && started > 0 {
		if end := time.Unix(started, 0).Add(hermesWait); end.Before(deadline) {
			deadline = end
		}
	}
	for asked := 0; ; asked++ {
		// "Exit 0 means ready" (Hermes' cli-commands.md of v1.0.4), with
		// its own deadline, and one for podman's exec, which a stuck
		// machine on a Mac can hold up
		ask, cancel := context.WithTimeout(ctx, 30*time.Second)
		_, err := output(ask, m.Podman, nil, "exec", name, hermesBin, "gateway", "ensure", "--timeout", "20")
		cancel()
		switch {
		case err == nil:
			return
		case time.Now().After(deadline):
			m.say("! Hermes' gateway does not run. See why with: kp logs hermes")
			return
		case asked == 0:
			m.say("Hermes is starting. kingo-pod waits for it, %s at most.", hermesWait)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(hermesEvery):
		}
	}
}
