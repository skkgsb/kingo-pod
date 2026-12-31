package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// The memory of Podman's machine, on a Mac: what wants it, what kp status
// and kp doctor say of it, and how the student gives it more.

// wants is what Podman's machine should have memory for at one time: the
// apps of one course or project (only those of one run), and kingo-pod's
// own containers for the agents, LibreOffice and the document search.
// Those are one each for the laptop and run beside the apps until kp down,
// so they count as soon as any project has them (Frank, 31 Dec 2026); one
// whose folder is gone starts no agent, and does not count.
type wants struct {
	apps string   // "the apps of om-2027"; "" for none
	own  []string // "LibreOffice", "the document search"
	mib  int
	how  string // where the student gives the machine more; "" for nowhere
}

// wantsMemory is wants for the apps of c (nil: none) and the projects l.
func (a *App) wantsMemory(l *project.List, c *apps.Course) wants {
	var w wants
	if c != nil {
		w.apps, w.mib = "the apps of "+c.Title(), apps.MachineMemory(*c)
		w.how = "run kp apps and choose Give the apps more memory"
	}
	if l == nil {
		return w
	}
	first := func(has func(*project.Project) bool) *project.Project {
		if i := slices.IndexFunc(l.Projects, func(p project.Project) bool { return isDir(p.Dir) && has(&p) }); i >= 0 {
			return &l.Projects[i]
		}
		return nil
	}
	if first(a.libreOfficeOn) != nil {
		w.own, w.mib = append(w.own, "LibreOffice"), w.mib+apps.Office.Memory
	}
	if p := first(a.searchOn); p != nil {
		w.own, w.mib = append(w.own, "the document search"), w.mib+apps.Search.Memory
		if w.how == "" {
			w.how = moreForSearch(p)
		}
	}
	return w
}

// moreMemoryChoice is the line of the search's menu that gives the machine
// more memory.
const moreMemoryChoice = "Give Podman's machine more memory"

// moreForSearch is the way to that line, in the menu of p's search.
func moreForSearch(p *project.Project) string {
	return fmt.Sprintf("run kp projects, choose %s, then Choose the documents its agents search, then %s", p.Name, moreMemoryChoice)
}

// beside is the memory, in MiB, that kingo-pod's own containers for the
// agents want beside a course's apps (apps.Manager.Beside).
func (a *App) beside() int {
	l, err := a.loadProjects()
	if err != nil {
		return 0
	}
	return a.wantsMemory(l, nil).mib
}

// say names what wants the memory, with verb, "want" or "need": "the apps
// of om-2027 and LibreOffice want", "the document search wants".
func (w wants) say(verb string) string {
	switch {
	case w.apps != "":
		return andList(slices.Concat([]string{w.apps}, w.own)) + " " + verb
	case len(w.own) == 1:
		return w.own[0] + " " + verb + "s"
	}
	return andList(w.own) + " " + verb
}

// memoryFinding: Podman's machine mc has less memory than w. When the Mac
// (total) can spare more, the student can give it; else doctor (all) says
// that things may be slow.
func memoryFinding(w wants, mc apps.Machine, total uint64, onlyIfMore bool) finding {
	have, limit := int(mc.Memory>>20), apps.MachineCap(total)
	if mc.Memory == 0 || have >= w.mib || w.how == "" {
		return finding{}
	}
	text := fmt.Sprintf("%s %s of memory, and Podman's machine has %s", upper(w.say("want")), apps.GiB(w.mib), apps.GiB(have))
	switch {
	case len(memorySizes(have, limit, w)) > 0: // what the menu offers
		return finding{warn, text + ". To give it more, " + w.how}
	case onlyIfMore || limit == 0: // the Mac's memory unknown: kingo cannot say
		return finding{}
	}
	slow := "The apps"
	if w.apps == "" {
		slow = "The search"
	}
	return finding{warn, text + fmt.Sprintf(". That is all this Mac can spare, because macOS keeps %s for itself. %s may be slow. Close the programs that you do not need", apps.GiB(apps.MacKeeps), slow)}
}

// memorySizes are the sizes the machine may grow to, in whole GB, from
// more than it has (have, in MiB) to limit; the first that gives w what it
// wants says so.
func memorySizes(have, limit int, w wants) []choice {
	var out []choice
	marked := have >= w.mib
	for mib := (have/1024 + 1) * 1024; mib <= limit; mib += 1024 {
		label := apps.GiB(mib)
		if !marked && mib >= w.mib {
			label += "  (what " + w.say("want") + ")"
			marked = true
		}
		out = append(out, choice{label, strconv.Itoa(mib)})
	}
	return out
}

// moreMemory gives Podman's machine more memory, on a Mac, after the
// student's yes (Skizze, Runde 32: "auf dem Mac mehr Speicher über kingo
// apps"); macOS keeps 3 GB. c are the apps that the student looks at; nil:
// the document search of a project without apps.
func (a *App) moreMemory(ctx context.Context, m *apps.Manager, l *project.List, c *apps.Course) error {
	list, err := m.Machines(ctx)
	if err != nil {
		return err
	}
	mc := apps.TheMachine(list)
	switch {
	case mc == nil && c == nil:
		return errors.New("Podman has no machine yet. kingo-pod makes it at the next start of an agent, with memory for the document search")
	case mc == nil:
		return apps.ErrNoMachine
	}
	in := a.inMachine(ctx, m, l, mc.Running)
	have, total, w := int(mc.Memory>>20), a.Laptop(ctx).MemTotal, a.wantsMemory(l, a.countedApps(l, c, in.again))
	sizes := memorySizes(have, apps.MachineCap(total), w)
	if len(sizes) == 0 {
		fmt.Fprintf(a.Out, "Podman's machine has %s. This Mac cannot give it more, because macOS keeps %s of its %s for itself.\n",
			apps.GiB(have), apps.GiB(apps.MacKeeps), size(total, 1<<30))
		return nil
	}
	picked, err := a.choose(fmt.Sprintf("Podman's machine has %s of memory. How much should it have?", apps.GiB(have)), sizes)
	if err != nil {
		return err
	}
	mib, _ := strconv.Atoi(picked)
	yes, err := a.confirmWith(fmt.Sprintf("Give Podman's machine %s?", apps.GiB(mib)), a.sayRestart(in, w))
	if err != nil || !yes {
		return err
	}
	return a.giveMemory(ctx, m, mib, in.again)
}

// giveMemory gives the machine mib of memory and starts the apps of again
// (nil: none), which ran in it before.
func (a *App) giveMemory(ctx context.Context, m *apps.Manager, mib int, again *project.Project) error {
	if err := m.SetMemory(ctx, mib); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ Podman's machine has %s now.\n", apps.GiB(mib))
	if again == nil {
		return nil
	}
	return a.appsUp(ctx, again.Dir)
}

// countedApps are the apps that the machine's memory is for: c, the ones
// the student looks at; without them those of ran, the project whose apps
// run now, else those of the project with apps used last, as in kp status;
// nil when no project has apps.
func (a *App) countedApps(l *project.List, c *apps.Course, ran *project.Project) *apps.Course {
	if c != nil {
		return c
	}
	if ran == nil {
		ran = a.usedApps(l)
	}
	if ran == nil {
		return nil
	}
	if c, err := a.projectApps(ran); err == nil {
		return &c
	}
	return nil
}

// inMachine is what runs in Podman's machine now, and so stops when the
// machine restarts.
type inMachine struct {
	again  *project.Project // whose apps kingo-pod starts again after it; nil: none
	stay   []string         // whose apps it cannot start again: it does not find the project or its folder
	others []string         // containers that are not kingo-pod's
	blind  bool             // Podman did not say what runs
}

func (a *App) inMachine(ctx context.Context, m *apps.Manager, l *project.List, running bool) inMachine {
	if !running {
		return inMachine{}
	}
	names, err := m.Runs(ctx)
	others, ferr := m.Foreign(ctx)
	in := inMachine{others: others, blind: err != nil || ferr != nil}
	for _, name := range names {
		if p := l.ByApps(name); in.again == nil && p != nil && isDir(p.Dir) && a.hasApps(p) {
			in.again = p
		} else {
			in.stay = append(in.stay, a.appsShown(name))
		}
	}
	return in
}

// sayRestart says what a restart of the machine stops, and what comes back
// by itself: the apps that kingo-pod starts again, and its own containers
// for the agents (w.own), which start with the next agent, as always.
func (a *App) sayRestart(in inMachine, w wants) string {
	what := "Podman's machine restarts for this, so everything in it stops for about a minute."
	if in.blind {
		what += " Podman did not say what runs in it now."
	}
	if in.again != nil {
		what += " kingo-pod starts the apps of " + a.appsShown(in.again.AppsName()) + " again."
	}
	if len(in.stay) > 0 {
		what += " The apps of " + andList(in.stay) + " stop too. kingo-pod cannot start them again, because it does not find their project any more."
	}
	if len(w.own) > 0 {
		what += fmt.Sprintf(" %s will be back when you next start an agent.", upper(andList(w.own)))
	}
	if len(in.others) > 0 {
		what += " These containers, which are not kingo-pod's, stop too and do not start again by themselves: " + strings.Join(in.others, ", ") + "."
	}
	return what
}

// machineFinding is status's line on the memory of Podman's machine, for
// the apps it shows, or for the project's document search when no project
// has apps.
func (a *App) machineFinding(lk *looked) finding {
	switch {
	case lk.apps != nil:
		if lk.apps.machine != nil {
			return memoryFinding(a.wantsMemory(lk.projects, &lk.apps.c), *lk.apps.machine, lk.laptop.MemTotal, true)
		}
	case lk.search != nil && lk.search.machine != nil:
		w := a.wantsMemory(lk.projects, nil)
		w.how = moreForSearch(lk.p)
		return memoryFinding(w, *lk.search.machine, lk.laptop.MemTotal, true)
	}
	return finding{}
}
