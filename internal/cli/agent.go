package cli

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	mathrand "math/rand/v2"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/browser"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/fetch"
	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
	"github.com/skkgsb/kingo-pod/v2/internal/settings"
	"github.com/skkgsb/kingo-pod/v2/internal/shell"
	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
	"github.com/skkgsb/kingo-pod/v2/internal/tools"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

func (a *App) agentCmds() []*cobra.Command {
	var out []*cobra.Command
	start := func(name, agent string, again bool) *cobra.Command {
		own := " [--key <name>] [--yolo]"
		if shortcut.TakesLogin(agent) {
			own += " [--login]" // Claude Code only; not with --key
		}
		return &cobra.Command{
			Use:                name + " [<folder>]" + own + " [--continue] [--read <folder>] [--write <folder>] [--nono '<flags>'] [what the agent gets]",
			Short:              "start " + agent + " in the sandbox",
			Hidden:             true, // the help names them in a section of their own
			DisableFlagParsing: true, // everything after kp's options goes to the agent
			RunE: func(c *cobra.Command, args []string) error {
				return a.startAgent(c.Context(), agent, args, again)
			},
		}
	}
	for _, s := range shortcut.All {
		// kpc as the last start in the project (again), and the agent by
		// name with only the switches its line names (Frank, 12 Dec 2026:
		// kp claude; part O)
		out = append(out, start(s.Name, s.Agent, true), start(s.Agent, s.Agent, false))
	}
	out = append(out, &cobra.Command{
		Use:    "listen-check",
		Short:  "refuse a command that would listen on every network card (the agents' hook and plugin run this)",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return a.listenCheck()
		},
	})
	out = append(out, &cobra.Command{
		Use:                "sandbox-exec [--opencode-server <port> | --codex | --pi] -- <program> …",
		Short:              "start the agent inside the sandbox (nono runs this)",
		Hidden:             true,
		DisableFlagParsing: true,
		RunE: func(_ *cobra.Command, args []string) error {
			port, inner := "", ""
			switch {
			case len(args) >= 2 && args[0] == "--opencode-server":
				port, args = args[1], args[2:]
			case len(args) >= 1 && (args[0] == "--codex" || args[0] == "--pi"):
				inner, args = args[0], args[1:]
			}
			if len(args) > 0 && args[0] == "--" {
				args = args[1:]
			}
			if len(args) == 0 {
				return usageError{"sandbox-exec needs a program to start"}
			}
			if a.GOOS == "linux" {
				if err := sandbox.LockUnixSockets(); err != nil {
					return fmt.Errorf("kingo-pod could not start the agent with the lock that the sandbox needs. The error was: %w. Send these lines and the output of kp status --all to your teacher", err)
				}
				os.Setenv("PATH", sandbox.OpenPath(os.Getenv("PATH")))
			}
			if inner != "" {
				argv, set, err := agent.Inside(inner, args, os.Getenv)
				if err != nil {
					return fmt.Errorf("%w. Send these lines and the output of kp status --all to your teacher", err)
				}
				for k, v := range set {
					os.Setenv(k, v) // the process is the agent's next
				}
				args = argv
			}
			env := os.Environ()
			if port == "" {
				return fmt.Errorf("kingo-pod could not start the agent: %w", sandbox.Exec(args, env))
			}
			// the server and OpenCode share a password no other program knows
			env = append(env, "OPENCODE_PASSWORD="+rand.Text())
			code, err := sandbox.RunWithServer(agent.OpenCodeServer(args[0], port), args, env)
			if err != nil {
				if portTaken(port) {
					// the kp outside starts it once more; what the server
					// said stays on the screen, for a second failure
					fmt.Fprintf(a.Err, "kp: OpenCode did not start: %v\n", err)
					return exitCode(agent.PortTaken)
				}
				return fmt.Errorf("OpenCode did not start: %w", err)
			}
			if code == agent.PortTaken {
				code = 1 // only kp's own word means a taken port
			}
			if code != 0 {
				return exitCode(code)
			}
			return nil
		},
	})
	return out
}

// startAgent starts the agent name with the start line args; again: as
// the agent's last start in the project did, with its --yolo, --continue
// and --nono (kpc), else with only those in args (kp claude).
func (a *App) startAgent(ctx context.Context, name string, args []string, again bool) error {
	opts, err := splitStart(args)
	if err != nil {
		return err
	}
	login, args := opts.login, opts.rest
	if err := agent.CheckLine(agent.Request{Agent: name, Login: login, Continue: opts.cont, Args: args}); err != nil {
		return usageError{err.Error()}
	}
	if login && opts.key != "" {
		return usageError{"--key and --login do not go together: with --login, " + versions.Label(name) + " takes your own login and no key"}
	}
	p, l, err := a.projectFor(opts.want)
	if err != nil || p == nil {
		return err
	}
	opts = a.switchesAgain(p, name, opts, again)
	yolo, nonoFlags := opts.yolo, opts.nonoFlags
	// --login is kept like a key (namedKey): the next start without --key
	// takes the login again (Frank, 13 Dec 2026: "wenn ich zuletzt mit kp
	// claude --login eingeloggt war, dann sollte kpc auch mit login
	// arbeiten"). chose says a new choice, once the list keeps it.
	var chose string
	switch {
	case login && p.AgentKeys[name] != project.Login:
		chose = a.takeLogin(l, p, name)
	case !login && opts.key == "" && takesLogin(p, name):
		login = true
		fmt.Fprintf(a.Err, "%s takes your Claude login, as you chose. For a key: %s\n", versions.Label(name), a.backToKey(l, p, name))
	}
	if opts.cont && !agent.Started(a.Places, name, p.ID) {
		// no session to go on with, and Claude Code would stop: "No
		// conversation found to continue" (the playground, a course's
		// project, the right-click entry "last session" on a new folder;
		// Frank, 12 Dec 2026: at the agent's first start in the project,
		// by kp's own folder, not by the agent's sessions)
		fmt.Fprintln(a.Err, "kingo-pod starts a new session: "+versions.Label(name)+" has not run in this project yet.")
		opts.cont = false
	}
	read, write, err := a.startFolders(l, p, opts.read, opts.write)
	if err != nil {
		return err
	}
	if !a.DryRun() {
		// a shared hold: kp setup --touch-id waits for no agent, and no
		// agent starts while it changes the keys
		unlock, err := a.holdAgents()
		if err != nil {
			return err
		}
		defer unlock()
		// and p, which kp does not delete under the agent
		leave, err := a.holdProject(p)
		if err != nil {
			return err
		}
		defer leave()
	}
	// the key first, which asks nothing; then Touch ID, if it guards the
	// keys, before the apps start: a cancel stops here, and the apps do
	// not ask once more (the opener remembers it)
	var key keys.Key
	var kf *keys.File
	var checks keys.Checks
	var to keyModel // where the key goes, and the model there, for its check
	var ms *models
	if !login {
		key, kf, checks, ms, err = a.findKey(ctx, l, p, name, opts.key, &chose)
		switch {
		case errors.Is(err, errLoginInstead):
			login, chose = true, a.takeLogin(l, p, name)
		case err != nil:
			return err
		}
	}
	if login && !a.DryRun() {
		// a login of kp 2.0.0-rc.25 and before, without a new login (part M3)
		if err := a.moveOldLogin(ctx); err != nil {
			return err
		}
	}
	if !login {
		to = ms.of(key, p)
		to.Provider = ms.providerOf(key, p) // also OpenRouter and Anthropic
		if to.Provider.Local && !a.DryRun() {
			if err := a.localAtStart(ctx, ms, key.Name, to, name); err != nil {
				return err
			}
		}
		if key.IsSealed() && !a.DryRun() {
			if _, err := a.opener().Identity(ctx, kf.Seal); err != nil {
				return fmt.Errorf("%w. The agent did not start", keysHint(err))
			}
		}
	}
	// the course's apps, LibreOffice and a new version of the course:
	// beside the check of the key. LibreOffice as the course on this laptop
	// has it: a version that comes now counts from the next start, as for
	// its apps. The CI's stand-in answers at LibreOffice's port on a Mac,
	// whose runners have no Podman (test/sandbox/libreoffice_test.go).
	office := a.libreOfficeOn(p)
	standIn := office && a.Getenv("KINGO_TEST_OFFICE") == "stand-in"
	var officeSide *sideStart
	if office && !standIn {
		officeSide = officeStart()
	}
	// the document search, when the project's agents have it (plan 3,
	// part B)
	docs := a.searchFor(ctx, p)
	elsewhere := a.searchViaFor(ctx, p) // on other computers
	started := a.startApps(ctx, p, officeSide, docs.start())
	lk := a.lookAtCourse(ctx, p)
	defer lk.close()

	req := agent.Request{Agent: name, Yolo: yolo, Login: login, Continue: opts.cont, Dir: p.Dir, Args: args, ID: p.ID, Read: read, Write: write, Nono: nonoFlags}
	if !login {
		if err := a.checkAtStart(ctx, kf, key, to, checks); err != nil {
			return err
		}
		req.KeyID = key.ID()
	}
	a.takeCourse(lk)
	started.wait(ctx, a)
	officeUp := officeSide.answers() || standIn && !a.DryRun()
	// kingo's files again at each start: new briefing files and skills,
	// and the course's
	c, spec, err := a.ensure(p)
	if err != nil {
		return err
	}
	// what the laptop lacks beside LibreOffice, asked before the agent
	// starts, where a warning would scroll away
	if req.LibreOffice = office; office {
		a.offerLibreOffice(ctx, a.Err, a.interactive())
	}
	if p.Course != "" { // and the course's programs, such as ffmpeg
		a.offerPrograms(a.Err, p.Course, spec, a.interactive())
	}
	// the courses on this laptop, read once: their apps' ports, and the
	// model of the key, with the project's course as ensure took it, so
	// that a version that came just now counts (simplify of 7q)
	onLaptop := a.coursesHere()
	if !login {
		forModel := maps.Clone(onLaptop)
		if p.Course != "" {
			forModel[p.Course] = spec
		}
		// a models.toml kp cannot read stops only a start with a key of
		// one's own, whose model it names (final code review of 7q)
		ms, err := a.loadModels(l, func() map[string]*course.Spec { return forModel })
		km := ms.of(key, p)
		switch {
		case km.From == fromBroken:
			return err
		case km.CourseErr != nil: // a course key's only (ofCourse)
			// here, after the start took a new version of the course,
			// which may be readable
			return unreadCourse(key, km)
		case err != nil:
			fmt.Fprintf(a.Err, "! %v.\n", err)
		}
		req.Model = km.Model
		// the provider of the key, at the addresses of the course's newest
		// version; a key whose provider kp does not know goes nowhere
		if req.Provider = ms.providerOf(key, p); req.Provider.Kind == "" {
			return fmt.Errorf("kingo-pod does not know where your key %q goes: no course on this laptop names a provider of the kind %s for the agents now", key.Name, key.Kind)
		}
	}
	if err := a.saveProjects(l); err != nil {
		return err
	}
	if chose != "" {
		fmt.Fprintln(a.Err, chose)
	}
	a.setLast(p)

	s, err := settings.Load(a.Places.SettingsFile())
	if err != nil {
		return err
	}
	nono, err := a.program(ctx, "nono")
	if err != nil {
		return err
	}
	prog, err := a.program(ctx, name)
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if r, err := filepath.EvalSymlinks(self); err == nil {
		self = r
	}
	tdir, read, ready := a.writeTools(ctx, a.psqlFor(self))
	if pkgs := a.browserNeeds(ctx); len(pkgs) > 0 {
		fmt.Fprintln(a.Err, "! "+lacksPackages(pkgs))
	}
	// the project's browser, when its programs are there this start
	browserMCP := ""
	switch {
	case p.Browser && ready:
		browserMCP = tools.MCPCommand(tdir)
	case p.Browser:
		fmt.Fprintln(a.Err, "! The agent starts without its browser this time: kingo-pod could not set it up (see above).")
	}
	// the key's session first, so that every plan has its variables
	var sessEnv []string
	if key.IsSealed() && !a.DryRun() {
		// Touch ID asked once, in keyFor; kp holds the opened file key for
		// nono until the session ends (part 7d)
		id, err := a.opener().Identity(ctx, kf.Seal)
		if err != nil {
			return err
		}
		sess := &keys.Session{File: a.Places.KeysFile(), ID: key.ID(), Key: id, Peer: a.KeyPeer, Log: a.Log.Info}
		if sess.Peer == nil {
			sess.Peer = keys.NonoChild(nono, self, key.ID())
		}
		if err := sess.Serve(a.keySockets()); err != nil {
			return fmt.Errorf("kingo-pod could not hold your key for the session: %w", err)
		}
		defer func() {
			sess.Close()
			a.Log.Info("key session", "answers", sess.Served())
		}()
		sessEnv = sess.Env()
	}
	elsewhere.wait(a)
	req.Search, req.SearchAt = docs.forAgent(), elsewhere.forAgent(p)
	appPorts := appPorts(onLaptop, l)
	up, upCA := modelUpstream(a.Getenv)
	cache, _ := strconv.Atoi(a.Getenv("KINGO_TEST_KEY_CACHE")) // the CI's short cache of the key; 0: nono's
	env := agent.Env{
		Places: a.Places, GOOS: a.GOOS, Kingo: self, Nono: nono, Program: prog,
		NonoList: s.NonoList, Upstream: up, UpstreamCA: upCA, SearchCA: a.Getenv("KINGO_TEST_SEARCH_CA"), Parent: a.Environ(), WSL: a.WSL,
		Tools: tdir, ToolsRead: read, DevPort: a.devPort(appPorts, req.Provider.Ports()), AppPorts: appPorts, Apps: a.agentApps(p, officeUp, docs, elsewhere),
		KeyCache:   max(cache, 0),
		BrowserMCP: browserMCP,
	}
	// build makes the plan; OpenCode's server gets a port each time, never
	// the one before (agent.PortTaken)
	build := func() (agent.Plan, error) {
		if err := a.ownFolder(p.Dir); err != nil { // Prepare makes the agent's folders there
			return agent.Plan{}, err
		}
		if name == "opencode" {
			// as late as can be: until the server takes it, another
			// program could
			port, err := freePort(append([]int{env.ServerPort, env.DevPort}, env.AppPorts...))
			if err != nil {
				return agent.Plan{}, fmt.Errorf("kingo-pod found no free port for OpenCode's server: %w", err)
			}
			env.ServerPort = port
		}
		plan, err := agent.Build(req, env)
		if err != nil {
			return plan, err
		}
		plan.Env = append(plan.Env, sessEnv...)
		return plan, nil
	}
	plan, err := build()
	if err != nil {
		return err
	}
	if err := plan.Prepare(); err != nil {
		return err
	}
	if len(nonoFlags) > 0 {
		// at every start with them, kpc's too (part Q; Frank, 15 Dec
		// 2026: "Warnzeilen bei jedem Start")
		shown := make([]string, len(nonoFlags))
		for i, f := range nonoFlags {
			shown[i] = quoteArg(f)
		}
		fmt.Fprintln(a.Err, "! --nono gives nono flags that kingo-pod does not check: "+strings.Join(shown, " ")+"\n"+
			"  With them, kingo-pod's locks may not hold. The agent may read your keys,\n"+
			"  reach your other projects, or put a program where it runs outside the\n"+
			"  sandbox. No test of kingo-pod covers these flags.")
	}
	// with --nono, kp says nothing of what the agent cannot reach: its
	// flags may open it
	switch {
	case yolo && len(nonoFlags) > 0:
		fmt.Fprintln(a.Err, "  With --yolo, the agent asks no questions, and it can reach every port on this laptop.")
	case yolo:
		fmt.Fprintln(a.Err, "  With --yolo, the agent asks no questions, and it can reach every port on this laptop.\n"+
			"  Without --yolo, it asks before it acts. Then it reaches only your dev server and the apps of the course.")
	case len(nonoFlags) == 0:
		if note := agent.AsklessNote(req); note != "" {
			fmt.Fprintln(a.Err, "  "+note)
		}
	}
	if a.DryRun() {
		fmt.Fprint(a.Out, "dry run: kingo-pod would start "+name+", "+plan.Show())
		return nil
	}
	if login {
		// after the dry run, which changes no file of the login, and after
		// moveOldLogin, whose stand-ins it may give (part M3b)
		a.shareLogin(p.ID)
	}
	// kingo waits for the session, to commit after it (Skizze, "Projekt-Ordner")
	if s.Commits {
		a.commit(p.Dir, project.MsgBefore, c.OutOfGit()...)
	}
	saving := a.sessionBackup(ctx, p, c.OutOfGit(), started)
	// spawn looks at the folders once more: the apps, Touch ID, the
	// downloads and the commit took their time, and an agent of another
	// project may have swapped one for a link meanwhile
	spawn := func() (int, error) {
		for _, dir := range slices.Concat(req.Read, req.Write) {
			if folder.Still(dir) != nil {
				return 0, fmt.Errorf("the way to %s changed while kingo-pod started the agent. Start it again", a.short(dir))
			}
		}
		if err := a.ownFolder(p.Dir); err != nil { // not Still: the student may have moved ~/projects and left a link
			return 0, err
		}
		return a.Spawn(plan.Dir, plan.Argv[0], plan.Argv, plan.Env)
	}
	a.Log.Info("start", "agent", name, "yolo", yolo, "login", login, "nono", sandbox.Names(nonoFlags))
	began := time.Now()
	code, err := spawn()
	if err == nil && code == agent.PortTaken && name == "opencode" {
		// once more, with another port (Frank, 8 Dec: "Beheben")
		fmt.Fprintln(a.Err, "  Another program took the port of OpenCode's server just now. kingo-pod starts OpenCode once more, on another port.")
		a.Log.Info("start again", "agent", name, "why", "port taken")
		if plan, err = build(); err == nil {
			err = plan.Prepare()
		}
		if err == nil {
			began = time.Now()
			code, err = spawn()
		}
	}
	took := time.Since(began)
	if err == nil {
		a.Log.Info("end", "agent", name, "code", code, "seconds", int(took.Seconds()))
	}
	if s.Commits && err == nil { // else no session ran
		a.commit(p.Dir, project.MsgAfter, c.OutOfGit()...)
	}
	saving.wait(a, "before this session")
	if err != nil {
		return fmt.Errorf("the sandbox did not start: %w", err)
	}
	if code == agent.PortTaken && name == "opencode" {
		return errors.New("OpenCode did not start: another program took the port of its server twice. Start OpenCode once more")
	}
	if len(args) == 0 { // not kpx exec and the like, whose end a script reads
		if note := endNote(versions.Label(name), code, took); note != "" {
			fmt.Fprintln(a.Err, note)
		}
	}
	if code != 0 {
		return exitCode(code)
	}
	return nil
}

// quickEnd is how soon a session's end looks like no session at all.
const quickEnd = 10 * time.Second

// endNote says how the session of the agent label ended, when the student
// may not have seen why: with an error code, or right after its start. In
// Frank's hand test of rc.36, the prompt came back twice and no agent had
// shown; nono is silent (-s), and kp said nothing either. "" for any other
// end, also by a signal, such as a closed window's.
func endNote(label string, code int, took time.Duration) string {
	if code >= 128 {
		return ""
	}
	failed := code != 0
	soon := ""
	if took < quickEnd {
		soon = fmt.Sprintf(" %s after its start", count(max(int(took.Seconds()), 1), "second"))
	}
	switch {
	case failed && soon != "":
		return fmt.Sprintf("! %s ended%s, with the error code %d.", label, soon, code)
	case failed:
		return fmt.Sprintf("! %s ended with the error code %d.", label, code)
	case soon != "":
		return fmt.Sprintf("  %s ended%s. If you did not close it yourself, start it again.", label, soon)
	}
	return ""
}

// switchesAgain are --yolo, --continue and --nono for the agent's start in
// p: with again (kpc), those of the line and of the agent's last start in
// p, else those of the line (kp claude). p keeps them for the next kpc;
// --nono in AgentNono (part Q; Frank, 15 Dec 2026: "kpc übernimmt sie"),
// and one in the line takes the kept one's place. A kept
// --continue skips a start with no session to go on with, or whose line
// gives the agent a word of its own first, a subcommand or a prompt (kpx
// exec, kpo models), and stays kept.
func (a *App) switchesAgain(p *project.Project, name string, s startLine, again bool) startLine {
	var kept []string
	var keptNono string
	if again {
		kept, keptNono = p.AgentSwitches[name], p.AgentNono[name]
	}
	fromKept := false
	if s.nono == "" && keptNono != "" {
		// checked again, as kp's rules may have grown since; a line they
		// refuse goes, and the start goes on without it, with every lock
		if flags, err := sandbox.OwnFlags(keptNono); err != nil {
			fmt.Fprintf(a.Err, "! kingo-pod leaves out the --nono of the last start in this project: %v.\n", err)
		} else {
			s.nono, s.nonoFlags, fromKept = keptNono, flags, true
		}
	}
	var keep []string
	for _, sw := range []struct {
		flag string
		on   bool
	}{{"--yolo", s.yolo}, {"--continue", s.cont}} {
		if sw.on || slices.Contains(kept, sw.flag) {
			keep = append(keep, sw.flag)
		}
	}
	p.KeepSwitches(name, keep)
	p.KeepNono(name, s.nono)
	var took []string // what the last start gives this one
	if !s.yolo && slices.Contains(kept, "--yolo") {
		s.yolo, took = true, append(took, "--yolo")
	}
	if !s.cont && slices.Contains(kept, "--continue") && (len(s.rest) == 0 || strings.HasPrefix(s.rest[0], "-")) && agent.Started(a.Places, name, p.ID) {
		s.cont, took = true, append(took, "--continue")
	}
	if fromKept {
		took = append(took, "--nono "+quoteArg(s.nono))
	}
	if len(took) > 0 {
		them := "it"
		if len(took) > 1 {
			them = "them"
		}
		fmt.Fprintf(a.Err, "%s starts %s as last time in this project, with %s. To start without %s: kp %s %s\n",
			shortcut.Plain(name), versions.Label(name), andList(took), them, name, quoteArg(a.short(p.Dir)))
	}
	return s
}

// findKey is the key the agent takes in p: the project's, the only one
// (in the playground, a course's after a question), the one the student
// picks, or, when no key fits, one the student pastes now (keyAtStart);
// with what kp knows of the models and of where the key goes as the
// courses on this laptop are now (the start then takes a new version). It
// opens no key. Its error is errLoginInstead when the student took the
// Claude login in place of a key: the start goes on with that.
func (a *App) findKey(ctx context.Context, l *project.List, p *project.Project, agentName, named string, chose *string) (keys.Key, *keys.File, keys.Checks, *models, error) {
	f, checks, err := a.loadKeys()
	if err != nil {
		return keys.Key{}, nil, nil, nil, err
	}
	ms, _ := a.loadModels(l, nil) // a broken models.toml counts later in the start
	picked, err := a.namedKey(ms, f, l, p, agentName, named, chose)
	switch {
	case err != nil:
		return keys.Key{}, nil, nil, nil, err
	case picked != nil: // the agent's alone: no giveKey
		return *picked, f, checks, ms, nil
	}
	pick := func() (*keys.Key, error) {
		return a.pickKey(ms, f, l, "", p, agentName, p.Name, func(string) string { return chooseKeysIn(p) })
	}
	if picked, err = pick(); err == nil && picked == nil {
		if err = a.keyAtStart(ctx, ms, f, p, agentName); err == nil {
			if f, checks, err = a.loadKeys(); err == nil {
				ms, _ = a.loadModels(l, nil)
				picked, err = pick()
			}
		}
	}
	switch {
	case err != nil:
		return keys.Key{}, nil, nil, nil, err
	case picked == nil: // the new key is of another kind than the agent's
		return keys.Key{}, nil, nil, nil, a.noAgentKey(ms, f, p, agentName)
	}
	if p.Keys[picked.Kind] != picked.ID() {
		fmt.Fprint(a.Err, ms.presetNote(p, *picked))
	}
	ms.giveKey(f, p, *picked)
	return *picked, f, checks, ms, nil
}

// noAgentKey says why the agent found no key in p that it can use, and
// what to do, for the first of the student's keys that tells: kp cannot
// read the course that says where the key goes; models.toml no longer
// says where a model on this laptop is; the provider that its course
// names does not offer the agent's API (plan "Anbieter mit
// Adresse"); Anthropic's keys are for Claude Code and pi only. Else there
// is no key yet.
func (a *App) noAgentKey(ms *models, f *keys.File, p *project.Project, agent string) error {
	if err := a.keyInTheWay(ms, f, p, agent); err != nil {
		return err
	}
	return errors.New("you " + a.noKeyYet(f) + orLogin(agent))
}

// keyInTheWay is noAgentKey for one of the student's keys that tells why;
// nil when there is no key yet that the agent might take.
func (a *App) keyInTheWay(ms *models, f *keys.File, p *project.Project, agent string) error {
	for _, k := range f.Keys {
		if err := ms.whyNot(p, agent, k); err != nil {
			return err
		}
	}
	if slices.ContainsFunc(f.Keys, func(k keys.Key) bool { return k.Kind == provider.Anthropic.Kind }) && provider.Anthropic.APIFor(agent) == "" {
		return errOnlyAnthropic(agent, addKey(a.keyNameFor(f)))
	}
	return nil
}

// errLoginInstead: the student takes their Claude login in place of the key
// that the agent lacks (keyAtStart), and the start goes on with it.
var errLoginInstead = errors.New("the Claude login in place of a key")

// keyAtStart has the student paste the key that the agent lacks in p, in a
// terminal, under the name kp proposes everywhere (keyNameFor), and keeps
// it, so that the start goes on: until Frank's hand test of rc.36, kpc
// stopped with a line to type. Claude Code works with the student's Claude
// subscription too, so kp asks first which of the two it takes: somebody
// with a subscription and no key was asked for a key in each new project
// (first test under Windows, 1 Jan 2027). Without a terminal, and when
// another key is in the way, it is noAgentKey's error. The projects stay as
// they are (newKey): the start holds their list and saves it itself.
func (a *App) keyAtStart(ctx context.Context, ms *models, f *keys.File, p *project.Project, agent string) error {
	if !a.interactive() || a.DryRun() || a.keyInTheWay(ms, f, p, agent) != nil {
		return a.noAgentKey(ms, f, p, agent)
	}
	label, name := versions.Label(agent), a.keyNameFor(f)
	fmt.Fprintf(a.Out, "%s has no key for the model that it can take in %s.\n", label, p.Name)
	fmt.Fprintln(a.Out, "  For a key of another provider than OpenRouter, press Esc, then run: kp keys add <name>")
	if shortcut.TakesLogin(agent) {
		own, at := "My Claude subscription (Pro or Max): log in when "+label+" asks", "key"
		if a.claudeLogin() {
			own = "My Claude login on this laptop"
			if p.Course == "" { // a course has its key
				at = "login"
			}
		}
		picked, err := a.chooseAt(label+" needs a key or your Claude login. What should it use in "+p.Name+"?",
			[]choice{{"An OpenRouter key: paste it now", "key"}, {own, "login"}}, at)
		if err != nil {
			return err
		}
		if picked == "login" {
			return errLoginInstead
		}
	}
	fmt.Fprintf(a.Out, "kingo-pod will keep the key you paste as %q.\n", name)
	return a.newKey(ctx, name, "", "", 0, nil, false, func(*keys.File, keys.Key) {})
}

// whyNot says why the agent cannot take k in p, when one of these is why:
// kp cannot read models.toml or the course that says where k goes,
// models.toml no longer says where a model on this laptop is, or the
// provider that k's course or the student named does not offer the
// agent's API. Else nil.
func (m *models) whyNot(p *project.Project, agent string, k keys.Key) error {
	switch km := m.named(k, p); {
	case km.From == fromBroken:
		return m.err
	case km.From == fromLost:
		return errors.New(lostLocal(k))
	case km.CourseErr != nil:
		return unreadCourse(k, km)
	case km.Provider.Named() && km.Provider.APIFor(agent) == "":
		return errors.New(notOffered(agent, k, km))
	}
	return nil
}

// takeLogin has the agent take the student's login in p from now on, and
// says so, once the list keeps it.
func (a *App) takeLogin(l *project.List, p *project.Project, agent string) string {
	p.Take(agent, project.Login)
	return fmt.Sprintf("✓ %s takes your Claude login in %s now, and next time too. To use a key again: %s", versions.Label(agent), p.Name, a.backToKey(l, p, agent))
}

// backToKey is how the student goes from the agent's login back to a key:
// kp claude --key with the key that the project gives the agent, if kp can
// name it.
func (a *App) backToKey(l *project.List, p *project.Project, agent string) string {
	if f, err := keys.Load(a.Places.KeysFile()); err == nil {
		ms, _ := a.loadModels(l, nil)
		if def, _ := ms.agentKey(f, p, agent); def != nil {
			return keyLine(agent, def)
		}
	}
	return "kp " + agent + " --key <name>"
}

// notOffered says that the provider of the key k (km: the one its course
// names, or the one the student named) does not offer the agent's API,
// and with which agents k works: "Codex needs OpenAI's Responses API,
// which KT does not offer for the course ai-mba-2027. Its key works with
// kpc and kpo."
func notOffered(agent string, k keys.Key, km keyModel) string {
	with := agentsOf(km.Provider, true)
	label, needs := versions.Label(agent), provider.AgentAPITitles(agent)
	if km.From == fromAddress {
		return fmt.Sprintf("%s needs %s, and you gave your key %q no address for it. That key works with %s. To give it one: kp keys add %q --replace --address %s=<address> --address …",
			label, needs, k.Name, andList(with), k.Name, provider.AgentAPI(agent))
	}
	return fmt.Sprintf("%s needs %s, which %s does not offer for the course %s. Its key works with %s",
		label, needs, km.Provider.Name, km.Course, andList(with))
}

// checkAtStart asks the provider about k in a few seconds; without an
// answer the agent starts anyway (Runde 34: offline is fine). Not in a
// dry run. to is the model the agent takes, and its provider: at an
// address the student gave, kp also looks whether the model is still
// there.
func (a *App) checkAtStart(ctx context.Context, f *keys.File, k keys.Key, to keyModel, checks keys.Checks) error {
	if a.DryRun() {
		return nil
	}
	var listed *[]keys.ModelAt
	if to.From == fromAddress {
		listed = &[]keys.ModelAt{}
	}
	credit, err := a.checkKey(ctx, f, k, to.Provider, checks, 3*time.Second, listed)
	checks.Save(a.checksFile())
	switch {
	case errors.Is(err, keys.ErrCancelled), errors.Is(err, keys.ErrLocked), errors.Is(err, keys.ErrOtherMac):
		return fmt.Errorf("%w. The agent did not start", keysHint(err))
	case errors.Is(err, keys.ErrRejected):
		return errors.New(rejected(k, to.Provider.Name)) // a provider kp checks has a name
	case errors.Is(err, errUnchecked):
		// a provider whose answer does not tell
	case errors.Is(err, keys.ErrOffline):
		fmt.Fprintln(a.Err, "! kingo-pod could not check your key, because this laptop seems to be offline. The agent starts anyway.")
	case err != nil:
		fmt.Fprintf(a.Err, "! kingo-pod could not check your key: %v. The agent starts anyway.\n", err)
	case credit.Low():
		fmt.Fprintf(a.Err, "! Your key %q has only %s.\n", k.Name, credit)
	case listed != nil:
		if gone := modelGone(k, to, *listed); gone != "" {
			fmt.Fprintf(a.Err, "! %s. The agent starts anyway.\n", gone)
		}
	}
	return nil
}

// program makes sure the fixed copy is there.
func (a *App) program(ctx context.Context, name string) (string, error) {
	it, err := versions.Item(name, versions.Platform())
	if err != nil {
		return "", err
	}
	return a.get(ctx, it)
}

func (a *App) get(ctx context.Context, it fetch.Item) (string, error) {
	if it.Have(a.Places.Programs()) || a.DryRun() {
		return it.Program(a.Places.Programs()), nil
	}
	fmt.Fprintf(a.Err, "kingo-pod is downloading %s %s …\n", versions.Label(it.Name), it.Version)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	return fetch.Get(ctx, a.HTTP, it, a.Places.Programs(), a.Places.Cache)
}

// writeTools gets what look and clickthrough need, and the programs for
// packages (part T), and writes them for this session, with psql linked
// to that program ("" for none); it returns their folder, the fixed copies
// the sandbox must read for them, and whether all that look needs is there
// (ready: also for the project's browser). Without them the agent starts
// all the same.
func (a *App) writeTools(ctx context.Context, psql string) (string, []string, bool) {
	share := a.Places.Programs()
	p := tools.Paths{Psql: psql}
	var read []string
	failed := false
	for _, name := range versions.Tools {
		it, err := versions.Item(name, versions.Platform())
		if err != nil {
			fmt.Fprintf(a.Err, "! %v, so the agent does not have it.\n", err)
			continue
		}
		// one that cannot be got is enough: the internet is likely gone,
		// and the student should not wait for the others
		if !failed {
			if _, err := a.get(ctx, it); err != nil {
				fmt.Fprintf(a.Err, "! kingo-pod could not download %s now, so in this session the agent may lack look and clickthrough, node, uv or pnpm. kp update gets them later.\n  The error was: %v\n", versions.Label(name), err)
				failed = true
			}
		}
		switch name {
		case "browser":
			p.Browser = it.Program(share)
		case "node":
			p.Node = it.Program(share)
		case "playwright":
			p.Playwright = it.Dir(share)
		case "uv":
			p.UV = it.Program(share)
		case "pnpm":
			p.PNPM = it.Program(share)
		}
		if isDir(it.Dir(share)) {
			read = append(read, it.Dir(share))
		}
	}
	dir, err := tools.Write(a.Places.Programs(), p)
	if err != nil {
		fmt.Fprintf(a.Err, "! kingo-pod could not write the agent's tools (look, clickthrough, uv, pnpm and others): %v\n", err)
		return "", nil, false
	}
	return dir, read, p.Ready()
}

// psqlFor is kp, self, as the agents' psql (part 7k): AGENTS.md tells them
// to reach the course's PostgreSQL with psql, and a fresh laptop has none.
// "" when the student's PATH has a psql of its own, which is the better
// one and stays theirs. KINGO_TEST_PSQL=kingo-pod takes kp's all the same:
// GitHub's runners have a psql, and the sandbox tests try kp's.
func (a *App) psqlFor(self string) string {
	if a.Getenv("KINGO_TEST_PSQL") != "kingo-pod" && shell.LookPath("psql", shell.Getenv(a.Environ(), "PATH")) != "" {
		return ""
	}
	return self
}

// appPorts are the ports no dev server may have, because apps answer
// there: the usual ones (tools.AppPorts), LibreOffice's container's and
// the document search's, and
// those of the apps of every course on this laptop and of every project in
// l (nil: none) with apps of its own, each with its port-offset. Another
// course's apps may run while this project's agent works.
func appPorts(courses map[string]*course.Spec, l *project.List) []int {
	ports := append(slices.Clone(tools.AppPorts), apps.OfficePort, apps.SearchPort)
	add := func(s *course.Spec) {
		if s != nil && s.HasApps() {
			ports = append(ports, apps.Ports(s.PortOffset)...)
		}
	}
	for _, s := range courses {
		add(s)
	}
	if l != nil {
		for i := range l.Projects {
			add(ownSpec(&l.Projects[i]))
		}
	}
	slices.Sort(ports)
	return slices.Compact(ports)
}

// devPort is the port of the student's dev server for clickthrough --dev:
// Vite's 5173, or the one in KINGO_DEV_PORT (kingo 1.4), unless apps
// answer there or the agent's model on this laptop (modelPorts).
func (a *App) devPort(appPorts, modelPorts []int) int {
	if v := a.Getenv("KINGO_DEV_PORT"); v != "" {
		n, ok := provider.LaptopPort(v)
		switch {
		case !ok:
			fmt.Fprintf(a.Err, "! KINGO_DEV_PORT=%s is not a port from 1024 to 65535, so the dev server's port is 5173.\n", v)
		case slices.Contains(appPorts, n):
			// the sandbox would open it to every program in it (kingo 1.4)
			fmt.Fprintf(a.Err, "! KINGO_DEV_PORT=%s is a port of the apps (n8n, Langflow and others). The sandbox never opens that port for a dev server, so the dev server's port is 5173.\n", v)
		case slices.Contains(modelPorts, n):
			// a page could ask the model server then
			fmt.Fprintf(a.Err, "! KINGO_DEV_PORT=%s is the port of your model on this laptop. The browser never opens that port for a dev server, so the dev server's port is 5173.\n", v)
		default:
			return n
		}
	}
	if slices.Contains(modelPorts, 5173) {
		// clickthrough and the browser refuse it (KINGO_MODEL_PORTS)
		fmt.Fprintln(a.Err, "! Your model on this laptop has port 5173, the dev server's, which the browser never opens. For a dev server, start the agent with another port for it, for example: KINGO_DEV_PORT=5174 kpc")
	}
	return 5173
}

// browserNeeds are the packages of the system the browser lacks: Linux
// only, and only when the browser is there.
func (a *App) browserNeeds(ctx context.Context) []string {
	it, err := versions.Item("browser", versions.Platform())
	if a.GOOS != "linux" || err != nil || !it.Have(a.Places.Programs()) {
		return nil
	}
	return a.BrowserNeeds(ctx, it.Program(a.Places.Programs()))
}

// offerPackages asks to install what the browser lacks (kingo 1.4: a
// warning before the agent starts scrolls away). When it may not ask
// (no terminal, setup --yes), in a dry run, or after a no, it names the line.
func (a *App) offerPackages(ctx context.Context, ask bool) {
	pkgs := a.browserNeeds(ctx)
	if len(pkgs) == 0 {
		return
	}
	if ask && a.aptGet("look and clickthrough need a few packages of your Linux: "+strings.Join(pkgs, " ")+". Install them now?",
		pkgs, func() []string { pkgs = a.browserNeeds(ctx); return pkgs }) {
		fmt.Fprintln(a.Out, "✓ kingo-pod installed the packages, and look can show pages now.")
		return
	}
	fmt.Fprintln(a.Err, "! "+lacksPackages(pkgs))
}

// aptGet installs pkgs, which Linux lacks, with sudo apt-get, after the
// student's yes to question; it reports whether need finds nothing missing
// then. A fresh Ubuntu may lack the lists of packages; without them kingo
// cannot tell the new names (…t64) from the old either, so after a failure
// it runs apt-get update and asks need again. Not in a dry run, and not
// without apt-get and sudo.
func (a *App) aptGet(question string, pkgs []string, need func() []string) bool {
	if a.DryRun() || !a.HasApt() {
		return false
	}
	yes, err := a.confirmAsked(question, "kingo-pod runs sudo apt-get, which asks for your Linux password.")
	if err != nil || !yes {
		return false
	}
	a.aptInstall(pkgs, need)
	return len(need()) == 0
}

// aptInstall is aptGet after the yes.
func (a *App) aptInstall(pkgs []string, need func() []string) {
	install := func() error { return a.Terminal("sudo", append([]string{"apt-get", "install", "-y"}, pkgs...)...) }
	if install() != nil && a.Terminal("sudo", "apt-get", "update") == nil {
		if pkgs = need(); len(pkgs) > 0 {
			install()
		}
	}
}

// lacksPackages says which packages look and clickthrough lack, with the
// line that installs them.
func lacksPackages(pkgs []string) string {
	return "look and clickthrough need a few packages of your Linux. Install them once: " + browser.InstallLine(pkgs)
}

// freePort is a port for OpenCode's server that no program uses now, and
// none of avoid (the port before, the dev server's, the apps'). It comes
// from below every system's range of ports for "any port" (Linux
// 32768-60999, macOS 49152-65535): from there nono's proxy, which starts in
// between, and every outgoing connection take theirs, and one of them took
// the port once (agent.PortTaken; the simplify of 8b).
func freePort(avoid []int) (int, error) {
	const low, high = 20000, 32768
	err := errors.New("every port kingo-pod tried is taken")
	for range 50 {
		port := low + mathrand.IntN(high-low)
		if slices.Contains(avoid, port) {
			continue
		}
		var l net.Listener
		if l, err = net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port)); err == nil {
			l.Close()
			return port, nil
		}
	}
	return 0, err
}

// portTaken says whether another program holds the port now: after
// OpenCode's server did not start, inside the sandbox, which lets kp listen
// on that port and connect to it. Taken means a listen that fails for that
// reason (not apps.portFree's any error: the sandbox may refuse a listen
// for its own reasons), or a program that answers there: on a Mac, Go's
// listen on 127.0.0.1 can succeed beside one on every address.
func portTaken(port string) bool {
	l, err := net.Listen("tcp", "127.0.0.1:"+port)
	if err != nil {
		return errors.Is(err, syscall.EADDRINUSE)
	}
	l.Close()
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+port, time.Second)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// listenCheck reads a command the agent is about to run, as JSON on stdin:
// Claude Code's hook input ({"tool_input": {"command": …}}) or kingo's
// OpenCode plugin's ({"command": …}). A command that would start a server on
// every network card ends in exit code 2 with sandbox.ListenFix, which both
// agents show the model (Claude Code Docs, Hooks: exit code 2 "Blocks the
// tool call"; the plugin throws it). Anything it cannot read passes.
func (a *App) listenCheck() error {
	var in struct {
		Command   string `json:"command"`
		ToolInput struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	json.NewDecoder(io.LimitReader(a.In, 1<<20)).Decode(&in)
	if sandbox.ListensEverywhere(cmp.Or(in.ToolInput.Command, in.Command)) {
		fmt.Fprintln(a.Err, sandbox.ListenFix)
		return exitCode(2)
	}
	return nil
}

// modelUpstream lets a test put a fake model in OpenRouter's place, but only
// on this laptop: KINGO_MODEL_UPSTREAM=http://127.0.0.1:…, or https at an
// address of one of its own network cards, with the test's CA in
// KINGO_MODEL_CA, which it returns too. A route to 127.0.0.1 takes this
// laptop out of NO_PROXY (nono-proxy, server.rs), and nono takes http only
// for 127.0.0.1; so the CI's probes of the apps see what a laptop with the
// real model sees (docs/sandbox.md).
func modelUpstream(getenv func(string) string) (upstream, ca string) {
	v := getenv("KINGO_MODEL_UPSTREAM")
	switch {
	case onThisLaptop(v, false):
		return v, ""
	case ownAddress(v):
		if ca = getenv("KINGO_MODEL_CA"); !filepath.IsAbs(ca) {
			ca = ""
		}
		return v, ca
	}
	return "", ""
}

// ownAddress reports whether v is https://<an address of this laptop's
// network cards>:<port>, read as the HTTP client reads it.
func ownAddress(v string) bool {
	u, err := url.Parse(v)
	if err != nil || u.User != nil || u.Opaque != "" || u.Scheme != "https" || u.Port() == "" {
		return false
	}
	ip := net.ParseIP(u.Hostname())
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && ip != nil && n.IP.Equal(ip) {
			return true
		}
	}
	return false
}
