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

// A project without a course, with apps the student chose (Frank, 24 Dec
// 2026): they run at ports of their own, n8n gets the project's key, a
// workflow comes back from a backup and with the app after it was away,
// and the project stays as long as its data does.
func TestOwnAppsInPodman(t *testing.T) {
	w := newWorld(t)
	dir := filepath.Join(w.home, "projects", "thesis")
	if code, _, errOut := w.kingo(w.home, "projects", "new", dir); code != 0 {
		t.Fatal(errOut)
	}
	w.giveKey(dir)
	if code, out, errOut := w.kingo(dir, "projects", "apps", "add", "n8n", "qdrant"); code != 0 || !strings.Contains(out, "✓ The project thesis has these apps now: n8n, Qdrant, with PostgreSQL.") {
		t.Fatalf("add: %d %s %s", code, out, errOut)
	}
	out, _ := w.up(t, dir)
	if !strings.Contains(out, "✓ The apps of thesis are running.") {
		t.Errorf("up: %s", out)
	}
	own := func() *project.Project {
		t.Helper()
		l, err := project.Load(w.places.ProjectsFile())
		if err != nil {
			t.Fatal(err)
		}
		p, _ := l.Find(dir, w.home)
		return p
	}
	p := own()
	c := p.AppsName()
	n8n := fmt.Sprintf("http://127.0.0.1:%d", 5678+p.Apps.Offset)
	sec, err := apps.LoadSecrets(w.places.AppsSecrets(c))
	if err != nil {
		t.Fatal(err)
	}
	running := func(want ...string) {
		t.Helper()
		var got []string
		for name, s := range w.ids(c) {
			if strings.HasSuffix(s, "running") {
				got = append(got, strings.TrimPrefix(name, box(c, "")))
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("running: %v, want %v", got, want)
		}
	}
	running("n8n", "n8n-runners", "postgres", "qdrant")
	if creds := credentialsAt(t, n8n, sec); len(creds) == 0 {
		t.Error("n8n has no credential for the project's key")
	}

	// the agent's own key makes a workflow, and a backup holds it
	wf := `{"name":"Mine","nodes":[{"parameters":{},"id":"0f6c1d2e-0000-4000-8000-000000000009","name":"Start","type":"n8n-nodes-base.manualTrigger","typeVersion":1,"position":[0,0]}],"connections":{},"settings":{}}`
	code, body := call(http.DefaultClient, "POST", n8n+"/api/v1/workflows", wf, "X-N8N-API-KEY", sec.N8n.AgentKey)
	var made struct{ ID string }
	if json.Unmarshal([]byte(body), &made); code != 200 || made.ID == "" {
		t.Fatalf("workflow: %d %.300s", code, body)
	}
	there := func() bool {
		sec, _ := apps.LoadSecrets(w.places.AppsSecrets(c)) // n8n anew has new keys
		code, _ := call(http.DefaultClient, "GET", n8n+"/api/v1/workflows/"+made.ID, "", "X-N8N-API-KEY", sec.N8n.KingoKey)
		return code == 200
	}
	if code, _, errOut := w.kingo(dir, "undo", "--to", "now"); code != 0 {
		t.Fatal(errOut)
	}
	list, _ := backup.List(w.places.ProjectBackups(p.ID))
	if len(list) != 1 || list[0].Parts["n8n/"+made.ID+".json"] == "" || len(list[0].Missing) > 0 {
		t.Fatalf("the backup: %+v", list)
	}
	deleteWorkflow(t, n8n, made.ID, []string{"X-N8N-API-KEY", sec.N8n.KingoKey})
	if code, _, errOut := w.kingo(dir, "undo", "--to", filepath.Base(list[0].Dir), "--what", "n8n"); code != 0 || !there() {
		t.Errorf("undo: %d %s", code, errOut)
	}

	// Qdrant goes, and what is in its volume stays; then n8n too
	if code, out, errOut := w.kingo(dir, "projects", "apps", "remove", "qdrant"); code != 0 || !strings.Contains(out, "✓ kingo-pod stopped what thesis no longer has: Qdrant. The data stays.") {
		t.Errorf("remove Qdrant: %d %s %s", code, out, errOut)
	}
	running("n8n", "n8n-runners", "postgres")
	w.podmanOut(t, "volume", "inspect", box(c, "qdrant"))
	if code, out, errOut := w.kingo(dir, "projects", "apps", "remove", "n8n"); code != 0 || !strings.Contains(out, "The apps of thesis keep their data in Podman") {
		t.Errorf("remove n8n: %d %s %s", code, out, errOut)
	}
	running()
	if code, _, errOut := w.kingo(w.home, "projects", "remove", dir, "--yes"); code != 1 || !strings.Contains(errOut, "the project thesis stays, because its apps have data") || own() == nil {
		t.Errorf("the project with data: %d %s", code, errOut)
	}
	if code, _, errOut := w.kingo(dir, "projects", "apps", "add", "n8n", "langflow"); code != 0 {
		t.Fatal(errOut)
	}
	if q := own(); q.Apps.Offset != p.Apps.Offset {
		t.Errorf("other ports: %+v", q.Apps)
	}
	if code, _, errOut := w.kingo(dir, "up"); code != 0 || !there() {
		t.Errorf("n8n again: %d %s", code, errOut)
	}
	langflow := fmt.Sprintf("http://127.0.0.1:%d/api/v1/flows/", 7860+p.Apps.Offset)
	sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
	code, body = call(http.DefaultClient, "POST", langflow, `{"name":"Mine","data":{"nodes":[],"edges":[]}}`, "x-api-key", sec.Langflow.APIKey)
	var flow struct{ ID string }
	if json.Unmarshal([]byte(body), &flow); code/100 != 2 || flow.ID == "" {
		t.Fatalf("flow: %d %.300s", code, body)
	}
	flowThere := func() bool {
		sec, _ := apps.LoadSecrets(w.places.AppsSecrets(c))
		code, _ := call(http.DefaultClient, "GET", langflow+flow.ID, "", "x-api-key", sec.Langflow.APIKey)
		return code == 200
	}
	if code, _, errOut := w.kingo(dir, "undo", "--to", "now"); code != 0 {
		t.Fatal(errOut)
	}
	if list, _ = backup.List(w.places.ProjectBackups(p.ID)); len(list[0].Missing) > 0 {
		t.Fatalf("the backup: %+v", list[0])
	}

	// a course's apps do not start beside them
	other := w.course("other-2027", "qdrant")
	if code, _, errOut := w.kingo(other, "up"); code != 1 || !strings.Contains(errOut, "the apps of thesis are running now.") {
		t.Errorf("a course beside them: %d %s", code, errOut)
	}

	// the data goes, as when the student types the name
	wipe := func() {
		t.Helper()
		w.down(t, dir)
		for name := range w.ids(c) {
			w.podmanOut(t, "rm", "-f", name)
		}
		for _, v := range strings.Fields(w.podmanOut(t, "volume", "ls", "-q", "--filter", "label=io.kp.course="+c)) {
			w.podmanOut(t, "volume", "rm", v)
		}
	}
	// a moment from before: n8n gets its workflows, Langflow its database;
	// the keys to the credentials and variables are gone
	wipe()
	if code, _, errOut := w.kingo(dir, "up"); code != 0 {
		t.Fatal(errOut)
	}
	for _, x := range []struct {
		app, note string
		back      func() bool
	}{
		{"n8n", "! Only the workflows of n8n came back, because its data was deleted since this moment.", there},
		{"langflow", "! Langflow cannot open the global variables from this moment that you made yourself, because its data was deleted since.", flowThere},
	} {
		code, out, errOut := w.kingo(dir, "undo", "--to", filepath.Base(list[0].Dir), "--what", x.app)
		if code != 0 || !x.back() || !strings.Contains(out, x.note) {
			t.Errorf("%s from before: %d %s %s\n%s", x.app, code, out, errOut, w.podmanOut(t, "logs", "--tail", "40", box(c, x.app)))
		}
	}
	sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
	if creds := credentialsAt(t, n8n, sec); len(creds) == 0 {
		t.Error("n8n has no credential for the project's key after the undo")
	}
	// without data, the project goes
	wipe()
	if code, _, errOut := w.kingo(w.home, "projects", "remove", dir, "--yes"); code != 0 || own() != nil {
		t.Errorf("the project without data: %d %s", code, errOut)
	}
}
