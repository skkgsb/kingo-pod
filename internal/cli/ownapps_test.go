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
	r := l.run("", "up")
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
