//go:build apps

package apps_test

import (
	"encoding/json"
	"fmt"
	"net/http"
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
	dir, c        string // its folder, and its apps' name in Podman
	n8n, langflow string // their addresses
	workflow      string // the ID of the workflow makeWorkflow made
}

// startOwnApps makes the project thesis with a key, gives it the apps names
// and starts them. added and up are what kp said to each.
func startOwnApps(t *testing.T, names ...string) (o *ownApps, added, up string) {
	t.Helper()
	w := newWorld(t)
	o = &ownApps{world: w, dir: filepath.Join(w.home, "projects", "thesis")}
	if code, _, errOut := w.kingo(w.home, "projects", "new", o.dir); code != 0 {
		t.Fatal(errOut)
	}
	w.giveKey(o.dir)
	added = o.add(t, names...)
	up, _ = w.up(t, o.dir)
	p := o.own()
	o.c = p.AppsName()
	o.n8n = fmt.Sprintf("http://127.0.0.1:%d", 5678+p.Apps.Offset)
	o.langflow = fmt.Sprintf("http://127.0.0.1:%d/api/v1/flows/", 7860+p.Apps.Offset)
	return o, added, up
}

// add gives the project the apps names.
func (o *ownApps) add(t *testing.T, names ...string) string {
	t.Helper()
	code, out, errOut := o.kingo(o.dir, append([]string{"projects", "apps", "add"}, names...)...)
	if code != 0 {
		t.Fatalf("add %s: %d %s %s", names, code, out, errOut)
	}
	return out
}

// own is the project in kingo-pod's list now; nil: it is gone.
func (o *ownApps) own() *project.Project {
	_, p := o.project(o.dir)
	return p
}

// secrets are the apps' keys as they are now: n8n made anew has new ones.
func (o *ownApps) secrets(t *testing.T) apps.Secrets {
	t.Helper()
	sec, err := apps.LoadSecrets(o.places.AppsSecrets(o.c))
	if err != nil {
		t.Fatal(err)
	}
	return sec
}

// makeWorkflow makes a workflow in n8n with the agent's own key.
func (o *ownApps) makeWorkflow(t *testing.T) {
	t.Helper()
	wf := `{"name":"Mine","nodes":[{"parameters":{},"id":"0f6c1d2e-0000-4000-8000-000000000009","name":"Start","type":"n8n-nodes-base.manualTrigger","typeVersion":1,"position":[0,0]}],"connections":{},"settings":{}}`
	code, body := call(http.DefaultClient, "POST", o.n8n+"/api/v1/workflows", wf, "X-N8N-API-KEY", o.secrets(t).N8n.AgentKey)
	var made struct{ ID string }
	if json.Unmarshal([]byte(body), &made); code != 200 || made.ID == "" {
		t.Fatalf("workflow: %d %.300s", code, body)
	}
	o.workflow = made.ID
}

// there reports whether n8n has the workflow of makeWorkflow.
func (o *ownApps) there(t *testing.T) bool {
	code, _ := call(http.DefaultClient, "GET", o.n8n+"/api/v1/workflows/"+o.workflow, "", "X-N8N-API-KEY", o.secrets(t).N8n.KingoKey)
	return code == 200
}

// save keeps this moment of the project, and returns the backups, the
// newest first.
func (o *ownApps) save(t *testing.T) []backup.About {
	t.Helper()
	if code, _, errOut := o.kingo(o.dir, "undo", "--to", "now"); code != 0 {
		t.Fatal(errOut)
	}
	list, _ := backup.List(o.places.ProjectBackups(o.own().ID))
	if len(list) == 0 || len(list[0].Missing) > 0 {
		t.Fatalf("the backup: %+v", list)
	}
	return list
}

// wipe stops the apps and deletes their data, as when the student types the
// name.
func (o *ownApps) wipe(t *testing.T) {
	t.Helper()
	o.down(t, o.dir)
	for name := range o.ids(o.c) {
		o.podmanOut(t, "rm", "-f", name)
	}
	for _, v := range strings.Fields(o.podmanOut(t, "volume", "ls", "-q", "--filter", "label=io.kp.course="+o.c)) {
		o.podmanOut(t, "volume", "rm", v)
	}
}

// The apps of a project without a course: they run at ports of their own,
// n8n gets the project's key, a workflow comes back from a backup and with
// the app after it was away, and the project stays as long as its data
// does.
func TestOwnAppsInPodman(t *testing.T) {
	o, added, up := startOwnApps(t, "n8n", "qdrant")
	if !strings.Contains(added, "✓ The project thesis has these apps now: n8n, Qdrant, with PostgreSQL.") {
		t.Errorf("add: %s", added)
	}
	if !strings.Contains(up, "✓ The apps of thesis are running.") {
		t.Errorf("up: %s", up)
	}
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
	if creds := credentialsAt(t, o.n8n, o.secrets(t)); len(creds) == 0 {
		t.Error("n8n has no credential for the project's key")
	}

	// the agent's own key makes a workflow, and a backup holds it
	o.makeWorkflow(t)
	list := o.save(t)
	if len(list) != 1 || list[0].Parts["n8n/"+o.workflow+".json"] == "" {
		t.Fatalf("the backup: %+v", list)
	}
	deleteWorkflow(t, o.n8n, o.workflow, []string{"X-N8N-API-KEY", o.secrets(t).N8n.KingoKey})
	if code, _, errOut := o.kingo(o.dir, "undo", "--to", filepath.Base(list[0].Dir), "--what", "n8n"); code != 0 || !o.there(t) {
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
	o.add(t, "n8n")
	if p := o.own(); p.Apps.Offset != before.Apps.Offset {
		t.Errorf("other ports: %+v, before %+v", p.Apps, before.Apps)
	}
	if code, _, errOut := o.kingo(o.dir, "up"); code != 0 || !o.there(t) {
		t.Errorf("n8n again: %d %s", code, errOut)
	}

	// a course's apps do not start beside them
	other := o.course("other-2027", "qdrant")
	if code, _, errOut := o.kingo(other, "up"); code != 1 || !strings.Contains(errOut, "the apps of thesis are running now.") {
		t.Errorf("a course beside them: %d %s", code, errOut)
	}

	// without data, the project goes
	o.wipe(t)
	if code, _, errOut := o.kingo(o.home, "projects", "remove", o.dir, "--yes"); code != 0 || o.own() != nil {
		t.Errorf("the project without data: %d %s", code, errOut)
	}
}

// A moment from before the data of a project's apps went: n8n gets its
// workflows, Langflow its database; the keys to the credentials and
// variables are gone, and kp says so. Before that, n8n comes to Langflow,
// which runs already. In a job of its own beside TestOwnAppsInPodman.
func TestOwnAppsFromBeforeInPodman(t *testing.T) {
	o, _, _ := startOwnApps(t, "langflow")
	o.add(t, "n8n")
	if code, _, errOut := o.kingo(o.dir, "up"); code != 0 {
		t.Fatal(errOut)
	}
	o.makeWorkflow(t)
	code, body := call(http.DefaultClient, "POST", o.langflow, `{"name":"Mine","data":{"nodes":[],"edges":[]}}`, "x-api-key", o.secrets(t).Langflow.APIKey)
	var flow struct{ ID string }
	if json.Unmarshal([]byte(body), &flow); code/100 != 2 || flow.ID == "" {
		t.Fatalf("flow: %d %.300s", code, body)
	}
	flowThere := func(t *testing.T) bool {
		code, _ := call(http.DefaultClient, "GET", o.langflow+flow.ID, "", "x-api-key", o.secrets(t).Langflow.APIKey)
		return code == 200
	}
	moment := filepath.Base(o.save(t)[0].Dir)

	o.wipe(t)
	if code, _, errOut := o.kingo(o.dir, "up"); code != 0 {
		t.Fatal(errOut)
	}
	for _, x := range []struct {
		app, note string
		back      func(*testing.T) bool
	}{
		{"n8n", "! Only the workflows of n8n came back, because its data was deleted since this moment.", o.there},
		{"langflow", "! Langflow cannot open the global variables from this moment that you made yourself, because its data was deleted since.", flowThere},
	} {
		code, out, errOut := o.kingo(o.dir, "undo", "--to", moment, "--what", x.app)
		if code != 0 || !x.back(t) || !strings.Contains(out, x.note) {
			t.Errorf("%s from before: %d %s %s\n%s", x.app, code, out, errOut, o.podmanOut(t, "logs", "--tail", "40", box(o.c, x.app)))
		}
	}
	if creds := credentialsAt(t, o.n8n, o.secrets(t)); len(creds) == 0 {
		t.Error("n8n has no credential for the project's key after the undo")
	}
}
