package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// kp projects metabase-ai on|off [<folder>] (Frank, 20 Dec 2026: a switch
// per project, as the agents' permissions in the apps): the course's line
// ([apps] metabase-ai) is the default, and the student's choice counts
// over it. Metabase is one of the course's apps, one container for all
// its projects, so the choice is the course's: the switch writes it into
// every project of the course, and a project without one takes another's
// (metabaseAIChoice). Two projects that differed would start Metabase
// anew at each switch between them (code review, 20 Dec 2026). A key goes
// into Metabase only where the course's line names one for it (appKeys:
// Metabase takes keys by line), which the course may only with its AI on:
// turned on against the course, Metabot gets no key of the course's, and
// the course's budget pays for no Metabot the teacher turned off.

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

// metabaseAIChoice is the student's choice for the Metabase of p's
// course: p's, else that of another project of the course.
func metabaseAIChoice(l *project.List, p *project.Project) string {
	if p.MetabaseAI != "" || l == nil {
		return p.MetabaseAI
	}
	for _, q := range l.Projects {
		if q.Course == p.Course && q.MetabaseAI != "" {
			return q.MetabaseAI
		}
	}
	return ""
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
		return nil, fmt.Errorf("the course %s of the project %s is not on this laptop. Install it with: kp install <its address>", p.Course, p.Name)
	}
	if !slices.Contains(in.Spec.Apps.On, "metabase") {
		return nil, fmt.Errorf("the course %s has no Metabase", p.Course)
	}
	return &in.Spec, nil
}

// setMetabaseAI turns Metabase's AI on or off in the apps of p's course,
// from their next start, for every project of the course.
func (a *App) setMetabaseAI(_ context.Context, l *project.List, p *project.Project, on bool) error {
	spec, err := a.metabaseCourse(p)
	if err != nil {
		return err
	}
	had := metabaseAIIn(metabaseAIChoice(l, p), spec)
	want, changed := onOff(on), false
	var names []string
	for i := range l.Projects {
		if q := &l.Projects[i]; q.Course == p.Course {
			names = append(names, q.Name)
			if q.MetabaseAI != want { // also the course's: the student's choice counts over a later course's
				q.MetabaseAI, changed = want, true
			}
		}
	}
	if changed {
		if err := a.saveProjects(l); err != nil {
			return err
		}
	}
	if had == on {
		fmt.Fprintf(a.Out, "Metabase's AI is %s in the apps of %s already.\n", want, p.Course)
		return nil
	}
	fmt.Fprintf(a.Out, "✓ Metabase's AI is %s in the apps of %s from their next start (kp up, or an agent's start). Metabase restarts then, for about a minute; its data stays.\n", want, p.Course)
	if len(names) > 1 {
		fmt.Fprintf(a.Out, "  It counts for all your projects of the course, which share its Metabase: %s.\n", strings.Join(names, ", "))
	}
	if on {
		fmt.Fprintln(a.Out, "  Metabot sends the provider your questions, the names of tables and columns, some of their values, and the rows of the queries it runs.")
		if c, err := a.projectApps(p); err != nil || !apps.MetabaseGetsKey(c) {
			fmt.Fprintln(a.Out, "  kingo-pod gives Metabase no key here: type one in Metabase under Admin, AI.")
		}
	}
	fmt.Fprintf(a.Out, "  To turn it %s again: kp projects metabase-ai %s\n", onOff(!on), onOff(!on))
	return nil
}
