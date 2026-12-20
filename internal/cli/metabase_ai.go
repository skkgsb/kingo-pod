package cli

import (
	"context"
	"fmt"
	"slices"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// kp projects metabase-ai on|off [<folder>] (Frank, 20 Dec 2026: a switch
// per project, as the agents' permissions in the apps): the course's line
// ([apps] metabase-ai) is the default, and the student's choice for the
// project counts over it. Metabase is one of the course's apps, so the
// choice counts when this project starts them. A key goes into Metabase
// only where the course's line names one for it (appKeys: Metabase takes
// keys by line), which the course may only with its AI on: a student who
// turns the AI on against the course types a key in Metabase, and the
// course's budget pays for no Metabot the teacher turned off.

// metabaseAIIn reports whether Metabase's AI is on when p starts its
// course's apps, with the course's spec (nil: none).
func metabaseAIIn(p *project.Project, spec *course.Spec) bool {
	switch p.MetabaseAI {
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
	in := a.courseOf(p.Course)
	if in == nil {
		return nil, fmt.Errorf("the course %s of the project %s is not on this laptop. Install it with: kp install <its address>", p.Course, p.Name)
	}
	if !slices.Contains(in.Spec.Apps.On, "metabase") {
		return nil, fmt.Errorf("the course %s has no Metabase", p.Course)
	}
	return &in.Spec, nil
}

// metabaseKeyByCourse reports whether the course gives Metabase a key: a
// line of its keys names "metabase".
func metabaseKeyByCourse(spec *course.Spec) bool {
	for _, use := range spec.Keys {
		if slices.Contains(use.For, "metabase") {
			return true
		}
	}
	return false
}

// setMetabaseAI turns Metabase's AI on or off for p, from the next start
// of the apps.
func (a *App) setMetabaseAI(_ context.Context, l *project.List, p *project.Project, on bool) error {
	spec, err := a.metabaseCourse(p)
	if err != nil {
		return err
	}
	had := metabaseAIIn(p, spec)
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
	if !on {
		fmt.Fprintf(a.Out, "✓ Metabase's AI is off for %s from the next start of the apps (kp up, or an agent's start). Metabase restarts then, for about a minute; its data stays.\n", p.Name)
		fmt.Fprintln(a.Out, "  To turn it on again: kp projects metabase-ai on")
		return nil
	}
	fmt.Fprintf(a.Out, "✓ Metabase's AI, Metabot, is on for %s from the next start of the apps (kp up, or an agent's start). Metabase restarts then, for about a minute; its data stays.\n", p.Name)
	fmt.Fprintln(a.Out, "  Metabot sends the provider your questions, the names of tables and columns, some of their values, and the rows of the queries it runs.")
	if !spec.Apps.MetabaseAI || !metabaseKeyByCourse(spec) {
		fmt.Fprintln(a.Out, "  Your course gives Metabase no key: type one in Metabase under Admin, AI.")
	}
	fmt.Fprintln(a.Out, "  To turn it off again: kp projects metabase-ai off")
	return nil
}
