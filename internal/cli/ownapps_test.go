package cli

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/backup"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakeapps"
)

// ownApps gives the project in dir the apps on, at ports free here, and
// returns their name in Podman.
func ownApps(t *testing.T, l *laptop, dir string, on ...string) (name string, offset int) {
	t.Helper()
	offset = freeOffset(t)
	list, err := project.Load(l.places.ProjectsFile())
	if err != nil {
		t.Fatal(err)
	}
	p, _ := list.Find(dir, l.places.Home)
	p.Apps = &project.OwnApps{On: on, From: "2.0.0", Offset: offset}
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	return p.AppsName(), offset
}

// ownN8n is a project without a course that has n8n, the project's key, and
// a Podman where n8n answers once it runs.
func ownN8n(t *testing.T) (l *laptop, dir, name string, f *fakePodman) {
	t.Helper()
	l = newLaptop(t)
	l.goos = "linux"
	if r := l.run(goodKey+"\n", "keys", "add", "my own"); r.code != 0 {
		t.Fatalf("keys add: %q", r.err)
	}
	dir = newProject(t, l, "thesis")
	name, offset := ownApps(t, l, dir, "n8n")
	f = &fakePodman{live: true, onRun: func(args []string) {
		if slices.Contains(args, "kingo-pod-"+name+"-n8n") {
			fakeapps.Serve(t, 5678+offset, &fakeapps.N8n{})
		}
	}}
	l.podman = f
	l.cwd = dir
	return l, dir, name, f
}

// A project without a course starts its own apps as a course's, under the
// project's name on the screen and its ID in Podman; its agents reach them,
// and AGENTS.md names them.
func TestOwnAppsRun(t *testing.T) {
	l, dir, name, f := ownN8n(t)
	// a project's own Python environment is on in the terminal, as VS Code
	// does: no agent for that (folder.Check), but the apps start
	env := filepath.Join(dir, ".venv", "bin")
	mkdirs(t, env)
	path := l.env["PATH"]
	l.env["PATH"] = env + ":/usr/bin"
	r := l.run("", "up")
	l.env["PATH"] = path
	if r.code != 0 || !strings.Contains(r.out, "✓ The apps of thesis are running.") {
		t.Fatalf("up: %d %s %s", r.code, r.out, r.err)
	}
	if strings.Contains(r.out+r.err, "own--") {
		t.Errorf("the student reads Podman's name:\n%s%s", r.out, r.err)
	}
	if f.called("run") == 0 || !slices.ContainsFunc(f.made, func(run []string) bool { return slices.Contains(run, "kingo-pod-"+name+"-n8n") }) {
		t.Errorf("containers: %v", f.made)
	}
	sec, err := apps.LoadSecrets(l.places.AppsSecrets(name))
	if err != nil || sec.N8n.AgentKey == "" {
		t.Fatalf("no key for the agents: %v", err)
	}
	if r := l.run("", "apps"); r.code != 0 || !strings.HasPrefix(r.out, "The project thesis has these apps:\n") {
		t.Errorf("apps: %d %s %s", r.code, r.out, r.err)
	}
	installed(t, l, "nono", "claude")
	if r := l.run("", "kpc"); r.code != 0 {
		t.Fatalf("kpc: %d %s", r.code, r.err)
	}
	if env := strings.Join(l.execEnv, "\n") + "\n"; !strings.Contains(env, "N8N_API_KEY="+sec.N8n.AgentKey+"\n") {
		t.Errorf("the agent's environment:\n%s", env)
	}
	if agents := read(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(agents, "## The apps of this project") {
		t.Errorf("AGENTS.md:\n%s", agents)
	}
	// the backup before the session went to the project's, with n8n's data
	list := momentsOf(t, l, dir)
	if len(list) != 1 || !list[0].HasData() || !strings.HasPrefix(list[0].Dir, l.places.BackupsOfProjects()) {
		t.Errorf("moments: %+v", list)
	}
}

// Before new versions, the data of a project's own apps goes to that
// project's backups, where kp undo finds it; without the project in the
// list, the new versions do not start.
func TestOwnAppsBeforeNewVersions(t *testing.T) {
	l, dir, name, _ := ownN8n(t)
	if r := l.run("", "up"); r.code != 0 {
		t.Fatalf("up: %d %s", r.code, r.err)
	}
	a, _ := l.app()
	list, _ := a.loadProjects()
	p := list.ByApps(name)
	c, err := a.projectApps(p)
	if err != nil {
		t.Fatal(err)
	}
	m, err := a.manager(name)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.backupBeforeNewVersions(context.Background(), c, m); err != nil {
		t.Fatal(err)
	}
	if got := momentsOf(t, l, dir); len(got) != 1 || got[0].Why != backup.Update || !got[0].HasData() || got[0].Parts[backup.Files] == "" {
		t.Errorf("moments: %+v", got)
	}
	list.Remove(p.ID)
	if err := a.saveProjects(list); err != nil {
		t.Fatal(err)
	}
	if err := a.backupBeforeNewVersions(context.Background(), c, m); err == nil || !strings.Contains(err.Error(), "does not find the project thesis") {
		t.Errorf("without the project: %v", err)
	}
	if _, err := os.Stat(l.places.Backups(name)); err == nil {
		t.Error("a folder of backups that nothing finds")
	}
}

// What else must know a project's own apps: the images that stay, the
// agents' permissions, the ports no dev server may have, and the secrets
// no packed file may hold.
func TestOwnAppsAreKnown(t *testing.T) {
	l, dir, name, _ := ownN8n(t)
	if r := l.run("", "up"); r.code != 0 {
		t.Fatalf("up: %d %s", r.code, r.err)
	}
	a, _ := l.app()
	cs, err := a.neededCourses()
	if err != nil || len(cs) != 1 || cs[0].Name != name || !slices.Equal(cs[0].On, []string{"n8n"}) {
		t.Errorf("needed: %+v %v", cs, err)
	}
	if yours, ok := a.yoursLogins(name); yours || !ok {
		t.Errorf("limited: %v %v", yours, ok)
	}
	if r := l.run("", "projects", permissionsName, "full"); r.code != 0 {
		t.Fatalf("full: %s", r.err)
	}
	if yours, ok := a.yoursLogins(name); !yours || !ok {
		t.Errorf("full: %v %v", yours, ok)
	}
	list, _ := a.loadProjects()
	p := list.ByApps(name)
	if got := appPorts(nil, list); !slices.Contains(got, 5678+p.Apps.Offset) {
		t.Errorf("ports: %v", got)
	}
	secrets, _ := a.knownSecrets(p)
	if secrets["the agent's key for n8n"] == "" {
		t.Errorf("secrets: %v", secrets)
	}
	if r := l.run("", "projects", "metabase-ai", "on", dir); r.code != 1 || !strings.Contains(r.err, "the project thesis has no Metabase") {
		t.Errorf("metabase-ai: %d %s", r.code, r.err)
	}
}

// kp projects remove: the data of a project's own apps goes first, only
// after its name, or the project stays; without data it goes as before.
func TestRemoveOwnApps(t *testing.T) {
	l, dir, name, f := ownN8n(t)
	if r := l.run("", "up"); r.code != 0 {
		t.Fatalf("up: %d %s", r.code, r.err)
	}
	f.volumes = map[string]string{"kingo-pod-" + name + "-postgres": name}
	r := l.run("", "projects", "remove", dir, "--yes")
	if r.code != 1 || !strings.Contains(r.err, "the project thesis stays, because its apps have data") || !strings.Contains(r.out, "The apps of thesis keep their data in Podman") {
		t.Fatalf("without a terminal: %d %s %s", r.code, r.out, r.err)
	}
	if ps := projects(t, l).Projects; len(ps) != 1 || ps[0].Apps == nil {
		t.Fatalf("the project: %+v", ps)
	}
	if f.called("volume", "rm") != 0 {
		t.Errorf("data went without the name: %v", f.calls)
	}

	defer func(was func(*App, string, string) (string, bool, error)) { typedName = was }(typedName)
	asked := ""
	typedName = func(_ *App, title, _ string) (string, bool, error) { asked = title; return "thesis", true, nil }
	r = l.run("", "projects", "remove", dir, "--yes")
	if r.code != 0 || !strings.Contains(r.out, "✓ kingo-pod deleted the apps of thesis and their data.") || !strings.Contains(r.out, "kingo-pod forgot thesis") {
		t.Fatalf("with the name: %d %s %s", r.code, r.out, r.err)
	}
	if !strings.Contains(asked, "Type thesis to delete them") || !strings.Contains(asked, "your database") {
		t.Errorf("asked: %s", asked)
	}
	if f.called("volume", "rm", "-f", "kingo-pod-"+name+"-postgres") != 1 || len(projects(t, l).Projects) != 0 {
		t.Errorf("after it: %v", f.calls)
	}
	if _, err := os.Stat(l.places.AppsSecrets(name)); !os.IsNotExist(err) {
		t.Errorf("the passwords stay: %v", err)
	}

	// apps chosen, never started: nothing to ask
	dir = newProject(t, l, "other")
	ownApps(t, l, dir, "n8n")
	l.podman = &fakePodman{}
	asked = ""
	if r := l.run("", "projects", "remove", dir, "--yes"); r.code != 0 || asked != "" {
		t.Errorf("never started: %d %s, asked %q", r.code, r.err, asked)
	}
}

// kp undo in a project with its own apps: n8n's workflows go back from a
// moment, and n8n starts anew, without a word of a course.
func TestUndoOwnApps(t *testing.T) {
	l, dir, name, _ := ownN8n(t)
	r := l.run("", "undo", "--to", "now")
	if r.code != 0 {
		t.Fatalf("save: %d %s", r.code, r.err)
	}
	list := momentsOf(t, l, dir)
	if len(list) != 1 || list[0].Parts[backup.Database("n8n")] == "" || list[0].Apps != "2.0.0" {
		t.Fatalf("moments: %+v", list)
	}
	r = l.run("", "undo", "--to", filepath.Base(list[0].Dir), "--what", "n8n")
	if r.code != 0 || !strings.Contains(r.out, "n8n from the moment today 11:40") {
		t.Errorf("n8n: %d %s %s", r.code, r.out, r.err)
	}
	all := r.out + r.err
	r = l.run("", "undo", "--to", "beginning", "--what", "n8n")
	if r.code != 0 || !strings.Contains(r.out, "✓ kingo-pod started n8n anew. Your files stayed as they were.") {
		t.Errorf("anew: %d %s %s", r.code, r.out, r.err)
	}
	if all += r.out + r.err; strings.Contains(all, "course") || strings.Contains(all, name) {
		t.Errorf("a course, or Podman's name:\n%s", all)
	}
}

// kp install puts no course into a project with apps of its own, whose
// data then had no project; it asks for no key before.
func TestInstallKeepsOwnApps(t *testing.T) {
	l := newLaptop(t)
	srv := tlsServer(t, l)
	dir := filepath.Join(l.places.Home, "ai-mba-2027") // where kp install puts the course
	if r := l.run("", "projects", "new", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	ownApps(t, l, dir, "n8n")
	srv.put("/ai-mba-2027.kp", buildCourse(t, l, "ai-mba-2027", "1.0.0", "First version.", "", nil))
	r := l.run("", "install", l.tls.URL+"/ai-mba-2027.kp")
	if r.code != 1 || !strings.Contains(r.err, "the project ai-mba-2027 in ~/ai-mba-2027 has apps of its own, so it cannot be the course's project") {
		t.Errorf("install: %d %s %s", r.code, r.out, r.err)
	}
	if ps := projects(t, l).Projects; len(ps) != 1 || ps[0].Course != "" || ps[0].Apps == nil {
		t.Errorf("the project: %+v", ps)
	}
}

// kp projects apps add and remove without a terminal: the choice stands in
// kingo-pod's list, at ports nothing else has; kingo-pod says how the apps
// start, and stops what goes; a word it does not know changes nothing.
func TestChooseOwnApps(t *testing.T) {
	l := newLaptop(t)
	l.podman = &fakePodman{}
	dir, other := newProject(t, l, "thesis"), newProject(t, l, "other")
	own := func(dir string) *project.OwnApps {
		t.Helper()
		p, _ := projects(t, l).Find(dir, l.places.Home)
		return p.Apps
	}
	r := l.run("", "projects", "apps", dir)
	if r.code != 0 || r.out != "The project thesis has no apps.\nIt can have: n8n, langflow, qdrant, cloudbeaver, jupyter (or jupyter:julia), metabase, hermes.\nTo change them: kp projects apps add <app>, or kp projects apps remove <app>\n" {
		t.Errorf("none yet: %d %q %s", r.code, r.out, r.err)
	}
	r = l.run("", "projects", "apps", "add", "Qdrant", "n8n", dir)
	if r.code != 0 || r.out != "✓ The project thesis has these apps now: n8n, Qdrant, with PostgreSQL.\n  Start them with: kp up ~/projects/thesis\n  kpc starts them too when it opens thesis.\n" {
		t.Fatalf("add: %d %q %s", r.code, r.out, r.err)
	}
	got := own(dir)
	if got == nil || !slices.Equal(got.On, []string{"n8n", "qdrant"}) || got.From != apps.Latest() || got.Offset <= ownOffsets || got.Hermes != "" || got.Keys != nil {
		t.Fatalf("the choice: %+v", got)
	}
	l.cwd = other
	if r := l.run("", "projects", "apps", "add", "n8n", "hermes"); r.code != 0 || !strings.Contains(r.out, "Hermes does not get the project's key. To give it the key: kp projects apps add hermes --give-key\n") {
		t.Errorf("Hermes: %d %s %s", r.code, r.out, r.err)
	}
	if o := own(other); o == nil || o.Offset == got.Offset || o.Hermes != "other" || o.Keys != nil {
		t.Errorf("another project: %+v beside %+v", o, got)
	}
	if r := l.run("", "projects", "apps", "add", "hermes", "--give-key"); r.code != 0 || r.out != "✓ From its next start, Hermes uses the project's key.\n" || !slices.Equal(own(other).Keys, []string{"hermes"}) {
		t.Errorf("the key: %d %q %+v", r.code, r.out, own(other))
	}
	if r := l.run("", "projects"); !strings.Contains(r.out, "· n8n, Hermes") {
		t.Errorf("kp projects: %s", r.out)
	}
	for _, c := range []struct {
		args []string
		err  string
	}{
		{[]string{"add", "mail"}, "Mail comes only with a course"},
		{[]string{"add", "postgres"}, "postgres comes along by itself"},
		{[]string{"add", "n9n"}, `kingo-pod has no app "n9n". The apps to choose are: n8n, langflow`},
		{[]string{"add", "n8n", "~/nowhere"}, "~/nowhere is not a kingo-pod project"},
	} {
		if r := l.run("", append([]string{"projects", "apps"}, c.args...)...); r.code == 0 || !strings.Contains(r.err, c.err) {
			t.Errorf("%v: %d %s", c.args, r.code, r.err)
		}
	}

	// away: the container goes, the data stays; with none left, the record
	// stays while there is data
	p, _ := projects(t, l).Find(dir, l.places.Home)
	name := p.AppsName()
	f := &fakePodman{ps: `[{"Names":["kingo-pod-` + name + `-qdrant"],"State":"running","Labels":{"io.kp.course":"` + name + `","io.kp.app":"qdrant"}}]`}
	l.podman = f
	r = l.run("", "projects", "apps", "remove", "qdrant", dir)
	if r.code != 0 || !strings.HasPrefix(r.out, "✓ The project thesis has these apps now: n8n, with PostgreSQL.\n✓ kingo-pod stopped what thesis no longer has: Qdrant. The data stays.\n") || f.called("volume", "rm") != 0 {
		t.Errorf("remove: %d %q %s", r.code, r.out, r.err)
	}
	f.ps, f.volumes = "", map[string]string{"kingo-pod-" + name + "-n8n": name}
	r = l.run("", "projects", "apps", "remove", "n8n", dir)
	if r.code != 0 || !strings.Contains(r.out, "✓ The project thesis has no apps any more.\n") || !strings.Contains(r.out, "The apps of thesis keep their data in Podman") {
		t.Errorf("the last one: %d %q %s", r.code, r.out, r.err)
	}
	if o := own(dir); o == nil || len(o.On) != 0 || o.Offset != got.Offset {
		t.Errorf("with data: %+v", o)
	}
	f.volumes = nil
	if r := l.run("", "projects", "apps", "add", "n8n", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := l.run("", "projects", "apps", "remove", "n8n", dir); r.code != 0 || own(dir) != nil {
		t.Errorf("without data: %d %s %+v", r.code, r.err, own(dir))
	}
}

// Jupyter in a project of the student's own has the project's packages;
// the student can choose one with its own packages by name, and a Jupyter
// that is there stays as it is (Frank, 30 Dec 2026).
func TestOwnJupyter(t *testing.T) {
	l := newLaptop(t)
	l.podman = &fakePodman{}
	dir := newProject(t, l, "thesis")
	add := func(app, variant, said string) {
		t.Helper()
		r := l.run("", "projects", "apps", "add", app, dir)
		p, _ := projects(t, l).Find(dir, l.places.Home)
		if r.code != 0 || !strings.HasPrefix(r.out, said) || p.Apps == nil || p.Apps.Variants["jupyter"] != variant {
			t.Errorf("add %s: %d %q %s %+v", app, r.code, r.out, r.err, p.Apps)
		}
	}
	other := "✓ From its next start, Jupyter in the project thesis has other packages.\n  Start them with: kp up"
	add("jupyter", apps.ProjectPackages, "✓ The project thesis has these apps now: Jupyter, with PostgreSQL.\n")
	add("Jupyter:julia", "", other)
	if r := l.run("", "projects", "apps", dir); !strings.Contains(r.out, "jupyter (or jupyter:project-packages), metabase") {
		t.Errorf("the ways from Julia: %s", r.out)
	}
	// it stays as it is; so does one that an earlier kingo-pod gave the
	// project, whose record names no variant either
	add("jupyter", "", "The project thesis has these apps already: Jupyter. Nothing changed.\n")
	add("n8n", "", "✓ The project thesis has these apps now: n8n, Jupyter, with PostgreSQL.\n")
	add("jupyter:"+apps.ProjectPackages, apps.ProjectPackages, other)
	// a project that an earlier kingo-pod gave Jupyter with TensorFlow has
	// the project's packages now (apps.VariantNow)
	file := l.places.ProjectsFile()
	data, err := os.ReadFile(file)
	old := strings.Replace(string(data), "\""+apps.ProjectPackages+"\"", `"ml"`, 1)
	if old == string(data) {
		old = strings.Replace(string(data), "'"+apps.ProjectPackages+"'", "'ml'", 1)
	}
	if err != nil || old == string(data) {
		t.Fatalf("the list names no variant: %v\n%s", err, data)
	}
	if err := os.WriteFile(file, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	add("jupyter", apps.ProjectPackages, "The project thesis has these apps already: n8n, Jupyter.")
	if r := l.run("", "projects", "apps", "add", "jupyter:gpu", dir); r.code == 0 || !strings.Contains(r.err, `kingo-pod has no "jupyter:gpu", only: jupyter, jupyter:julia`) {
		t.Errorf("an unknown variant: %d %s", r.code, r.err)
	}
	if r := l.run("", "projects", "apps", "add", "n8n:ml", dir); r.code == 0 {
		t.Errorf("n8n has no variants: %s", r.out)
	}
	// away and back: as for a new one
	if r := l.run("", "projects", "apps", "remove", "jupyter", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	if p, _ := projects(t, l).Find(dir, l.places.Home); len(p.Apps.Variants) != 0 {
		t.Errorf("without Jupyter: %+v", p.Apps)
	}
	add("jupyter", apps.ProjectPackages, "✓ The project thesis has these apps now: n8n, Jupyter")
}

// A course's project gets its apps from the course only.
func TestCourseChoosesItsApps(t *testing.T) {
	l := newLaptop(t)
	dir, _, _ := appsCoursePreview(t, l, "ai-mba-2027")
	for _, args := range [][]string{{"add", "qdrant", dir}, {dir}, {"update", dir}} {
		if r := l.run("", append([]string{"projects", "apps"}, args...)...); r.code != 1 || !strings.Contains(r.err, "is the project of the course ai-mba-2027-preview, and the course chooses its apps") {
			t.Errorf("%v: %d %s", args, r.code, r.err)
		}
	}
}

// kp status in a project with its own apps shows them there, without a
// word of a course.
func TestStatusOfOwnApps(t *testing.T) {
	l, _, _, _ := ownN8n(t)
	r := l.run("", "status")
	if !strings.Contains(r.out, "  Apps       not started yet: kpc starts them\n") || strings.Contains(r.out, "  Course ") {
		t.Errorf("before the start:\n%s", r.out)
	}
	// outside, kp apps takes them too, and kpc does not open that project
	l.cwd = newProject(t, l, "practice")
	if r := l.run("", "status"); !strings.Contains(r.out, "  Apps       thesis: not started yet: kp up ~/projects/thesis starts them\n") {
		t.Errorf("in another project:\n%s", r.out)
	}
}

// Metabase's AI in a project of one's own: on without the key, and the way
// to give it one.
func TestOwnMetabaseAI(t *testing.T) {
	l := newLaptop(t)
	l.podman = &fakePodman{}
	if r := l.run(goodKey+"\n", "keys", "add", "my own"); r.code != 0 {
		t.Fatalf("keys add: %q", r.err)
	}
	dir := newProject(t, l, "thesis")
	if r := l.run("", "projects", "apps", "add", "metabase", dir); r.code != 0 || strings.Contains(r.out, "key") {
		t.Fatalf("add: %d %s %s", r.code, r.out, r.err)
	}
	r := l.run("", "projects", "metabase-ai", "on", dir)
	if r.code != 0 || !strings.Contains(r.out, "Metabase does not get the project's key. To give it the key: kp projects apps add metabase --give-key") || !strings.Contains(r.out, "kingo-pod gives Metabot no AI key here") {
		t.Errorf("on: %d %s %s", r.code, r.out, r.err)
	}
	if r := l.run("", "projects", "apps", "add", "metabase", dir, "--give-key"); r.code != 0 || !strings.Contains(r.out, "From its next start, Metabase uses the project's key") {
		t.Errorf("the key: %d %s %s", r.code, r.out, r.err)
	}
	a, _ := l.app()
	list, _ := a.loadProjects()
	p, _ := list.Find(dir, l.places.Home)
	if c, err := a.projectApps(p); err != nil || !apps.MetabaseGetsKey(c) || !c.MetabaseAI {
		t.Errorf("Metabase: %+v %v", c, err)
	}
}

// kp projects remove when kingo-pod cannot see into Podman: a project whose
// apps never started goes, one whose apps started stays, with the way on.
func TestRemoveOwnAppsUnseen(t *testing.T) {
	stopped := `[{"Name":"podman-machine-default*","Default":true,"Running":false,"Memory":"4294967296"}]`
	for _, tc := range []struct {
		name    string
		podman  *fakePodman // nil: not on this laptop
		started bool
		stays   string
	}{
		{"never started, no Podman", nil, false, ""},
		{"never started, a stopped machine", &fakePodman{machines: stopped}, false, ""},
		{"no machine", &fakePodman{machines: "[]"}, true, ""},
		{"no Podman any more", nil, true, "Podman is not on this laptop"},
		{"a stopped machine", &fakePodman{machines: stopped}, true, "Podman's machine does not run"},
	} {
		l := newLaptop(t)
		l.goos = "darwin"
		dir := newProject(t, l, "thesis")
		name, _ := ownApps(t, l, dir, "n8n")
		if tc.podman != nil {
			l.podman = tc.podman
		}
		if tc.started {
			if _, err := apps.EnsureSecrets(l.places.AppsSecrets(name)); err != nil {
				t.Fatal(err)
			}
		}
		r := l.run("", "projects", "remove", dir, "--yes")
		if tc.stays == "" {
			if r.code != 0 || len(projects(t, l).Projects) != 0 {
				t.Errorf("%s: %d %s", tc.name, r.code, r.err)
			}
			continue
		}
		if want := "cannot see whether its apps have data: " + tc.stays + ". Start its apps once, then remove it again: kp up ~/projects/thesis"; r.code != 1 || !strings.Contains(r.err, want) || len(projects(t, l).Projects) != 1 {
			t.Errorf("%s: %d %s", tc.name, r.code, r.err)
		}
	}
}

// --give-key counts for the app it names, and each project's Hermes has a
// folder of its own, also before the first start.
func TestOwnKeysAndFolders(t *testing.T) {
	l := newLaptop(t)
	l.podman = &fakePodman{}
	dir := newProject(t, l, "thesis")
	twin := filepath.Join(l.places.Home, "uni", "thesis")
	if r := l.run("", "projects", "new", twin); r.code != 0 {
		t.Fatal(r.err)
	}
	for _, d := range []string{dir, twin} {
		if r := l.run("", "projects", "apps", "add", "hermes", "metabase", d); r.code != 0 {
			t.Fatal(r.err)
		}
	}
	if r := l.run("", "projects", "apps", "add", "hermes", "--give-key", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	a, b := projects(t, l).Projects[0].Apps, projects(t, l).Projects[1].Apps
	if !slices.Equal(a.Keys, []string{"hermes"}) || b.Keys != nil {
		t.Errorf("keys: %v and %v", a.Keys, b.Keys)
	}
	if a.Hermes != "thesis" || b.Hermes != "thesis-2" {
		t.Errorf("folders: %q and %q", a.Hermes, b.Hermes)
	}
}

// Versions of a newer kingo-pod: this one takes no app away.
func TestOwnAppsOfANewerKingo(t *testing.T) {
	l := newLaptop(t)
	l.podman = &fakePodman{}
	dir := newProject(t, l, "thesis")
	ownApps(t, l, dir, "n8n")
	list := projects(t, l)
	list.Projects[0].Apps.From = "9.9.9"
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "qdrant", dir}, {"remove", "n8n", dir}, {"update", dir}} {
		if r := l.run("", append([]string{"projects", "apps"}, args...)...); r.code != 1 || !strings.Contains(r.err, "the versions of kingo-pod 9.9.9, and this kingo-pod does not know them. Get a newer kingo-pod with: kp update") {
			t.Errorf("%v: %d %s", args, r.code, r.err)
		}
	}
	if got := projects(t, l).Projects[0].Apps; !slices.Equal(got.On, []string{"n8n"}) {
		t.Errorf("the apps: %+v", got)
	}
}

// Jupyter alone has nothing that starts anew.
func TestUndoNothingAnew(t *testing.T) {
	l := newLaptop(t)
	l.podman = &fakePodman{}
	dir := newProject(t, l, "thesis")
	// a moment of the files alone: Jupyter would not answer here
	if r := l.run("", "undo", dir, "--to", "now"); r.code != 0 {
		t.Fatal(r.err)
	}
	ownApps(t, l, dir, "jupyter")
	if r := l.run("", "undo", dir, "--to", "beginning"); r.code != 1 || !strings.Contains(r.err, "nothing in the apps of thesis can start anew") {
		t.Errorf("%d %s %s", r.code, r.out, r.err)
	}
	if r := l.run("", "undo", dir); r.code != 0 || !strings.Contains(r.out, "To bring one back, run kp undo in a terminal.") {
		t.Errorf("the list: %s", r.out)
	}
}

// A moment from before the data was deleted: n8n does not start with the
// database of then, so only its workflows come back, and kp undo says so.
func TestUndoBeforeTheDataWent(t *testing.T) {
	l, _, course, f := undoCourse(t)
	if r := l.run("", "undo", "--to", "now"); r.code != 0 {
		t.Fatalf("save: %d %s", r.code, r.err)
	}
	list, _ := backup.List(l.places.Backups(course))
	saved := filepath.Base(list[0].Dir)
	for made, gone := range map[string]bool{"2020-01-01T00:00:00Z": false, "2090-01-01T00:00:00.5+09:00": true} {
		f.volumeMade, f.inputs = made, nil
		r := l.run("", "undo", "--to", saved, "--what", "n8n")
		if r.code != 0 || strings.Contains(r.out, "! Only the workflows of n8n came back, because its data was deleted since this moment.") != gone {
			t.Errorf("a volume of %s: %d %s %s", made, r.code, r.out, r.err)
		}
		in := strings.Join(f.inputs, "\n")
		if strings.Contains(in, "import:workflow") != gone || strings.Contains(in, "n8n_kingo_back") == gone {
			t.Errorf("a volume of %s: into Podman went %q", made, in)
		}
	}

	// the import fails, though n8n has a workflow with that ID already
	f.importFails, f.volumeMade = true, "2090-01-01T00:00:00Z"
	if r := l.run("", "undo", "--to", saved, "--what", "n8n"); r.code != 1 || !strings.Contains(r.err, "n8n did not come back: the workflow wf1 did not go into n8n") || strings.Contains(r.out, "✓ kingo-pod brought back") {
		t.Errorf("a failed import: %d %s %s", r.code, r.out, r.err)
	}
	f.importFails = false

	// a moment without the workflows as files: n8n stays as it is
	os.Remove(filepath.Join(list[0].Dir, "n8n", "wf1.json"))
	about := filepath.Join(list[0].Dir, "about.toml")
	data, _ := os.ReadFile(about)
	without := slices.DeleteFunc(strings.Split(string(data), "\n"), func(line string) bool { return strings.Contains(line, "n8n/wf1.json") })
	os.WriteFile(about, []byte(strings.Join(without, "\n")), 0o600)
	f.inputs = nil
	r := l.run("", "undo", "--to", saved, "--what", "n8n")
	if r.code != 1 || !strings.Contains(r.err, "n8n did not come back: its data was deleted since this moment, and this moment holds no workflows as files.") || strings.Contains(strings.Join(f.inputs, "\n"), "n8n_kingo_back") {
		t.Errorf("no workflows: %d %s %s", r.code, r.out, r.err)
	}
	// the other parts of everything come back all the same
	f.inputs = nil
	r = l.run("", "undo", "--to", saved, "--what", "everything")
	if in := strings.Join(f.inputs, "\n"); r.code != 0 || !strings.Contains(r.out, "! n8n stays as it is now: its data was deleted since this moment, and this moment holds no workflows as files.") ||
		!strings.Contains(r.out, "✓ kingo-pod brought back your files and classroom from") || strings.Contains(in, "n8n_kingo_back") || !strings.Contains(in, "classroom_kingo_back") {
		t.Errorf("everything but n8n: %d %s %s\n%s", r.code, r.out, r.err, in)
	}
}

// Outside a project's folder, kp mailbox takes the course with Mail, not
// the student's own project used last; kp logs takes the latter.
func TestMailboxTakesTheCourse(t *testing.T) {
	l := newLaptop(t)
	l.podman = &fakePodman{}
	dir, _, _ := appsCoursePreview(t, l, "ai-mba-2027")
	own := newProject(t, l, "thesis")
	ownApps(t, l, own, "n8n")
	list := projects(t, l)
	thesis, _ := list.Find(own, l.places.Home)
	course, _ := list.Find(dir, l.places.Home)
	if err := os.WriteFile(filepath.Join(l.places.State, "last-project"), []byte(thesis.ID+"\n"+course.ID+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	l.cwd = l.places.Home
	if r := l.run("", "mailbox"); r.code != 1 || !strings.Contains(r.err, "the course ai-mba-2027-preview has no mail service") {
		t.Errorf("mailbox: %d %s", r.code, r.err)
	}
	if r := l.run("", "logs", "langflow"); !strings.Contains(r.err, `the project thesis has no app "langflow"`) {
		t.Errorf("logs: %d %s", r.code, r.err)
	}
}

// Each app that needs a yes for the key has its question, and only those.
func TestOwnKeyQuestions(t *testing.T) {
	for _, name := range apps.All() {
		app, _ := apps.Lookup(name)
		if _, asks := ownKeyWhat[name]; asks != app.Asks() || app.Asks() && !app.Keys {
			t.Errorf("%s: a question %v, asks %v, keys %v", name, asks, app.Asks(), app.Keys)
		}
	}
}
