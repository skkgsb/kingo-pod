package cli

import (
	"context"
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
// so they count as soon as any project has them (Frank, 31 Dec 2026).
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
		if i := slices.IndexFunc(l.Projects, func(p project.Project) bool { return has(&p) }); i >= 0 {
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
			w.how = fmt.Sprintf("run kp projects, choose %s, then Choose the documents its agents search, then %s", p.Name, moreMemoryChoice)
		}
	}
	return w
}

// moreMemoryChoice is the line of the search's menu that gives the machine
// more memory.
const moreMemoryChoice = "Give Podman's machine more memory"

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
// the document search alone. The apps that ran start again; LibreOffice
// and the document search start with the next agent, as always.
func (a *App) moreMemory(ctx context.Context, m *apps.Manager, l *project.List, c *apps.Course) error {
	list, err := m.Machines(ctx)
	if err != nil {
		return err
	}
	mc := apps.TheMachine(list)
	if mc == nil {
		return apps.ErrNoMachine
	}
	have, total, w := int(mc.Memory>>20), a.Laptop(ctx).MemTotal, a.wantsMemory(l, c)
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
	ran, what := a.beforeRestart(ctx, m, l, w)
	yes, err := a.confirmWith(fmt.Sprintf("Give Podman's machine %s?", apps.GiB(mib)), what)
	if err != nil || !yes {
		return err
	}
	if err := m.SetMemory(ctx, mib); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ Podman's machine has %s now.\n", apps.GiB(mib))
	if ran == nil {
		return nil
	}
	return a.appsUp(ctx, ran.Dir)
}

// beforeRestart says what a restart of Podman's machine stops, and what
// starts again by itself; ran is the project whose apps run now and which
// kingo-pod starts again, nil for none.
func (a *App) beforeRestart(ctx context.Context, m *apps.Manager, l *project.List, w wants) (ran *project.Project, what string) {
	what = "Podman's machine restarts for this, so everything in it stops for about a minute."
	if ran = a.runs(ctx, m, a.withApps(l, a.hasApps)); ran != nil {
		title := ran.AppsName()
		if c, err := a.projectApps(ran); err == nil {
			title = c.Title()
		}
		what += " kingo-pod starts the apps of " + title + " again."
	}
	if len(w.own) > 0 {
		what += fmt.Sprintf(" %s will be back when you next start an agent.", upper(andList(w.own)))
	}
	if others, _ := m.Foreign(ctx); len(others) > 0 {
		what += " These containers, which are not kingo-pod's, stop too and do not start again by themselves: " + strings.Join(others, ", ") + "."
	}
	return ran, what
}

// machineFinding is status's line on the memory of Podman's machine, for
// the apps of the project, or for its document search when it has no apps.
func (a *App) machineFinding(lk *looked) finding {
	switch {
	case lk.apps != nil:
		if lk.apps.machine != nil {
			return memoryFinding(a.wantsMemory(lk.projects, &lk.apps.c), *lk.apps.machine, lk.laptop.MemTotal, true)
		}
	case lk.search != nil && lk.search.machine != nil:
		return memoryFinding(a.wantsMemory(lk.projects, nil), *lk.search.machine, lk.laptop.MemTotal, true)
	}
	return finding{}
}
