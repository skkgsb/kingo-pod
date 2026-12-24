package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// rightsWords say what each of the agents' permissions in the apps means,
// as the student reads it (Frank, 19 Dec 2026: names with a clear
// explanation).
var rightsWords = map[apps.Rights]string{
	apps.Limited: "they read the course's data and build their own tables, workflows and charts, but change and delete nothing of yours, and read no mailbox of your own",
	apps.Full:    "they may do in the apps what you may do there: change and delete the course's data, your workflows and your charts, and read a mailbox of your own",
}

// rightsFor are the rightsWords of r for p: a project of the student's own
// has no course's data, and no Mail (ownChoosable).
func rightsFor(p *project.Project, r apps.Rights) string {
	if p.Course != "" {
		return rightsWords[r]
	}
	return strings.NewReplacer("the course's data", "the data", ", and read no mailbox of your own", "", ", and read a mailbox of your own", "").Replace(rightsWords[r])
}

// permissionsName is the command of rightsCmd.
const permissionsName = "agent-permissions-in-apps"

// rightsCmd is kp projects agent-permissions-in-apps limited|full
// [<folder>] (Frank, 19 Dec 2026, after rc.32 had agent-rights-in-apps
// limited|yours).
func (a *App) rightsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   permissionsName + " limited|full [<folder>]",
		Short: "what its agents may do in the apps: limited or full",
		Long: "Says what the agents of a project may do in its apps.\n\n" +
			rightsHelp(apps.Limited) + rightsHelp(apps.Full) +
			"\nIt counts from the agents' next start. A course may choose for its\n" +
			"project; what you choose here counts over it.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(c *cobra.Command, args []string) error {
			r, err := apps.ParseRights(args[0])
			if err != nil {
				return fmt.Errorf("%v. For example: kp projects %s limited", err, permissionsName)
			}
			l, p, err := a.switchProject(args[1:], permissionsName+" limited")
			if err != nil {
				return err
			}
			return a.setRights(l, p, r)
		},
	}
}

// rightsHelp is the line of r in the command's help: rightsWords, wrapped
// to fit 80 columns.
func rightsHelp(r apps.Rights) string {
	var out, line strings.Builder
	line.WriteString(fmt.Sprintf("  %-8s ", r))
	words := strings.Fields(rightsWords[r])
	words[0] = strings.ToUpper(words[0][:1]) + words[0][1:]
	words[len(words)-1] += "."
	for _, w := range words {
		if line.Len()+1+len(w) > 78 {
			out.WriteString(strings.TrimRight(line.String(), " ") + "\n")
			line.Reset()
			line.WriteString(strings.Repeat(" ", 11))
		}
		line.WriteString(w + " ")
	}
	out.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	return out.String()
}

// setRights gives p's agents the rights r in its course's apps, from their
// next start; the student's choice counts over the course's.
func (a *App) setRights(l *project.List, p *project.Project, r apps.Rights) error {
	if p.Course == "" && !a.hasApps(p) {
		return errors.New(noApps(p))
	}
	return a.setRightsFrom(l, p, a.rightsInApps(p), r)
}

// setRightsFrom is setRights for p, whose agents have had now.
func (a *App) setRightsFrom(l *project.List, p *project.Project, had, r apps.Rights) error {
	if p.PermissionsInApps != string(r) { // also the course's: the student's choice counts over a later course's
		p.PermissionsInApps = string(r)
		if err := a.saveProjects(l); err != nil {
			return err
		}
	}
	if had == r {
		fmt.Fprintf(a.Out, "The agents of %s have %s permissions in the apps already: %s.\n", p.Name, r, rightsFor(p, r))
		return nil
	}
	fmt.Fprintf(a.Out, "✓ From their next start, the agents of %s have %s permissions in the apps: %s.\n", p.Name, r, rightsFor(p, r))
	if r == apps.Full {
		fmt.Fprintf(a.Out, "  A web page or a file that tricks an agent can then do all of that too. To take it back: kp projects %s limited\n", permissionsName)
	} else {
		fmt.Fprintln(a.Out, "  kingo-pod takes back the logins with full permissions at the next start of the apps (kp up, or an agent's start).")
	}
	return nil
}

// rightsInApps are what p's agents may do in its course's apps: the
// student's choice, else the course's ([agents] permissions-in-apps in the
// version on this laptop), else limited.
func (a *App) rightsInApps(p *project.Project) apps.Rights {
	return rightsIn(p, a.appsSpec(p))
}

// appsSpec is the spec that p's apps come from, as appsFrom; also of a
// course without apps. nil without one.
func (a *App) appsSpec(p *project.Project) *course.Spec {
	if p.Course == "" {
		return ownSpec(p)
	}
	if in := a.courseOf(p.Course); in != nil {
		return &in.Spec
	}
	return nil
}

// rightsIn are p's rights in the apps with its course's spec (nil: none).
func rightsIn(p *project.Project, spec *course.Spec) apps.Rights {
	if r, err := apps.ParseRights(p.PermissionsInApps); err == nil {
		return r
	}
	if spec != nil {
		if r, err := apps.ParseRights(spec.Agents.PermissionsInApps); err == nil {
			return r
		}
	}
	return apps.Limited
}

// yoursLogins reports whether the project whose apps are called name gives
// its agents the student's rights: the logins with them stay while it does
// (apps.Manager.YoursLogins). ok is false when kingo-pod cannot tell.
func (a *App) yoursLogins(name string) (yours, ok bool) {
	l, err := a.loadProjects()
	if err != nil {
		return false, false
	}
	p := l.ByApps(name)
	return p != nil && a.rightsInApps(p) == apps.Full, true
}

// chooseRights asks which rights p's agents get in the apps; they have
// now.
func (a *App) chooseRights(l *project.List, p *project.Project, now apps.Rights) error {
	var list []choice
	for _, r := range []apps.Rights{apps.Limited, apps.Full} {
		list = append(list, choice{fmt.Sprintf("%-8s %s", r, rightsFor(p, r)), string(r)})
	}
	picked, err := a.chooseAt(fmt.Sprintf("What may the agents of %s do in the apps?", p.Name), list, string(now))
	if err != nil {
		return err
	}
	return a.setRightsFrom(l, p, now, apps.Rights(picked))
}
