package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/backup"
	"github.com/skkgsb/kingo-pod/v2/internal/browser"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/settings"
	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// projectsCmd is `kingo projects`: the list is the menu; `new` and `remove`
// are the direct forms for workbooks and scripts (Skizze, Runde 29; Frank,
// 30 Nov: "besser kingo projects … und dort kann man dann new usw.
// auswählen").
func (a *App) projectsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:         "projects",
		Short:       "your projects: open, new, pack, load, browser, remove",
		Annotations: map[string]string{levelKey: Student},
		Args:        cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return a.projectsMenu(c.Context())
		},
	}
	var key string
	add := &cobra.Command{
		Use:   "new <folder>",
		Short: "make a folder a project, and the folder if missing",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.projectsNew(args[0], key)
		},
	}
	add.Flags().StringVar(&key, "key", "", "the name of the key the project uses, when you have several")
	var yes bool
	remove := &cobra.Command{
		Use:   "remove <folder>",
		Short: "forget a project; its folder and your files stay",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.projectsRemove(args[0], yes)
		},
	}
	remove.Flags().BoolVar(&yes, "yes", false, "remove without asking")
	pack := &cobra.Command{
		Use:   "pack [<folder>]",
		Short: "pack files, workflows, flows in one file to hand in",
		Long: "Packs the files, workflows and flows of a project into one file, to hand in: the\n" +
			"project in the folder you name, else the one whose folder you are in. Outside a\n" +
			"project's folder, with two projects or more, it asks first which project.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return a.packProject(c.Context(), firstArg(args))
		},
	}
	load := &cobra.Command{
		Use:   "load <file> [<folder>]",
		Short: "load a packed file; it saves the project first",
		Long: "Loads a packed file into a project of its course, after saving the project:\n" +
			"the project in the folder you name, else the one whose folder you are in.\n" +
			"Outside a project's folder, with two projects of the course or more, it asks\n" +
			"first which project.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(c *cobra.Command, args []string) error {
			return a.loadPacked(c.Context(), args[0], firstArg(args[1:]))
		},
	}
	browser := a.switchCmd("browser", "give its agents a browser to drive, or take it away",
		func(_ context.Context, l *project.List, p *project.Project, on bool) error {
			return a.setBrowser(l, p, on)
		})
	office := a.switchCmd("libreoffice", "give its agents LibreOffice for PDF, or take it away", a.setLibreOffice)
	ai := a.switchCmd("metabase-ai", "turn Metabase's AI, Metabot, on or off", a.setMetabaseAI)
	ai.Long = "Turns Metabase's AI on or off in the apps of a project, from their\n" +
		"next start: Metabot, with Metabase's MCP server and its Agent API. Metabot\n" +
		"sends the provider your questions, the names of tables and columns, some of\n" +
		"their values, and the rows of the queries it runs. A course may choose for\n" +
		"its project; what you choose here counts over it."
	cmd.AddCommand(add, pack, load, a.ownAppsCmd(), browser, office, formerSearchCmd(), a.rightsCmd(), ai, remove)
	return cmd
}

// switchCmd is kp projects <name> on|off [<folder>]: it turns a switch of
// the project in the folder, or of the one the student is in: the browser
// (part 7c), LibreOffice (part P).
func (a *App) switchCmd(name, short string, set func(context.Context, *project.List, *project.Project, bool) error) *cobra.Command {
	return &cobra.Command{
		Use:   name + " on|off [<folder>]",
		Short: short,
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(c *cobra.Command, args []string) error {
			if args[0] != "on" && args[0] != "off" {
				return fmt.Errorf("kp projects %s takes on or off, not %q. For example: kp projects %s on", name, args[0], name)
			}
			l, p, err := a.switchProject(args[1:], name+" on")
			if err != nil {
				return err
			}
			return set(c.Context(), l, p, args[0] == "on")
		},
	}
}

// switchProject is the project of a switch: the one in the folder args
// names, or the one the student is in; example is the switch and its
// value, for the error.
func (a *App) switchProject(args []string, example string) (*project.List, *project.Project, error) {
	l, err := a.loadProjects()
	if err != nil {
		return nil, nil, err
	}
	want := cmp.Or(firstArg(args), a.cwd())
	p := a.findProject(l, want)
	if p == nil {
		return nil, nil, fmt.Errorf("%s is not a kingo-pod project. Name one, for example: kp projects %s ~/projects/practice. See yours: kp projects", a.short(a.full(want)), example)
	}
	return l, p, nil
}

// setBrowser turns the browser of p's agents on or off, from their next
// start: Playwright's MCP server with the locks of clickthrough (Frank, 6
// Dec 2026: "pro Projekt einschaltbar").
func (a *App) setBrowser(l *project.List, p *project.Project, on bool) error {
	if p.Browser == on {
		if on {
			fmt.Fprintf(a.Out, "The agents of %s have a browser already.\n", p.Name)
		} else {
			fmt.Fprintf(a.Out, "The agents of %s have no browser. Nothing changed.\n", p.Name)
		}
		return nil
	}
	p.Browser = on
	if err := a.saveProjects(l); err != nil {
		return err
	}
	if on {
		fmt.Fprintf(a.Out, "✓ The agents of %s have a browser from their next start: they open pages, click and type themselves, with the locks of clickthrough.\n", p.Name)
		fmt.Fprintln(a.Out, "  Its tools take room in every request to the model. To take it away again: kp projects browser off")
	} else {
		fmt.Fprintf(a.Out, "✓ The agents of %s have no browser from their next start. look and clickthrough stay.\n", p.Name)
	}
	return nil
}

// setLibreOffice gives p's agents LibreOffice, or takes it away, from
// their next start (part P). With it on, it offers what the laptop lacks
// for it. A course that gives it keeps it on in its project.
func (a *App) setLibreOffice(ctx context.Context, l *project.List, p *project.Project, on bool) error {
	byCourse := a.courseGivesLibreOffice(p)
	switch {
	case on && (p.LibreOffice || byCourse):
		fmt.Fprintf(a.Out, "The agents of %s have LibreOffice already.\n", p.Name)
		a.offerLibreOffice(ctx, a.Out, a.interactive())
		return nil
	case !on && !p.LibreOffice && !byCourse:
		fmt.Fprintf(a.Out, "The agents of %s have no LibreOffice. Nothing changed.\n", p.Name)
		return nil
	case p.LibreOffice != on:
		p.LibreOffice = on
		if err := a.saveProjects(l); err != nil {
			return err
		}
	}
	switch {
	case on:
		fmt.Fprintf(a.Out, "✓ The agents of %s have LibreOffice from their next start: they turn documents and slides into PDF and pictures, and recalculate workbooks.\n", p.Name)
		a.offerLibreOffice(ctx, a.Out, a.interactive())
		fmt.Fprintln(a.Out, "  To take it away again: kp projects libreoffice off")
	case byCourse:
		fmt.Fprintf(a.Out, "The course %s gives the agents of %s LibreOffice. kingo-pod keeps it on there.\n", p.Course, p.Name)
	default:
		fmt.Fprintf(a.Out, "✓ The agents of %s have no LibreOffice from their next start.\n", p.Name)
	}
	return nil
}

// libreOfficeOn reports whether p's agents have LibreOffice: the
// project's switch, or its course's.
func (a *App) libreOfficeOn(p *project.Project) bool {
	return p.LibreOffice || a.courseGivesLibreOffice(p)
}

// courseGivesLibreOffice reports whether p's course gives its agents
// LibreOffice ([agents] libreoffice = true), in the version on this laptop.
func (a *App) courseGivesLibreOffice(p *project.Project) bool {
	return a.courseAgents(p).LibreOffice
}

// courseAgents is what p's course gives the agents of its project
// ([agents]), in the version on this laptop; nothing without a course.
func (a *App) courseAgents(p *project.Project) course.Agents {
	if p.Course == "" {
		return course.Agents{}
	}
	in, err := course.Installed(a.Places.Courses(), p.Course)
	if err != nil || in == nil {
		return course.Agents{}
	}
	return in.Spec.Agents
}

// offerLibreOffice asks to install what the agents lack beside
// LibreOffice on this laptop (libreoffice.Missing): under Linux with sudo apt-get, as for the browser
// (aptGet), and on a Mac with Homebrew (brewInstall). When it may not ask
// (ask), and after a no, it names the line in w.
func (a *App) offerLibreOffice(ctx context.Context, w io.Writer, ask bool) {
	need := func() []string { return a.LibreOfficeNeeds(ctx, a.GOOS) }
	pkgs := need()
	if len(pkgs) == 0 {
		return
	}
	if ask && a.GOOS == "linux" && a.aptGet("LibreOffice for the agents needs a few packages of your Linux beside it: "+strings.Join(pkgs, " ")+". Install them now?",
		pkgs, func() []string { pkgs = need(); return pkgs }) {
		fmt.Fprintln(w, "✓ kingo-pod installed the packages. The agents can turn documents and slides into PDF and pictures, and recalculate workbooks, now.")
		return
	}
	if ask && a.GOOS == "darwin" && a.canInstallPrograms() {
		if yes, err := a.confirmAsked("LibreOffice for the agents needs "+andList(pkgs)+" beside it, which makes pictures of the pages. Install it now?", a.brewHow(pkgs)); err == nil && yes {
			a.brewInstall(ctx, pkgs)
			if pkgs = need(); len(pkgs) == 0 {
				fmt.Fprintln(w, "✓ kingo-pod installed it. The agents can make pictures of documents and slides now.")
				return
			}
		}
	}
	if a.GOOS == "darwin" {
		fmt.Fprintln(w, "! LibreOffice for the agents needs a program that this Mac lacks. Install it once: "+a.brewLine(pkgs))
		return
	}
	fmt.Fprintln(w, "! LibreOffice for the agents needs a few packages of your Linux beside it. Install them once: "+browser.InstallLine(pkgs))
}

func (a *App) loadProjects() (*project.List, error) { return project.Load(a.Places.ProjectsFile()) }

// playground is the student's own project for anything: kp setup makes
// it, and kpc opens it outside a project's folder while they have used no
// other project without a course (Frank, 11 Dec 2026: "das standard
// project … sollte sowas wie die spielwiese sein, oder das eigene digital
// brain etc; nie der kurs").
const playground = "~/projects/kp-playground"

func (a *App) saveProjects(l *project.List) error {
	unlock, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return err
	}
	defer unlock()
	return l.Save(a.Places.ProjectsFile())
}

// lastFile lists the IDs of the projects used last, the newest first:
// when the student is in no project's folder, kp undo, kp backup and
// kp projects pack take the first (Skizze, "Befehle"), kpc the first
// without a course, the apps the first with apps, and the course's commands
// the first with a course. kingo-pod 2.0.0-rc.21 and older wrote one ID.
func (a *App) lastFile() string { return filepath.Join(a.Places.State, "last-project") }

func (a *App) used() []string {
	data, _ := os.ReadFile(a.lastFile())
	return strings.Fields(string(data))
}

func (a *App) last() string {
	if u := a.used(); len(u) > 0 {
		return u[0]
	}
	return ""
}

// setLast puts p first among the projects used last.
func (a *App) setLast(p *project.Project) {
	a.writeUsed(append([]string{p.ID}, without(a.used(), p.ID)...))
}

// without is list but the words out.
func without(list []string, out ...string) []string {
	return slices.DeleteFunc(slices.Clone(list), func(s string) bool { return slices.Contains(out, s) })
}

func (a *App) writeUsed(ids []string) {
	if len(ids) == 0 {
		os.Remove(a.lastFile())
		return
	}
	ids = ids[:min(len(ids), 20)]
	fsx.WriteFile(a.lastFile(), []byte(strings.Join(ids, "\n")+"\n"), 0o600, 0o700)
}

// folderEnv is what the folder rules look at; l are the projects.
func (a *App) folderEnv(l *project.List) folder.Env {
	beside := func(dir string) string { return filepath.Join(filepath.Dir(dir), "kingo") }
	return folder.Env{
		Home: a.Places.Home, Cwd: a.cwd(), Path: filepath.SplitList(a.Getenv("PATH")), AgentsWrite: a.agentsWrite(l),
		Private: []string{
			a.Places.Config, a.Places.Share, a.Places.State, a.Places.Cache,
			filepath.Join(a.Places.Home, ".config", "nono"), filepath.Join(a.Places.Home, ".local", "state", "nono"),
			// kingo 1.x's: its keys, its programs, its agents' settings
			beside(a.Places.Config), beside(a.Places.Share), beside(a.Places.State), beside(a.Places.Cache),
			filepath.Join(a.Places.Home, ".kingo-claude"), filepath.Join(a.Places.Home, ".kingo-claude-login"),
		},
	}
}

// ownFolder refuses dir, the folder of a project, when it is or lies behind
// a link that an agent of another project could have made: before kingo-pod
// writes there, and before an app gets it. The other rules hold for what an
// agent gets (folder.Check).
func (a *App) ownFolder(dir string) error {
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	return folder.NoAgentsLink(dir, a.agentsWrite(l))
}

// agentsWrite are the folders that agents write, with links resolved: that
// of each project of l, each further folder that a project's agents may
// change (kp projects, then Folders), and each folder in ~/hermes, where
// the Hermes of a course or a project works (part V), also of one that is
// gone. An agent can put a link in them. In ~/hermes itself only the
// student can: such a link leads to where they moved a Hermes folder, and
// Hermes works there.
func (a *App) agentsWrite(l *project.List) []string {
	var out []string
	moved := map[string]string{} // the folder → its project's ID, "" for a further folder
	hermes := a.Places.Hermes("")
	entries, _ := os.ReadDir(hermes)
	for _, e := range entries {
		if real, err := filepath.EvalSymlinks(filepath.Join(hermes, e.Name())); err == nil {
			out = append(out, real)
		}
	}
	kept := func(dir, id string) {
		if errors.Is(folder.Still(dir), folder.ErrLink) {
			moved[dir] = cmp.Or(id, moved[dir]) // it may be another project's further folder too
		} else {
			out = append(out, dir)
		}
	}
	for i := range l.Projects {
		kept(l.Projects[i].Dir, l.Projects[i].ID)
		for _, f := range l.Projects[i].Folders {
			if f.Write {
				kept(f.Dir, "")
			}
		}
	}
	// one that lies behind a link by now: the student moved it, and agents
	// write there; or an agent swapped it, and the folder behind the link
	// is none of theirs. The folders above come first: they tell which. A
	// project carries its ID along
	for _, dir := range slices.Sorted(maps.Keys(moved)) {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			continue
		}
		if id := moved[dir]; folder.NoAgentsLink(dir, out) == nil || id != "" && project.ReadID(real) == id {
			out = append(out, real)
		}
	}
	return out
}

func (a *App) cwd() string {
	if a.Cwd == nil {
		return ""
	}
	cwd, err := a.Cwd()
	if err != nil {
		return ""
	}
	return cwd
}

// full is a folder the student names, as a full path: ~ and ~/… from the
// home folder, any other relative path from where kingo was started.
func (a *App) full(want string) string {
	switch {
	case want == "~":
		return a.Places.Home
	case strings.HasPrefix(want, "~/"):
		return filepath.Join(a.Places.Home, want[2:])
	case !filepath.IsAbs(want) && a.cwd() != "":
		return filepath.Join(a.cwd(), want)
	}
	return filepath.Clean(want)
}

// short writes a folder the way the student types it: ~/projects/practice.
func (a *App) short(dir string) string {
	homes := []string{a.Places.Home}
	if real, err := filepath.EvalSymlinks(a.Places.Home); err == nil && real != a.Places.Home {
		homes = append(homes, real) // a home reached through a link (/var is /private/var on a Mac)
	}
	for _, home := range homes {
		if rel, err := filepath.Rel(home, dir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			return "~/" + rel
		}
	}
	return dir
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// projectFor is the project kc or ko opens. With a folder: the project that
// holds it; a folder that is none becomes one, after one question (Skizze,
// "Agenten": "Make 'Desktop' a kingo project?"). Without: see pickOwn; when
// that is none, kc makes the playground. nil and no error: the student
// said no.
func (a *App) projectFor(want string) (*project.Project, *project.List, error) {
	l, err := a.loadProjects()
	if err != nil {
		return nil, nil, err
	}
	cwd := a.cwd()
	env := a.folderEnv(l)
	open := func(p *project.Project) (*project.Project, *project.List, error) {
		res, err := folder.Check(p.Dir, env)
		if err != nil {
			return nil, nil, err
		}
		if res.Warning != "" {
			fmt.Fprintln(a.Err, "! "+res.Warning)
		}
		return p, l, nil
	}
	if want == "" {
		p, why := a.pickOwn(l, cwd)
		if p == nil {
			if p, err = a.makePlayground(l); err != nil {
				return nil, nil, fmt.Errorf("%w. Name a project's folder instead, such as: kpc ~/projects/thesis", err)
			}
			why = inPlayground
		}
		hint := func() string {
			if c := a.courseLine(l, true); c != "" {
				return " Your course opens with: " + c
			}
			return ""
		}
		switch why {
		case movedFolder:
			fmt.Fprintf(a.Err, "kingo-pod found the project %s in its new folder, %s.\n", p.Name, a.short(p.Dir))
		case usedLast:
			fmt.Fprintf(a.Err, "kingo-pod opens %s (%s), the project without a course that you used last.%s\n", p.Name, a.short(p.Dir), hint())
		case inPlayground:
			fmt.Fprintf(a.Err, "kingo-pod opens your playground, %s (%s).%s\n", p.Name, a.short(p.Dir), hint())
		}
		return open(p)
	}
	res, err := folder.Check(want, env)
	if err != nil {
		return nil, nil, err
	}
	if res.Warning != "" {
		fmt.Fprintln(a.Err, "! "+res.Warning)
	}
	if p, moved := l.Find(res.Dir, a.Places.Home); p != nil {
		if moved {
			fmt.Fprintf(a.Err, "kingo-pod found the project %s in its new folder, %s.\n", p.Name, a.short(p.Dir))
		}
		return p, l, nil
	}
	if !a.interactive() {
		return nil, nil, fmt.Errorf("%s is not a kingo-pod project yet. Make it one: kp projects new %s", a.short(res.Dir), quoteArg(a.short(res.Dir)))
	}
	yes, err := a.confirmWith(fmt.Sprintf("Make %q a kingo-pod project?", filepath.Base(res.Dir)),
		"kingo-pod adds AGENTS.md and the folders ai-briefing, ai-skills, ai-memory and ai-sessions, and keeps your files in git.")
	if err != nil {
		return nil, nil, err
	}
	if !yes {
		fmt.Fprintln(a.Out, "Nothing changed. The agents work only in kingo-pod projects. To see yours, run: kp projects")
		return nil, nil, nil
	}
	p, err := a.makeProject(l, projectToMake{dir: res.Dir})
	if err == nil {
		a.setLast(p) // also when the start stops later, such as for a key
	}
	return p, l, err
}

// reason says why kc opens a project when no folder is named.
type reason int

const (
	none reason = iota
	inFolder
	movedFolder
	usedLast
	inPlayground
)

func (r reason) String() string {
	return [...]string{"", "you are in its folder", "you are in its folder, which moved",
		"it is the project without a course that you used last", "it is your playground"}[r]
}

// pick is the project kp undo, kp backup and kp projects pack take
// without a folder: the one whose folder the student is in, else the one
// used last whose folder is there, a course's too; nil if none. kp undo and
// pack ask first when there are two projects or more (asking). kp projects
// load takes pickFor.
func (a *App) pick(l *project.List, cwd string) *project.Project {
	if p, _ := a.here(l, cwd); p != nil {
		return p
	}
	return a.usedFirst(l, nil)
}

// pickFor is pick for a command that fits only the projects keep takes,
// such as kp projects load a packed file of one course: the one whose
// folder the student is in, else the one used last that keep takes, else
// the first such; nil if none.
func (a *App) pickFor(keep func(*project.Project) bool) func(*project.List, string) *project.Project {
	return func(l *project.List, cwd string) *project.Project {
		if p, _ := a.here(l, cwd); p != nil {
			return p
		}
		return a.usedOrFirst(l, keep)
	}
}

// usedFirst is the project used last whose folder is there and that keep
// takes (nil: any); nil if none.
func (a *App) usedFirst(l *project.List, keep func(*project.Project) bool) *project.Project {
	for _, id := range a.used() {
		if p := l.ByID(id); p != nil && isDir(p.Dir) && (keep == nil || keep(p)) {
			return p
		}
	}
	return nil
}

// pickCourse is the project the course's commands take: the one whose
// folder the student is in, with a course or without (a course that is gone
// too: its commands say so), else usedCourse; never one without a course
// outside its folder (Frank's hand test, 17 Dec 2026: "Ja, Projekt mit
// Kurs"). nil if none.
func (a *App) pickCourse(l *project.List, cwd string) *project.Project {
	if p, _ := a.here(l, cwd); p != nil {
		return p
	}
	return a.usedCourse(l)
}

// usedCourse is the project used last whose course is on this laptop, else
// the first such in the list; nil if none.
func (a *App) usedCourse(l *project.List) *project.Project {
	return a.usedOrFirst(l, func(p *project.Project) bool { return p.Course != "" && a.courseOf(p.Course) != nil })
}

// byUse are the projects in l whose folders are there: the one used last
// first, then the others as in the list.
func (a *App) byUse(l *project.List) iter.Seq[*project.Project] {
	return func(yield func(*project.Project) bool) {
		var seen []*project.Project
		next := func(p *project.Project) bool {
			if p == nil || slices.Contains(seen, p) || !isDir(p.Dir) {
				return true
			}
			seen = append(seen, p)
			return yield(p)
		}
		for _, id := range a.used() {
			if !next(l.ByID(id)) {
				return
			}
		}
		for i := range l.Projects {
			if !next(&l.Projects[i]) {
				return
			}
		}
	}
}

// usedOrFirst is the first project of byUse that keep takes; nil if none.
func (a *App) usedOrFirst(l *project.List, keep func(*project.Project) bool) *project.Project {
	for p := range a.byUse(l) {
		if keep(p) {
			return p
		}
	}
	return nil
}

// withApps are the projects of byUse that keep takes (hasApps, hasMail).
func (a *App) withApps(l *project.List, keep func(*project.Project) bool) []*project.Project {
	var out []*project.Project
	for p := range a.byUse(l) {
		if keep(p) {
			out = append(out, p)
		}
	}
	return out
}

// pickApps is the project kp up and kp apps take without a folder: the one
// whose folder the student is in, else usedApps.
func (a *App) pickApps(l *project.List, cwd string) *project.Project {
	if p, _ := a.here(l, cwd); p != nil {
		return p
	}
	return a.usedApps(l)
}

// usedApps is the project used last that has apps, its course's or its
// own, else the first such, else usedCourse, whose course then says that
// it has none; nil if none.
func (a *App) usedApps(l *project.List) *project.Project {
	return cmp.Or(a.usedOrFirst(l, a.hasApps), a.usedCourse(l))
}

// picker is how a command takes its project when the student names none.
type picker func(l *project.List, cwd string) (*project.Project, error)

// quiet is a picker that takes what pick takes, without asking.
func quiet(pick func(*project.List, string) *project.Project) picker {
	return func(l *project.List, cwd string) (*project.Project, error) { return pick(l, cwd), nil }
}

// asking is a picker that takes what pick takes, but outside a project's
// folder, in a terminal, with two projects or more that keep takes (nil:
// any), it asks which, with the cursor on pick's (Frank, 18 Dec 2026: kp
// up, kp undo and kp projects pack; 19 Dec: kp projects load). The one picked counts as used last,
// so that the quiet commands follow it.
func (a *App) asking(title string, pick func(*project.List, string) *project.Project, keep func(*project.Project) bool) picker {
	return func(l *project.List, cwd string) (*project.Project, error) {
		p := pick(l, cwd)
		if h, _ := a.here(l, cwd); h != nil || p == nil || !a.interactive() {
			return p, nil
		}
		list := a.projectChoices(l, keep)
		if list == nil {
			return p, nil
		}
		id, err := a.chooseAt(title, list, p.ID)
		if err != nil {
			return nil, err
		}
		p = l.ByID(id)
		a.setLast(p)
		return p, nil
	}
}

// projectChoices are the projects that keep takes (nil: any) and whose
// folders are there, for asking's menu; nil if there are fewer than two.
func (a *App) projectChoices(l *project.List, keep func(*project.Project) bool) []choice {
	var list []choice
	width := nameWidth(l)
	for _, q := range l.Projects {
		if !isDir(q.Dir) || (keep != nil && !keep(&q)) {
			continue
		}
		label := a.projectLabel(width, &q)
		if q.Course != "" {
			label += " · course " + q.Course
		}
		list = append(list, choice{label, q.ID})
	}
	if len(list) < 2 {
		return nil
	}
	return list
}

// projectLabel is p's name, width wide, and its folder: a project in a menu.
func (a *App) projectLabel(width int, p *project.Project) string {
	return fmt.Sprintf("%-*s %s", width, p.Name, a.short(p.Dir))
}

// hasMail reports whether p's course has the mail service.
func (a *App) hasMail(p *project.Project) bool {
	spec, _, err := a.appsFrom(p)
	return err == nil && spec.HasApp("mail")
}

// pickRunning is the project kp logs and kp mailbox take without a folder:
// the one whose folder the student is in, else, of those that keep takes
// (hasApps, hasMail), the one used last whose apps run now (only those of
// one course or project run at a time), else the one used last (Frank, 18
// Dec 2026). Podman is asked only when keep takes two or more.
func (a *App) pickRunning(ctx context.Context, keep func(*project.Project) bool) func(*project.List, string) *project.Project {
	return func(l *project.List, cwd string) *project.Project {
		if p, _ := a.here(l, cwd); p != nil {
			return p
		}
		list := a.withApps(l, keep)
		switch len(list) {
		case 0: // one without says what it lacks
			return cmp.Or(a.usedCourse(l), a.usedApps(l))
		case 1:
			return list[0]
		}
		if m, err := a.manager(""); err == nil {
			if runs, err := m.Runs(ctx); err == nil {
				for _, p := range list {
					if slices.Contains(runs, p.AppsName()) {
						return p
					}
				}
			}
		}
		return list[0]
	}
}

// pickOwn is the project kc opens without a folder, and why: the one whose
// folder the student is in, else the one without a course used last, else
// the playground; never a course's outside its folder (Frank, 11 Dec
// 2026). nil if the playground is no project yet.
func (a *App) pickOwn(l *project.List, cwd string) (*project.Project, reason) {
	if p, why := a.here(l, cwd); p != nil {
		return p, why
	}
	if p := a.usedFirst(l, func(p *project.Project) bool { return p.Course == "" }); p != nil {
		return p, usedLast
	}
	if p, _ := a.here(l, a.full(playground)); p != nil && p.Course == "" {
		return p, inPlayground
	}
	return nil, none
}

// here is the project whose folder the student is in, and why; nil if none.
func (a *App) here(l *project.List, cwd string) (*project.Project, reason) {
	if real, err := filepath.EvalSymlinks(cwd); err == nil && cwd != "" {
		if p, moved := l.Find(real, a.Places.Home); p != nil {
			if moved {
				return p, movedFolder
			}
			return p, inFolder
		}
	}
	return nil, none
}

// makePlayground makes the playground a project, and its folder if it is
// missing: kp setup and kc, without questions. Its agents take the key kc
// gives them at their first start.
func (a *App) makePlayground(l *project.List) (*project.Project, error) {
	p, _, err := a.projectAt(l, playground, projectToMake{playground: true})
	switch {
	case err != nil:
		return nil, fmt.Errorf("kingo-pod could not make your playground, %s: %w", playground, err)
	case p.Course != "":
		return nil, fmt.Errorf("%s is in the project of the course %s, and kpc opens no course outside its folder", playground, p.Course)
	}
	return p, nil
}

// projectAt is the project of the folder want: the one that holds it,
// else a new one, which np describes; made says which.
func (a *App) projectAt(l *project.List, want string, np projectToMake) (p *project.Project, made bool, err error) {
	res, err := a.newFolder(l, a.full(want), want)
	if err != nil {
		return nil, false, err
	}
	if p, moved := l.Find(res.Dir, a.Places.Home); p != nil {
		if moved {
			err = a.saveProjects(l)
		}
		return p, false, err
	}
	np.dir = res.Dir
	p, err = a.makeProject(l, np)
	return p, err == nil, err
}

// courseLine is the line that opens the course's project used last, ""
// if none; latest: only if it is the project used last. kpc names it when
// it opens a project of the student's own outside a folder: until
// kingo-pod 2.0.0-rc.21, it opened the course there after kp install.
func (a *App) courseLine(l *project.List, latest bool) string {
	p := a.usedCourse(l)
	if latest && p != a.usedFirst(l, nil) {
		return ""
	}
	if p == nil {
		return ""
	}
	return "kpc " + quoteArg(a.short(p.Dir))
}

// quoteArg quotes a folder for the shell when it needs it.
func quoteArg(s string) string {
	if !strings.ContainsAny(s, " \t\n'\"$`\\!*?[](){}&;|<>#") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// projectToMake is a project for makeProject to make.
type projectToMake struct {
	dir  string // checked with folder.Check
	name string // "" for the folder's name
	key  string // the name of the key the student chose, if any
	// course is the course, by the name kingo keeps it under. A course's
	// project gets its keys from install, or from kc at the first start
	course string
	// playground: kingo-pod makes it unasked, so it asks for no key
	playground bool
}

// makeProject turns a checked folder into a project: kingo's files and the
// course's, git, the key, the list.
func (a *App) makeProject(l *project.List, np projectToMake) (*project.Project, error) {
	f, _, err := a.loadKeys()
	if err != nil {
		return nil, err
	}
	dir, name := np.dir, np.name
	if name == "" {
		name = filepath.Base(dir)
	}
	var key *keys.Key
	if np.course == "" && !np.playground {
		ms, _ := a.loadModels(l, nil)
		key, err = a.pickKey(ms, f, l, np.key, nil, "claude", name, func(example string) string {
			return fmt.Sprintf("kp projects new %s --key %q", quoteArg(a.short(dir)), example) // a line to paste
		})
		if err != nil {
			return nil, err
		}
	}
	s, err := settings.Load(a.Places.SettingsFile())
	if err != nil {
		return nil, err
	}
	p := &project.Project{Name: name, Dir: dir, ID: project.NewID(), Added: a.Now(), Course: np.course}
	c, _, err := a.ensure(p)
	if err != nil {
		return nil, err
	}
	switch above := project.GitAbove(dir, a.Places.Home); {
	case project.HasGit(dir):
		fmt.Fprintln(a.Out, "This folder has git already. kingo-pod added only its own files and its lines in .gitignore.")
	case above != "":
		fmt.Fprintf(a.Out, "! This folder is inside the git repository %s. kingo-pod does not start git here, and it does not commit.\n", a.short(above))
	default:
		if err := project.Init(dir); err != nil {
			return nil, fmt.Errorf("kingo-pod could not start git in %s: %w", dir, err)
		}
		if s.Commits {
			a.commit(dir, project.MsgNew, c.OutOfGit()...)
		}
	}
	if key != nil {
		p.Keys = map[string]string{key.Kind: key.ID()}
	}
	l.Add(*p)
	if err := a.saveProjects(l); err != nil {
		return nil, err
	}
	a.Log.Info("new project", "id", p.ID)
	if np.playground {
		fmt.Fprintf(a.Out, "✓ kingo-pod made your playground, %s: a project of your own, for anything.\n", a.short(dir))
	} else {
		fmt.Fprintf(a.Out, "✓ %s is a kingo-pod project now (%s).\n", name, a.short(dir))
	}
	return l.ByID(p.ID), nil
}

// commit saves the project's files in git and says what it left out; it
// never stops a start.
func (a *App) commit(dir, message string, outOfGit ...string) {
	now := a.Now()
	err := a.ownFolder(dir)
	var s project.Saved
	if err == nil {
		s, err = project.Save(dir, message, now, outOfGit...)
	}
	if err != nil {
		fmt.Fprintf(a.Err, "! kingo-pod could not commit your files: %v\n", err)
		a.Log.Info("commit failed", "error", err.Error())
		return
	}
	for _, f := range s.LeftOut {
		fmt.Fprintf(a.Err, "! kingo-pod left %s out of git, because it has over %d MB.\n", f, project.MaxFile>>20)
	}
	if s.Why != "" && s.Why != "this folder has no git" {
		fmt.Fprintf(a.Err, "! kingo-pod did not commit your files, because %s.\n", s.Why)
	}
}

func (a *App) projectsNew(want, keyName string) error {
	if strings.HasPrefix(want, "-") {
		return usageError{fmt.Sprintf("%s is not a folder. Name a folder, for example ~/projects/practice", want)}
	}
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	p, made, err := a.projectAt(l, want, projectToMake{key: keyName})
	switch {
	case err != nil:
		return err
	case !made:
		fmt.Fprintf(a.Out, "✓ %s is a kingo-pod project already (%s).\n", p.Name, a.short(p.Dir))
		return nil
	}
	a.setLast(p)
	fmt.Fprintf(a.Out, "  Open it with: kpc %s\n", quoteArg(a.short(p.Dir)))
	return nil
}

// makeDirs makes a folder and the ones above it that are missing, and
// returns those it made, top first.
func makeDirs(dir string) ([]string, error) {
	var missing []string
	for d := filepath.Clean(dir); ; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil || !errors.Is(err, fs.ErrNotExist) || d == filepath.Dir(d) {
			break
		}
		missing = append([]string{d}, missing...)
	}
	for _, d := range missing {
		if err := os.Mkdir(d, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return missing, nil
}

// newFolder makes the folder full, if it is missing, and checks it for a
// project (folder.Check). What it made for a folder that does not do, it
// removes again. shown is the folder as the student named it.
func (a *App) newFolder(l *project.List, full, shown string) (folder.Result, error) {
	made, err := makeDirs(full)
	if err != nil {
		return folder.Result{}, fmt.Errorf("kingo-pod could not make the folder %s: %w", shown, err)
	}
	res, err := folder.Check(full, a.folderEnv(l))
	if err != nil {
		for i := len(made) - 1; i >= 0; i-- {
			os.Remove(made[i]) // only what kingo made, and only when empty
		}
		return res, err
	}
	if res.Warning != "" {
		fmt.Fprintln(a.Err, "! "+res.Warning)
	}
	return res, nil
}

// findProject is the project a student names by its folder, also when the
// folder is gone.
func (a *App) findProject(l *project.List, want string) *project.Project {
	full := a.full(want)
	for i := range l.Projects {
		if l.Projects[i].Dir == full {
			return &l.Projects[i]
		}
	}
	if real, err := filepath.EvalSymlinks(full); err == nil {
		if p, _ := l.Find(real, a.Places.Home); p != nil {
			return p
		}
	}
	return nil
}

func (a *App) projectsRemove(want string, yes bool) error {
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	p := a.findProject(l, want)
	if p == nil {
		return fmt.Errorf("%s is not a kingo-pod project. See yours: kp projects", want)
	}
	unlock, err := a.noAgentIn(p)
	if err != nil {
		return err
	}
	defer unlock()
	moments := a.ownMoments(p)
	if !yes {
		if !a.interactive() {
			return fmt.Errorf("kingo-pod asks before it removes a project. To remove %s without the question, run: kp projects remove %s --yes", p.Name, quoteArg(a.short(p.Dir)))
		}
		gone := "the agents' settings for it"
		if moments {
			gone += " and the moments kp undo saved of it"
		}
		sure, err := a.confirmWith(fmt.Sprintf("Remove %s from kingo-pod?", p.Name),
			fmt.Sprintf("The folder %s stays, with your files and git. kingo-pod forgets the project and deletes %s.", a.short(p.Dir), gone))
		if err != nil {
			return err
		}
		if !sure {
			fmt.Fprintln(a.Out, "Nothing changed.")
			return nil
		}
	}
	if p.Course == "" && p.Apps != nil {
		// their data has no owner once the project is gone: it goes first,
		// or the project stays
		gone, err := a.removeApps(context.Background(), p.AppsName())
		switch {
		case errors.Is(err, errUnseen):
			return fmt.Errorf("the project %s stays, because %w. Start its apps once, then remove it again: kp up %s", p.Name, err, quoteArg(a.short(p.Dir)))
		case err != nil:
			return err
		case !gone:
			return fmt.Errorf("the project %s stays, because its apps have data. kingo-pod removes it once you typed its name in a terminal, which deletes that data: kp projects remove %s", p.Name, quoteArg(a.short(p.Dir)))
		}
	}
	name, dir, crs := p.Name, p.Dir, p.Course
	if err := a.forget(l, p.ID); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ kingo-pod forgot %s. The folder %s stays as it is.\n", name, a.short(dir))
	if moments {
		fmt.Fprintln(a.Out, "  kingo-pod deleted the moments kp undo saved of it.")
	}
	return a.removeCourse(crs, l, yes)
}

// ownMoments reports whether p has moments that kp undo saved and that go
// with it: those of its own folder, from while it had no course, also when
// it has one now (a course's stay with the course).
func (a *App) ownMoments(p *project.Project) bool {
	dir, err := a.ownBackups(p.ID)
	return err == nil && backup.Has(dir)
}

// removeCourse asks, after the course's project went, whether the course
// goes too (plan of step 3, "Remove …"): its key, its password and its
// copies; a preview's copy goes without a question. A course another
// project still has stays.
func (a *App) removeCourse(name string, l *project.List, yes bool) error {
	if name == "" || l.ByCourse(name) != nil {
		return nil
	}
	if a.installed(name) == nil {
		if course.IsPreview(name) {
			if err := a.forgetCourse(name); err != nil {
				return err
			}
			_, err := a.removeSeen(context.Background(), name)
			return err
		}
		return nil
	}
	if yes || !a.interactive() {
		fmt.Fprintf(a.Out, "  kingo-pod keeps the course %s. To install it in another folder, run: kp install <its address>\n", name)
		return nil
	}
	sure, err := a.confirmWith(fmt.Sprintf("Remove the course %s too?", name),
		"kingo-pod forgets its address, its teacher's key and its password, and deletes its copies. You can install it again.")
	if err != nil || !sure {
		return err
	}
	if err := a.forgetCourse(name); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ kingo-pod forgot the course %s too.\n", name)
	_, err = a.removeSeen(context.Background(), name)
	return err
}

// forget takes the project id off the list, and, for an ID kingo-pod
// makes, deletes what kingo keeps for it outside its folder: the agents' settings, the list of what kingo
// wrote into it from its course, and its backups without a course, which
// nothing could reach again: a folder made a project anew gets a new ID
// (a course's backups stay with the course). The folder stays, with the
// conversations.
func (a *App) forget(l *project.List, id string) error {
	l.Remove(id)
	if err := a.saveProjects(l); err != nil {
		return err
	}
	if u := a.used(); slices.Contains(u, id) {
		a.writeUsed(without(u, id))
	}
	a.Log.Info("removed project", "id", id)
	// its token opens nothing any more, and what the search noted goes
	// with the last project that searched
	if err := a.syncSearch(context.Background()); err != nil {
		fmt.Fprintf(a.Err, "! %v\n", err)
	}
	if !project.ValidID(id) {
		// an ID kingo-pod does not make (projects.toml changed by hand):
		// "" would name the folders of every project below
		return nil
	}
	for _, pattern := range []string{
		filepath.Join(a.Places.Share, "agents", "*", id),
		filepath.Join(a.Places.Cache, "agents", "*", id),
		filepath.Join(a.Places.State, "sandbox", id),
	} {
		dirs, _ := filepath.Glob(pattern)
		for _, d := range dirs {
			os.RemoveAll(d)
		}
	}
	os.Remove(a.Places.Written(id))
	os.Remove(a.Places.SessionLock(id))
	if dir, err := a.ownBackups(id); err == nil {
		if err := backup.Remove(dir); err != nil {
			fmt.Fprintf(a.Err, "! kingo-pod could not delete all the moments kp undo saved of this project, in %s: %v\n", a.short(dir), err)
		}
	}
	return nil
}

// writeProjects prints the list.
func (a *App) writeProjects(w io.Writer, l *project.List, f *keys.File) {
	if len(l.Projects) == 0 {
		fmt.Fprintln(w, "You have no projects yet. Type kpc: it makes your playground, "+playground+", and opens it.")
		return
	}
	fmt.Fprintln(w, "Your projects")
	width := nameWidth(l)
	ms, _ := a.loadModels(l, nil)
	for _, p := range l.Projects {
		fmt.Fprintf(w, "  %-*s %s\n", width, p.Name, a.projectLine(p, f, ms))
	}
}

// nameWidth is the width of the column of project names: 16, or the
// longest name, such as "ai-mba-2027-preview".
func nameWidth(l *project.List) int {
	width := 16
	for _, p := range l.Projects {
		width = max(width, utf8.RuneCountInString(p.Name))
	}
	return width
}

func (a *App) projectLine(p project.Project, f *keys.File, ms *models) string {
	parts := []string{a.short(p.Dir)}
	if !isDir(p.Dir) {
		return parts[0] + " · the folder is gone"
	}
	parts = append(parts, projectKeysLine(p, f, ms))
	if p.Browser {
		parts = append(parts, "browser")
	}
	if a.libreOfficeOn(&p) {
		parts = append(parts, "libreoffice")
	}
	if a.searchOn(&p) || len(p.SearchVia) > 0 {
		parts = append(parts, "document search")
	}
	if spec := a.appsSpec(&p); spec != nil {
		if p.Course == "" {
			parts = append(parts, labelsOf(spec.Apps.On))
		}
		if rightsIn(&p, spec) == apps.Full {
			parts = append(parts, "full permissions in the apps")
		}
		if spec.HasApp("metabase") && metabaseAIIn(p.MetabaseAI, spec) {
			parts = append(parts, "Metabase's AI")
		}
	}
	if p.ID == a.last() {
		parts = append(parts, "used last")
	}
	return strings.Join(parts, " · ")
}

func (a *App) projectsMenu(ctx context.Context) error {
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	f, _, err := a.loadKeys()
	if err != nil {
		return err
	}
	if !a.interactive() {
		a.writeProjects(a.Out, l, f)
		return nil
	}
	var list []choice
	width := nameWidth(l)
	ms, _ := a.loadModels(l, nil)
	for _, p := range l.Projects {
		list = append(list, choice{fmt.Sprintf("%-*s %s", width, p.Name, a.projectLine(p, f, ms)), p.ID})
	}
	list = append(list, choice{"+ New project", "+"})
	picked, err := a.choose("Your projects", list)
	if err != nil {
		return err
	}
	if picked == "+" {
		dir, err := a.askText("The folder for the new project", "~/projects/practice", nil)
		if err != nil {
			return err
		}
		if dir == "" {
			dir = "~/projects/practice"
		}
		return a.projectsNew(dir, "")
	}
	p := l.ByID(picked)
	browser := choice{"Give its agents a browser", "browser"}
	if p.Browser {
		browser.label = "Take the browser from its agents"
	}
	office := choice{"Give its agents LibreOffice", "libreoffice"}
	hasOffice := a.libreOfficeOn(p) // the course's: setLibreOffice says so
	if hasOffice {
		office.label = "Take LibreOffice from its agents"
	}
	docs := choice{"Let its agents search documents", "search"}
	if a.searchOn(p) || len(p.SearchVia) > 0 {
		docs.label = "Choose the documents its agents search"
	}
	var rights []choice
	spec := a.appsSpec(p)
	now := rightsIn(p, spec)
	if p.Course == "" && p.AppsName() != "" {
		rights = append(rights, choice{"Choose its apps", "apps"})
		if spec != nil && spec.Apps.From != apps.Latest() && apps.HasSet(spec.Apps.From) {
			rights = append(rights, choice{"Update its apps", "update"})
		}
	}
	if p.Course != "" || spec != nil {
		rights = append(rights, choice{fmt.Sprintf("Choose what its agents may do in the apps (now: %s)", now), "rights"})
	}
	aiOn := false
	if spec != nil && spec.HasApp("metabase") {
		aiOn = metabaseAIIn(p.MetabaseAI, spec)
		ai := choice{"Turn on Metabase's AI, Metabot", "metabase-ai"}
		if aiOn {
			ai.label = "Turn off Metabase's AI, Metabot"
		}
		rights = append(rights, ai)
	}
	var open []choice
	for _, sc := range shortcut.All {
		open = append(open, choice{"Open with " + versions.Label(sc.Agent), sc.Agent})
	}
	what, err := a.choose(fmt.Sprintf("What do you want to do with %s?", p.Name), slices.Concat(open, []choice{
		{"Show the folder", "show"},
		{"Pack into one file", "pack"},
		{"Load a packed file", "load"},
		{"Choose its keys", "keys"},
		{"Give its agents more folders", "folders"},
		browser,
		office,
		docs,
	}, rights, []choice{{"Remove …", "remove"}}))
	if err != nil {
		return err
	}
	if shortcut.Plain(what) != "" {
		return a.startAgent(ctx, what, []string{p.Dir}, true) // as kpc there
	}
	switch what {
	case "show":
		fmt.Fprintln(a.Out, p.Dir)
		if err := a.Open(p.Dir); err != nil {
			fmt.Fprintf(a.Err, "! kingo-pod could not open the folder: %v\n", err)
		}
		return nil
	case "pack":
		return a.packProject(ctx, p.Dir)
	case "load":
		file, err := a.pickPacked(p)
		if err != nil || file == "" {
			return err
		}
		return a.loadPacked(ctx, file, p.Dir)
	case "keys":
		return a.projectKeys(l, p, f)
	case "folders":
		return a.projectFolders(l, p)
	case "browser":
		return a.setBrowser(l, p, !p.Browser)
	case "libreoffice":
		return a.setLibreOffice(ctx, l, p, !hasOffice)
	case "search":
		return a.searchMenu(ctx, l, p)
	case "apps":
		return a.ownAppsMenu(ctx, l, p)
	case "update":
		return a.updateOwnApps(l, p)
	case "rights":
		return a.chooseRights(l, p, now)
	case "metabase-ai":
		return a.setMetabaseAI(ctx, l, p, !aiOn)
	default:
		return a.projectsRemove(p.Dir, false)
	}
}
