package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/version"
)

// The apps of a course: PostgreSQL, n8n and Langflow in Podman (plan of
// step 4, part 4a). kingo up, down and logs are in kp help; kc
// starts the apps itself (part 4d).
func (a *App) appsCmds() []*cobra.Command {
	up := &cobra.Command{
		Use:   "up [<folder>]",
		Short: "start the apps, such as n8n and Langflow",
		Long: "Starts the apps of a project: the one in the folder you name, else the one whose\n" +
			"folder you are in, else the project with apps you pick (with one, that one;\n" +
			"without a terminal, the one you used last). A course brings its apps; for a\n" +
			"project of your own, you choose them, and kp up shows the list when it has none.\n" +
			"The first time, kingo-pod gets them; that takes a while.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return a.appsUp(c.Context(), firstArg(args))
		},
	}
	var all bool
	down := &cobra.Command{
		Use:   "down",
		Short: "stop the apps; their data stays",
		Long: "Stops the apps and kingo-pod's own containers for the agents. Their data stays.\n" +
			"The document search runs on while other people search here (kp search serve);\n" +
			"--all stops it too.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return a.appsDown(c.Context(), all) },
	}
	down.Flags().BoolVar(&all, "all", false, "stop the document search too, while others search here")
	logs := &cobra.Command{
		Use:   "logs [<app>]",
		Short: "show what the apps wrote last",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return a.appsLogs(c.Context(), args)
		},
	}
	menu := &cobra.Command{
		Use:         "apps [<folder>]",
		Short:       "your apps: addresses, logins, restart",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{levelKey: Student},
		RunE: func(c *cobra.Command, args []string) error {
			return a.appsMenu(c.Context(), firstArg(args))
		},
	}
	hermes := &cobra.Command{
		Use:   "hermes [<words for Hermes>...]",
		Short: "chat with Hermes, set up its Telegram bot and cron jobs",
		Long: "Runs Hermes' own command in its container, with the words after kp hermes:\n" +
			"kp hermes chats with it, kp hermes gateway setup sets up its Telegram bot, and\n" +
			"kp hermes cron list shows its jobs. Hermes runs with the apps of a project that\n" +
			"has it. Its own guide holds for the rest: hermes-agent.nousresearch.com",
		DisableFlagParsing: true,
		RunE: func(c *cobra.Command, args []string) error {
			return a.hermes(c.Context(), args)
		},
	}
	return []*cobra.Command{menu, up, down, logs, hermes}
}

// hermes runs Hermes' command with args in the container of the Hermes
// that runs (part V), in the terminal when there is one. Its exit code is
// kp's.
func (a *App) hermes(ctx context.Context, args []string) error {
	m, err := a.manager("")
	if errors.Is(err, apps.ErrNoPodman) {
		return errors.New("Hermes runs in Podman, which is not on this laptop")
	}
	if err != nil {
		return err
	}
	name, err := m.Hermes(ctx)
	if err != nil {
		return err
	}
	if name == "" {
		return errors.New("Hermes is not running. It runs with the apps of a project that has it: go to that project and run kp up")
	}
	path := "podman" // a stand-in's, which a.Spawn's stand-in takes
	if p, ok := m.Podman.(apps.Podman); ok {
		path = p.Path
	}
	argv := append([]string{"podman"}, apps.HermesExec(name, a.interactive(), args)...)
	if a.DryRun() {
		fmt.Fprintf(a.Out, "dry run: kingo-pod would run %s\n", strings.Join(argv, " "))
		return nil
	}
	if apps.HermesWaits(args) {
		m.WaitForHermes(ctx, name)
	}
	code, err := a.Spawn(a.cwd(), path, argv, a.Environ())
	if err != nil {
		return fmt.Errorf("kingo-pod could not run Hermes: %w", err)
	}
	if code != 0 {
		return exitCode(code)
	}
	return nil
}

// agentApps is the way to the apps of p's course for the agent, once kingo
// up has set them up, with office to LibreOffice's container (part P), and
// to the document search that answered at this start (docs; plan 3, part
// B) and to those on other computers (elsewhere); nil for none of them.
func (a *App) agentApps(p *project.Project, office bool, docs *documentSearch, elsewhere *searchesVia) *agent.Apps {
	out := &agent.Apps{Env: map[string]string{}}
	if c, err := a.projectApps(p); err == nil {
		if access, ok := a.appAccess(c); ok {
			if len(access.NotYet) > 0 {
				fmt.Fprintf(a.Err, "! The agents of %s have full permissions in the apps, but kingo-pod has no login with them yet in %s. There they have limited permissions until kp up sets it up.\n",
					p.Name, strings.Join(access.NotYet, " and "))
			}
			maps.Copy(out.Env, access.Env)
			out.Ports = access.Ports
			for name, m := range access.MCP {
				if out.MCP == nil {
					out.MCP = map[string]agent.MCP{}
				}
				out.MCP[name] = agent.MCP{URL: m.URL, TokenVar: m.TokenVar}
			}
		}
	}
	if office {
		out.Env[agent.OfficeVar] = apps.OfficeURL()
		out.Ports = append(out.Ports, apps.OfficePort)
	}
	docs.agentSearch(out)
	elsewhere.agentSearch(out)
	if len(out.Env) == 0 && len(out.Ports) == 0 && out.MCP == nil {
		return nil
	}
	return out
}

// appAccess is the agents' way to the apps of c: their addresses and keys
// (N8N_API_KEY, LANGFLOW_API_KEY, PGPASSWORD …), once kingo up has set the
// apps up; ok is false before.
func (a *App) appAccess(c apps.Course) (access apps.Access, ok bool) {
	sec, err := apps.LoadSecrets(a.Places.AppsSecrets(c.Name))
	if err != nil || sec.Postgres.Agent == "" {
		return apps.Access{}, false
	}
	return apps.AgentAccess(c, sec), true
}

// stateWords say an app's state as the student reads it.
var stateWords = map[string]string{"runs": "runs", "starting": "starting …", "stopped": "stopped", "not made yet": "not started yet"}

// appLine is an app with its address and its state.
func appLine(s apps.AppState) string {
	where := fmt.Sprintf("http://localhost:%d", s.Port)
	switch {
	case s.Port == 0: // n8n's runners: no address
		where = ""
	case s.Health == "":
		where = fmt.Sprintf("localhost:%d", s.Port)
	}
	return fmt.Sprintf("%-*s %-23s %s", labelWidth, s.Label, where, stateWords[s.State])
}

// labelWidth is the width of the longest label of an app, for appLine.
var labelWidth = func() int {
	n := 0
	for _, name := range apps.All() {
		a, _ := apps.Lookup(name)
		n = max(n, len(a.Label))
	}
	return n
}()

// appsMenu shows the course's apps; in a terminal, what to do with one.
func (a *App) appsMenu(ctx context.Context, want string) error {
	c, err := a.appsOrChoose(ctx, want, quiet(a.pickApps))
	if errors.Is(err, errNoneChosen) {
		return nil
	}
	if err != nil {
		return err
	}
	m, err := a.courseManager(c, false)
	if err != nil {
		return err
	}
	states, err := m.States(ctx, c)
	if err != nil {
		return err
	}
	running := slices.ContainsFunc(states, func(s apps.AppState) bool { return s.State == "runs" || s.State == "starting" })
	if !a.interactive() {
		fmt.Fprintf(a.Out, "%s has these apps:\n", upper(c.Whose()))
		for _, s := range states {
			fmt.Fprintln(a.Out, "  "+appLine(s))
		}
		if !running {
			fmt.Fprintln(a.Out, "Start them with: kp up")
		} else if hint := loginHint(c, " in a terminal"); hint != "" {
			fmt.Fprintln(a.Out, hint)
		}
		return nil
	}
	var list []choice
	for _, s := range states {
		list = append(list, choice{appLine(s), s.Name})
	}
	if running {
		list = append(list, choice{"Stop all", "stop"})
	} else {
		list = append(list, choice{"Start them", "start"})
	}
	if a.GOOS == "darwin" {
		list = append(list, choice{"Give the apps more memory", "memory"})
	}
	picked, err := a.choose("The apps of "+c.Title(), list)
	switch {
	case err != nil:
		return err
	case picked == "stop":
		return a.appsDown(ctx, false)
	case picked == "start":
		return a.appsUp(ctx, c.Dir)
	case picked == "memory":
		l, err := a.loadProjects()
		if err != nil {
			return err
		}
		return a.moreMemory(ctx, m, l, &c)
	}
	app, _ := apps.Lookup(picked)
	var what []choice
	if app.Health != "" {
		what = append(what, choice{"Open in the browser", "open"})
	}
	what = append(what, choice{"Restart", "restart"})
	if _, has := apps.Login(app.Name, apps.Secrets{}); has {
		what = append(what, choice{"Show the login", "login"})
	}
	ask, say, canReset := apps.ResetQuestion(app.Name)
	if canReset {
		what = append(what, choice{"Reset the login", "reset"})
	}
	do, err := a.choose("What do you want to do with "+app.Label+"?", what)
	if err != nil {
		return err
	}
	url := fmt.Sprintf("http://localhost:%d%s", c.HostPort(app), app.Page)
	switch do {
	case "open":
		sec, _ := apps.LoadSecrets(a.Places.AppsSecrets(c.Name))
		page := apps.OpenPage(app, sec)
		if login, _ := apps.Login(app.Name, sec); page == app.Page && len(login) > 0 {
			// the page asks for it, and a student may take it for a login
			// of their own (first test under Windows, 1 Jan 2027); Jupyter
			// opens logged in
			a.writeLogin(app.Label, url, login)
		}
		return a.Browse(fmt.Sprintf("http://localhost:%d%s", c.HostPort(app), page))
	case "restart":
		return m.Restart(ctx, c, app.Name)
	case "login":
		sec, err := apps.LoadSecrets(a.Places.AppsSecrets(c.Name))
		if err != nil {
			return err
		}
		login, _ := apps.Login(app.Name, sec)
		if len(login) == 0 {
			return fmt.Errorf("kingo-pod has no login for %s yet. Start the apps first: kp up", app.Label)
		}
		a.writeLogin(app.Label, url, login)
		return nil
	case "reset":
		yes, err := a.confirmWith(ask, say)
		if err != nil || !yes {
			return err
		}
		login, err := m.ResetLogin(ctx, c, app.Name)
		if err != nil {
			return err
		}
		a.writeLogin(app.Label, url, login)
	}
	return nil
}

// writeLogin shows the login of the app label at url: each of login, its
// values in one column.
func (a *App) writeLogin(label, url string, login [][2]string) {
	width := 0
	for _, l := range login {
		width = max(width, len(l[0])+1)
	}
	fmt.Fprintf(a.Out, "Log in to %s at %s with:\n", label, url)
	for _, l := range login {
		fmt.Fprintf(a.Out, "  %-*s %s\n", width, l[0]+":", l[1])
	}
}

// manager is the manager of the apps of the course name, with this
// laptop's Podman.
func (a *App) manager(name string) (*apps.Manager, error) {
	runner := a.Podman
	if runner == nil {
		if a.FindPodman == nil {
			return nil, apps.ErrNoPodman
		}
		path, err := a.FindPodman()
		if err != nil {
			return nil, err
		}
		runner = apps.Podman{Path: path}
	}
	m := &apps.Manager{
		Podman: runner, GOOS: a.GOOS,
		Secrets: a.Places.AppsSecrets(name), Temp: a.Places.AppsTemp(), Lock: a.Places.AppsLock(),
		TZ:       timeZone(a.Getenv),
		Say:      func(format string, args ...any) { fmt.Fprintf(a.Err, format+"\n", args...) },
		HTTP:     a.HTTP,
		Wait:     5 * time.Minute,
		Settle:   a.AppsSettle,
		MailSync: a.AppsMailSync,
		MemTotal: func() uint64 { return a.Laptop(context.Background()).MemTotal },
		Room: func(ctx context.Context, what string, need uint64) error {
			return a.roomForApps(ctx, a.Laptop(ctx), what, need)
		},
	}
	// a backup before new versions, whatever starts the apps: kp up, kc,
	// kp mailbox forget, a new login of CloudBeaver (code review of step 6)
	m.BeforeNewVersions = func(ctx context.Context, was apps.Course) error { return a.backupBeforeNewVersions(ctx, was, m) }
	m.Folder = a.ownFolder
	m.Needed = a.neededCourses
	m.Beside = a.beside
	m.YoursLogins = a.yoursLogins
	m.Shown = a.appsShown
	if a.othersCould() {
		m.SearchLine = a.Places.SearchLine()
	}
	return m, nil
}

// neededCourses are the courses on this laptop whose apps' images stay:
// every version kingo-pod keeps of each, previews too (part U), and the
// projects' own apps. One it cannot read is an error: then no image goes.
func (a *App) neededCourses() ([]apps.Course, error) {
	l, err := a.loadProjects()
	if err != nil {
		return nil, err
	}
	var out []apps.Course
	for i := range l.Projects {
		p := &l.Projects[i]
		if own := ownSpec(p); own != nil {
			out = append(out, specApps(p.AppsName(), own))
		}
	}
	courses, err := os.ReadDir(a.Places.Courses())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	for _, e := range courses {
		// a dot first: being filled, or left by a preview cut short
		// (fsx.ReplaceDir)
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		vs, err := course.Versions(a.Places.Courses(), e.Name())
		if err != nil {
			return nil, err
		}
		for _, v := range vs {
			c, err := course.At(a.Places.Courses(), e.Name(), v)
			if err != nil {
				return nil, err
			}
			if c.Spec.HasApps() {
				out = append(out, specApps(e.Name(), &c.Spec))
			}
		}
	}
	return out, nil
}

// offerPodman offers to install Podman under Linux (Ubuntu, WSL) for the
// apps of course (Frank, 3 Dec 2026: "kingo fragt und installiert"), as
// the packages Chrome needs; it reports whether kingo finds Podman then.
// Only in a terminal; on a Mac, its installer needs the admin password, so
// kingo names it (podmanHow).
func (a *App) offerPodman(c apps.Course) bool {
	if a.GOOS != "linux" || !a.interactive() || a.FindPodman == nil {
		return false
	}
	need := func() []string {
		if _, err := a.FindPodman(); err != nil {
			return []string{"podman"}
		}
		return nil
	}
	if !a.aptGet(fmt.Sprintf("The apps of %s need Podman, which is not on this laptop. Install it now?", c.Title()), []string{"podman"}, need) {
		return false
	}
	// apt-get gives the Podman of this Ubuntu, which may be too old
	if m, err := a.manager(c.Name); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		v, err := m.Version(ctx)
		if cmp, cerr := version.Compare(v, apps.MinPodman); err == nil && cerr == nil && cmp < 0 {
			fmt.Fprintf(a.Err, "! kingo-pod installed Podman %s, but the apps need Podman %s or newer. %s\n", v, apps.MinPodman, a.newerPodmanHow())
			return true
		}
	}
	fmt.Fprintln(a.Out, "✓ kingo-pod installed Podman, which runs the apps.")
	return true
}

// courseManager is the manager of the apps of c; without Podman, its error
// says how to get it (Skizze, "Weg der Studierenden", step 0). offer: under
// Linux, in a terminal, kingo first offers to install Podman (offerPodman):
// in kingo up and kingo install, not in kc, whose apps start beside its
// questions.
func (a *App) courseManager(c apps.Course, offer bool) (*apps.Manager, error) {
	m, err := a.manager(c.Name)
	if offer && errors.Is(err, apps.ErrNoPodman) && a.offerPodman(c) {
		m, err = a.manager(c.Name)
	}
	if err != nil {
		return nil, a.forCourse(c, err)
	}
	return m, nil
}

// forCourse is err of a.manager, said for c's apps when Podman is missing.
func (a *App) forCourse(c apps.Course, err error) error {
	if !errors.Is(err, apps.ErrNoPodman) {
		return err
	}
	return fmt.Errorf("the apps of %s need Podman, which is not on this laptop. Get it with %s. Then run: kp up", c.Title(), a.podmanHow())
}

// noProjectWithApps is what a command of the apps says when kingo-pod
// finds no project for it.
const noProjectWithApps = "none of your projects has apps. A course brings its own, and you give apps to a project of yours with: kp projects apps add n8n <folder>"

// appsCourse are the apps of the project want, else of the one pick takes.
func (a *App) appsCourse(want string, pick picker) (apps.Course, error) {
	l, p, err := a.wantProject(want, noProjectWithApps, pick)
	if err != nil {
		return apps.Course{}, err
	}
	if p.Course == "" && !a.hasApps(p) {
		// the student is in a project's folder without apps, or named
		// one: name where the apps are (Frank, 17 Dec 2026)
		return apps.Course{}, a.noCourse(l, p, want != "")
	}
	return a.projectApps(p)
}

// noCourse says that the project p has no apps, and where the projects
// with apps are (withApps), or how p gets apps of its own. named: the
// student named p's folder, so they name the other one instead of going
// there.
func (a *App) noCourse(l *project.List, p *project.Project, named bool) error {
	msg := noApps(p)
	give := "kp projects apps add n8n"
	if named {
		give += " " + quoteArg(a.short(p.Dir))
	}
	var dirs []string
	owner := []string{"Your course's apps", "Your courses' apps"}
	for _, q := range a.withApps(l, a.hasApps) {
		dirs = append(dirs, quoteArg(a.short(q.Dir)))
		if q.Course == "" {
			owner = []string{"The apps of " + q.Name, "Your apps"}
		}
	}
	switch {
	case p.AppsName() == "":
		return errors.New(msg)
	case len(dirs) == 0:
		return fmt.Errorf("%s. To give it some: %s", msg, give)
	}
	where, that := owner[0]+" belong to "+dirs[0], "that folder"
	if len(dirs) > 1 {
		where, that = owner[1]+" belong to "+strings.Join(dirs, ", "), "one of them"
	}
	if named {
		return fmt.Errorf("%s. %s. Name %s instead of %s, or give %s apps of its own: %s", msg, where, that, quoteArg(a.short(p.Dir)), p.Name, give)
	}
	return fmt.Errorf("%s. %s. Go there, then run this again: cd %s\nOr give %s apps of its own: %s", msg, where, dirs[0], p.Name, give)
}

// noApps says that the project p has no apps.
func noApps(p *project.Project) string { return whose(p) + " has no apps" }

// wantProject is the project want names, else the one pick takes, in its
// list; none says what to do when there is none. The list keeps the new
// folder of a project that moved (movedFrom).
func (a *App) wantProject(want, none string, pick picker) (*project.List, *project.Project, error) {
	l, err := a.loadProjects()
	if err != nil {
		return nil, nil, err
	}
	before := slices.Clone(l.Projects)
	var p *project.Project
	if want != "" {
		if p = a.findProject(l, want); p == nil {
			return nil, nil, fmt.Errorf("%s is not a kingo-pod project. You can see your projects with: kp projects", a.short(a.full(want)))
		}
	} else if p, err = pick(l, a.cwd()); err != nil {
		return l, p, err
	}
	if p == nil {
		return nil, nil, errors.New(none)
	}
	if slices.ContainsFunc(before, func(q project.Project) bool { return q.ID == p.ID && q.Dir != p.Dir && a.movedFrom(q.Dir, p.Dir) }) {
		fmt.Fprintf(a.Err, "kingo-pod found the project %s in its new folder, %s.\n", p.Name, a.short(p.Dir))
		if err := a.saveProjects(l); err != nil {
			return nil, nil, err
		}
	}
	return l, p, nil
}

// movedFrom reports whether a project moved from the folder was to now, as
// List.Find found it: was is a link to now, or gone from the home folder.
// Else now may be a copy, whose original is on a drive that is away, or
// lost its first line of AGENTS.md: only the start of an agent there makes
// the copy the project.
func (a *App) movedFrom(was, now string) bool {
	if _, err := os.Lstat(was); !errors.Is(err, fs.ErrNotExist) {
		return project.SameFolder(was, now)
	}
	// the nearest folder around it that is there: a link to a drive that is
	// away leads out of the home folder too
	around := filepath.Dir(was)
	for around != filepath.Dir(around) {
		if _, err := os.Lstat(around); err == nil {
			break
		}
		around = filepath.Dir(around)
	}
	real, err1 := filepath.EvalSymlinks(around)
	home, err2 := filepath.EvalSymlinks(a.Places.Home)
	if err1 != nil || err2 != nil {
		return false
	}
	_, in := folder.Inside(real, home)
	return in
}

// wantFolder is wantProject for a command that reads or writes the
// project's files (ownFolder).
func (a *App) wantFolder(want, none string, pick picker) (*project.List, *project.Project, error) {
	l, p, err := a.wantProject(want, none, pick)
	if err != nil {
		return l, p, err
	}
	return l, p, a.ownFolder(p.Dir)
}

// projectApps are the apps of the project p (appsFrom), with the project's
// keys for them.
func (a *App) projectApps(p *project.Project) (apps.Course, error) {
	spec, dir, err := a.appsFrom(p)
	if err != nil {
		return apps.Course{}, err
	}
	ks, err := a.appKeys(p, spec)
	if err != nil {
		return apps.Course{}, err
	}
	c := specApps(p.AppsName(), spec)
	c.Shown = ownName(p)
	c.Dir, c.Keys, c.Rights, c.MetabaseAI = p.Dir, ks, rightsIn(p, spec), metabaseAIIn(p.MetabaseAI, spec)
	if dir == "" {
		if p.Apps.Hermes != "" {
			c.Workspace = a.Places.Hermes(p.Apps.Hermes)
		}
	} else { // what a course brings for its apps
		c.Workspace = a.Places.Hermes(p.Course)
		c.Source, c.Version = dir, spec.Version
		c.Data, c.Templates = filepath.Join(dir, course.DataFolder), filepath.Join(dir, course.TemplatesFolder)
	}
	return c, nil
}

// notOnLaptop is the error for p, whose course is not on this laptop.
func notOnLaptop(p *project.Project) error {
	return fmt.Errorf("the course %s of the project %s is not on this laptop. Install it with: kp install <its address>", p.Course, p.Name)
}

// specApps are the apps called name (project.AppsName), as spec has them:
// where they run, without a project. What else they need projectApps adds:
// only it starts them.
func specApps(name string, spec *course.Spec) apps.Course {
	return apps.Course{Name: name, Offset: spec.PortOffset, On: spec.Apps.On, From: spec.Apps.From, Variants: spec.Apps.Variants}
}

// appKeys are the project's keys for the apps, by kind, each with where it
// goes (appProvider). A key goes to every app that getsKeys names, unless
// the course names its kind and says who uses it: then only to the apps it
// names (for = ["agents", "n8n"]). A model on this laptop goes to none: it has no key,
// and the apps' containers reach the laptop by another way (plan "Modelle
// auf dem eigenen Laptop", not in it). Nor does the key of a document
// search, which opens no model.
func (a *App) appKeys(p *project.Project, spec *course.Spec) ([]apps.Key, error) {
	if len(p.Keys) == 0 {
		return nil, nil
	}
	f, err := keys.Load(a.Places.KeysFile())
	if err != nil {
		return nil, err
	}
	// where a key of one's own goes (models.toml), and the course of p
	// as spec has it: no other course (appProvider)
	ms, _ := a.loadModels(nil, func() map[string]*course.Spec { return map[string]*course.Spec{p.Course: spec} })
	var out []apps.Key
	for _, kind := range slices.Sorted(maps.Keys(p.Keys)) {
		k, ok := f.Find(p.Keys[kind])
		if !ok || k.Keyless() || k.Search() != "" { // the last: chosen for the project with an older kp
			continue
		}
		to := apps.KeyApps(spec.Apps.From)
		if use, ok := spec.Keys[kind]; ok {
			to = slices.DeleteFunc(to, func(app string) bool { return !slices.Contains(use.For, app) })
		} else {
			to = slices.DeleteFunc(to, func(app string) bool { return !getsKeys(p, app) })
		}
		if len(to) > 0 { // the key itself only inside the request that sends it (part 7d)
			out = append(out, apps.Key{Kind: kind, Sum: k.Stamp(), Apps: to, Provider: ms.appProvider(k, p.Course),
				Model: ms.of(k, p).ID, Open: func(ctx context.Context) (string, error) { return a.keyValue(ctx, f, k) }})
		}
	}
	return out, nil
}

// unreadModelsNote says, before kp up puts c's keys into its apps, that
// n8n gets no credential for a key of c's without a provider while
// models.toml, which may name it, cannot be read (byAddress).
func (a *App) unreadModelsNote(c apps.Course) {
	if !slices.ContainsFunc(c.Keys, func(k apps.Key) bool { return k.Provider.Kind == "" && slices.Contains(k.Apps, "n8n") }) {
		return
	}
	if _, err := keys.LoadModels(a.Places.ModelsFile()); err != nil {
		fmt.Fprintf(a.Err, "! n8n gets no credential for a key at an address you gave while kingo-pod cannot read %s: %v. Correct the file, then run kp up again.\n", a.short(a.Places.ModelsFile()), err)
	}
}

// appsUp starts the apps of the project want.
func (a *App) appsUp(ctx context.Context, want string) error {
	c, err := a.appsOrChoose(ctx, want, a.asking("Start the apps of which project?", a.pickApps, a.hasApps))
	if errors.Is(err, errNoneChosen) {
		return nil
	}
	if err != nil {
		return err
	}
	a.unreadModelsNote(c)
	m, err := a.courseManager(c, true)
	if err != nil {
		return err
	}
	err = a.upInstead(ctx, m, c, a.upLocked(ctx, m, c))
	if errors.Is(err, errNotChanged) {
		fmt.Fprintln(a.Out, "Nothing changed.")
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ The apps of %s are running. You can stop them with: kp down\n", c.Title())
	if hint := loginHint(c, ""); hint != "" {
		fmt.Fprintln(a.Out, "  "+hint)
	}
	return nil
}

// loginHint says where the logins of c's apps are: those with one (n8n,
// CloudBeaver, Metabase, Qdrant's key, Jupyter's token); where: " in a terminal",
// or "".
func loginHint(c apps.Course, where string) string {
	var labels []string
	for _, a := range c.Apps() {
		if _, has := apps.Login(a.Name, apps.Secrets{}); has {
			labels = append(labels, a.Label)
		}
	}
	switch len(labels) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("To see your login for %s, run kp apps%s and pick %s, then Show the login.", labels[0], where, labels[0])
	}
	return fmt.Sprintf("To see your logins for %s, run kp apps%s and pick the app, then Show the login.", andList(labels), where)
}

// upLocked starts c's apps, with a backup before new versions (manager);
// Up takes the lock of all apps (up and down).
func (a *App) upLocked(ctx context.Context, m *apps.Manager, c apps.Course) error {
	return m.Up(ctx, c)
}

// errNotChanged: the student kept the other course's apps.
var errNotChanged = errors.New("the other course's apps run on")

// closeTabs is what kp says when it stopped one project's apps to start
// another's. A browser tab of a stopped app keeps trying to reach it, and
// Firefox connects one WebSocket at a time to an address, whatever the
// port, and waits longer after each failure (its nsWSAdmissionManager; RFC
// 6455, 4.1 and 7.2.3). The WebSockets of the new apps wait behind it, and
// Jupyter loads a notebook through one: it asked Frank three times whether
// to go on waiting (hand test, 30 Dec 2026). Measured with Firefox 162 and
// two Jupyters: 0.1 s without such a tab, 6 s with one whose Jupyter
// stopped 45 s before, 15 s after 4.5 min; Chrome does not wait.
const closeTabs = "  Close the browser tabs of the apps that are stopped now. With such a tab open, Firefox takes long to load a notebook in Jupyter."

// upInstead asks whether to stop the other course's apps and start c's,
// when err (of starting c's apps) is an *apps.OtherCourseError; any other
// err it returns as it is. Only one course's apps run at a time (Skizze,
// "Apps und Ports").
func (a *App) upInstead(ctx context.Context, m *apps.Manager, c apps.Course, err error) error {
	var other *apps.OtherCourseError
	if !errors.As(err, &other) {
		return err
	}
	if !a.interactive() {
		return fmt.Errorf("%w. Stop them first with: kp down", err)
	}
	yes, qerr := a.confirmWith(fmt.Sprintf("The apps of %s are running now. Stop them and start the apps of %s?", strings.Join(other.Courses, " and "), c.Title()),
		"Only the apps of one course or project can run at a time. Your data in the apps stays.")
	if qerr != nil {
		return qerr
	}
	if !yes {
		return errNotChanged
	}
	if err := m.StopAll(ctx); err != nil {
		return err
	}
	m.Say(closeTabs)
	return a.upLocked(ctx, m, c)
}

// upper is s with its first letter in upper case, for an error at the start
// of a line.
func upper(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// startingApps are the apps of a project's course, which kc starts beside
// its checks of key and course (plan of step 4, part 4d), and kingo-pod's
// own containers for its agents: LibreOffice (part P) and the document
// search (plan 3, part B). What they say waits until the checks are done,
// so that it does not cut into a question.
type startingApps struct {
	c     apps.Course
	m     *apps.Manager
	done  chan error   // the course's apps; nil: none
	sides []*sideStart // LibreOffice, the document search
	mu    sync.Mutex
	said  []string
	// out: the checks are done (wait began), and what the apps say goes
	// out as it comes: a download of minutes shows while it runs
	out io.Writer
}

// sideStart is one of kingo-pod's own containers for the agents that
// starts beside an agent: LibreOffice, or the document search.
type sideStart struct {
	what string // as a line names it: "LibreOffice", "the document search"
	up   func(context.Context, *apps.Manager) error
	done chan error
	ok   bool // it answers: wait says
}

// answers reports whether the container answered at this start; false for
// one that was not started.
func (s *sideStart) answers() bool { return s != nil && s.ok }

// officeStart is LibreOffice's container as a sideStart.
func officeStart() *sideStart {
	return &sideStart{what: "LibreOffice",
		up: func(ctx context.Context, m *apps.Manager) error { return m.OfficeUp(ctx) }}
}

// course reports whether s starts a course's apps, not only kingo-pod's
// own containers.
func (s *startingApps) course() bool { return s != nil && s.done != nil }

// startApps starts the apps of p's course, if it has any, and sides, the
// containers of kingo-pod's own that p's agents get (nil: not this one);
// nil when there is nothing to start, in a dry run, and without Podman (it
// says so: the agent starts without them).
func (a *App) startApps(ctx context.Context, p *project.Project, sides ...*sideStart) *startingApps {
	sides = slices.DeleteFunc(sides, func(s *sideStart) bool { return s == nil })
	if a.DryRun() {
		return nil
	}
	c, err := a.projectApps(p)
	course := err == nil // else no course, or one without apps
	if !course && len(sides) == 0 {
		return nil
	}
	m, err := a.manager(c.Name) // "" without a course
	if err != nil {
		if course {
			fmt.Fprintf(a.Err, "! %s. The agent starts without the apps.\n", upper(a.forCourse(c, err).Error()))
		}
		for _, side := range sides {
			a.saySideDown(side.what, err)
		}
		return nil
	}
	m.PackagesLater = true
	s := &startingApps{c: c, m: m, sides: sides}
	if course {
		s.done = make(chan error, 1)
	}
	for _, side := range sides {
		side.done = make(chan error, 1)
	}
	m.Say = func(format string, args ...any) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if line := fmt.Sprintf(format, args...); s.out != nil {
			fmt.Fprintln(s.out, line)
		} else {
			s.said = append(s.said, line)
		}
	}
	// one after the other: on a Mac each would start Podman's machine
	go func() {
		if len(sides) > 0 {
			// a machine made now is big enough for all of them
			ready := m.ReadyForAgents
			if course {
				ready = func(ctx context.Context) error { return m.Ready(ctx, c) }
			}
			down := ready(ctx)
			for _, side := range sides {
				err := down
				if err == nil {
					err = side.up(ctx, m)
				}
				side.done <- err
			}
		}
		if s.done != nil {
			s.done <- a.upLocked(ctx, m, c)
		}
	}()
	return s
}

// saySideDown says why one of kingo-pod's own containers for the agents
// (what: "LibreOffice", "the document search") did not start (err).
func (a *App) saySideDown(what string, err error) {
	switch {
	case errors.Is(err, apps.ErrNoPodman):
		fmt.Fprintf(a.Err, "! %s for the agents runs in Podman, which is not on this laptop. Get it with %s. The agent starts without %s.\n", upper(what), a.podmanHow(), what)
	default:
		fmt.Fprintf(a.Err, "! %s for the agents did not start: %v. The agent starts without it.\n", upper(what), err)
	}
}

// wait waits for the apps and kingo-pod's own containers and says how
// they are; each sideStart then knows whether its container answers. The
// agent starts in any case: an app that does not start costs a line, not
// the session (kingo 1.4 stopped there; plan of step 4, gap 6).
func (s *startingApps) wait(ctx context.Context, a *App) {
	if s == nil {
		return
	}
	var names []string
	if s.done != nil {
		names = append(names, "the apps of "+s.c.Title())
	}
	for _, side := range s.sides {
		names = append(names, side.what)
	}
	// what they said so far, and from now on each line as it comes
	s.mu.Lock()
	for _, l := range s.said {
		fmt.Fprintln(a.Err, l)
	}
	s.said, s.out = nil, a.Err
	s.mu.Unlock()
	// one line, when they take longer than a second
	said := false
	recv := func(ch chan error, what string) error {
		if ch == nil {
			return nil
		}
		select {
		case err := <-ch:
			return err
		case <-time.After(time.Second):
			if !said {
				s.mu.Lock()
				fmt.Fprintf(a.Err, "  kingo-pod is starting %s …\n", what)
				s.mu.Unlock()
				said = true
			}
			return <-ch
		}
	}
	errs := make([]error, len(s.sides))
	for i, side := range s.sides {
		errs[i] = recv(side.done, andList(names))
	}
	err := recv(s.done, "the apps of "+s.c.Title())
	s.m.Say = func(format string, args ...any) { fmt.Fprintf(a.Err, format+"\n", args...) }
	for i, side := range s.sides {
		if side.ok = errs[i] == nil; side.ok {
			fmt.Fprintf(a.Err, "✓ %s for the agents is running.\n", upper(side.what))
		} else {
			a.saySideDown(side.what, errs[i])
		}
	}
	if s.done == nil {
		return
	}
	var short noRoom
	switch err = a.upInstead(ctx, s.m, s.c, err); {
	case errors.Is(err, errNotChanged):
		fmt.Fprintf(a.Err, "  The agent starts without the apps of %s.\n", s.c.Title())
	case errors.As(err, &short):
		fmt.Fprintf(a.Err, "! %s. The agent starts without the apps.\n", upper(short.Error()))
	case err != nil:
		fmt.Fprintf(a.Err, "! The apps of %s did not start: %v. The agent starts without the apps.\n  kp logs shows why. kp up tries again.\n", s.c.Title(), err)
	default:
		fmt.Fprintf(a.Err, "✓ The apps of %s are running. kp apps shows their addresses.\n", s.c.Title())
	}
}

// appsDown stops the apps of every course; only one course's run at a time.
// The document search runs on while others search here (kp search serve),
// unless all: they do not work with the apps, and do not see this terminal
// (Frank, 31 Dec 2026: "ok, aber mit hinweis und kp down --all").
func (a *App) appsDown(ctx context.Context, all bool) error {
	s := a.serving()
	if s.Serves() && all {
		if err := a.serveService("stop"); err != nil { // the apps stop all the same
			fmt.Fprintf(a.Err, "! %v. So the search starts again within a minute. To stop it: kp search serve off\n", err)
		}
	}
	m, err := a.manager("")
	if errors.Is(err, apps.ErrNoPodman) {
		fmt.Fprintln(a.Out, "No apps are running, because Podman is not on this laptop.")
		return nil
	}
	if err != nil {
		return err
	}
	if err := m.StopAll(ctx); err != nil {
		return err
	}
	office, err := m.OfficeStop(ctx) // LibreOffice's container too (part P)
	if err != nil {
		return err
	}
	docs := false
	if !s.Serves() || all {
		if docs, err = m.SearchStop(ctx); err != nil { // and the document search's (plan 3, part B)
			return err
		}
		if s.Serves() { // its address stays on the list
			_, err = m.AddressStop(ctx)
		} else {
			err = a.addressEnd(ctx)
		}
		if err != nil {
			return err
		}
	}
	fmt.Fprintln(a.Out, "✓ The apps are stopped now. Your data in the apps stays. Start them again with: kp up")
	var too []string
	if office {
		too = append(too, "LibreOffice")
	}
	if docs {
		too = append(too, "the document search")
	}
	if len(too) > 0 {
		fmt.Fprintf(a.Out, "  %s for the agents stopped too. The next start of an agent that uses it starts it again.\n", upper(strings.Join(too, " and ")))
	}
	switch {
	case s.Serves() && all:
		fmt.Fprintf(a.Out, "  Until it runs again, %s cannot search here. kp search serve on starts it, and so does a restart of this computer.\n", cmp.Or(personNames(s.People), "others"))
	case len(s.Now()) > 0:
		fmt.Fprintf(a.Out, "  The document search goes on running, because others search here: %s. To stop it too: kp down --all\n", personNames(s.People))
	case s.Serves():
		fmt.Fprintf(a.Out, "  The document search goes on running, because this computer answers at %s. To stop it too: kp down --all\n", s.Address.Name)
	}
	return nil
}

// appsLogs shows what the apps of the course wrote last; in a terminal it
// goes on showing, until Ctrl-C.
func (a *App) appsLogs(ctx context.Context, args []string) error {
	c, err := a.appsCourse("", quiet(a.pickRunning(ctx, a.hasApps)))
	if err != nil {
		return err
	}
	names := c.Names()
	if len(args) == 1 {
		if !slices.Contains(names, args[0]) {
			return usageError{fmt.Sprintf("%s has no app %q. Its apps are: %s", c.Whose(), args[0], strings.Join(names, ", "))}
		}
		names = args
	}
	m, err := a.courseManager(c, false)
	if err != nil {
		return err
	}
	return m.Logs(ctx, c, a.Out, a.interactive(), names...)
}

// timeZone is the laptop's time zone, for the apps: TZ, else where
// /etc/localtime points ("…/zoneinfo/Asia/Seoul"); "" if neither says.
func timeZone(getenv func(string) string) string {
	if tz := strings.TrimPrefix(getenv("TZ"), ":"); tz != "" && !strings.HasPrefix(tz, "/") {
		return tz
	}
	target, err := os.Readlink("/etc/localtime")
	if err != nil {
		return ""
	}
	if _, zone, ok := strings.Cut(target, "zoneinfo/"); ok {
		return zone
	}
	return ""
}

// typedName asks the student to type a name, to delete or replace data;
// keep says what Enter does. asked is false without a terminal, where
// nothing changes (a test puts its own answer here).
var typedName = func(a *App, title, keep string) (typed string, asked bool, err error) {
	if !a.interactive() {
		return "", false, nil
	}
	v, err := a.askText(title, keep, nil)
	return v, true, err
}

// errUnseen: Podman does not say what it holds of the apps (removeApps).
var errUnseen = errors.New("kingo-pod cannot see whether its apps have data")

// removeApps offers to delete the apps called name (project.AppsName) and
// their data (workflows, flows, their database), once their course or
// project goes: only when the student types its name (plan of step 4, part
// 4d). Enter, --yes and a script keep them, and kingo says where they are.
// gone: nothing of them is left. errUnseen says why kingo-pod cannot tell,
// but not for apps that never started: they have nothing.
func (a *App) removeApps(ctx context.Context, name string) (gone bool, err error) {
	secrets := a.Places.AppsSecrets(name) // the first kp up makes it
	var ks, vs []string
	m, err := a.manager(name)
	if err == nil {
		ks, vs, err = m.Leftovers(ctx, name)
	}
	if err != nil {
		if _, no := os.Stat(secrets); !errors.Is(no, fs.ErrNotExist) {
			return false, fmt.Errorf("%w: %w", errUnseen, err)
		}
	}
	if len(ks)+len(vs) == 0 {
		os.Remove(secrets)
		return true, nil
	}
	shown, db := a.appsShown(name), "the course's database"
	if project.IsOwnApps(name) {
		db = "your database"
	}
	typed, asked, err := typedName(a, fmt.Sprintf("Delete the apps of %s and their data too? Their data is your workflows, your flows and %s. Type %s to delete them.", shown, db, shown), "Enter keeps them")
	if err != nil {
		return false, err
	}
	if typed != shown {
		if asked && typed != "" {
			fmt.Fprintf(a.Out, "%q is not %s, so nothing was deleted.\n", typed, shown)
		}
		fmt.Fprintf(a.Out, "  The apps of %s keep their data in Podman, in the volumes %s-….\n", shown, apps.Course{Name: name}.Network())
		return false, nil
	}
	if err := m.Remove(ctx, name); err != nil {
		return false, err
	}
	fmt.Fprintf(a.Out, "✓ kingo-pod deleted the apps of %s and their data.\n", shown)
	return true, nil
}

// removeSeen is removeApps where the command goes on without it: apps that
// kingo-pod cannot see stay, and it says so.
func (a *App) removeSeen(ctx context.Context, name string) (gone bool, err error) {
	shown := a.appsShown(name)
	gone, err = a.removeApps(ctx, name)
	if errors.Is(err, errUnseen) {
		fmt.Fprintf(a.Err, "! %v. The apps of %s stay as they are.\n", err, shown)
		return false, nil
	}
	return gone, err
}

// uninstallApps stops the apps of every course and deletes LibreOffice's
// container and the document search's, so that nothing of kingo runs on; with all, it offers to delete each course's apps and data, which
// goes only when the student types the course's name. Their data stays
// otherwise, for a kingo that comes again; so does what the document
// search noted of the documents, which goes with all. Then the images go
// that nothing needs any more; with all, every image of kingo-pod that no
// container holds, LibreOffice's and the document search's too (part U;
// Frank, 15 Dec 2026: "Ja, alle löschen").
func (a *App) uninstallApps(ctx context.Context, all bool) {
	m, err := a.manager("")
	if err != nil {
		return
	}
	// LibreOffice's container holds no data (part P): in a machine that
	// stands still it stays without a word
	if err := m.OfficeRemove(ctx); err != nil && !errors.Is(err, apps.ErrMachineStopped) {
		fmt.Fprintf(a.Err, "! LibreOffice's container for the agents stays in Podman: %v\n", err)
	}
	switch err := m.SearchRemove(ctx, all); {
	case errors.Is(err, apps.ErrMachineStopped):
		// with all, kingo-pod promised that the search's notes go
		// (dataGoes); its folder for the list is there while there are any
		if all && isDir(a.Places.SearchAccess()) {
			fmt.Fprintf(a.Err, "! What the document search noted of your documents stays in Podman, whose machine does not run. To delete it: podman machine start && podman rm -f %[1]s && podman volume rm %[1]s\n", apps.SearchContainer)
		}
	case err != nil:
		fmt.Fprintf(a.Err, "! The document search's container for the agents stays in Podman: %v\n", err)
	}
	if isDir(a.Places.ServeAddress()) {
		if err := m.AddressRemove(ctx, all); err != nil {
			fmt.Fprintf(a.Err, "! The web server for the address of the document search stays in Podman: %v\n", err)
		}
	}
	a.stopCourses(ctx, m, all)
	m.Say = func(format string, args ...any) { fmt.Fprintf(a.Out, format+"\n", args...) } // beside uninstall's other lines
	if err := m.RemoveImages(ctx, all); err != nil {
		fmt.Fprintf(a.Err, "! The images of the apps stay in Podman: %v.\n", err)
	}
}

// stopCourses stops the apps of every course, and with all offers to
// delete each course's apps and data (uninstallApps).
func (a *App) stopCourses(ctx context.Context, m *apps.Manager, all bool) {
	names, err := m.Courses(ctx)
	if err != nil || len(names) == 0 {
		return
	}
	if err := m.StopAll(ctx); err != nil {
		fmt.Fprintf(a.Err, "! The apps did not stop: %v\n", err)
	} else {
		fmt.Fprintf(a.Out, "✓ kingo-pod stopped the apps of %s.\n", strings.Join(a.appsShownAll(names), " and "))
	}
	if !all {
		fmt.Fprintln(a.Out, "  Your data in the apps stays in Podman, in case you install kingo-pod again.")
		return
	}
	for _, name := range names {
		if project.IsOwnApps(name) {
			fmt.Fprintf(a.Out, "  kingo-pod forgets the project %s now. If you keep the data of its apps, a new kingo-pod cannot open it again.\n", a.appsShown(name))
		}
		if _, err := a.removeSeen(ctx, name); err != nil {
			fmt.Fprintf(a.Err, "! %v\n", err)
		}
	}
}
