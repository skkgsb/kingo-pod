package cli

import (
	"context"
	"fmt"
	"slices"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// kp projects metabase-ai on|off [<folder>] (Frank, 20 Dec 2026), as the
// agents' permissions in the apps: the project's choice over the course's
// line. A course's key goes into Metabase only where the course's line
// names one for it, which the course may only with its AI on: turned on
// against the course, Metabot gets no key of the course's. In a project
// with apps of its own, the key goes there after a yes (askMetabaseKey).

// metabaseAIIn reports whether Metabase's AI is on with the student's
// choice ("on", "off", "": none) and the course's spec (nil: none).
func metabaseAIIn(choice string, spec *course.Spec) bool {
	switch choice {
	case "on":
		return true
	case "off":
		return false
	}
	return spec != nil && spec.Apps.MetabaseAI
}

// metabaseSpec is the spec that p's apps come from (appsFrom), if they have
// Metabase.
func (a *App) metabaseSpec(p *project.Project) (*course.Spec, error) {
	spec, _, err := a.appsFrom(p)
	if err != nil {
		return nil, err
	}
	if !spec.HasApp("metabase") {
		return nil, fmt.Errorf("%s has no Metabase", whose(p))
	}
	return spec, nil
}

// setMetabaseAI turns Metabase's AI on or off for p, from the next start
// of the apps.
func (a *App) setMetabaseAI(_ context.Context, l *project.List, p *project.Project, on bool) error {
	spec, err := a.metabaseSpec(p)
	if err != nil {
		return err
	}
	had := metabaseAIIn(p.MetabaseAI, spec)
	if on && !had { // before anything is saved: Esc leaves all as it was
		if err := a.askMetabaseKey(p); err != nil {
			return err
		}
	}
	if want := onOff(on); p.MetabaseAI != want { // also the course's: the student's choice counts over a later course's
		p.MetabaseAI = want
		if err := a.saveProjects(l); err != nil {
			return err
		}
	}
	if had == on {
		fmt.Fprintf(a.Out, "Metabase's AI is %s for %s already.\n", onOff(on), p.Name)
		return nil
	}
	fmt.Fprintf(a.Out, "✓ Metabase's AI is %s for %s from the next start of the apps (kp up, or an agent's start). Metabase restarts then, for about a minute; its data stays.\n", onOff(on), p.Name)
	if on {
		fmt.Fprintln(a.Out, "  Metabot sends the provider your questions, the names of tables and columns, some of their values, and the rows of the queries it runs.")
		if c, err := a.projectApps(p); err == nil && !apps.MetabaseGetsKey(c) { // also a key the course names but the project lacks
			fmt.Fprintln(a.Out, "  kingo-pod gives Metabot no AI key here. To use Metabot, add an AI provider's key in Metabase under Admin, AI.")
		}
	}
	fmt.Fprintf(a.Out, "  To turn it %s again: kp projects metabase-ai %s\n", onOff(!on), onOff(!on))
	return nil
}

// askMetabaseKey asks whether Metabase's AI may use the key of p, a project
// with apps of its own: once, and only when p has a key that Metabase
// takes. It notes a yes in p, which the caller saves. For a course's
// project the course says it.
func (a *App) askMetabaseKey(p *project.Project) error {
	if p.Course != "" || slices.Contains(p.Apps.Keys, "metabase") {
		return nil
	}
	after, own := *p, *p.Apps // p as it is after a yes
	own.Keys = append(slices.Clone(own.Keys), "metabase")
	after.Apps = &own
	c, err := a.projectApps(&after)
	if err != nil || !apps.MetabaseGetsKey(c) {
		return err
	}
	yes, err := a.askOwnKey("metabase")
	if yes {
		p.Apps.Keys = own.Keys
	}
	return err
}
