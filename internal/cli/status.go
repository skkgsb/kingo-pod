package cli

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/machine"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/rightclick"
	"github.com/skkgsb/kingo-pod/v2/internal/settings"
	"github.com/skkgsb/kingo-pod/v2/internal/shell"
	"github.com/skkgsb/kingo-pod/v2/internal/ui"
	"github.com/skkgsb/kingo-pod/v2/internal/update"
	"github.com/skkgsb/kingo-pod/v2/internal/version"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// kingo status is the info page (Skizze, Runden 30–32): first the verdict
// and what needs the student, each with its command; then a line per
// question a student has, in their words; the technology only with --all,
// to send to the teacher. kingo doctor checks more, and slower.

// sign is a traffic light that reads without colour too (Runde 31).
type sign int

const (
	good sign = iota
	warn      // needs the student
	bad       // does not work until the student acts
)

func (s sign) String() string { return [...]string{"✓", "!", "✗"}[s] }

// finding is one thing kingo found, in the student's words. For warn and
// bad, the text ends with what to do.
type finding struct {
	sign sign
	text string
}

// The free room below which kingo warns, and below which it says kc may
// fail. *(Vorschlag: the agents and their caches take about 1 GB.)*
const (
	roomLow  = 5e9
	roomFull = 1e9
)

func (a *App) statusCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:         "status",
		Short:       "is everything ready? what kpc opens, your key, your laptop",
		Annotations: map[string]string{levelKey: Student},
		Args:        cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			lk := a.look(c.Context(), 2*time.Second, true)
			lk.wait()
			if all {
				a.writeAll(a.Out, lk)
			} else {
				a.writeStatus(a.Out, lk)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "add the technical details for your teacher (no keys)")
	return cmd
}

// newer is what kingo knows about a newer kingo.
type newer int

const (
	ownBuild newer = iota // dev: kingo update leaves it as it is
	unknown               // no answer from GitHub
	newest
	newerOut
)

// looked is what kingo status found.
type looked struct {
	projects *project.List
	keys     *keys.File
	checks   keys.Checks
	models   *models // the model of each key
	settings settings.Settings
	setUp    bool // kingo setup ran (it writes the settings)

	// a file kingo cannot read: said first, and what depends on it is not
	broken                                     []finding
	projectsBroken, keysBroken, settingsBroken bool

	p       *project.Project // what kc opens without a folder; nil: kc makes the playground
	why     reason           // and why
	openErr error            // kc would refuse p's folder
	c       *project.Project // its course shows (pickCourse, but never one without a course)
	appsOf  *project.Project // its apps show: what kp apps takes (pickApps, but one with apps before the folder's without)
	away    string           // appsOf's folder, when the student is in a project's without apps

	key       *keys.Key // the key kc takes without asking
	keyChoice bool      // several keys: kc asks
	askKey    bool      // key is a course's: the playground takes it after a question
	kcLogin   bool      // kc takes the login in p, as the student chose
	keptErr   error     // kc cannot take the key kept for it with --key

	newer      newer
	newest     update.Release
	newestErr  error
	serverTime time.Time // GitHub's clock when it answered
	answered   time.Time // the laptop's then

	laptop    machine.Info
	kingoSize int64 // -1: not counted in time
	// packagesSize is the agents' shared folder of packages
	// (places.Packages: uv's cache and Pythons, pnpm's store; part T), -1
	// as kingoSize
	packagesSize int64

	rc       string
	rcErr    error    // a shell kingo does not know
	hasBlock bool     // kingo's block is in rc
	names    []string // and the names in it
	blockErr error    // kingo's block cannot be read
	kingo1   bool     // kingo 1's shortcuts are in the file too
	entries  []string // right-click bundles
	login    bool     // a Claude login for kcl

	apps *appsLook // the apps of appsOf; nil for none
	// search: the document search on this laptop, for p; nil when it
	// searches no folder for p's agents
	search *searchLook
	// searchVia: the other computers that search folders for p's agents,
	// and what each answered
	searchVia *searchesVia

	wait func() // until the answer from GitHub (and the size) is in
}

// look gathers what is on this laptop. The question for a newer kingo goes
// out to the internet, and with sizes the size of kingo's files is
// counted, each for at most wait; both run on while look returns:
// lk.wait(). A file kingo cannot read is a finding, not an end: status and
// doctor are what a student runs then.
func (a *App) look(ctx context.Context, wait time.Duration, sizes bool) *looked {
	lk := &looked{}
	var wg sync.WaitGroup
	lk.wait = wg.Wait
	wg.Go(func() {
		ctx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		var s update.Script
		s, lk.serverTime, lk.newestErr = update.Newest(ctx, a.HTTP, a.updateSource())
		lk.newest = s.For(version.Version, false) // what kingo update gets
		lk.answered = time.Now()
		lk.newer = newerState(lk)
	})
	if sizes {
		// each within wait, -1 when it took longer
		count := func(n *int64, dirs ...string) {
			wg.Go(func() {
				ctx, cancel := context.WithTimeout(ctx, wait)
				defer cancel()
				for _, d := range dirs {
					m, done := dirSize(ctx, d)
					if !done {
						*n = -1
						return
					}
					*n += m
				}
			})
		}
		count(&lk.kingoSize, a.Places.Programs(), filepath.Join(a.Places.Share, "agents"), filepath.Join(a.Places.Cache, "agents"))
		count(&lk.packagesSize, a.Places.Packages())
	}
	broken := func(what, path string, err error, fix string) {
		lk.broken = append(lk.broken, finding{bad, fmt.Sprintf("kingo-pod cannot read %s (%s): %v. %s", what, a.short(path), err, fix)})
	}
	var err error
	if lk.projects, err = a.loadProjects(); err != nil {
		lk.projects, lk.projectsBroken = &project.List{}, true
		broken("the list of your projects", a.Places.ProjectsFile(), err, "Correct the file, or move it away. Your folders stay. Run kp projects new <folder> to add each of them again")
	}
	if lk.keys, lk.checks, err = a.loadKeys(); err != nil {
		lk.keys, lk.checks, lk.keysBroken = &keys.File{}, keys.Checks{}, true
		broken("your keys", a.Places.KeysFile(), err, "Correct the file, or move it away and add your key again: "+addKey(a.keyNameFor(lk.keys)))
	}
	if lk.models, err = a.loadModels(lk.projects, nil); err != nil {
		lk.broken = append(lk.broken, finding{bad, err.Error()})
	}
	if lk.settings, err = settings.Load(a.Places.SettingsFile()); err != nil {
		lk.settings, lk.settingsBroken = settings.Defaults(), true
		broken("your settings", a.Places.SettingsFile(), err, "Correct the file, or move it away and run: kp setup")
	}
	_, err = os.Stat(a.Places.SettingsFile())
	lk.setUp = err == nil
	cwd := a.cwd()
	if lk.p, lk.why = a.pickOwn(lk.projects, cwd); lk.p != nil {
		_, lk.openErr = folder.Check(lk.p.Dir, a.folderEnv(lk.projects)) // as kc does before it opens it
	}
	here, _ := a.here(lk.projects, cwd)
	if here != nil && here.Course != "" {
		lk.c = here
	} else {
		lk.c = a.usedCourse(lk.projects)
	}
	if here != nil && (here.Course != "" || a.hasApps(here)) {
		lk.appsOf = here
	} else if lk.appsOf = a.usedApps(lk.projects); lk.appsOf != nil && here != nil {
		// in the folder of a project without apps, such as the playground
		// after kpc: kp apps and kpc take the others only from their folder
		lk.away = quoteArg(a.short(lk.appsOf.Dir))
	}
	// what kc takes: the login or the key that the student chose for it
	// (--login, --key), else the project's
	switch kept := keptKey(lk.keys, lk.p, "claude"); {
	case takesLogin(lk.p, "claude"):
		lk.kcLogin = true
	case kept != nil:
		lk.key, lk.keptErr = kept, lk.models.keptKeyErr(lk.keys, lk.p, "claude", *kept)
	default:
		lk.key, lk.keyChoice = lk.models.agentKey(lk.keys, lk.p, "claude")
		lk.askKey = a.askFirst(lk.models, lk.projects, lk.p, lk.key)
	}
	wg.Go(func() { lk.apps = a.lookAtApps(ctx, lk.appsOf, wait) })
	wg.Go(func() { lk.search = a.lookAtSearch(ctx, lk.p, wait) })
	if !lk.keysBroken {
		wg.Go(func() { lk.searchVia = a.lookAtSearchVia(ctx, lk.keys, lk.p, wait) })
	}
	lk.laptop = a.Laptop(ctx)
	lk.rc, _, lk.rcErr = shell.RC(a.Getenv("SHELL"), a.Places.Home, a.Getenv("ZDOTDIR"), a.GOOS)
	if lk.rcErr == nil {
		lk.names, lk.hasBlock, lk.blockErr = shell.Block(lk.rc)
		if data, err := os.ReadFile(lk.rc); err == nil {
			lk.kingo1 = strings.Contains(string(data), shell.Old)
		}
	}
	if a.GOOS == "darwin" {
		lk.entries, _ = rightclick.Mine(a.Places.Home)
	}
	lk.login = a.claudeLogin()
	return lk
}

func newerState(lk *looked) newer {
	v := version.Version
	switch {
	case !version.Valid(v):
		return ownBuild
	case lk.newestErr != nil:
		return unknown
	}
	if c, _ := version.Compare(lk.newest.Version, v); c > 0 { // Parse let only versions through
		return newerOut
	}
	return newest
}

// problems are what needs the student, worst first.
func (a *App) problems(lk *looked) []finding {
	out := slices.Clone(lk.broken)
	add := func(f finding) {
		if f.sign != good {
			out = append(out, f)
		}
	}
	if lk.openErr != nil {
		add(finding{bad, fmt.Sprintf("kpc cannot open %s: %v", lk.p.Name, lk.openErr)})
	}
	add(a.keyFinding(lk))
	add(a.courseFinding(lk.c))
	add(a.programsFinding(lk.c))
	add(a.appsFinding(lk.apps))
	for _, f := range lk.searchVia.findings() {
		if f.sign == bad { // no answer is no problem: the student may be outside of its network
			add(f)
		}
	}
	add(a.machineFinding(lk))
	add(a.roomFinding(lk.laptop))
	switch {
	case lk.settingsBroken:
	case !lk.setUp:
		add(finding{warn, "kingo-pod is not set up yet, so kpc is not in your terminal. Set it up: kp setup"})
	default:
		add(a.terminalFinding(lk))
		add(a.rightClickFinding(lk))
	}
	add(a.kingoFinding(lk))
	// bad before warn, else in this order
	slices.SortStableFunc(out, func(x, y finding) int { return cmp.Compare(y.sign, x.sign) })
	return out
}

// keyFinding is what the last check said about the key kc takes.
func (a *App) keyFinding(lk *looked) finding {
	switch {
	case lk.kcLogin:
		s := "kpc takes your Claude login in this project, as you chose"
		if !lk.login {
			s += ". It asks you to log in when it starts"
		}
		return finding{good, s}
	case lk.keysBroken:
		return finding{} // said already
	case lk.keptErr != nil:
		return finding{bad, lk.keptErr.Error()}
	case lk.keyChoice:
		return finding{good, "kpc asks which of your keys to use"}
	case lk.key == nil:
		// a model on this laptop that models.toml no longer names is no
		// key the agents can use; kpc says why (noAgentKey)
		for _, k := range lk.keys.Keys {
			if k.Keyless() && lk.models.named(k, lk.p).From == fromLost {
				return finding{bad, lostLocal(k)}
			}
		}
		return finding{bad, "You " + a.noKeyYet(lk.keys)}
	}
	k := lk.key
	c, ok := lk.checks[k.ID()]
	switch {
	case k.Keyless():
		return finding{good, fmt.Sprintf("Your model %q is on this laptop. To check that it answers: kp keys check", k.Name)}
	case !ok:
		return finding{good, fmt.Sprintf("kingo-pod has not checked your key %q yet", k.Name)}
	case c.Rejected:
		return finding{bad, rejected(*k, lk.models.kindName(*k, lk.p))}
	case !c.Credit.Known:
		return finding{good, fmt.Sprintf("Your key %q works. %s accepts it", k.Name, lk.models.kindName(*k, lk.p))}
	case c.Credit.Low():
		return finding{warn, fmt.Sprintf("Your key %q has only %s. %s", k.Name, c.Credit, refill(c.Credit))}
	}
	return finding{good, fmt.Sprintf("Your key %q works. It has %s", k.Name, c.Credit)}
}

// refill says when a key's money comes back.
func refill(c keys.Credit) string {
	when := map[string]string{"daily": "tomorrow", "weekly": "next week", "monthly": "next month"}[c.Reset]
	if when == "" {
		return "If you need more, ask your teacher."
	}
	return "It fills up again " + when + ". If you need more now, ask your teacher."
}

// noRoom is roomForApps' error: nothing was downloaded, so kp logs has
// nothing to show and kp up refuses the same way.
type noRoom struct{ error }

// roomForApps is nil when the laptop in has room to download what ("the
// apps of om-2027", "n8n"), whose images take need bytes, with a fifth
// more beside them for unpacking, or when kingo-pod cannot tell; else it
// says how much to free. It is the one rule for every download
// (apps.Manager.Room) and for kp doctor. On a Mac, statfs leaves out what
// macOS frees only when it is needed, so the Finder's figure counts too.
func (a *App) roomForApps(ctx context.Context, in machine.Info, what string, need uint64) error {
	if in.DiskTotal == 0 {
		return nil
	}
	want, free := need/5*6, in.DiskFree
	if free < want && a.GOOS == "darwin" && a.FinderFree != nil {
		if f, ok := a.FinderFree(ctx); ok && f > free {
			free = f
		}
	}
	if free >= want {
		return nil
	}
	return noRoom{fmt.Errorf("to download %s, kingo-pod needs %s free: about %s for the images and a fifth more to unpack them. This laptop has %s free, so delete at least %s of files that you no longer need%s",
		what, size(want, 1e9), size(need, 1e9), size(free, 1e9), size(want-free, 1e9), trash(a.GOOS))}
}

func (a *App) roomFinding(in machine.Info) finding {
	free := size(in.DiskFree, 1e9)
	switch {
	case in.DiskTotal == 0:
		return finding{good, ""}
	case in.DiskFree < roomFull && a.GOOS == "darwin":
		// macOS frees some room only when it is needed (local Time Machine
		// snapshots, iCloud files); the Finder counts it, statfs does not,
		// so kingo cannot know (Frank, 30 Nov: "ok")
		return finding{warn, fmt.Sprintf("Your Mac is nearly full. It has %s free. The Finder may show more, because macOS frees some room only when it is needed. If the agents fail, delete files that you no longer need%s", free, trash(a.GOOS))}
	case in.DiskFree < roomFull:
		return finding{bad, fmt.Sprintf("Your laptop is nearly full. It has only %s free, so the agents may fail. Delete files that you no longer need%s", free, trash(a.GOOS))}
	case in.DiskFree < roomLow:
		return finding{warn, fmt.Sprintf("Your laptop has little room left. It has %s free. Delete files that you no longer need%s", free, trash(a.GOOS))}
	}
	return finding{good, free + " free on the laptop"}
}

func trash(goos string) string {
	if goos == "darwin" {
		return ", then empty the Trash"
	}
	return ""
}

func (a *App) terminalFinding(lk *looked) finding {
	switch {
	case lk.rcErr != nil:
		return finding{good, ""} // a shell kingo does not know: setup said so
	case lk.blockErr != nil:
		return finding{warn, fmt.Sprintf("kingo-pod cannot read its lines in %s: %v. Take them out by hand, from %q to %q, then run: kp setup", a.short(lk.rc), lk.blockErr, shell.Start, shell.End)}
	case !lk.hasBlock:
		return finding{warn, "kpc is not in your terminal yet. Add it: kp setup"}
	}
	// not those of kp 2.0.0-rc.25, which the block keeps for a while
	now := slices.DeleteFunc(slices.Clone(lk.names), func(n string) bool { return !slices.Contains(shell.Names, n) })
	if len(now) == 0 {
		return finding{good, fmt.Sprintf("kingo-pod's lines are in %s. They have no shortcuts, because you kept your own", a.short(lk.rc))}
	}
	return finding{good, fmt.Sprintf("kingo-pod's lines in %s give you these shortcuts: %s", a.short(lk.rc), strings.Join(now, " "))}
}

func (a *App) rightClickFinding(lk *looked) finding {
	if a.GOOS != "darwin" || !lk.setUp || len(lk.settings.RightClick) == 0 {
		return finding{good, ""} // kingo setup makes them
	}
	for _, e := range rightclick.Entries {
		if slices.Contains(lk.settings.RightClick, e.Name) && !slices.Contains(lk.entries, filepath.Join(rightclick.Dir(a.Places.Home), rightclick.Bundle(e))) {
			return finding{warn, "Some right-click entries are missing. Make them again: kp setup"}
		}
	}
	return finding{good, fmt.Sprintf("%d right-click entries", len(lk.settings.RightClick))}
}

func (a *App) kingoFinding(lk *looked) finding {
	v := version.Version
	switch lk.newer {
	case ownBuild:
		return finding{good, "kingo-pod " + v + ", a build of its own"}
	case unknown:
		return finding{good, "kingo-pod " + v}
	case newerOut:
		return finding{warn, fmt.Sprintf("kingo-pod %s is out, and it is newer than yours. Get it: kp update", lk.newest.Version)}
	}
	return finding{good, "kingo-pod " + v + ", the newest"}
}

// The page.

func (a *App) writeStatus(w io.Writer, lk *looked) {
	probs := a.problems(lk)
	if len(probs) == 0 {
		fmt.Fprintln(w, a.paint(good, "✓ Everything is ready."))
	} else {
		worst := probs[0].sign
		n := "1 thing needs you:"
		if len(probs) > 1 {
			n = fmt.Sprintf("%d things need you:", len(probs))
		}
		fmt.Fprintln(w, a.paint(worst, worst.String()+" "+n))
		for i, p := range probs {
			fmt.Fprintf(w, "  %d. %s %s\n", i+1, a.paint(p.sign, p.sign.String()), p.text)
		}
	}
	fmt.Fprintln(w)
	row := func(name, text string) { fmt.Fprintf(w, "  %-10s %s\n", name, text) }
	courseLines := func() {
		for _, r := range a.courseRows(lk.c, false, lk.c != lk.p) {
			row(r[0], r[1])
		}
	}
	appsLine := func() {
		if lk.apps == nil {
			return
		}
		text := a.appsText(lk.apps, lk.away, lk.appsOf == lk.p)
		if lk.appsOf != lk.p && lk.appsOf != lk.c { // no row above names it
			text = lk.appsOf.Name + ": " + text
		}
		row("Apps", text)
	}
	if lk.p != nil {
		row("kpc opens", fmt.Sprintf("%s, because %s", lk.p.Name, lk.why))
		row("Folder", a.short(lk.p.Dir))
		if lk.c == lk.p {
			courseLines()
		}
		if lk.appsOf == lk.p {
			appsLine()
		}
		if last := a.lastBackup(lk.p); last != "" {
			row("Backup", last+". To go back: kp undo")
		}
		if len(lk.p.Folders) > 0 {
			row("Folders", a.foldersLine(*lk.p))
		}
		for _, line := range searchLines(a.lookAtSearched(lk.p, lk.search, lk.searchVia, true)) {
			row("Documents", line)
		}
	} else {
		row("kpc opens", makesPlayground)
	}
	if s := a.serving(); s.Serves() {
		text := "may search here, but nobody is on your list"
		if len(s.People) > 0 {
			text = "search here: " + personNames(s.People)
		}
		if s.Address != nil {
			text += ", at " + s.Address.Name
		}
		row("Others", text+" · who may search what: kp search serve")
	}
	if lk.c != lk.p {
		courseLines()
	}
	if lk.appsOf != lk.p {
		appsLine()
	}
	if lk.kcLogin {
		row("AI", "Claude's models with your own Claude account: kpc takes your login here")
	} else if len(lk.keys.ForModels()) > 0 {
		switch k := lk.key; {
		case k != nil && k.Kind == "anthropic":
			row("AI", "Claude's models through Anthropic, paid with your key")
		case k != nil:
			km := lk.models.of(*k, lk.p)
			via := ""
			switch {
			case km.Provider.Local: // the agents take a model on this laptop only where kp knows its server
				row("AI", km.which()+", without a key")
			case km.Provider.Named():
				via = " through " + km.Provider.Name // "glm-5 through KT"
				fallthrough
			default:
				row("AI", km.String()+via+", paid with your key")
			}
		default: // kpc asks which key: the model of one of one's own
			row("AI", lk.models.inProject(lk.p).String()+", paid with your key")
		}
		if lk.login {
			row("", "with kp claude --login: your own Claude account")
		}
		if k := lk.key; k != nil {
			text := "not checked yet; check it: kp keys check"
			if k.Keyless() {
				text = "no key, a model on this laptop; check that it answers: kp keys check"
			}
			if c, ok := lk.checks[k.ID()]; ok {
				text = a.checkSays(lk.models.kindName(*k, lk.p), c)
			}
			if lk.askKey {
				text += " · kpc asks before your playground uses it, as it is your course's"
			}
			if keptKey(lk.keys, lk.p, "claude") != nil {
				text += " · kpc takes it here, as you chose with --key"
			}
			row("Your key", k.Name+": "+text)
		}
	}
	in := lk.laptop
	row("Laptop", strings.Join(nonEmpty(in.Kind, systemName(in, a.WSL), in.Chip), " · "))
	if in.MemTotal > 0 {
		label := "in use"
		if a.WSL {
			label = "in use, of what Windows gives Linux"
		}
		row("Memory", fmt.Sprintf("%s  %s of %s %s", a.bar(in.MemUsed, in.MemTotal), size(in.MemUsed, 1<<30), size(in.MemTotal, 1<<30), label))
	}
	if in.DiskTotal > 0 {
		where := ""
		if in.DiskWindows {
			where = " on Windows' drive C:"
		}
		row("Storage", fmt.Sprintf("%s  %s free of %s%s%s", a.bar(in.DiskTotal-in.DiskFree, in.DiskTotal), size(in.DiskFree, 1e9), size(in.DiskTotal, 1e9), where, a.kingoUses(lk)))
	}
	var others []string
	for _, p := range lk.projects.Projects {
		if lk.p == nil || p.ID != lk.p.ID {
			others = append(others, p.Name)
		}
	}
	if len(others) > 0 {
		if len(others) > 3 {
			others = append(others[:3], "…")
		}
		row("Also", strings.Join(others, ", ")+" · all: kp projects")
	}
	fmt.Fprintln(w)
	line := "kingo-pod " + version.Version
	switch lk.newer {
	case newerOut:
		line += ", a newer one is out: " + lk.newest.Version
	case unknown:
		line += " (kingo-pod could not check for a newer one)"
	case newest:
		line += ", the newest"
	}
	fmt.Fprintln(w, line)
	fmt.Fprintln(w, "Stuck? Run kp status --all and send what it shows to your teacher.")
}

// kingoUses is the room of the agents and their files, and of the apps'
// images.
func (a *App) kingoUses(lk *looked) string {
	s := ""
	if lk.kingoSize >= 1e6 {
		s = " · kingo-pod uses " + size(uint64(lk.kingoSize), 1e9)
	}
	if lk.packagesSize >= 1e6 {
		s += " · the agents' packages " + size(uint64(lk.packagesSize), 1e9)
	}
	if lk.apps != nil && lk.apps.size >= 1e6 {
		s += " · the apps " + size(lk.apps.size, 1e9)
	}
	return s
}

// makesPlayground is what kpc opens when the playground is no project yet.
const makesPlayground = "your playground, " + playground + ", which it makes first"

// writeAll is the page for the teacher: the technology, without keys and
// without what is in the projects.
func (a *App) writeAll(w io.Writer, lk *looked) {
	now := a.Now()
	fmt.Fprintf(w, "kp status --all · %s · no keys in here\n\n", now.Format("2 Jan 2006 15:04 MST"))
	row := func(name, text string) { fmt.Fprintf(w, "%-12s %s\n", name, text) }
	// rows: one line each, the name on the first; "none" for none
	rows := func(name string, lines []string) {
		if len(lines) == 0 {
			lines = []string{"none"}
		}
		for i, l := range lines {
			if i > 0 {
				name = ""
			}
			row(name, l)
		}
	}
	newest := "newest: " + lk.newest.Version
	if lk.newestErr != nil {
		newest = "newest: unknown (" + lk.newestErr.Error() + ")"
	}
	self, _ := os.Executable()
	row("kingo-pod", strings.Join([]string{version.Version, a.short(self), newest}, " · "))
	in := lk.laptop
	row("System", strings.Join(nonEmpty(versions.Platform(), in.Kind, systemName(in, a.WSL), in.Chip, fmt.Sprintf("%d cores", in.Cores)), " · "))
	row("Memory", fmt.Sprintf("%s of %s in use", size(in.MemUsed, 1<<30), size(in.MemTotal, 1<<30)))
	disk := "the home folder's disk"
	if in.DiskWindows {
		disk = "drive C: of Windows, fuller than Linux's own disk"
	}
	row("Storage", fmt.Sprintf("%s free of %s (%s)%s", size(in.DiskFree, 1e9), size(in.DiskTotal, 1e9), disk, a.kingoUses(lk)))
	sh := a.Getenv("SHELL")
	switch {
	case lk.rcErr != nil:
		row("Shell", sh+" · "+lk.rcErr.Error())
	case lk.blockErr != nil:
		row("Shell", sh+" · "+a.short(lk.rc)+" · "+lk.blockErr.Error())
	default:
		names := "no kingo-pod lines"
		if lk.hasBlock {
			names = "kingo-pod's lines: " + orNone(strings.Join(lk.names, " "))
		}
		if lk.kingo1 {
			names += " · kingo 1's lines too"
		}
		row("Shell", sh+" · "+a.short(lk.rc)+" · "+names)
	}
	var progs []string
	for _, name := range versions.Names {
		it, err := versions.Item(name, versions.Platform())
		if err != nil {
			progs = append(progs, versions.Label(name)+": "+err.Error())
			continue
		}
		state := "there"
		switch {
		case it.Have(a.Places.Programs()):
		case versions.OnDemand(name) != "":
			state = "comes with the first " + versions.OnDemand(name)
		default:
			state = "not there yet"
		}
		progs = append(progs, fmt.Sprintf("%s %s %s", versions.Label(name), it.Version, state))
	}
	row("Programs", strings.Join(progs, " · "))
	s := lk.settings
	settingsFile := "settings"
	if !lk.setUp {
		settingsFile = "kp setup never ran; the defaults"
	}
	row("Settings", fmt.Sprintf("%s: tab-completion %s · commits %s · nono-list %s · right-click %s", settingsFile,
		onOff(s.TabCompletion), onOff(s.Commits), onOff(s.NonoList), orNone(strings.Join(s.RightClick, " "))))
	if a.GOOS == "darwin" {
		var names []string
		for _, e := range lk.entries {
			names = append(names, filepath.Base(e))
		}
		rows("Right-click", names)
	}
	var projects []string
	for _, p := range lk.projects.Projects {
		projects = append(projects, p.Name+" · "+a.projectLine(p, lk.keys, lk.models)+" · id "+p.ID)
	}
	rows("Projects", projects)
	if lk.p != nil {
		row("kpc opens", lk.p.Name+", because "+lk.why.String())
	} else {
		row("kpc opens", makesPlayground)
	}
	for _, r := range a.courseRows(lk.c, true, lk.c != lk.p) {
		row(r[0], r[1])
	}
	rows("Apps", a.appsRows(lk.apps))
	if lk.p != nil {
		rows("Documents", searchLines(a.lookAtSearched(lk.p, lk.search, lk.searchVia, true)))
		for _, f := range lk.searchVia.findings() {
			row("", f.sign.String()+" "+f.text)
		}
	}
	var keyLines []string
	for _, k := range lk.keys.Keys {
		kind := k.Kind
		if k.Search() != "" {
			kind = keys.KindName(k.Kind)
		}
		text := fmt.Sprintf("%s (%s) · added %s", k.Name, kind, when(k.Added, now))
		if c, ok := lk.checks[k.ID()]; ok {
			text += " · checked " + when(c.Checked, now) + ": "
			if c.Rejected {
				text += "rejected"
			} else {
				text += c.Credit.String()
			}
		}
		keyLines = append(keyLines, text)
	}
	rows("Keys", keyLines)
	row("Login", map[bool]string{true: "a Claude login for Claude Code · log out: kp login logout", false: "no Claude login"}[lk.login])
	row("Places", strings.Join([]string{a.short(a.Places.Config), a.short(a.Places.Share), a.short(a.Places.State), a.short(a.Places.Cache)}, " · "))
	if t, cmd, msg := lastError(a.Places.LogFile()); cmd != "" {
		row("Last error", when(t, now)+" · "+cmd+" · "+msg)
	}
	if probs := a.problems(lk); len(probs) > 0 {
		fmt.Fprintln(w)
		for _, p := range probs {
			fmt.Fprintf(w, "%s %s\n", p.sign, p.text)
		}
	}
}

// lastError is the last failed command in kingo's log.
func lastError(path string) (time.Time, string, string) {
	f, err := os.Open(path)
	if err != nil {
		return time.Time{}, "", ""
	}
	defer f.Close()
	var t time.Time
	var cmd, msg string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		l := sc.Text()
		if !strings.Contains(l, " msg=failed ") {
			continue
		}
		v := logFields(l)
		if tt, err := time.Parse(time.RFC3339Nano, v["time"]); err == nil {
			t = tt
		}
		cmd, msg = v["command"], v["error"]
	}
	return t, cmd, msg
}

// logFields reads one line of slog's text format: key=value, a value with
// spaces quoted as Go quotes it.
func logFields(l string) map[string]string {
	out := map[string]string{}
	for l != "" {
		k, rest, ok := strings.Cut(l, "=")
		if !ok {
			break
		}
		v := ""
		if q, err := strconv.QuotedPrefix(rest); err == nil {
			v, _ = strconv.Unquote(q)
			rest = rest[len(q):]
		} else {
			v, rest, _ = strings.Cut(rest, " ")
		}
		out[k] = v
		l = strings.TrimLeft(rest, " ")
	}
	return out
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func systemName(in machine.Info, wsl bool) string {
	if wsl && in.System != "" {
		return "Linux in Windows (WSL) · " + in.System
	}
	return in.System
}

func nonEmpty(parts ...string) []string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// size says a size in GB, as the Mac says it: memory in units of 2^30,
// storage in units of 10^9; under 1 GB in MB.
func size(n uint64, unit float64) string {
	v := float64(n) / unit
	switch {
	case v < 1:
		return fmt.Sprintf("%.0f MB", v*1000)
	case v >= 100:
		return fmt.Sprintf("%.0f GB", v)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + " GB"
}

// bar is 16 boxes: in use, then free (Runde 32).
func (a *App) bar(used, total uint64) string {
	const width = 16
	n := 0
	if total > 0 {
		n = int((used*width + total/2) / total)
	}
	n = max(0, min(width, n))
	return a.color("33", strings.Repeat("█", n)) + strings.Repeat("░", width-n)
}

// paint colours a text by its sign, in a terminal that wants colours.
func (a *App) paint(s sign, text string) string {
	return a.color([...]string{"32", "33", "31"}[s], text)
}

func (a *App) color(code, text string) string {
	if text == "" || !ui.IsTerminal(a.Out) || a.Getenv("NO_COLOR") != "" || a.Getenv("TERM") == "dumb" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

// dirSize is the size of the files in a folder, without following links;
// done is false when ctx ended first.
func dirSize(ctx context.Context, dir string) (n int64, done bool) {
	filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return filepath.SkipAll
		}
		if err == nil && d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n, ctx.Err() == nil
}
