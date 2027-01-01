//go:build apps

package apps_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/backup"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
)

// mbURL is Metabase's address in the course bi-2027 (ports +2029).
const mbURL = "http://127.0.0.1:5029"

// mbLogin logs in to Metabase as the student, with what kingo-pod noted.
func mbLogin(sec apps.Secrets) (int, string) {
	body, _ := json.Marshal(map[string]string{"username": sec.Metabase.Email, "password": sec.Metabase.Password})
	return call(http.DefaultClient, "POST", mbURL+"/api/session", string(body))
}

// mbMemory is what Metabase's container holds in memory that is its own,
// not the files it read (cgroup v2, memory.stat "anon"): what App.Memory
// stands for.
func mbMemory(t *testing.T, w *world, mb string) string {
	stat, _ := w.podman("", "exec", mb, "cat", "/sys/fs/cgroup/memory.stat")
	for _, l := range strings.Split(stat, "\n") {
		if v, ok := strings.CutPrefix(l, "anon "); ok {
			n, _ := strconv.ParseInt(v, 10, 64)
			return fmt.Sprintf("%d MiB", n>>20)
		}
	}
	return "unknown: " + stat
}

// TestMetabaseInPodman: Metabase in a course of its own (part 7b), beside
// the others: set up without clicks, with classroom as the role student,
// nothing that goes out by itself, its database in the backups and in kp
// undo, stopped and started, PostgreSQL made anew, a lost secrets file that
// costs no question, and its AI. What it takes on the disk and in memory
// goes into the log, for App.Disk and App.Memory.
//
// The CI runs its subtests in two jobs (apps-metabase and
// apps-metabase-anew in kingo2.yml): those from "down, then up" on need
// nothing the ones before them left.
func TestMetabaseInPodman(t *testing.T) {
	w := newWorld(t)
	dir := w.course("bi-2027", "metabase") // ports +2029
	c := "bi-2027" + course.PreviewSuffix
	pg, mb := box(c, "postgres"), box(c, "metabase")
	_, errOut := w.up(t, dir)
	for _, want := range []string{"kingo-pod is downloading Metabase v0.64.10 …", "✓ Metabase is running at http://localhost:5029"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("up did not say %q", want)
		}
	}
	if strings.Contains(errOut, "could not set up Metabase") {
		t.Fatalf("up:\n%s", errOut)
	}
	t.Logf("the images:\n%s", w.podmanOut(t, "images", "--format", "{{.Repository}}:{{.Tag}} {{.Size}}"))
	// the course's data
	w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "classroom", "-qc",
		"CREATE TABLE public.sales (id int PRIMARY KEY, amount numeric); INSERT INTO public.sales VALUES (1, 10), (2, 32)")

	sec, _ := apps.LoadSecrets(w.places.AppsSecrets(c))
	key := func() []string { return []string{"X-API-Key", sec.Metabase.KingoKey} }
	get := func(t *testing.T, path string, out any) {
		t.Helper()
		code, body := call(http.DefaultClient, "GET", mbURL+path, "", key()...)
		if code != 200 || json.Unmarshal([]byte(body), out) != nil {
			t.Fatalf("GET %s: %d %.300s", path, code, body)
		}
	}
	post := func(t *testing.T, path string, body any) int {
		t.Helper()
		data, _ := json.Marshal(body)
		code, out := call(http.DefaultClient, "POST", mbURL+path, string(data), key()...)
		var made struct{ ID int }
		if json.Unmarshal([]byte(out), &made); code != 200 || made.ID == 0 {
			t.Fatalf("POST %s: %d %.300s", path, code, out)
		}
		return made.ID
	}
	// databases are the ids of classroom and of the agents' connection
	databases := func(t *testing.T) (classroom, agents int) {
		t.Helper()
		var list struct {
			Data []struct {
				ID     int
				Name   string
				Engine string
			}
		}
		get(t, "/api/database", &list)
		// no sample database either; the agents' beside it
		if len(list.Data) != 2 || list.Data[0].Name != "classroom" || list.Data[0].Engine != "postgres" || list.Data[1].Name != apps.MetabaseAgentsDB {
			t.Fatalf("databases: %+v", list.Data)
		}
		return list.Data[0].ID, list.Data[1].ID
	}
	classroom := func(t *testing.T) int {
		t.Helper()
		id, _ := databases(t)
		return id
	}
	// synced has Metabase look for the tables of its connection id, until
	// it knows sales, with its columns looked at (its fingerprints)
	synced := func(t *testing.T, id int) {
		t.Helper()
		if code, out := call(http.DefaultClient, "POST", fmt.Sprintf("%s/api/database/%d/sync_schema", mbURL, id), "", key()...); code != 200 {
			t.Fatalf("sync: %d %.300s", code, out)
		}
		out := ""
		for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(2 * time.Second) {
			_, out = call(http.DefaultClient, "GET", fmt.Sprintf("%s/api/database/%d/metadata", mbURL, id), "", key()...)
			if strings.Contains(out, `"name":"sales"`) && strings.Contains(out, `"distinct-count"`) {
				return
			}
		}
		t.Fatalf("Metabase did not find the table sales: %.500s", out)
	}
	question := func(t *testing.T, name string) int {
		t.Helper()
		return post(t, "/api/card", map[string]any{"name": name, "type": "question", "display": "table", "visualization_settings": map[string]any{},
			"dataset_query": map[string]any{"database": classroom(t), "type": "native", "native": map[string]any{"query": "SELECT 1"}}})
	}
	asks := func(id int) (int, string) {
		return call(http.DefaultClient, "GET", mbURL+"/api/card/"+strconv.Itoa(id), "", key()...)
	}

	t.Run("the student's login; nothing goes out by itself", func(t *testing.T) {
		if code, out := mbLogin(sec); code != 200 || !strings.Contains(out, `"id"`) {
			t.Errorf("login as %s: %d %.300s", sec.Metabase.Email, code, out)
		}
		// the public settings, as the page reads them
		var props map[string]any
		if _, out := call(http.DefaultClient, "GET", mbURL+"/api/session/properties", ""); json.Unmarshal([]byte(out), &props) != nil {
			t.Fatalf("properties: %.300s", out)
		}
		for _, k := range []string{"anon-tracking-enabled", "ai-features-enabled?"} {
			if props[k] != false {
				t.Errorf("%s: %v", k, props[k])
			}
		}
		// a setting from the environment: GET /api/setting/<key> answers 204,
		// the list says where it comes from
		var settings []map[string]any
		get(t, "/api/setting", &settings)
		for _, s := range settings {
			switch k := s["key"]; k {
			case "anon-tracking-enabled", "check-for-updates", "ai-features-enabled?":
				if s["is_env_setting"] != true {
					t.Errorf("%s does not come from the environment: %v", k, s)
				}
			}
		}
		classroom(t)
		if _, out, _ := w.kingo(dir, "apps"); !strings.Contains(out, "Metabase") || !strings.Contains(out, "http://localhost:5029") {
			t.Errorf("kp apps:\n%s", out)
		}
	})

	t.Run("Metabase's own database: its role only", func(t *testing.T) {
		sql := func(user, pw, db string) error {
			_, err := w.podman("", "exec", "-e", "PGPASSWORD="+pw, pg, "psql", "-h", "127.0.0.1", "-U", user, "-d", db, "-qAtc", "SELECT 1")
			return err
		}
		if err := sql("metabase", sec.Postgres.Metabase, "metabase"); err != nil {
			t.Errorf("metabase into its database: %v", err)
		}
		for _, c := range [][3]string{{"agent", sec.Postgres.Agent, "metabase"}, {"student", sec.Postgres.Student, "metabase"}, {"metabase", sec.Postgres.Metabase, "n8n"}} {
			if sql(c[0], c[1], c[2]) == nil {
				t.Errorf("%s into %s", c[0], c[2])
			}
		}
	})

	t.Run("classroom, synced, as the role student", func(t *testing.T) {
		id := classroom(t)
		synced(t, id)
		query := func(sql string) (int, string) {
			body, _ := json.Marshal(map[string]any{"database": id, "type": "native", "native": map[string]any{"query": sql}})
			return call(http.DefaultClient, "POST", mbURL+"/api/dataset", string(body), key()...)
		}
		if code, out := query("SELECT sum(amount) AS total, current_user AS who FROM public.sales"); code/100 != 2 || !strings.Contains(out, `"rows":[[42,"student"]]`) {
			t.Errorf("a query: %d %.500s", code, out)
		}
		// Metabase marks its connection read-only, which does not stop
		// every write (its driver's source): the role decides. For the
		// record, as student may write
		code, out := query("INSERT INTO public.sales VALUES (3, 1) RETURNING id")
		t.Logf("a write through Metabase as student: %d %.300s", code, out)
		t.Logf("Metabase's own memory, warm: %s", mbMemory(t, w, mb))
		t.Logf("podman stats:\n%s", w.podmanOut(t, "stats", "--no-stream", "--format", "{{.Name}} {{.MemUsage}}"))
	})

	// the agents' key (Frank, 19 Dec 2026): limited, their connection as
	// agent and their collection only; with yours, the student's account's
	t.Run("the agents' key: their database and collection; with yours, all", func(t *testing.T) {
		sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
		if sec.Metabase.AgentKey == "" {
			t.Fatal("no key for the agents")
		}
		as := func(k, method, path string, body any) (int, string) {
			data, _ := json.Marshal(body)
			if body == nil {
				data = nil
			}
			return call(http.DefaultClient, method, mbURL+path, string(data), "X-API-Key", k)
		}
		var list struct {
			Data []struct {
				ID   int
				Name string
			}
		}
		get(t, "/api/database", &list)
		theirs := list.Data[1].ID
		var colls []struct {
			ID   any
			Name string
		}
		get(t, "/api/collection", &colls)
		coll := 0
		for _, cl := range colls {
			if id, ok := cl.ID.(float64); ok && cl.Name == apps.MetabaseAgentsCollection {
				coll = int(id)
			}
		}
		if coll == 0 {
			t.Fatalf("no collection for the agents: %+v", colls)
		}
		sql := func(k string, db int, q string) (int, string) {
			return as(k, "POST", "/api/dataset", map[string]any{"database": db, "type": "native", "native": map[string]any{"query": q}})
		}
		card := func(k string, db int, collection any) (int, string) {
			return as(k, "POST", "/api/card", map[string]any{"name": "By the agent", "type": "question", "display": "bar", "collection_id": collection,
				"visualization_settings": map[string]any{}, "dataset_query": map[string]any{"database": db, "type": "native", "native": map[string]any{"query": "SELECT id, amount FROM public.sales"}}})
		}
		agent := sec.Metabase.AgentKey
		if code, out := sql(agent, theirs, "SELECT sum(amount) AS total, current_user AS who FROM public.sales"); code/100 != 2 || !strings.Contains(out, `"agent"]]`) {
			t.Errorf("the agent's SQL: %d %.500s", code, out)
		}
		if code, out := sql(agent, theirs, "INSERT INTO public.sales VALUES (90, 1)"); code/100 == 2 && !strings.Contains(out, "permission denied") {
			t.Errorf("the agent writes the course's data through Metabase: %d %.500s", code, out)
		}
		if code, out := sql(agent, classroom(t), "SELECT 1"); code/100 == 2 && !strings.Contains(out, "permission") {
			t.Errorf("the agent's SQL on the student's connection: %d %.500s", code, out)
		}
		code, out := card(agent, theirs, coll)
		var made struct{ ID int }
		if json.Unmarshal([]byte(out), &made); code != 200 || made.ID == 0 {
			t.Fatalf("the agent's question: %d %.500s", code, out)
		}
		code, out = as(agent, "POST", "/api/dashboard", map[string]any{"name": "The agent's board", "collection_id": coll})
		var board struct{ ID int }
		if json.Unmarshal([]byte(out), &board); code != 200 || board.ID == 0 {
			t.Fatalf("the agent's dashboard: %d %.500s", code, out)
		}
		if code, out := as(agent, "PUT", fmt.Sprintf("/api/dashboard/%d", board.ID), map[string]any{"dashcards": []map[string]any{
			{"id": -1, "card_id": made.ID, "row": 0, "col": 0, "size_x": 12, "size_y": 6}}}); code != 200 || !strings.Contains(out, fmt.Sprintf(`"card_id":%d`, made.ID)) {
			t.Errorf("the question on the dashboard: %d %.500s", code, out)
		}
		if code, out := card(agent, theirs, nil); code == 200 {
			t.Errorf("the agent's question in the root collection: %d %.300s", code, out)
		}
		students := question(t, "The student's")
		if code, _ := asks(students); code != 200 {
			t.Errorf("the student's question: %d", code)
		}
		if code, out := as(agent, "GET", fmt.Sprintf("/api/card/%d", students), nil); code == 200 {
			t.Errorf("the agent reads the student's question: %d %.300s", code, out)
		}

		if code, out, errOut := w.kingo(dir, "projects", "agent-permissions-in-apps", "full"); code != 0 {
			t.Fatalf("full: %d %s %s", code, out, errOut)
		}
		if code, _, errOut := w.kingo(dir, "up"); code != 0 {
			t.Fatal(errOut)
		}
		sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
		yours := sec.Metabase.YoursKey
		if code, out := as(yours, "GET", fmt.Sprintf("/api/card/%d", students), nil); yours == "" || code != 200 {
			t.Errorf("yours reads the student's question: %d %.300s", code, out)
		}
		if code, out := sql(yours, classroom(t), "SELECT current_user"); code/100 != 2 || !strings.Contains(out, `"student"`) {
			t.Errorf("yours on the student's connection: %d %.300s", code, out)
		}
		if code, out, errOut := w.kingo(dir, "projects", "agent-permissions-in-apps", "limited"); code != 0 {
			t.Fatalf("limited: %d %s %s", code, out, errOut)
		}
		if code, _, errOut := w.kingo(dir, "up"); code != 0 {
			t.Fatal(errOut)
		}
		if code, _ := as(yours, "GET", "/api/user/current", nil); code != 401 {
			t.Errorf("the key with the student's rights after limited: %d", code)
		}
		sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
	})

	t.Run("backups: Metabase's database, and nothing that changes by itself", func(t *testing.T) {
		card := question(t, "Sales")
		dashboard := post(t, "/api/dashboard", map[string]any{"name": "Sales board"})
		// the agents' connection knows the table sales too, before its
		// hourly sync finds it between the two backups (CI run 50734866605)
		_, agents := databases(t)
		synced(t, agents)
		first := w.saveBackup(t, dir, c)
		if first.Parts[backup.Database("metabase")] == "" {
			t.Fatalf("no metabase: %v", first.Parts)
		}
		// without its search index, which Metabase builds again
		raw, _ := os.ReadFile(filepath.Join(first.Dir, filepath.FromSlash(backup.Database("metabase"))))
		if zr, err := gzip.NewReader(bytes.NewReader(raw)); err != nil {
			t.Error(err)
		} else if dump, _ := io.ReadAll(zr); strings.Contains(string(dump), "search_index__") || !strings.Contains(string(dump), "report_card") {
			t.Errorf("the dump has the search index, or no questions (%d bytes)", len(dump))
		}
		// nothing changed: Metabase restarted and set up again, the student
		// logged in, opened the question and the dashboard and ran the
		// question
		w.podmanOut(t, "restart", "-t", "30", mb)
		if code, _, errOut := w.kingo(dir, "up"); code != 0 {
			t.Fatal(errOut)
		}
		mbLogin(sec)
		for _, path := range []string{fmt.Sprintf("/api/card/%d", card), fmt.Sprintf("/api/dashboard/%d", dashboard)} {
			if code, out := call(http.DefaultClient, "GET", mbURL+path, "", key()...); code != 200 {
				t.Errorf("GET %s: %d %.300s", path, code, out)
			}
		}
		if code, out := call(http.DefaultClient, "POST", fmt.Sprintf("%s/api/card/%d/query", mbURL, card), "", key()...); code/100 != 2 {
			t.Errorf("run the question: %d %.300s", code, out)
		}
		time.Sleep(30 * time.Second) // what Metabase does by itself after its start
		second := w.saveBackup(t, dir, c)
		if second.Same != first.Same {
			a, _ := apps.Lookup("metabase")
			for _, part := range []string{backup.Database("metabase"), backup.Database("classroom")} {
				if first.Parts[part] != second.Parts[part] {
					t.Errorf("%s changed though nothing did:\n%s", part, dumpDiff(t, first, second, part, append(a.Noise, a.Logs...)...))
				}
			}
		}
	})

	t.Run("undo: a question back, and Metabase anew", func(t *testing.T) {
		id := question(t, "Undo me")
		if code, _, errOut := w.kingo(dir, "undo", "--to", "now"); code != 0 {
			t.Fatal(errOut)
		}
		list, _ := backup.List(w.places.Backups(c))
		moment := filepath.Base(list[0].Dir)
		if code, out := call(http.DefaultClient, "DELETE", fmt.Sprintf("%s/api/card/%d", mbURL, id), "", key()...); code/100 != 2 {
			t.Fatalf("delete: %d %.300s", code, out)
		}
		if code, out, errOut := w.kingo(dir, "undo", "--to", moment, "--what", "metabase"); code != 0 || !strings.Contains(out, "✓ kingo-pod brought back ") {
			t.Fatalf("undo: %d %s %s", code, out, errOut)
		}
		sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
		if code, out := asks(id); code != 200 || !strings.Contains(out, `"name":"Undo me"`) {
			t.Errorf("the question: %d %.300s", code, out)
		}
		// its search index comes back without the backup: Metabase builds it
		if code, out := call(http.DefaultClient, "GET", mbURL+"/api/search?q=Undo", "", key()...); code != 200 {
			t.Errorf("search after undo: %d %.300s", code, out)
		}

		code, out, errOut := w.kingo(dir, "undo", "--to", "beginning", "--what", "metabase")
		if code != 0 || !strings.Contains(out, "✓ kingo-pod started Metabase anew") {
			t.Fatalf("anew: %d %s %s", code, out, errOut)
		}
		sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
		if code, _ := asks(id); code != 404 {
			t.Errorf("the question after Metabase anew: %d", code)
		}
		classroom(t) // set up again: the account, the key, the connection
		if code, out := mbLogin(sec); code != 200 {
			t.Errorf("login after Metabase anew: %d %.300s", code, out)
		}
	})

	// as TestAppsLifecycleInPodman does for the other apps
	t.Run("down, then up: the same container, the same key", func(t *testing.T) {
		before := w.ids(c)[mb]
		if code, _ := w.down(t, dir); code != 0 {
			t.Fatal("down")
		}
		if code, _, errOut := w.kingo(dir, "up"); code != 0 || strings.Contains(errOut, "could not set up Metabase") {
			t.Fatalf("up: %d %s", code, errOut)
		}
		if after := w.ids(c)[mb]; idOf(after) != idOf(before) || !strings.HasSuffix(after, "running") {
			t.Errorf("Metabase: %s, before %s", after, before)
		}
		if again, _ := apps.LoadSecrets(w.places.AppsSecrets(c)); again.Metabase.KingoKey != sec.Metabase.KingoKey {
			t.Error("a new key, though the old one works")
		}
		classroom(t)
	})

	t.Run("PostgreSQL made anew: Metabase finds it, its questions stay", func(t *testing.T) {
		id := question(t, "Through")
		w.podmanOut(t, "rm", "-f", "-t", "10", pg)
		if code, _, errOut := w.kingo(dir, "up"); code != 0 || strings.Contains(errOut, "could not set up Metabase") {
			t.Fatalf("up: %d %s", code, errOut)
		}
		if code, out := asks(id); code != 200 || !strings.Contains(out, `"name":"Through"`) {
			t.Errorf("the question: %d %.300s", code, out)
		}
		if code, out := mbLogin(sec); code != 200 {
			t.Errorf("login: %d %.300s", code, out)
		}
	})

	t.Run("a lost secrets file costs no question", func(t *testing.T) {
		id := question(t, "Kept")
		before := sec
		if err := os.Remove(w.places.AppsSecrets(c)); err != nil {
			t.Fatal(err)
		}
		code, _, errOut := w.kingo(dir, "up")
		if code != 0 || strings.Contains(errOut, "could not set up Metabase") {
			t.Fatalf("up: %d %s", code, errOut)
		}
		sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
		if sec.Metabase.Password == before.Metabase.Password || sec.Metabase.KingoKey == before.Metabase.KingoKey {
			t.Error("the same password or key")
		}
		if code, out := asks(id); code != 200 || !strings.Contains(out, `"name":"Kept"`) {
			t.Errorf("the question: %d %.300s", code, out)
		}
		if code, out := mbLogin(sec); code != 200 {
			t.Errorf("login with the new password: %d %.300s", code, out)
		}
		// kingo-pod's old key went: one is left
		_, out := call(http.DefaultClient, "GET", mbURL+"/api/api-key", "", key()...)
		if strings.Count(out, `"name":"kingo-pod"`) != 1 {
			t.Errorf("keys: %.400s", out)
		}
		classroom(t)
	})

	// its AI where the course turns it on, with the project's key
	// (Frank, 19 Dec 2026): Metabase checks the key against OpenRouter's
	// list of models, which answers without a key, so the test's key
	// passes; no question goes to a model
	t.Run("its AI, with the course's key", func(t *testing.T) {
		src := filepath.Join(w.home, "courses", "bi-2027")
		spec := filepath.Join(src, course.SpecFile)
		data, _ := os.ReadFile(spec)
		text := strings.Replace(string(data), "from = \"2.0.0\"\n", "from = \"2.0.0\"\nmetabase-ai = true\n", 1)
		text = strings.Replace(text, `openrouter = { for = ["agents", "n8n", "langflow"] }`, `openrouter = { for = ["agents", "metabase"] }`, 1)
		os.WriteFile(spec, []byte(text), 0o644)
		if code, _, errOut := w.kingo(w.home, "course", "preview", src); code != 0 {
			t.Fatal(errOut)
		}
		w.giveKey(dir)
		code, _, errOut := w.kingo(dir, "up")
		if code != 0 || strings.Contains(errOut, "could not set up Metabase") {
			t.Fatalf("up: %d %s", code, errOut)
		}
		sec, _ = apps.LoadSecrets(w.places.AppsSecrets(c))
		var props map[string]any
		if _, out := call(http.DefaultClient, "GET", mbURL+"/api/session/properties", ""); json.Unmarshal([]byte(out), &props) != nil || props["ai-features-enabled?"] != true {
			t.Errorf("AI: %v", props["ai-features-enabled?"])
		}
		if code, out := call(http.DefaultClient, "GET", mbURL+"/api/llm/providers", "", key()...); code != 200 || !strings.Contains(out, `"name":"kingo-pod"`) ||
			!strings.Contains(out, `"type":"openrouter"`) || strings.Contains(out, fakeKey) {
			t.Errorf("the connection: %d %.500s", code, out)
		}
		if code, out := call(http.DefaultClient, "GET", mbURL+"/api/setting/llm-metabot-provider", "", key()...); code != 200 || !strings.Contains(out, "/z-ai/glm-5.3-flash") {
			t.Errorf("Metabot's model: %d %.300s", code, out)
		}

		aiOn := func() any {
			var props map[string]any
			_, out := call(http.DefaultClient, "GET", mbURL+"/api/session/properties", "")
			json.Unmarshal([]byte(out), &props)
			return props["ai-features-enabled?"]
		}
		// Metabase's Agent API and MCP server follow its AI setting
		// (mcp/settings.clj, agent_api/settings.clj). Called with the key
		// the agents get, they need no key for a model (docs/ai/mcp.md);
		// Yanbo's point. The key must work first, or a refusal proves nothing.
		agentAPI := func() (ping, mcp int, out string) {
			t.Helper()
			client := &http.Client{Timeout: time.Minute}
			agentKey := sec.Metabase.AgentKey // the agents' METABASE_API_KEY: their permissions are limited again since the subtest above
			if code, out := call(client, "GET", mbURL+"/api/user/current", "", "X-API-Key", agentKey); code != 200 {
				t.Fatalf("the agents' key: %d %.300s", code, out)
			}
			ping, _ = call(client, "GET", mbURL+"/api/agent/v1/ping", "", "X-API-Key", agentKey)
			mcp, out = call(client, "POST", mbURL+"/api/metabase-mcp", mcpInit,
				"X-API-Key", agentKey, "Accept", "application/json, text/event-stream")
			return
		}
		// with the course's line
		if ping, mcp, out := agentAPI(); ping != 200 || mcp != 200 || !strings.Contains(out, "protocolVersion") {
			t.Errorf("the Agent API (%d) and the MCP server (%d) with the course's line: %.300s", ping, mcp, out)
		}
		theirs, agents := databases(t)
		synced(t, agents) // the table sales, for the search
		// the skill's search and execute-sql (internal/project/files.go),
		// with limited rights on the agents' connection only
		agentKey := sec.Metabase.AgentKey
		if code, out := call(http.DefaultClient, "POST", mbURL+"/api/agent/v1/search", `{"term_queries": ["sales"]}`, "X-API-Key", agentKey); code != 200 || !strings.Contains(out, `"data"`) {
			t.Errorf("the Agent API's search: %d %.300s", code, out)
		}
		executeSQL := func(db int) (int, string) {
			return call(http.DefaultClient, "POST", mbURL+"/api/agent/v1/execute-sql", fmt.Sprintf(`{"database_id": %d, "sql": "SELECT 1"}`, db), "X-API-Key", agentKey)
		}
		if code, out := executeSQL(agents); code/100 != 2 {
			t.Errorf("the Agent API's execute-sql on the agents' connection: %d %.300s", code, out)
		}
		if code, out := executeSQL(theirs); code/100 == 2 {
			t.Errorf("the Agent API's execute-sql on classroom with limited rights: %d %.300s", code, out)
		}
		keyLeft := func() string {
			return w.podmanOut(t, "exec", pg, "psql", "-U", "kingo", "-d", "metabase", "-qAtc", "SELECT value FROM setting WHERE key = 'llm-providers'")
		}
		// the student turns it off against the course (Frank, 20 Dec 2026):
		// Metabase starts anew without its AI, and the key goes
		if code, out, errOut := w.kingo(dir, "projects", "metabase-ai", "off"); code != 0 || !strings.Contains(out, "Metabase's AI is off") {
			t.Fatalf("metabase-ai off: %d %s %s", code, out, errOut)
		}
		if code, _, errOut := w.kingo(dir, "up"); code != 0 || strings.Contains(errOut, "could not set up Metabase") {
			t.Fatalf("up: %d %s", code, errOut)
		}
		if on := aiOn(); on != false {
			t.Errorf("AI after the student's off: %v", on)
		}
		if ping, mcp, out := agentAPI(); ping == 200 || mcp == 200 {
			t.Errorf("the Agent API (%d) or the MCP server (%d) with the AI off: %.300s", ping, mcp, out)
		}
		if left := keyLeft(); strings.Contains(left, "kingo-pod") || strings.Contains(left, fakeKey) {
			t.Errorf("the key stays after the student's off: %.300s", left)
		}
		// and on again: the course's key comes back
		if code, out, errOut := w.kingo(dir, "projects", "metabase-ai", "on"); code != 0 || !strings.Contains(out, "Metabase's AI is on") {
			t.Fatalf("metabase-ai on: %d %s %s", code, out, errOut)
		}
		if code, _, errOut := w.kingo(dir, "up"); code != 0 || strings.Contains(errOut, "could not set up Metabase") {
			t.Fatalf("up: %d %s", code, errOut)
		}
		if on := aiOn(); on != true {
			t.Errorf("AI after the student's on: %v", on)
		}
		if code, out := call(http.DefaultClient, "GET", mbURL+"/api/llm/providers", "", key()...); code != 200 || !strings.Contains(out, `"name":"kingo-pod"`) {
			t.Errorf("the connection after the student's on: %d %.500s", code, out)
		}

		// the course turns it off and names no key for Metabase any more:
		// the key goes out of Metabase's database (code review, 19 Dec
		// 2026), while the student's on keeps Metabot, now without a key
		// of the course's
		text = strings.Replace(text, "metabase-ai = true\n", "", 1)
		text = strings.Replace(text, `openrouter = { for = ["agents", "metabase"] }`, `openrouter = { for = ["agents"] }`, 1)
		os.WriteFile(spec, []byte(text), 0o644)
		if code, _, errOut := w.kingo(w.home, "course", "preview", src); code != 0 {
			t.Fatal(errOut)
		}
		if code, _, errOut := w.kingo(dir, "up"); code != 0 || strings.Contains(errOut, "could not set up Metabase") {
			t.Fatalf("up: %d %s", code, errOut)
		}
		if left := keyLeft(); strings.Contains(left, "kingo-pod") || strings.Contains(left, fakeKey) {
			t.Errorf("the key stays after the course named none: %.300s", left)
		}
		if on := aiOn(); on != true {
			t.Errorf("AI with the student's on against the course: %v", on)
		}
		if ping, mcp, out := agentAPI(); ping != 200 || mcp != 200 || !strings.Contains(out, "protocolVersion") {
			t.Errorf("the Agent API (%d) and the MCP server (%d) without a key for a model: %.300s", ping, mcp, out)
		}
	})

	t.Logf("Metabase's own memory at the end: %s", mbMemory(t, w, mb))
}
