package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// The apps of a project without a course (Frank, 21 Dec 2026: "Apps auch
// für eigene Projekte erlauben klingt sinnvoll", 24 Dec: "los mit Plan
// 2"). A course names its apps in kingo-pod-course.toml; for a project of
// their own, the student chooses them, and kingo-pod keeps the choice in
// its list of projects (project.OwnApps). Everything else asks here where
// a project's apps come from, and takes both the same way.

// appsFrom is where the apps of the project p come from: its course's
// spec, as on this laptop, and the course's folder, else what the student
// chose for p, as such a spec, and no folder. The error says why p has
// none.
func (a *App) appsFrom(p *project.Project) (*course.Spec, string, error) {
	if p.Course == "" {
		if s := ownSpec(p); s != nil {
			return s, "", nil
		}
		return nil, "", errors.New(noApps(p))
	}
	cur, err := course.Installed(a.Places.Courses(), p.Course)
	switch {
	case err != nil:
		return nil, "", err
	case cur == nil:
		return nil, "", notOnLaptop(p)
	case !cur.Spec.HasApps():
		return nil, "", errors.New(noApps(p))
	}
	return &cur.Spec, cur.Dir, nil
}

// ownSpec are p's own apps as a course's spec has its apps; nil for a
// project with a course, and for one without apps.
func ownSpec(p *project.Project) *course.Spec {
	if p.Course != "" || p.AppsName() == "" || len(ownOn(p)) == 0 {
		return nil
	}
	return &course.Spec{PortOffset: p.Apps.Offset, Apps: course.Apps{On: p.Apps.On, From: p.Apps.From, Variants: p.Apps.Variants}}
}

// ownName is p's name where its apps are its own (apps.Course.Shown), ""
// where they are its course's.
func ownName(p *project.Project) string {
	if p.Course != "" {
		return ""
	}
	return p.Name
}

// hasApps reports whether p has apps that kingo-pod can start: its
// course's, on this laptop, or its own.
func (a *App) hasApps(p *project.Project) bool {
	_, _, err := a.appsFrom(p)
	return err == nil
}

// whose says whose apps p's are: "the course ai-mba-2027", or "the project
// thesis" (apps.Course.Whose, for a project whose apps may not be read).
func whose(p *project.Project) string {
	if p.Course != "" {
		return "the course " + p.Course
	}
	return "the project " + p.Name
}

// briefApps are p's apps as AGENTS.md tells the agent of them, with spec
// (appsFrom, or projectCourse's); nil without apps.
func briefApps(p *project.Project, spec *course.Spec) *project.Apps {
	if spec == nil || !spec.HasApps() {
		return nil
	}
	return &project.Apps{On: spec.Apps.On, Course: p.Course != "", Rights: rightsIn(p, spec), MetabaseAI: metabaseAIIn(p.MetabaseAI, spec),
		ProjectPackages: spec.Apps.Variants["jupyter"] == apps.ProjectPackages}
}

// appsShown is what the student reads for the name of apps
// (project.AppsName): a course's name as it is, and for a project's own
// apps the project's name; the name itself once the project is gone.
func (a *App) appsShown(name string) string {
	if l, err := a.loadProjects(); err == nil {
		if p := l.ByApps(name); p != nil && p.Course == "" {
			return p.Name
		}
	}
	return name
}

// appsShownAll is appsShown for each of names.
func (a *App) appsShownAll(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = a.appsShown(name)
	}
	return out
}

// ownAppsCmd is kp projects apps: the apps of a project of the student's
// own, as a list to tick, and add, remove and update for scripts.
func (a *App) ownAppsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "apps [<folder>]",
		Short: "choose the apps of a project of your own",
		Long: "Chooses the apps of a project without a course: n8n, Langflow, Metabase and\n" +
			"others, with PostgreSQL. In a terminal, it shows them as a list to tick. Each\n" +
			"project has its own data in them. An app that you take away keeps its data, for\n" +
			"when you choose it again. A course chooses the apps of its project itself.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			l, p, err := a.ownProject(args)
			if err != nil {
				return err
			}
			if !a.interactive() {
				a.writeOwnApps(p)
				return nil
			}
			return a.ownAppsMenu(c.Context(), l, p)
		},
	}
	var giveKey bool
	add := &cobra.Command{
		Use:   "add <app>... [<folder>]",
		Short: "give a project of your own more apps",
		Long: "Gives a project without a course more apps. The notebooks of its Jupyter have\n" +
			"the packages of the project: those of pyproject.toml, which your agent uses too.\n" +
			"To get Julia with JuMP and Ipopt instead, add jupyter:julia, and for TensorFlow\n" +
			"with the MNIST data jupyter:ml. These two bring their own packages.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return a.changeOwnApps(c.Context(), args, giveKey, func(had, names []string) []string { return append(slices.Clone(had), names...) })
		},
	}
	add.Flags().BoolVar(&giveKey, "give-key", false, "let the Hermes or Metabase you name use its keys")
	remove := &cobra.Command{
		Use:   "remove <app>... [<folder>]",
		Short: "take apps away from it; their data stays",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return a.changeOwnApps(c.Context(), args, false, func(had, names []string) []string {
				return slices.DeleteFunc(slices.Clone(had), func(app string) bool { return slices.Contains(names, app) })
			})
		},
	}
	update := &cobra.Command{
		Use:   "update [<folder>]",
		Short: "give its apps the newest versions kingo-pod knows",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			l, p, err := a.ownProject(args)
			if err != nil {
				return err
			}
			return a.updateOwnApps(l, p)
		},
	}
	cmd.AddCommand(add, remove, update)
	return cmd
}

// ownProject is the project that args name, else the one the student is
// in (switchProject), if it may have apps of its own.
func (a *App) ownProject(args []string) (*project.List, *project.Project, error) {
	l, p, err := a.switchProject(args, "apps add n8n")
	switch {
	case err != nil:
		return nil, nil, err
	case p.Course != "":
		return nil, nil, fmt.Errorf("%s is the project of the course %s, and the course chooses its apps. For other apps, make a project of your own: kp projects new ~/projects/practice", p.Name, p.Course)
	case p.AppsName() == "":
		return nil, nil, fmt.Errorf("the project %s cannot have apps, because its id in %s is not one that kingo-pod makes", p.Name, a.short(a.Places.ProjectsFile()))
	}
	return l, p, nil
}

// ownChoosable are the apps a project of the student's own may have with
// the versions from: a course's, but Mail, which reads the course's files
// (App.CourseFolder).
func ownChoosable(from string) []string {
	return slices.DeleteFunc(apps.Choosable(from), func(name string) bool {
		app, _ := apps.Lookup(name)
		return app.CourseFolder != ""
	})
}

// ownVersions are the versions p's apps have, or get when it has none yet.
func ownVersions(p *project.Project) string {
	if p.Apps != nil && p.Apps.From != "" {
		return p.Apps.From
	}
	return apps.Latest()
}

// knownVersions is an error when a newer kingo-pod chose the versions of
// p's apps: this one knows neither their images nor which apps they are.
func knownVersions(p *project.Project) error {
	if apps.HasSet(ownVersions(p)) {
		return nil
	}
	return fmt.Errorf("the apps of %s have the versions of kingo-pod %s, and this kingo-pod does not know them. Get a newer kingo-pod with: kp update", p.Name, p.Apps.From)
}

// ownOn are the apps p has now, without PostgreSQL.
func ownOn(p *project.Project) []string {
	if p.Apps == nil {
		return nil
	}
	return p.Apps.On
}

// labelsOf are the labels of the apps names: "n8n, Metabase".
func labelsOf(names []string) string {
	labels := make([]string, len(names))
	for i, name := range names {
		app, _ := apps.Lookup(name)
		labels[i] = app.Label
	}
	return strings.Join(labels, ", ")
}

// writeOwnApps says which apps p has and which it can have, without a
// terminal.
func (a *App) writeOwnApps(p *project.Project) {
	if on := ownOn(p); len(on) > 0 {
		fmt.Fprintf(a.Out, "The project %s has these apps: %s, with PostgreSQL.\n", p.Name, labelsOf(on))
	} else {
		fmt.Fprintf(a.Out, "The project %s has no apps.\n", p.Name)
	}
	can := ownChoosable(ownVersions(p))
	for i, name := range can {
		now := ownVariant(ownVersions(p), name)
		if slices.Contains(ownOn(p), name) {
			now = p.Apps.Variants[name]
		}
		if others := otherVariants(ownVersions(p), name, now); len(others) > 0 {
			can[i] += " (or " + strings.Join(others, ", ") + ")"
		}
	}
	fmt.Fprintf(a.Out, "It can have: %s.\nTo change them: kp projects apps add <app>, or kp projects apps remove <app>\n", strings.Join(can, ", "))
}

// ownVariant is the variant of the app that a project of the student's own
// gets with the versions from when the student names none.
func ownVariant(from, name string) string {
	app, _ := apps.Lookup(name)
	if slices.Contains(apps.VariantsOf(from, name), app.Own) {
		return app.Own
	}
	return ""
}

// otherVariants are the ways to choose the app with other packages than
// those of its variant now, as the student types them: "jupyter:julia",
// "jupyter:ml".
func otherVariants(from, name, now string) (out []string) {
	app, _ := apps.Lookup(name)
	if now != "" && app.Plain != "" {
		out = append(out, name+":"+app.Plain)
	}
	for _, v := range apps.VariantsOf(from, name) {
		if v != now {
			out = append(out, name+":"+v)
		}
	}
	return out
}

// appArgs are the apps that args name, by name or label, the variants they
// name, by app ("jupyter:ml"; "" for the app without one), and the folder
// after them.
func (a *App) appArgs(args []string) (names []string, variants map[string]string, folder []string, err error) {
	can := ownChoosable(apps.Latest())
	variants = map[string]string{}
	for i, arg := range args {
		said, variant, named := strings.Cut(arg, ":")
		at := slices.IndexFunc(apps.All(), func(name string) bool {
			app, _ := apps.Lookup(name)
			return strings.EqualFold(said, name) || strings.EqualFold(said, app.Label)
		})
		switch {
		case at >= 0 && slices.Contains(can, apps.All()[at]):
			name := apps.All()[at]
			names = append(names, name)
			if !named {
				continue
			}
			app, _ := apps.Lookup(name)
			switch {
			case app.Plain != "" && variant == app.Plain:
				variants[name] = ""
			case slices.Contains(apps.VariantsOf(apps.Latest(), name), variant):
				variants[name] = variant
			default:
				return nil, nil, nil, usageError{fmt.Sprintf("kingo-pod has no %q. The apps to choose are: %s", arg, strings.Join(slices.Insert(can, slices.Index(can, name)+1, otherVariants(apps.Latest(), name, ownVariant(apps.Latest(), name))...), ", "))}
			}
		case at >= 0 && apps.All()[at] == "mail":
			return nil, nil, nil, errors.New("Mail comes only with a course, because it reads the course's files")
		case at >= 0:
			return nil, nil, nil, fmt.Errorf("%s comes along by itself. The apps to choose are: %s", arg, strings.Join(can, ", "))
		case i > 0 && i == len(args)-1 && (strings.ContainsAny(arg, "/~") || isDir(a.full(arg))):
			folder = args[i:]
		default:
			return nil, nil, nil, usageError{fmt.Sprintf("kingo-pod has no app %q. The apps to choose are: %s", arg, strings.Join(can, ", "))}
		}
	}
	return names, variants, folder, nil
}

// changeOwnApps is kp projects apps add and remove: change makes the new
// list of apps from the one the project has and the names in args.
func (a *App) changeOwnApps(ctx context.Context, args []string, giveKey bool, change func(had, names []string) []string) error {
	names, variants, folder, err := a.appArgs(args)
	if err != nil {
		return err
	}
	l, p, err := a.ownProject(folder)
	if err != nil {
		return err
	}
	if err := knownVersions(p); err != nil {
		return err
	}
	on := change(ownOn(p), names)
	for _, name := range on {
		if !slices.Contains(ownChoosable(ownVersions(p)), name) {
			app, _ := apps.Lookup(name)
			return fmt.Errorf("%s has the app versions of kingo-pod %s, which have no %s. Get newer ones first: kp projects apps update %s", p.Name, ownVersions(p), app.Label, quoteArg(a.short(p.Dir)))
		}
		if v := variants[name]; v != "" && !slices.Contains(apps.VariantsOf(ownVersions(p), name), v) {
			return fmt.Errorf("%s has the app versions of kingo-pod %s, which have no %s:%s. Get newer ones first: kp projects apps update %s", p.Name, ownVersions(p), name, v, quoteArg(a.short(p.Dir)))
		}
	}
	if !giveKey {
		names = nil
	}
	added, err := a.setOwnApps(ctx, l, p, on, variants, names)
	if err != nil || !added {
		return err
	}
	return a.offerStart(ctx, p)
}

// ownAppsMenu lets the student tick p's apps, and offers to start them.
func (a *App) ownAppsMenu(ctx context.Context, l *project.List, p *project.Project) error {
	added, err := a.tickOwnApps(ctx, l, p)
	if err != nil || !added {
		return err
	}
	return a.offerStart(ctx, p)
}

// tickOwnApps shows the apps p can have as a list to tick, with what each
// takes on the disk, and gives p what the student ticked. added: p has an
// app that it did not have before.
func (a *App) tickOwnApps(ctx context.Context, l *project.List, p *project.Project) (added bool, err error) {
	if err := knownVersions(p); err != nil {
		return false, err
	}
	from := ownVersions(p)
	var list []choice
	for _, name := range ownChoosable(from) {
		app, _ := apps.Lookup(name)
		variant := ownVariant(from, name)
		if slices.Contains(ownOn(p), name) {
			variant = p.Apps.Variants[name]
		}
		list = append(list, choice{fmt.Sprintf("%-*s %-36s %s", labelWidth, app.Label, app.About, size(ownNeed(from, name, variant), 1e9)), name})
	}
	on, err := a.chooseSome(fmt.Sprintf("Which apps should %s have? PostgreSQL always comes along.", p.Name), list, ownOn(p))
	if err != nil {
		return false, err
	}
	return a.setOwnApps(ctx, l, p, on, nil, nil)
}

// ownNeed is what the images of the app name, in its variant, take on the
// disk, with those that come along with it, without PostgreSQL's.
func ownNeed(from, name, variant string) uint64 {
	c := apps.Course{On: []string{name}, From: from, Variants: map[string]string{name: variant}}
	return c.DiskNeed(slices.DeleteFunc(c.Names(), func(name string) bool { return name == "postgres" }))
}

// setOwnApps gives p the apps on, in kingo-pod's list at once, stops those
// it no longer has, and says so. variants are those the student named; an
// app that is new gets ownVariant, and one that p had stays as it is. give
// are apps that get the project's keys without a question (askOwnKey).
// added: p has an app, or a variant, that it did not have before.
func (a *App) setOwnApps(ctx context.Context, l *project.List, p *project.Project, on []string, variants map[string]string, give []string) (added bool, err error) {
	had, want := slices.Clone(ownOn(p)), []string{}
	for _, name := range apps.All() { // each once, in the order they start
		if slices.Contains(on, name) {
			want = append(want, name)
			added = added || !slices.Contains(had, name)
		}
	}
	if p.Apps == nil {
		if len(want) == 0 {
			fmt.Fprintf(a.Out, "The project %s has no apps. Nothing changed.\n", p.Name)
			return false, nil
		}
		offset, err := a.ownOffset(l)
		if err != nil {
			return false, err
		}
		p.Apps = &project.OwnApps{From: apps.Latest(), Offset: offset}
	}
	var other []string // the apps p had, now with other packages
	chosen := map[string]string{}
	for _, app := range want {
		v, named := variants[app]
		switch {
		case slices.Contains(had, app) && !named:
			v = p.Apps.Variants[app]
		case slices.Contains(had, app) && v != p.Apps.Variants[app]:
			other = append(other, app)
		case !named:
			v = ownVariant(p.Apps.From, app)
		}
		if v != "" {
			chosen[app] = v
		}
	}
	p.Apps.On, p.Apps.Variants = want, chosen
	p.Apps.Keys = slices.DeleteFunc(p.Apps.Keys, func(app string) bool { return !slices.Contains(want, app) })
	if slices.Contains(want, "hermes") && p.Apps.Hermes == "" {
		p.Apps.Hermes = a.hermesFolder(l, p)
	}
	var keyed []string // the apps that get the keys now
	for _, app := range want {
		def, _ := apps.Lookup(app)
		if !def.Asks() || slices.Contains(p.Apps.Keys, app) {
			continue
		}
		yes := slices.Contains(give, app)
		// a new one; Metabase's AI is off until kp projects metabase-ai on,
		// which asks
		if !yes && def.ByItself && !slices.Contains(had, app) {
			if yes, err = a.askOwnKey(app); err != nil {
				return false, err
			}
		}
		if yes {
			keyed = append(keyed, app)
		}
	}
	p.Apps.Keys = append(p.Apps.Keys, keyed...)
	if err := a.saveProjects(l); err != nil {
		return false, err
	}
	gone := slices.ContainsFunc(had, func(app string) bool { return !slices.Contains(want, app) })
	switch {
	case !added && !gone:
		if len(other) > 0 {
			fmt.Fprintf(a.Out, "✓ From its next start, %s in the project %s has other packages.\n", labelsOf(other), p.Name)
		}
		if len(keyed) > 0 {
			fmt.Fprintf(a.Out, "✓ From its next start, %s uses the project's key.\n", labelsOf(keyed))
		}
		switch {
		case len(other)+len(keyed) > 0:
		case len(want) == 0:
			fmt.Fprintf(a.Out, "The project %s has no apps. Nothing changed.\n", p.Name)
		default:
			fmt.Fprintf(a.Out, "The project %s has these apps already: %s. Nothing changed.\n", p.Name, labelsOf(want))
		}
		return len(other) > 0, nil
	case len(want) > 0:
		fmt.Fprintf(a.Out, "✓ The project %s has these apps now: %s, with PostgreSQL.\n", p.Name, labelsOf(want))
	default:
		fmt.Fprintf(a.Out, "✓ The project %s has no apps any more.\n", p.Name)
	}
	if gone {
		a.dropOwnApps(ctx, p)
	}
	return added || len(other) > 0, nil
}

// dropOwnApps stops the containers of the apps that p no longer has. When
// none is left, it offers to delete their data; once that is gone, p is as
// if it never had apps.
func (a *App) dropOwnApps(ctx context.Context, p *project.Project) {
	name := p.AppsName()
	m, err := a.manager(name)
	if err != nil {
		return // without Podman nothing runs
	}
	m.Say = func(format string, args ...any) { fmt.Fprintf(a.Out, format+"\n", args...) }
	c := apps.Course{Name: name, Shown: ownName(p), On: p.Apps.On, From: p.Apps.From, Offset: p.Apps.Offset}
	if err := m.Drop(ctx, c); err != nil {
		fmt.Fprintf(a.Err, "! Podman did not stop the apps that %s no longer has: %v. Stop them with: kp down\n", p.Name, err)
		return
	}
	if len(p.Apps.On) > 0 {
		return
	}
	gone, err := a.removeSeen(ctx, name)
	if err != nil {
		fmt.Fprintf(a.Err, "! kingo-pod could not delete the data of the apps: %v\n", err)
	}
	if gone {
		a.changeProjects(func(q *project.Project) bool {
			if q.ID != p.ID || q.Apps == nil || len(q.Apps.On) > 0 {
				return false
			}
			q.Apps = nil
			return true
		})
	}
}

// ownKeyWhat asks whether an app may use the project's keys, for each app
// that needs a yes (apps.App.Asks). The others get them without a
// question, as a course's do: there, a workflow of the student's uses the
// key.
var ownKeyWhat = map[string][2]string{
	"hermes": {"Should Hermes use this project's key for its AI model?",
		"Hermes also works while you are away, such as for a daily job. The key pays for that."},
	"metabase": {"Should Metabase's AI use this project's key?",
		"kingo-pod puts the key into Metabase, which keeps it in its database. The key pays for Metabot."},
}

// askOwnKey asks whether the app may use the project's keys; without a
// terminal it may not, and kingo-pod says how to change that. A yes counts
// until the app goes.
func (a *App) askOwnKey(app string) (bool, error) {
	if a.interactive() {
		return a.confirmWith(ownKeyWhat[app][0], ownKeyWhat[app][1])
	}
	fmt.Fprintf(a.Out, "  %s does not get the project's key. To give it the key: kp projects apps add %s --give-key\n", labelsOf([]string{app}), app)
	return false, nil
}

// getsKeys reports whether the app of p may use p's keys when its course
// does not say who uses them: every app, but Metabase (App.ByLine), and in
// a project's own apps, each that needs a yes (App.Asks) only after it.
func getsKeys(p *project.Project, app string) bool {
	def, _ := apps.Lookup(app)
	if p.Course == "" && def.Asks() {
		return p.Apps != nil && slices.Contains(p.Apps.Keys, app)
	}
	return !def.ByLine
}

// offerStart asks whether p's apps start now; without a terminal it says
// how they do.
func (a *App) offerStart(ctx context.Context, p *project.Project) error {
	if a.interactive() {
		c := apps.Course{On: p.Apps.On, From: p.Apps.From, Variants: p.Apps.Variants}
		yes, err := a.confirmAsked("Start them now?", fmt.Sprintf("kingo-pod downloads what is not on this laptop yet, all together about %s. The apps run in Podman.", size(c.DiskNeed(c.Names()), 1e9)))
		if err != nil {
			return err
		}
		if yes {
			return a.appsUp(ctx, p.Dir)
		}
	}
	fmt.Fprintf(a.Out, "  Start them with: kp up %s\n  kpc starts them too when it opens %s.\n", quoteArg(a.short(p.Dir)), p.Name)
	return nil
}

// errNoneChosen: the student ticked no app for a project without apps.
var errNoneChosen = errors.New("no app chosen")

// appsOrChoose is appsCourse for a command of the apps that can begin with
// none: in a terminal, for a project without apps, it shows the list to
// tick, and first asks which project when others have apps.
func (a *App) appsOrChoose(ctx context.Context, want string, pick picker) (apps.Course, error) {
	if !a.interactive() {
		return a.appsCourse(want, pick)
	}
	l, p, err := a.wantProject(want, noProjectWithApps, pick)
	if err != nil {
		return apps.Course{}, err
	}
	if p.Course != "" || p.AppsName() == "" || a.hasApps(p) {
		return a.projectApps(p)
	}
	if others := a.withApps(l, a.hasApps); want == "" && len(others) > 0 {
		var list []choice
		for _, q := range others {
			list = append(list, choice{fmt.Sprintf("The apps of %s, in %s", q.Name, a.short(q.Dir)), q.ID})
		}
		list = append(list, choice{fmt.Sprintf("Choose apps for %s", p.Name), p.ID})
		id, err := a.choose(fmt.Sprintf("%s has no apps yet. What do you want?", p.Name), list)
		if err != nil {
			return apps.Course{}, err
		}
		if id != p.ID {
			return a.projectApps(l.ByID(id))
		}
	}
	if _, err := a.tickOwnApps(ctx, l, p); err != nil {
		return apps.Course{}, err
	}
	if !a.hasApps(p) {
		return apps.Course{}, errNoneChosen
	}
	return a.projectApps(p)
}

// updateOwnApps gives p's apps the newest versions this kingo-pod knows,
// from their next start, which saves their data first
// (apps.Manager.BeforeNewVersions).
func (a *App) updateOwnApps(l *project.List, p *project.Project) error {
	if ownSpec(p) == nil {
		return errors.New(noApps(p))
	}
	if err := knownVersions(p); err != nil {
		return err
	}
	if p.Apps.From == apps.Latest() {
		fmt.Fprintf(a.Out, "The apps of %s have the newest versions that this kingo-pod knows, those of %s. Nothing changed.\n", p.Name, p.Apps.From)
		return nil
	}
	p.Apps.From = apps.Latest()
	if err := a.saveProjects(l); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ From their next start, the apps of %s have the versions of kingo-pod %s. kingo-pod saves their data before that. n8n and Langflow cannot go back to older versions.\n", p.Name, p.Apps.From)
	return nil
}

// ownOffsets is where the port-offsets of the student's own projects
// begin: above those of the courses (apps.OffsetFor: the year and a
// letter), at ports the browsers open.
const ownOffsets = 4100

// ownOffset is a port-offset for the apps of a project in l: one that no
// course on this laptop and no other project has, at ports free now.
func (a *App) ownOffset(l *project.List) (int, error) {
	taken := map[int]bool{}
	for _, s := range a.coursesHere() {
		if s != nil {
			taken[s.PortOffset] = true
		}
	}
	for _, p := range l.Projects {
		if p.Apps != nil {
			taken[p.Apps.Offset] = true
		}
	}
	for offset := ownOffsets + 1; offset < ownOffsets+1000; offset++ {
		if !taken[offset] && !slices.ContainsFunc(apps.Ports(offset), func(port int) bool { return !apps.PortFree(port) }) {
			return offset, nil
		}
	}
	return 0, errors.New("kingo-pod found no free ports for the apps on this laptop")
}

// hermesFolder is a name for p's folder in ~/hermes, where p's Hermes
// works: the project's, with a number when something has that folder, such
// as a course's Hermes, another project's in l, which may not have started
// yet, or the one of a project that is gone.
func (a *App) hermesFolder(l *project.List, p *project.Project) string {
	name := p.Name
	for n := 2; ; n++ {
		_, err := os.Lstat(a.Places.Hermes(name))
		if errors.Is(err, os.ErrNotExist) && !isDir(a.Places.Course(name)) &&
			!slices.ContainsFunc(l.Projects, func(q project.Project) bool { return q.Apps != nil && q.Apps.Hermes == name }) {
			return name
		}
		name = fmt.Sprintf("%s-%d", p.Name, n)
	}
}
