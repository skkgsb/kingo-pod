//go:build apps

package apps_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/backup"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
)

// TestAppsDataInPodman: what the apps hold, in a course of its own beside
// TestAppsInPodman: backups, kp undo, rows that point to executions, pack
// and load, and the beginning. In this order: each works on what the ones
// before it left. The course has the apps whose data a backup takes: n8n,
// Langflow and Qdrant, and Mail with its tables in classroom. Of
// CloudBeaver and Jupyter it takes nothing (see the table in internal/apps),
// so they stay out, and their images need no download here. A program that
// stays connected to classroom stands in for CloudBeaver (connected).
func TestAppsDataInPodman(t *testing.T) {
	w := newWorld(t)
	dir := w.course("apps-2027", "n8n", "langflow", "qdrant", "mail")
	c := "apps-2027" + course.PreviewSuffix
	w.giveKey(dir)
	w.giveOwnKeys(dir)
	w.up(t, dir)
	pg, n8n, lf := box(c, "postgres"), box(c, "n8n"), box(c, "langflow")
	w.someData(t, dir, c)

	t.Run("backups", func(t *testing.T) {
		// what kingo compares to see new versions of the apps: ps names
		// the image as kingo ran it
		ps := w.podmanOut(t, "ps", "--filter", "name=^"+n8n+"$", "--format", "{{.Image}}")
		img, _ := apps.Course{From: "2.0.0"}.Image("n8n")
		if ps != img.Ref() {
			t.Errorf("ps names n8n's image %q, kingo-pod ran %q", ps, img.Ref())
		}
		sec, _ := apps.LoadSecrets(w.places.AppsSecrets(c))
		wf := `{"name":"Triage","nodes":[{"parameters":{},"id":"0f6c1d2e-0000-4000-8000-000000000002","name":"Start","type":"n8n-nodes-base.manualTrigger","typeVersion":1,"position":[0,0]}],"connections":{},"settings":{}}`
		code, out := call(http.DefaultClient, "POST", n8nURL+"/api/v1/workflows", wf, "X-N8N-API-KEY", sec.N8n.KingoKey)
		var made struct{ ID string }
		if json.Unmarshal([]byte(out), &made); code != 200 || made.ID == "" {
			t.Fatalf("workflow: %d %.300s", code, out)
		}
		code, out = call(http.DefaultClient, "POST", langflowURL+"/api/v1/flows/", `{"name":"Reply","data":{"nodes":[],"edges":[]}}`, "x-api-key", sec.Langflow.APIKey)
		var flow struct{ ID string }
		if json.Unmarshal([]byte(out), &flow); code/100 != 2 || flow.ID == "" {
			t.Fatalf("flow: %d %.300s", code, out)
		}
		w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "classroom", "-qc",
			"CREATE TABLE public.mails (id serial PRIMARY KEY, subject text); INSERT INTO public.mails (subject) VALUES ('Where is my order?')")
		os.WriteFile(filepath.Join(dir, "notes.md"), []byte("my notes"), 0o644)

		save := func(args ...string) backup.About { t.Helper(); return w.saveBackup(t, dir, c, args...) }
		first := save()
		for _, part := range []string{backup.Files, backup.Database("classroom"), backup.Database("n8n"), backup.Database("langflow"),
			"n8n/" + made.ID + ".json", "langflow/" + flow.ID + ".json"} {
			if first.Parts[part] == "" {
				t.Errorf("no %s: %v", part, first.Parts)
			}
		}
		if len(first.Missing) > 0 || first.Executions {
			t.Errorf("first: %+v", first)
		}
		if n := len(first.Parts); n > 8 {
			t.Errorf("Langflow's examples in the backup? %d parts: %v", n, first.Parts)
		}

		// each dump goes back into an empty database
		for db, check := range map[string]string{
			"n8n":       `SELECT name FROM workflow_entity WHERE id = '` + made.ID + `'`,
			"langflow":  `SELECT name FROM flow WHERE id::text = '` + flow.ID + `'`,
			"classroom": `SELECT subject FROM public.mails`,
		} {
			raw, err := os.ReadFile(filepath.Join(first.Dir, filepath.FromSlash(backup.Database(db))))
			if err != nil {
				t.Fatal(err)
			}
			zr, err := gzip.NewReader(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			sql, _ := io.ReadAll(zr)
			if db == "n8n" && strings.Contains(string(sql), "COPY public.execution_entity (") {
				t.Errorf("n8n's dump has executions")
			}
			// each -c in a transaction of its own: DROP DATABASE cannot run in one with others
			w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "postgres", "-q", "-c", "DROP DATABASE IF EXISTS back", "-c", "CREATE DATABASE back")
			if out, err := w.podman(string(sql), "exec", "-i", pg, "psql", "-U", "kingo", "-d", "back", "-q", "-v", "ON_ERROR_STOP=1"); err != nil {
				t.Errorf("%s back into an empty database: %v %.2000s", db, err, out)
				continue
			}
			got := w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "back", "-qAtc", check)
			if want := map[string]string{"n8n": "Triage", "langflow": "Reply", "classroom": "Where is my order?"}[db]; got != want {
				t.Errorf("%s back: %q, want %q", db, got, want)
			}
		}

		// nothing changed, the apps restarted and set up again: the same
		// state (what n8n and Langflow write by themselves does not count)
		w.podmanOut(t, "restart", n8n, lf) // each with its own --stop-timeout (part 7g)
		if code, _, errOut := w.kingo(dir, "up"); code != 0 {
			t.Fatal(errOut)
		}
		second := save()
		if second.Same != first.Same {
			for part, sum := range second.Parts {
				if first.Parts[part] != sum && !strings.HasSuffix(part, ".json") {
					t.Errorf("%s changed though nothing did:\n%s", part, dumpDiff(t, first, second, part))
				}
			}
		}
		// executions on request
		if third := save("--executions"); third.Parts[backup.Executions] == "" || !third.Executions {
			t.Errorf("executions: %+v", third)
		}
	})

	// kingo undo (part 4g): a moment, then everything, one workflow and one
	// flow back, with their IDs
	t.Run("undo", func(t *testing.T) {
		sec, _ := apps.LoadSecrets(w.places.AppsSecrets(c))
		key := []string{"X-N8N-API-KEY", sec.N8n.KingoKey}
		lfKey := []string{"x-api-key", sec.Langflow.APIKey}
		wf := `{"name":"Undo me","nodes":[{"parameters":{},"id":"0f6c1d2e-0000-4000-8000-000000000003","name":"Start","type":"n8n-nodes-base.manualTrigger","typeVersion":1,"position":[0,0]}],"connections":{},"settings":{}}`
		code, out := call(http.DefaultClient, "POST", n8nURL+"/api/v1/workflows", wf, key...)
		var made struct{ ID string }
		if json.Unmarshal([]byte(out), &made); code != 200 || made.ID == "" {
			t.Fatalf("workflow: %d %.300s", code, out)
		}
		code, out = call(http.DefaultClient, "POST", langflowURL+"/api/v1/flows/", `{"name":"Back","data":{"nodes":[],"edges":[]}}`, lfKey...)
		var flow struct{ ID string }
		if json.Unmarshal([]byte(out), &flow); code/100 != 2 || flow.ID == "" {
			t.Fatalf("flow: %d %.300s", code, out)
		}
		w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "classroom", "-qc", "CREATE TABLE public.undo_rows (id int); INSERT INTO public.undo_rows VALUES (1)")
		os.WriteFile(filepath.Join(dir, "undo.md"), []byte("as it was"), 0o644)
		newCollection(t, sec, "undo_me", 2)
		qdrantBefore := collections(t, sec)
		if code, _, errOut := w.kingo(dir, "undo", "--to", "now"); code != 0 {
			t.Fatal(errOut)
		}
		list, _ := backup.List(w.places.Backups(c))
		saved := filepath.Base(list[0].Dir)
		if list[0].Why != backup.Saved || len(list[0].Missing) > 0 || list[0].Parts[backup.Snapshot("qdrant", "undo_me")] == "" {
			t.Fatalf("saved: %+v", list[0])
		}

		// then all of it changes
		if code, out := call(http.DefaultClient, "DELETE", n8nURL+"/api/v1/workflows/"+made.ID, "", key...); code != 200 {
			t.Fatalf("delete the workflow: %d %.300s", code, out)
		}
		if code, out := call(http.DefaultClient, "PATCH", langflowURL+"/api/v1/flows/"+flow.ID, `{"name":"Changed"}`, lfKey...); code != 200 {
			t.Fatalf("change the flow: %d %.300s", code, out)
		}
		w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "classroom", "-qc", "INSERT INTO public.undo_rows VALUES (2)")
		os.WriteFile(filepath.Join(dir, "undo.md"), []byte("changed"), 0o644)
		qdrantCall(sec, "DELETE", "/collections/undo_me", "")
		newCollection(t, sec, "later", 1)
		w.connected(t, pg)

		code, out, errOut := w.kingo(dir, "undo", "--to", saved, "--what", "everything")
		if code != 0 || !strings.Contains(out, "✓ kingo-pod brought back ") {
			t.Fatalf("everything: %d %s %s", code, out, errOut)
		}
		sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
		if code, out := call(http.DefaultClient, "GET", n8nURL+"/api/v1/workflows/"+made.ID, "", "X-N8N-API-KEY", sec.N8n.KingoKey); code != 200 || !strings.Contains(out, `"name":"Undo me"`) {
			t.Errorf("the workflow: %d %.300s", code, out)
		}
		if code, out := call(http.DefaultClient, "GET", langflowURL+"/api/v1/flows/"+flow.ID, "", "x-api-key", sec.Langflow.APIKey); code != 200 || !strings.Contains(out, `"name":"Back"`) {
			t.Errorf("the flow: %d %.300s", code, out)
		}
		if rows := w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "classroom", "-qAtc", "SELECT count(*) FROM public.undo_rows"); rows != "1" {
			t.Errorf("classroom: %s rows", rows)
		}
		if data, _ := os.ReadFile(filepath.Join(dir, "undo.md")); string(data) != "as it was" {
			t.Errorf("undo.md: %q", data)
		}
		// Qdrant's collections as they were: undo_me back, later gone (part 6d)
		if got := collections(t, sec); !maps.Equal(got, qdrantBefore) {
			t.Errorf("Qdrant: %v, want %v", got, qdrantBefore)
		}
		testClassroom(t, sec) // n8n decrypts its credentials, PostgreSQL takes the passwords
		if !slices.ContainsFunc(func() []backup.About { l, _ := backup.List(w.places.Backups(c)); return l }(), func(b backup.About) bool { return b.Why == backup.Undo }) {
			t.Error("no moment before the undo")
		}

		// one workflow and one flow, each gone, come back with their IDs
		key, lfKey = []string{"X-N8N-API-KEY", sec.N8n.KingoKey}, []string{"x-api-key", sec.Langflow.APIKey}
		call(http.DefaultClient, "DELETE", n8nURL+"/api/v1/workflows/"+made.ID, "", key...)
		call(http.DefaultClient, "DELETE", langflowURL+"/api/v1/flows/"+flow.ID, "", lfKey...)
		for _, what := range []string{"n8n/" + made.ID, "langflow/" + flow.ID} {
			if code, out, errOut := w.kingo(dir, "undo", "--to", saved, "--what", what); code != 0 {
				t.Errorf("%s: %d %s %s", what, code, out, errOut)
			}
		}
		if code, out := call(http.DefaultClient, "GET", n8nURL+"/api/v1/workflows/"+made.ID, "", key...); code != 200 || !strings.Contains(out, `"name":"Undo me"`) {
			t.Errorf("one workflow: %d %.300s", code, out)
		}
		if code, out := call(http.DefaultClient, "GET", langflowURL+"/api/v1/flows/"+flow.ID, "", lfKey...); code != 200 || !strings.Contains(out, `"name":"Back"`) {
			t.Errorf("one flow: %d %.300s", code, out)
		}
	})

	// a dump without the executions goes back, though rows point to them
	// (code review of 4g): n8n's own such keys, for the record, and one of
	// ours, as n8n's evaluations point to their executions
	t.Run("rows that point to executions", func(t *testing.T) {
		fks := w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "n8n", "-qAtc",
			`SELECT conrelid::regclass || ' -> ' || confrelid::regclass FROM pg_constraint WHERE contype = 'f' `+
				`AND confrelid::regclass::text LIKE 'execution%' AND conrelid::regclass::text NOT LIKE 'execution%' ORDER BY 1`)
		t.Logf("n8n's foreign keys from other tables into its executions:\n%s", fks)
		w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "n8n", "-qc",
			"CREATE TABLE execution_kingo_probe (id int PRIMARY KEY); CREATE TABLE kingo_probe_ref (eid int REFERENCES execution_kingo_probe (id)); "+
				"INSERT INTO execution_kingo_probe VALUES (1); INSERT INTO kingo_probe_ref VALUES (1)")
		if code, _, errOut := w.kingo(dir, "undo", "--to", "now"); code != 0 {
			t.Fatal(errOut)
		}
		list, _ := backup.List(w.places.Backups(c))
		code, out, errOut := w.kingo(dir, "undo", "--to", filepath.Base(list[0].Dir), "--what", "n8n")
		if code != 0 {
			t.Fatalf("n8n back: %d %s %s", code, out, errOut)
		}
		if got := w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "n8n", "-qAtc", "SELECT count(*) FROM kingo_probe_ref"); got != "1" {
			t.Errorf("rows that point to executions: %s", got)
		}
		w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "n8n", "-qc", "DROP TABLE kingo_probe_ref, execution_kingo_probe")
	})

	// Pack into one file, n8n anew (as on a new laptop: other IDs of the
	// credentials), then Load a packed file: the workflow and the flow come
	// back with their IDs, the workflow's credential by its name (part 4h)
	t.Run("pack and load", func(t *testing.T) {
		sec, _ := apps.LoadSecrets(w.places.AppsSecrets(c))
		key := []string{"X-N8N-API-KEY", sec.N8n.KingoKey}
		credID := func() string {
			t.Helper()
			_, out := call(http.DefaultClient, "GET", n8nURL+"/api/v1/credentials?limit=250", "", key...)
			var list struct {
				Data []struct{ ID, Name, Type string }
			}
			json.Unmarshal([]byte(out), &list)
			for _, cr := range list.Data {
				if cr.Name == "PostgreSQL (classroom)" {
					return cr.ID
				}
			}
			t.Fatalf("no credential classroom: %.500s", out)
			return ""
		}
		wf := `{"name":"Packed","nodes":[{"parameters":{"operation":"executeQuery","query":"SELECT 1"},"id":"0f6c1d2e-0000-4000-8000-000000000004","name":"Query",` +
			`"type":"n8n-nodes-base.postgres","typeVersion":2.5,"position":[0,0],"credentials":{"postgres":{"id":"` + credID() + `","name":"classroom"}}}],"connections":{},"settings":{}}`
		code, out := call(http.DefaultClient, "POST", n8nURL+"/api/v1/workflows", wf, key...)
		var made struct{ ID string }
		if json.Unmarshal([]byte(out), &made); code != 200 || made.ID == "" {
			t.Fatalf("workflow: %d %.300s", code, out)
		}
		// two more: all go back with one import (step 5, part 5a)
		var more []string
		for _, name := range []string{"Packed 2", "Packed 3"} {
			code, out := call(http.DefaultClient, "POST", n8nURL+"/api/v1/workflows", `{"name":"`+name+`","nodes":[{"parameters":{},"id":"0f6c1d2e-0000-4000-8000-00000000000`+name[len(name)-1:]+
				`","name":"Start","type":"n8n-nodes-base.manualTrigger","typeVersion":1,"position":[0,0]}],"connections":{},"settings":{}}`, key...)
			var w struct{ ID string }
			if json.Unmarshal([]byte(out), &w); code != 200 || w.ID == "" {
				t.Fatalf("%s: %d %.300s", name, code, out)
			}
			more = append(more, w.ID)
		}
		code, out = call(http.DefaultClient, "POST", langflowURL+"/api/v1/flows/", `{"name":"Packed flow","data":{"nodes":[],"edges":[]}}`, "x-api-key", sec.Langflow.APIKey)
		var flow struct{ ID string }
		if json.Unmarshal([]byte(out), &flow); code/100 != 2 || flow.ID == "" {
			t.Fatalf("flow: %d %.300s", code, out)
		}
		os.WriteFile(filepath.Join(dir, "packed.md"), []byte("as packed"), 0o644)
		code, out, errOut := w.kingo(dir, "projects", "pack", dir)
		if code != 0 || !strings.Contains(out, "✓ kingo-pod packed ") {
			t.Fatalf("pack: %d %s %s", code, out, errOut)
		}
		file := strings.TrimSpace(out[strings.LastIndex(out, "kp projects load ")+len("kp projects load "):])
		file = strings.Replace(file, "~", w.places.Home, 1)

		if code, out, errOut := w.kingo(dir, "undo", "--to", "beginning", "--what", "n8n"); code != 0 {
			t.Fatalf("n8n anew: %d %s %s", code, out, errOut)
		}
		sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
		key = []string{"X-N8N-API-KEY", sec.N8n.KingoKey}
		call(http.DefaultClient, "DELETE", langflowURL+"/api/v1/flows/"+flow.ID, "", "x-api-key", sec.Langflow.APIKey)
		os.WriteFile(filepath.Join(dir, "packed.md"), []byte("changed"), 0o644)

		began := time.Now()
		code, out, errOut = w.kingo(dir, "projects", "load", file, dir)
		if code != 0 || !strings.Contains(out, "✓ kingo-pod loaded ") {
			t.Fatalf("load: %d %s %s", code, out, errOut)
		}
		t.Logf("the load took %s", time.Since(began).Round(time.Second))
		for i, id := range more {
			if code, out := call(http.DefaultClient, "GET", n8nURL+"/api/v1/workflows/"+id, "", key...); code != 200 || !strings.Contains(out, fmt.Sprintf(`"name":"Packed %d"`, i+2)) {
				t.Errorf("workflow %s: %d %.300s", id, code, out)
			}
		}
		code, out = call(http.DefaultClient, "GET", n8nURL+"/api/v1/workflows/"+made.ID, "", key...)
		if want := `"postgres":{"id":"` + credID() + `"`; code != 200 || !strings.Contains(out, `"name":"Packed"`) || !strings.Contains(out, want) {
			t.Errorf("the workflow, with %s: %d %.800s", want, code, out)
		}
		if code, out := call(http.DefaultClient, "GET", langflowURL+"/api/v1/flows/"+flow.ID, "", "x-api-key", sec.Langflow.APIKey); code != 200 || !strings.Contains(out, `"name":"Packed flow"`) {
			t.Errorf("the flow: %d %.300s", code, out)
		}
		if data, _ := os.ReadFile(filepath.Join(dir, "packed.md")); string(data) != "as packed" {
			t.Errorf("packed.md: %q", data)
		}
	})

	// the beginning: n8n, Langflow and classroom anew, with the course's
	// data and its templates (part 4h); n8n keeps the key that locks its
	// credentials
	t.Run("the beginning", func(t *testing.T) {
		n8nKey := w.podmanOut(t, "exec", n8n, "cat", "/home/node/.n8n/config")
		src := filepath.Join(w.home, "courses", "apps-2027")
		os.MkdirAll(filepath.Join(src, "app-templates", "n8n"), 0o755)
		os.MkdirAll(filepath.Join(src, "app-templates", "langflow"), 0o755)
		os.WriteFile(filepath.Join(src, "app-templates", "n8n", "welcome.json"), []byte(`{"id":"kingoWelcome0001","name":"Welcome","nodes":[{"parameters":{},`+
			`"id":"0f6c1d2e-0000-4000-8000-000000000005","name":"Start","type":"n8n-nodes-base.manualTrigger","typeVersion":1,"position":[0,0]}],"connections":{},"settings":{}}`), 0o644)
		os.WriteFile(filepath.Join(src, "app-templates", "langflow", "welcome.json"), []byte(`{"id":"7d1b6a0e-5c3f-4e2a-9b8d-0a1b2c3d4e5f","name":"Welcome flow","data":{"nodes":[],"edges":[]}}`), 0o644)
		os.MkdirAll(filepath.Join(src, "course-data"), 0o755)
		os.WriteFile(filepath.Join(src, "course-data", "01-tables.sql"), []byte("CREATE TABLE public.products (id int PRIMARY KEY, name text);\n"), 0o644)
		os.WriteFile(filepath.Join(src, "course-data", "products.csv"), []byte("id,name\n1,Espresso\n2,\"Latte, large\"\n"), 0o644)
		// a schema of the course's own (code review of step 4)
		os.WriteFile(filepath.Join(src, "course-data", "02-mail.sql"), []byte("CREATE SCHEMA mail;\nCREATE TABLE mail.inbox (id int PRIMARY KEY, subject text);\n"), 0o644)
		os.WriteFile(filepath.Join(src, "course-data", "mail.inbox.csv"), []byte("id,subject\n1,Hello\n"), 0o644)
		if code, out, errOut := w.kingo(w.home, "course", "preview", src); code != 0 || !strings.Contains(out, "course-data/ changed") {
			t.Fatalf("preview: %d %s %s", code, out, errOut)
		}
		w.connected(t, pg)
		code, out, errOut := w.kingo(dir, "undo", "--to", "beginning", "--what", "everything")
		if code != 0 || !strings.Contains(out, "✓ kingo-pod started n8n, Langflow, Qdrant and course data anew, as at the start of the course.") {
			t.Fatalf("everything: %d %s %s", code, out, errOut)
		}
		sec, _ := apps.LoadSecrets(w.places.AppsSecrets(c))
		// only the course's templates, with their IDs
		code, out = call(http.DefaultClient, "GET", n8nURL+"/api/v1/workflows", "", "X-N8N-API-KEY", sec.N8n.KingoKey)
		var wfs struct{ Data []struct{ ID, Name string } }
		if json.Unmarshal([]byte(out), &wfs); code != 200 || len(wfs.Data) != 1 || wfs.Data[0].ID != "kingoWelcome0001" || wfs.Data[0].Name != "Welcome" {
			t.Errorf("n8n's workflows: %d %.500s", code, out)
		}
		code, out = call(http.DefaultClient, "GET", langflowURL+"/api/v1/flows/?get_all=true&remove_example_flows=true", "", "x-api-key", sec.Langflow.APIKey)
		var flows []struct{ ID, Name string }
		if json.Unmarshal([]byte(out), &flows); code != 200 || len(flows) != 1 || flows[0].ID != "7d1b6a0e-5c3f-4e2a-9b8d-0a1b2c3d4e5f" || flows[0].Name != "Welcome flow" {
			t.Errorf("Langflow's flows: %d %.500s", code, out)
		}
		if ids := credentials(t, sec); ids["PostgreSQL (classroom) postgres"] == "" || ids["OpenRouter (your key) openRouterApi"] == "" {
			t.Errorf("credentials: %v", ids)
		}
		testClassroom(t, sec)
		if got := collections(t, sec); len(got) != 0 {
			t.Errorf("Qdrant kept %v", got)
		}
		if w.podmanOut(t, "exec", n8n, "cat", "/home/node/.n8n/config") != n8nKey {
			t.Error("n8n has a new key")
		}
		if got := w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "classroom", "-qAtc", "SELECT string_agg(name, '|' ORDER BY id) FROM public.products"); got != "Espresso|Latte, large" {
			t.Errorf("the course data: %q", got)
		}
		if got := w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "classroom", "-qAtc", "SELECT to_regclass('public.undo_rows') IS NULL"); got != "t" {
			t.Error("classroom kept what was written there")
		}
		// the agent reads the course's tables
		if out, err := w.podman("", "exec", "-e", "PGPASSWORD="+sec.Postgres.Agent, pg, "psql", "-h", "127.0.0.1", "-U", "agent", "-d", "classroom", "-qAtc", "SELECT count(*) FROM public.products"); err != nil || out != "2" {
			t.Errorf("the agent reads products: %v %s", err, out)
		}
		// in the course's own schema: the agent reads, n8n's role writes
		if out, err := w.podman("", "exec", "-e", "PGPASSWORD="+sec.Postgres.Agent, pg, "psql", "-h", "127.0.0.1", "-U", "agent", "-d", "classroom", "-qAtc", "SELECT subject FROM mail.inbox"); err != nil || out != "Hello" {
			t.Errorf("the agent reads mail.inbox: %v %s", err, out)
		}
		if out, err := w.podman("", "exec", "-e", "PGPASSWORD="+sec.Postgres.Student, pg, "psql", "-h", "127.0.0.1", "-U", "student", "-d", "classroom", "-qAtc", "INSERT INTO mail.inbox VALUES (2, 'Re: Hello')"); err != nil {
			t.Errorf("n8n's role writes mail.inbox: %v %s", err, out)
		}
	})
}

// someData puts something into every app of the course c before its first
// backup: a run of a workflow in n8n, a collection in Qdrant, tables with
// serial ids of the course's and of the agent's, a function of the agent's
// and a mail proposed in classroom, and a notebook in the project. And a
// program that is connected to classroom all the time (connected).
func (w *world) someData(t *testing.T, dir, c string) {
	t.Helper()
	sec, err := apps.LoadSecrets(w.places.AppsSecrets(c))
	if err != nil {
		t.Fatal(err)
	}
	// a run that succeeds: n8n writes the first failure of a workflow into
	// its database a moment after the run, and the second backup would find
	// it (CI run 47505832790)
	if code, out, why := hookRun(t, sec, "Before the backups", "kingo-data-01", map[string]any{"name": "Langflow", "type": "n8n-nodes-base.httpRequest", "typeVersion": 4.2,
		"parameters": map[string]any{"url": "http://langflow:7860/health", "options": map[string]any{}}}); code != 200 {
		t.Fatalf("a run: %d %.500s\nits error: %.1000s", code, out, why)
	}
	newCollection(t, sec, "notes", 3)
	pg := box(c, "postgres")
	// what Langflow writes by itself a moment after its first start: an MCP
	// server for its Starter Project, with a key. Before the first backup,
	// or the second one finds it (CI run 53098214257).
	for end := time.Now().Add(time.Minute); w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "langflow", "-qAtc", "SELECT count(*) FROM mcp_server") == "0"; time.Sleep(time.Second) {
		if time.Now().After(end) {
			t.Fatal("Langflow made no MCP server for its Starter Project")
		}
	}
	w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "classroom", "-v", "ON_ERROR_STOP=1", "-qc",
		"CREATE TABLE public.orders (id serial PRIMARY KEY, x int); INSERT INTO public.orders (x) VALUES (1); "+
			"INSERT INTO n8n_workshop_mail.outbox (mode, to_addrs, subject, body) VALUES ('send', ARRAY['student@example.org'], 'Hello', 'A test')")
	w.podmanOut(t, "exec", "-e", "PGPASSWORD="+sec.Postgres.Agent, pg, "psql", "-h", "127.0.0.1", "-U", "agent", "-d", "classroom", "-v", "ON_ERROR_STOP=1", "-qc",
		"CREATE TABLE project.mine (id serial PRIMARY KEY, x int); INSERT INTO project.mine (x) VALUES (1); "+
			"CREATE FUNCTION project.k7(i int) RETURNS int LANGUAGE sql BEGIN ATOMIC SELECT CASE WHEN i > 0 THEN i END; END")
	w.podmanOut(t, "exec", "-d", "-e", "PGPASSWORD="+sec.Postgres.Student, pg, "sh", "-c",
		`while :; do psql -h 127.0.0.1 -U student -d classroom -c "SELECT pg_sleep(600)"; sleep 1; done`)
	os.MkdirAll(filepath.Join(dir, "notebooks"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "notebooks", "week-1.ipynb"), []byte(notebook("python3", "python", "print('kingo')")), 0o644); err != nil {
		t.Fatal(err)
	}
}

// connected waits until the program of someData has its session in
// classroom. As CloudBeaver and a student's own programs do, it connects
// again when kp undo ends that session to put another classroom in place.
func (w *world) connected(t *testing.T, pg string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
		if w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "postgres", "-qAtc",
			"SELECT count(*) FROM pg_stat_activity WHERE datname = 'classroom' AND usename = 'student' AND query LIKE '%pg_sleep%'") != "0" {
			return
		}
	}
	t.Error("no program is connected to classroom")
}
