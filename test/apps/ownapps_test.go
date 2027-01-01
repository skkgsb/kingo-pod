//go:build apps

package apps_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/backup"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// ownApps is the project thesis without a course, with apps the student
// chose (Frank, 24 Dec 2026).
type ownApps struct {
	*world
	dir, c   string // its folder, and its apps' name in Podman
	n8n      string // n8n's address
	workflow string // the ID of the workflow makeWorkflow made
}

// startOwnApps makes the project thesis with a key, gives it the apps names
// and starts them.
func startOwnApps(t *testing.T, names ...string) *ownApps {
	t.Helper()
	w := newWorld(t)
	o := &ownApps{world: w, dir: filepath.Join(w.home, "projects", "thesis")}
	if code, _, errOut := w.kingo(w.home, "projects", "new", o.dir); code != 0 {
		t.Fatal(errOut)
	}
	w.giveKey(o.dir)
	o.add(names...)
	if out, _ := w.up(t, o.dir); !strings.Contains(out, "✓ The apps of thesis are running.") {
		t.Errorf("up: %s", out)
	}
	p := o.own()
	o.c, o.n8n = p.AppsName(), fmt.Sprintf("http://127.0.0.1:%d", 5678+p.Apps.Offset)
	return o
}

// add gives the project the apps names.
func (o *ownApps) add(names ...string) {
	o.t.Helper()
	code, out, errOut := o.kingo(o.dir, append([]string{"projects", "apps", "add"}, names...)...)
	if code != 0 || !strings.Contains(out, "✓ The project thesis has these apps now: ") {
		o.t.Fatalf("add %s: %d %s %s", names, code, out, errOut)
	}
}

// own is the project in kingo-pod's list now; nil: it is gone.
func (o *ownApps) own() *project.Project {
	_, p := o.project(o.dir)
	return p
}

// keys are the apps' keys as they are now: n8n made anew has new ones.
func (o *ownApps) keys() apps.Secrets {
	o.t.Helper()
	return o.secrets(o.t, o.c)
}

// makeWorkflow makes a workflow in n8n with the agent's own key.
func (o *ownApps) makeWorkflow() {
	o.t.Helper()
	wf := `{"name":"Mine","nodes":[{"parameters":{},"id":"0f6c1d2e-0000-4000-8000-000000000009","name":"Start","type":"n8n-nodes-base.manualTrigger","typeVersion":1,"position":[0,0]}],"connections":{},"settings":{}}`
	code, body := call(http.DefaultClient, "POST", o.n8n+"/api/v1/workflows", wf, "X-N8N-API-KEY", o.keys().N8n.AgentKey)
	var made struct{ ID string }
	if json.Unmarshal([]byte(body), &made); code != 200 || made.ID == "" {
		o.t.Fatalf("workflow: %d %.300s", code, body)
	}
	o.workflow = made.ID
}

// there reports whether n8n has the workflow of makeWorkflow.
func (o *ownApps) there() bool {
	code, _ := call(http.DefaultClient, "GET", o.n8n+"/api/v1/workflows/"+o.workflow, "", "X-N8N-API-KEY", o.keys().N8n.KingoKey)
	return code == 200
}

// save keeps this moment of the project, and returns its backup.
func (o *ownApps) save() backup.About {
	o.t.Helper()
	if code, _, errOut := o.kingo(o.dir, "undo", "--to", "now"); code != 0 {
		o.t.Fatal(errOut)
	}
	return newestBackup(o.t, o.places.ProjectBackups(o.own().ID))
}

// wipe stops the apps and deletes their data, as when the student types the
// name.
func (o *ownApps) wipe() {
	o.t.Helper()
	o.down(o.t, o.dir)
	for name := range o.ids(o.c) {
		o.podmanOut(o.t, "rm", "-f", name)
	}
	for _, v := range strings.Fields(o.podmanOut(o.t, "volume", "ls", "-q", "--filter", "label=io.kp.course="+o.c)) {
		o.podmanOut(o.t, "volume", "rm", v)
	}
}

// The apps of a project without a course: they run at ports of their own,
// n8n gets the project's key, a workflow comes back from a backup and with
// the app after it was away, and the project stays as long as its data
// does. Two subtests of the apps' lifecycle that need no more than n8n are
// here too, where a stop and a start of all apps take seconds.
func TestOwnAppsInPodman(t *testing.T) {
	o := startOwnApps(t, "n8n", "qdrant")
	running := func(want ...string) {
		t.Helper()
		var got []string
		for name, s := range o.ids(o.c) {
			if strings.HasSuffix(s, "running") {
				got = append(got, strings.TrimPrefix(name, box(o.c, "")))
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("running: %v, want %v", got, want)
		}
	}
	running("n8n", "n8n-runners", "postgres", "qdrant")
	if creds := credentialsAt(t, o.n8n, o.keys()); len(creds) == 0 {
		t.Error("n8n has no credential for the project's key")
	}

	// the agent's own key makes a workflow, and a backup holds it
	o.makeWorkflow()
	saved := o.save()
	if saved.Parts["n8n/"+o.workflow+".json"] == "" {
		t.Fatalf("the backup: %+v", saved)
	}
	if list, _ := backup.List(filepath.Dir(saved.Dir)); len(list) != 1 {
		t.Errorf("more backups than the one: %+v", list)
	}
	deleteWorkflow(t, o.n8n, o.workflow, []string{"X-N8N-API-KEY", o.keys().N8n.KingoKey})
	if code, _, errOut := o.kingo(o.dir, "undo", "--to", filepath.Base(saved.Dir), "--what", "n8n"); code != 0 || !o.there() {
		t.Errorf("undo: %d %s", code, errOut)
	}

	// Qdrant goes, and what is in its volume stays; then n8n too
	if code, out, errOut := o.kingo(o.dir, "projects", "apps", "remove", "qdrant"); code != 0 || !strings.Contains(out, "✓ kingo-pod stopped what thesis no longer has: Qdrant. The data stays.") {
		t.Errorf("remove Qdrant: %d %s %s", code, out, errOut)
	}
	running("n8n", "n8n-runners", "postgres")
	o.podmanOut(t, "volume", "inspect", box(o.c, "qdrant"))
	if code, out, errOut := o.kingo(o.dir, "projects", "apps", "remove", "n8n"); code != 0 || !strings.Contains(out, "The apps of thesis keep their data in Podman") {
		t.Errorf("remove n8n: %d %s %s", code, out, errOut)
	}
	running()
	before := o.own()
	if code, _, errOut := o.kingo(o.home, "projects", "remove", o.dir, "--yes"); code != 1 || !strings.Contains(errOut, "the project thesis stays, because its apps have data") || o.own() == nil {
		t.Errorf("the project with data: %d %s", code, errOut)
	}
	o.add("n8n")
	if p := o.own(); p.Apps.Offset != before.Apps.Offset {
		t.Errorf("other ports: %+v, before %+v", p.Apps, before.Apps)
	}
	if code, _, errOut := o.kingo(o.dir, "up"); code != 0 || !o.there() {
		t.Errorf("n8n again: %d %s", code, errOut)
	}

	// a course's apps do not start beside them
	other := o.course("other-2027", "qdrant")
	if code, _, errOut := o.kingo(other, "up"); code != 1 || !strings.Contains(errOut, "the apps of thesis are running now.") {
		t.Errorf("a course beside them: %d %s", code, errOut)
	}

	// what an unclean shutdown leaves (kingo 1.x, WSL, 14 Sep 2026): a
	// container only Podman's storage holds, by n8n's name. buildah makes
	// one: Podman sees its containers only with --external.
	t.Run("a ghost takes n8n's name", func(t *testing.T) {
		n8n := box(o.c, "n8n")
		o.down(t, o.dir)
		o.podmanOut(t, "rm", n8n) // its volume stays
		img, err := apps.Course{From: "2.0.0"}.Image("n8n")
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("buildah", "from", "--name", n8n, img.Ref())
		cmd.Env = o.env()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("buildah: %v %s", err, out)
		}
		// whole names: n8n's runners begin with n8n's name
		if names := o.podmanOut(t, "ps", "-a", "--format", "{{.Names}}"); slices.Contains(strings.Fields(names), n8n) {
			t.Fatalf("Podman knows the ghost: %s", names)
		}
		if names := o.podmanOut(t, "ps", "-a", "--external", "--format", "{{.Names}}"); !slices.Contains(strings.Fields(names), n8n) {
			t.Fatalf("no ghost: %s", names)
		}
		code, _, errOut := o.kingo(o.dir, "up")
		if code != 0 || !strings.Contains(errOut, "kingo-pod cleared what an unclean shutdown had left of "+n8n+".") {
			t.Fatalf("%d %s", code, errOut)
		}
		if !answers(o.n8n + "/healthz/readiness") {
			t.Error("n8n does not answer")
		}
	})

	// an app that does not end on SIGTERM: kp down names it (part 6r).
	// sleep as a container's first process ignores SIGTERM, so Podman ends
	// it after n8n's 10 s; it stands in for an n8n of another course.
	t.Run("an app that does not stop within its time: kp down names it", func(t *testing.T) {
		img, err := apps.Course{From: "2.0.0"}.Image("postgres")
		if err != nil {
			t.Fatal(err)
		}
		stubborn := "kingo-pod-stubborn-2027-n8n"
		o.podmanOut(t, "run", "-d", "--name", stubborn, "--label", "io.kp.course=stubborn-2027", "--entrypoint", "sleep", img.Ref(), "600")
		t.Cleanup(func() { o.podmanOut(t, "rm", "-f", stubborn) })
		code, _, errOut := o.kingo(o.dir, "down")
		if code != 0 || !strings.Contains(errOut, "! n8n of stubborn-2027 did not stop within 10 s. Podman ended it.") || strings.Count(errOut, "Podman ended it") != 1 {
			t.Errorf("down: %d %s", code, errOut)
		}
	})

	// without data, the project goes
	o.wipe()
	if code, _, errOut := o.kingo(o.home, "projects", "remove", o.dir, "--yes"); code != 0 || o.own() != nil {
		t.Errorf("the project without data: %d %s", code, errOut)
	}
}

// A moment from before the data of a project's apps went: n8n gets its
// workflows, Langflow its database; the keys to the credentials and
// variables are gone, and kp says so.
func TestOwnAppsFromBeforeInPodman(t *testing.T) {
	o := startOwnApps(t, "n8n")
	o.makeWorkflow()
	// Langflow comes to apps that run and have data: to a PostgreSQL
	// without a database for it
	o.add("langflow")
	if code, _, errOut := o.kingo(o.dir, "up"); code != 0 || !o.there() {
		t.Fatalf("up with one more app: %d %s", code, errOut)
	}
	flows := fmt.Sprintf("http://127.0.0.1:%d/api/v1/flows/", 7860+o.own().Apps.Offset)
	code, body := call(http.DefaultClient, "POST", flows, `{"name":"Mine","data":{"nodes":[],"edges":[]}}`, "x-api-key", o.keys().Langflow.APIKey)
	var flow struct{ ID string }
	if json.Unmarshal([]byte(body), &flow); code/100 != 2 || flow.ID == "" {
		t.Fatalf("flow: %d %.300s", code, body)
	}
	flowThere := func() bool {
		code, _ := call(http.DefaultClient, "GET", flows+flow.ID, "", "x-api-key", o.keys().Langflow.APIKey)
		return code == 200
	}
	moment := filepath.Base(o.save().Dir)

	o.wipe()
	if code, _, errOut := o.kingo(o.dir, "up"); code != 0 {
		t.Fatal(errOut)
	}
	for _, x := range []struct {
		app, note string
		back      func() bool
	}{
		{"n8n", "! Only the workflows of n8n came back, because its data was deleted since this moment.", o.there},
		{"langflow", "! Langflow cannot open the global variables from this moment that you made yourself, because its data was deleted since.", flowThere},
	} {
		code, out, errOut := o.kingo(o.dir, "undo", "--to", moment, "--what", x.app)
		if code != 0 || !x.back() || !strings.Contains(out, x.note) {
			t.Errorf("%s from before: %d %s %s\n%s", x.app, code, out, errOut, o.podmanOut(t, "logs", "--tail", "40", box(o.c, x.app)))
		}
	}
	if creds := credentialsAt(t, o.n8n, o.keys()); len(creds) == 0 {
		t.Error("n8n has no credential for the project's key after the undo")
	}
}
