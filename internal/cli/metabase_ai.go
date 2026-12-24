package cli

import (
	"context"
	"fmt"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// kp projects metabase-ai on|off [<folder>] (Frank, 20 Dec 2026), as the
// agents' permissions in the apps: the project's choice over the course's
// line. A key goes into Metabase only where the course's line names one
// for it, which the course may only with its AI on: turned on against the
// course, Metabot gets no key of the course's.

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

// metabaseCourse is the spec of p's course, as on this laptop, if its
// apps have Metabase.
func (a *App) metabaseCourse(p *project.Project) (*course.Spec, error) {
	if p.Course == "" {
		return nil, fmt.Errorf("the project %s has no course, so it has no Metabase", p.Name)
	}
	in, err := course.Installed(a.Places.Courses(), p.Course)
	if err != nil {
		return nil, err
	}
	if in == nil {
		return nil, notOnLaptop(p)
	}
	if !in.Spec.HasApp("metabase") {
		return nil, fmt.Errorf("the course %s has no Metabase", p.Course)
	}
	return &in.Spec, nil
}

// setMetabaseAI turns Metabase's AI on or off for p, from the next start
// of the apps.
func (a *App) setMetabaseAI(_ context.Context, l *project.List, p *project.Project, on bool) error {
	spec, err := a.metabaseCourse(p)
	if err != nil {
		return err
	}
	had := metabaseAIIn(p.MetabaseAI, spec)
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
