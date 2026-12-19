package cli

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// rightsWords say what each of the agents' rights in the apps means, as
// the student reads it (Frank, 19 Dec 2026: names with a clear
// explanation).
var rightsWords = map[apps.Rights]string{
	apps.Limited: "they read the course's data and build their own tables, workflows and charts, but change and delete nothing of yours, and read no mailbox of your own",
	apps.Yours:   "they may do in the apps what you may do there: change and delete the course's data, your workflows and your charts, and read a mailbox of your own",
}

// rightsCmd is kp projects agent-rights-in-apps limited|yours [<folder>].
func (a *App) rightsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "agent-rights-in-apps limited|yours [<folder>]",
		Short: "what its agents may do in the apps: limited or yours",
		Long: "Says what the agents of a project may do in its course's apps.\n\n" +
			"  limited  They read the course's data and build their own tables,\n" +
			"           workflows and charts, but change and delete nothing of yours,\n" +
			"           and read no mailbox of your own.\n" +
			"  yours    They may do in the apps what you may do there: change and\n" +
			"           delete the course's data, your workflows and your charts, and\n" +
			"           read a mailbox of your own.\n\n" +
			"It counts from the agents' next start. A course may choose for its\n" +
			"project; what you choose here counts over it.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(c *cobra.Command, args []string) error {
			r, err := apps.ParseRights(args[0])
			if err != nil {
				return fmt.Errorf("%v. For example: kp projects agent-rights-in-apps limited", err)
			}
			l, p, err := a.switchProject(args[1:], "agent-rights-in-apps limited")
			if err != nil {
				return err
			}
			return a.setRights(l, p, r)
		},
	}
}

// setRights gives p's agents the rights r in its course's apps, from their
// next start; the student's choice counts over the course's.
func (a *App) setRights(l *project.List, p *project.Project, r apps.Rights) error {
	if p.Course == "" {
		return fmt.Errorf("the project %s has no course, so its agents reach no apps", p.Name)
	}
	had := a.rightsInApps(p)
	if p.RightsInApps != string(r) { // also the course's: the student's choice counts over a later course's
		p.RightsInApps = string(r)
		if err := a.saveProjects(l); err != nil {
			return err
		}
	}
	if had == r {
		fmt.Fprintf(a.Out, "The agents of %s have %s rights in the apps already: %s.\n", p.Name, r, rightsWords[r])
		return nil
	}
	fmt.Fprintf(a.Out, "✓ From their next start, the agents of %s have %s rights in the apps: %s.\n", p.Name, r, rightsWords[r])
	if r == apps.Yours {
		fmt.Fprintln(a.Out, "  A web page or a file that tricks an agent can then do all of that too. To take it back: kp projects agent-rights-in-apps limited")
	} else {
		fmt.Fprintln(a.Out, "  kingo-pod takes back the logins with your rights at the next start of the apps (kp up, or an agent's start).")
	}
	return nil
}

// rightsInApps are what p's agents may do in its course's apps: the
// student's choice, else the course's ([agents] rights-in-apps in the
// version on this laptop), else limited.
func (a *App) rightsInApps(p *project.Project) apps.Rights {
	var spec *course.Spec
	if p.Course != "" {
		if in, err := course.Installed(a.Places.Courses(), p.Course); err == nil && in != nil {
			spec = &in.Spec
		}
	}
	return rightsIn(p, spec)
}

// rightsIn are p's rights in the apps with its course's spec (nil: none).
func rightsIn(p *project.Project, spec *course.Spec) apps.Rights {
	if r, err := apps.ParseRights(p.RightsInApps); err == nil {
		return r
	}
	if spec != nil {
		if r, err := apps.ParseRights(spec.Agents.RightsInApps); err == nil {
			return r
		}
	}
	return apps.Limited
}

// yoursLogins reports whether a project of the course name, whose spec is
// spec, gives its agents the student's rights: the logins with them stay
// while one does (apps.Course.YoursLogins).
func (a *App) yoursLogins(name string, spec *course.Spec) bool {
	l, err := a.loadProjects()
	if err != nil {
		return false
	}
	for i := range l.Projects {
		if q := &l.Projects[i]; q.Course == name && rightsIn(q, spec) == apps.Yours {
			return true
		}
	}
	return false
}

// chooseRights asks which rights p's agents get in the apps.
func (a *App) chooseRights(l *project.List, p *project.Project) error {
	now := a.rightsInApps(p)
	var list []choice
	for _, r := range []apps.Rights{apps.Limited, apps.Yours} {
		list = append(list, choice{fmt.Sprintf("%-8s %s", r, rightsWords[r]), string(r)})
	}
	picked, err := a.chooseAt(fmt.Sprintf("What may the agents of %s do in the apps?  (↑ ↓ Enter, Esc to leave)", p.Name), list, string(now))
	if err != nil {
		return err
	}
	return a.setRights(l, p, apps.Rights(picked))
}
