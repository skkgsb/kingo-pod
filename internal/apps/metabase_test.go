package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakeapps"
)

// fakeMetabase answers what kingo-pod asks of Metabase 0.64, as its source
// does: the setup with its closed body and token, logins with a password
// kept as bcrypt of salt and password, API keys, sessions and databases.
type fakeMetabase struct {
	mu          sync.Mutex
	token       string // the setup token; "" once there is an account
	email       string
	salt, hash  string
	sessions    map[string]bool
	keys, names map[int]string // API keys and their names, by ID
	keyGroups   map[int]int    // the group of each key
	next        int
	dbs         []map[string]any
	logins      int
	puts        int
	// groups beside All Users (1) and Administrators (2), by name;
	// collections by name; the two graphs, by group, as the last PUT left
	// them, and how often each was PUT
	groups      map[string]int
	collections map[string]int
	dataGraph   map[string]any
	collGraph   map[string]map[string]any
	graphPuts   int
	// the connections for its AI, by key, and the model Metabot asks
	llm     map[string]map[string]any
	metabot string
	llmPuts int
}

func newFakeMetabase() *fakeMetabase {
	return &fakeMetabase{token: "setup-123", sessions: map[string]bool{}, keys: map[int]string{}, names: map[int]string{}, keyGroups: map[int]int{},
		groups: map[string]int{}, collections: map[string]int{}, dataGraph: map[string]any{}, collGraph: map[string]map[string]any{}, llm: map[string]map[string]any{}}
}

var mbCredentials = regexp.MustCompile(`UPDATE auth_identity SET credentials = '([^']+)'.*RETURNING`)

// SQL runs what kingo-pod sends to psql in the database metabase: a new
// password for the account.
func (f *fakeMetabase) SQL(sql string) string {
	m := mbCredentials.FindStringSubmatch(sql)
	if m == nil {
		return ""
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	var creds struct {
		Hash string `json:"password_hash"`
		Salt string `json:"password_salt"`
	}
	if json.Unmarshal([]byte(m[1]), &creds) != nil || f.email == "" {
		return ""
	}
	f.hash, f.salt = creds.Hash, creds.Salt
	return f.email + "\n"
}

// logsIn reports whether Metabase takes the email and password.
func (f *fakeMetabase) logsIn(email, pw string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.email != "" && email == f.email && bcrypt.CompareHashAndPassword([]byte(f.hash), []byte(f.salt+pw)) == nil
}

func (f *fakeMetabase) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	answer := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		if v != nil {
			json.NewEncoder(w).Encode(v)
		}
	}
	var body map[string]any
	json.NewDecoder(r.Body).Decode(&body)
	route := r.Method + " " + r.URL.Path
	switch route {
	case "GET /api/session/properties":
		var token any
		if f.token != "" {
			token = f.token
		}
		answer(200, map[string]any{"setup-token": token, "has-user-setup": f.email != "", "anon-tracking-enabled": false})
		return
	case "POST /api/setup":
		user, _ := body["user"].(map[string]any)
		prefs, _ := body["prefs"].(map[string]any)
		closed := func(m map[string]any, allowed ...string) bool {
			return m != nil && !slices.ContainsFunc(slices.Collect(maps.Keys(m)), func(k string) bool { return !slices.Contains(allowed, k) })
		}
		if !closed(body, "token", "user", "prefs") || !closed(user, "email", "password", "first_name", "last_name") ||
			!closed(prefs, "site_name", "site_locale") || prefs["site_name"] == nil {
			answer(400, map[string]any{"errors": "invalid body"})
			return
		}
		if f.token == "" || body["token"] != f.token {
			answer(403, map[string]any{"errors": "Token does not match the setup token."})
			return
		}
		f.email, f.salt = user["email"].(string), "salt-1"
		hash, _ := bcrypt.GenerateFromPassword([]byte(f.salt+user["password"].(string)), 4)
		f.hash, f.token = string(hash), ""
		answer(200, map[string]any{"id": "setup-session"})
		return
	case "POST /api/session":
		f.logins++
		if f.email == "" || body["username"] != f.email || bcrypt.CompareHashAndPassword([]byte(f.hash), []byte(f.salt+fmt.Sprint(body["password"]))) != nil {
			answer(401, map[string]any{"errors": map[string]string{"password": "did not match stored password"}})
			return
		}
		id := fmt.Sprintf("session-%d", f.logins)
		f.sessions[id] = true
		answer(200, map[string]any{"id": id})
		return
	}
	session := f.sessions[r.Header.Get("X-Metabase-Session")]
	key := slices.Contains(slices.Collect(maps.Values(f.keys)), r.Header.Get("X-API-Key")) && r.Header.Get("X-API-Key") != ""
	if !session && !key {
		w.WriteHeader(401)
		w.Write([]byte("Unauthenticated"))
		return
	}
	id, _ := strconv.Atoi(r.URL.Path[strings.LastIndexByte(r.URL.Path, '/')+1:])
	switch {
	case route == "DELETE /api/session":
		delete(f.sessions, r.Header.Get("X-Metabase-Session"))
		answer(204, nil)
	case route == "GET /api/permissions/group":
		list := []map[string]any{{"id": 1, "name": "All Users", "magic_group_type": "all-internal-users"}, {"id": 2, "name": "Administrators", "magic_group_type": "admin"}}
		for name, id := range f.groups {
			list = append(list, map[string]any{"id": id, "name": name, "magic_group_type": nil})
		}
		answer(200, list)
	case route == "POST /api/permissions/group":
		f.groups[body["name"].(string)] = 10 + len(f.groups)
		answer(200, map[string]any{"id": f.groups[body["name"].(string)], "name": body["name"]})
	case route == "GET /api/llm/providers":
		var list []map[string]any
		for k, p := range f.llm {
			list = append(list, map[string]any{"key": k, "type": p["type"], "name": p["name"], "source": "db"})
		}
		answer(200, list)
	case route == "POST /api/llm/providers":
		k := body["type"].(string)
		if f.llm[k] != nil {
			k += "-2"
		}
		f.llmPuts++
		f.llm[k] = body
		if f.metabot == "" {
			f.metabot = k + "/" + body["model"].(string)
		}
		answer(200, map[string]any{"key": k, "type": body["type"], "name": body["name"], "source": "db"})
	case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/api/llm/providers/"):
		k := strings.TrimPrefix(r.URL.Path, "/api/llm/providers/")
		f.llmPuts++
		f.llm[k]["config"] = body["config"]
		answer(200, nil)
	case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/api/llm/providers/"):
		delete(f.llm, strings.TrimPrefix(r.URL.Path, "/api/llm/providers/"))
		answer(200, nil)
	case route == "PUT /api/setting/llm-metabot-provider":
		f.metabot = body["value"].(string)
		answer(204, nil)
	case route == "GET /api/user/current":
		answer(200, map[string]any{"id": 1})
	case route == "GET /api/collection":
		list := []map[string]any{{"id": "root", "name": "Our analytics"}}
		for name, id := range f.collections {
			list = append(list, map[string]any{"id": id, "name": name, "location": "/", "archived": false, "personal_owner_id": nil})
		}
		answer(200, list)
	case route == "POST /api/collection":
		f.collections[body["name"].(string)] = 100 + len(f.collections)
		answer(200, map[string]any{"id": f.collections[body["name"].(string)]})
	case route == "GET /api/permissions/graph", route == "GET /api/collection/graph":
		answer(200, map[string]any{"revision": f.graphPuts, "groups": map[string]any{}})
	case route == "PUT /api/permissions/graph", route == "PUT /api/collection/graph":
		if body["revision"] != float64(f.graphPuts) {
			answer(409, map[string]any{"message": "revision"})
			return
		}
		f.graphPuts++
		for g, v := range body["groups"].(map[string]any) {
			if route == "PUT /api/permissions/graph" {
				f.dataGraph[g] = v
				continue
			}
			if f.collGraph[g] == nil {
				f.collGraph[g] = map[string]any{}
			}
			maps.Copy(f.collGraph[g], v.(map[string]any))
		}
		answer(200, map[string]any{"revision": f.graphPuts})
	case route == "GET /api/api-key":
		var list []map[string]any
		for id, name := range f.names {
			list = append(list, map[string]any{"id": id, "name": name})
		}
		answer(200, list)
	case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/api/api-key/"):
		delete(f.keys, id)
		delete(f.names, id)
		answer(204, nil)
	case route == "POST /api/api-key":
		group := int(body["group_id"].(float64))
		if group != 2 && !slices.Contains(slices.Collect(maps.Values(f.groups)), group) {
			answer(400, map[string]any{"errors": "no such group"})
			return
		}
		if slices.Contains(slices.Collect(maps.Values(f.names)), body["name"].(string)) {
			answer(400, map[string]any{"errors": "An API key with this name already exists."})
			return
		}
		f.next++
		f.keys[f.next], f.names[f.next], f.keyGroups[f.next] = fmt.Sprintf("mb_key%d", f.next), body["name"].(string), group
		answer(200, map[string]any{"id": f.next, "name": body["name"], "unmasked_key": f.keys[f.next]})
	case route == "GET /api/database":
		answer(200, map[string]any{"data": f.dbs, "total": len(f.dbs)})
	case route == "POST /api/database":
		f.dbs = append(f.dbs, map[string]any{"id": len(f.dbs) + 1, "name": body["name"], "engine": body["engine"], "details": body["details"]})
		answer(200, f.dbs[len(f.dbs)-1])
	case r.Method == "PUT" && strings.HasPrefix(r.URL.Path, "/api/database/"):
		f.puts++
		f.dbs[id-1]["details"] = body["details"]
		answer(200, f.dbs[id-1])
	default:
		answer(404, nil)
	}
}

// metabaseCourse is a course with Metabase, which f answers for.
func metabaseCourse(t *testing.T) (Course, *fakeMetabase, *Manager, *Secrets, *[]string) {
	c := Course{Name: "om-2027", Offset: freeOffset(t), On: []string{"metabase"}, From: "2.0.0", Dir: t.TempDir()}
	f := newFakeMetabase()
	a, _ := Lookup("metabase")
	fakeapps.Serve(t, c.HostPort(a), f)
	m := newManager(t, &fake{appSQL: map[string]func(string) string{"metabase": f.SQL}, tries: 1}) // PostgreSQL answered pg_isready
	var said []string
	m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
	sec, err := EnsureSecrets(m.Secrets)
	if err != nil {
		t.Fatal(err)
	}
	return c, f, m, &sec, &said
}

func TestMetabaseSetUp(t *testing.T) {
	c, f, m, sec, said := metabaseCourse(t)
	ctx := context.Background()
	save := func() error { return SaveSecrets(m.Secrets, *sec) }
	setUp := appHooks["metabase"].setUp

	// the first start: the account, kingo-pod's key, the connection classroom
	if err := setUp(ctx, m, c, sec, save); err != nil || len(*said) != 0 {
		t.Fatalf("%v %v", err, *said)
	}
	pw := sec.Metabase.Password
	if !f.logsIn(MetabaseEmail, pw) || sec.Metabase.Email != MetabaseEmail || f.token != "" {
		t.Errorf("account: %q %q", sec.Metabase.Email, pw)
	}
	if login, _ := Login("metabase", *sec); !slices.Equal(login, [][2]string{{"Email", MetabaseEmail}, {"Password", pw}}) {
		t.Errorf("login: %v", login)
	}
	key := sec.Metabase.KingoKey
	names := func() []string { return slices.Sorted(maps.Values(f.names)) }
	if key == "" || !slices.Equal(names(), []string{metabaseAgentsKey, "kingo-pod"}) || len(f.sessions) != 0 {
		t.Errorf("key %q, keys %v, sessions left %v", key, f.names, f.sessions)
	}
	details, _ := f.dbs[0]["details"].(map[string]any)
	if len(f.dbs) != 2 || f.dbs[0]["name"] != "classroom" || f.dbs[0]["engine"] != "postgres" || details["host"] != "postgres" ||
		details["user"] != "student" || details["password"] != sec.Postgres.Student || details["dbname"] != "classroom" {
		t.Errorf("databases: %v", f.dbs)
	}
	// the agents' way (Frank, 19 Dec 2026): their connection as agent,
	// their group, collection and key; All Users loses classroom and the
	// collections
	theirs, _ := f.dbs[1]["details"].(map[string]any)
	if f.dbs[1]["name"] != MetabaseAgentsDB || theirs["user"] != "agent" || theirs["password"] != sec.Postgres.Agent {
		t.Errorf("the agents' database: %v", f.dbs[1])
	}
	group := f.groups[metabaseAgentsGroup]
	coll := strconv.Itoa(f.collections[MetabaseAgentsCollection])
	if group == 0 || coll == "0" || f.keyGroups[f.next] != group || sec.Metabase.AgentKey != f.keys[f.next] {
		t.Errorf("group %d, collection %s, keys %v in %v, agents' key %q", group, coll, f.names, f.keyGroups, sec.Metabase.AgentKey)
	}
	g := strconv.Itoa(group)
	if f.collGraph["1"]["root"] != "none" || f.collGraph["1"][coll] != "none" || f.collGraph[g]["root"] != "none" || f.collGraph[g][coll] != "write" {
		t.Errorf("collections: %v", f.collGraph)
	}
	data := fmt.Sprint(f.dataGraph)
	if want := fmt.Sprintf("map[1:map[1:%v 2:%v] %s:map[1:%v 2:%v]]", metabaseNoQueries, metabaseNoQueries, g, metabaseNoQueries, metabaseQueries); data != want {
		t.Errorf("databases' rights:\n%s\nwant\n%s", data, want)
	}
	if a := AgentAccess(c, *sec); a.Env["METABASE_API_KEY"] != sec.Metabase.AgentKey || a.Env["METABASE_URL"] != c.LocalURL(App{Name: "metabase", Port: 3000}) {
		t.Errorf("the agents' way: %v", a.Env)
	}
	if saved, _ := LoadSecrets(m.Secrets); saved.Metabase.KingoKey != key {
		t.Error("the key is not in the file")
	}

	// again: the key works, nothing changes
	logins, graphs, made := f.logins, f.graphPuts, f.next
	if err := setUp(ctx, m, c, sec, save); err != nil || f.logins != logins || len(f.dbs) != 2 || f.puts != 0 || f.graphPuts != graphs || f.next != made || len(*said) != 0 {
		t.Errorf("again: %v, %d logins, %d databases, %d puts, %d graphs, %d keys, %v", err, f.logins-logins, len(f.dbs), f.puts, f.graphPuts-graphs, f.next-made, *said)
	}
	// student's new password: the connection again, in place
	sec.Postgres.Student = "newstudentpw"
	if err := setUp(ctx, m, c, sec, save); err != nil || f.puts != 1 || len(f.dbs) != 2 || f.dbs[0]["details"].(map[string]any)["password"] != "newstudentpw" {
		t.Errorf("a new password of student: %v %d %v", err, f.puts, f.dbs)
	}
	// with the student's rights: a key in Administrators; back, it goes
	c.Rights, c.YoursLogins = Yours, true
	if err := setUp(ctx, m, c, sec, save); err != nil || sec.Metabase.YoursKey == "" || f.keyGroups[f.next] != 2 || f.names[f.next] != metabaseYoursKey {
		t.Errorf("yours: %v %q %v", err, sec.Metabase.YoursKey, f.names)
	}
	if a := AgentAccess(c, *sec); a.Env["METABASE_API_KEY"] != sec.Metabase.YoursKey {
		t.Errorf("the agents' way with yours: %v", a.Env)
	}
	c.Rights, c.YoursLogins = Limited, false
	if err := setUp(ctx, m, c, sec, save); err != nil || sec.Metabase.YoursKey != "" || slices.Contains(names(), metabaseYoursKey) {
		t.Errorf("limited again: %v %q %v", err, sec.Metabase.YoursKey, f.names)
	}

	// a lost secrets file: another password, no key. kingo-pod gives the
	// account a new password in Metabase's database and makes a new key;
	// the old one goes
	lost, err := EnsureSecrets(t.TempDir() + "/lost.toml")
	if err != nil {
		t.Fatal(err)
	}
	*sec = lost
	if err := setUp(ctx, m, c, sec, save); err != nil || len(*said) != 0 {
		t.Fatalf("lost: %v %v", err, *said)
	}
	if !f.logsIn(MetabaseEmail, sec.Metabase.Password) || sec.Metabase.Email != MetabaseEmail {
		t.Errorf("after a lost file: %q", sec.Metabase.Password)
	}
	if k := sec.Metabase.KingoKey; k == "" || k == key || !slices.Equal(names(), []string{metabaseAgentsKey, "kingo-pod"}) {
		t.Errorf("keys after a lost file: %q %v", k, f.names)
	}
	if len(f.dbs) != 2 || len(f.groups) != 1 || len(f.collections) != 1 {
		t.Errorf("twice: %v %v %v", f.dbs, f.groups, f.collections)
	}

	// Metabase refuses: kp up says so and goes on
	sec.Metabase.KingoKey = "mb_gone"
	f.mu.Lock()
	f.email, f.token = "", "" // no account, and no token to make one
	f.mu.Unlock()
	if err := setUp(ctx, m, c, sec, save); err != nil || len(*said) != 1 || !strings.HasPrefix((*said)[0], "! kingo-pod could not set up Metabase: Metabase did not make the account: ") {
		t.Errorf("a failed setup: %v %v", err, *said)
	}
}

// kp apps gives Metabase a new password, straight in its database; the
// questions and kingo-pod's key stay.
func TestMetabaseReset(t *testing.T) {
	c, f, m, sec, _ := metabaseCourse(t)
	ctx := context.Background()
	save := func() error { return SaveSecrets(m.Secrets, *sec) }
	if err := appHooks["metabase"].setUp(ctx, m, c, sec, save); err != nil {
		t.Fatal(err)
	}
	oldPw, oldKey := sec.Metabase.Password, sec.Metabase.KingoKey
	m.Podman = &fake{appSQL: map[string]func(string) string{"metabase": f.SQL}, tries: 1, ps: `[{"Names":["kingo-pod-om-2027-postgres"],"State":"running","Labels":{"io.kp.course":"om-2027"}}]`}
	login, err := m.ResetLogin(ctx, c, "metabase")
	if err != nil || len(login) != 2 || login[0][1] != MetabaseEmail || login[1][1] == oldPw || !f.logsIn(MetabaseEmail, login[1][1]) {
		t.Errorf("%v %v", login, err)
	}
	if after, _ := LoadSecrets(m.Secrets); after.Metabase.KingoKey != oldKey || after.Metabase.Password != login[1][1] {
		t.Errorf("the file: %+v", after.Metabase)
	}
	if ask, say, ok := ResetQuestion("metabase"); !ok || ask != "Give Metabase a new password?" || !strings.Contains(say, "questions and dashboards stay") {
		t.Errorf("question: %q %q", ask, say)
	}
	// without PostgreSQL running
	m.Podman = &fake{ps: "[]"}
	if _, err := m.ResetLogin(ctx, c, "metabase"); err == nil || err.Error() != "the apps are not running. Start them first with: kp up" {
		t.Errorf("got %v", err)
	}
}

func TestMetabaseHooks(t *testing.T) {
	c := Course{Name: "om-2027", Offset: 2028, On: []string{"metabase"}, From: "2.0.0", Dir: t.TempDir()}
	var sec Secrets
	sec.Postgres.Metabase = "metabasepw"
	a, _ := Lookup("metabase")
	_, env := (&Manager{TZ: "Asia/Seoul"}).runArgs(c, a, sec, true, map[string]string{"metabase": "10.89.3.17"})
	for _, want := range []string{"MB_DB_TYPE=postgres", "MB_DB_HOST=postgres", "MB_DB_DBNAME=metabase", "MB_DB_USER=metabase",
		"MB_DB_PASS=metabasepw", "JAVA_OPTS=-Xmx1g", "MB_ANON_TRACKING_ENABLED=false", "MB_CHECK_FOR_UPDATES=false",
		"MB_LOAD_SAMPLE_CONTENT=false", "MB_AI_FEATURES_ENABLED=false", "MB_SITE_URL=http://localhost:5028"} {
		if !slices.Contains(env, want) {
			t.Errorf("no %s in %v", want, env)
		}
	}
	if c.HostPort(a) != 5028 {
		t.Errorf("port %d", c.HostPort(a))
	}
	// no login before kingo-pod made the account
	if login, has := Login("metabase", sec); !has || login != nil {
		t.Errorf("login before: %v %v", login, has)
	}
	// the agent gets nothing of it before kp up made its key
	if access := AgentAccess(c, sec); slices.Contains(access.Ports, 5028) || len(access.Env) != 0 {
		t.Errorf("the agent: %+v", access)
	}
	// its AI where the course turns it on
	c.MetabaseAI = true
	if _, env := (&Manager{TZ: "Asia/Seoul"}).runArgs(c, a, sec, true, map[string]string{"metabase": "10.89.3.17"}); !slices.Contains(env, "MB_AI_FEATURES_ENABLED=true") {
		t.Errorf("AI on: %v", env)
	}
	c.MetabaseAI = false
	// its own role and database, which nobody else connects to
	sql := initSQL(sec)
	for _, want := range []string{"CREATE ROLE metabase LOGIN", "ALTER ROLE metabase PASSWORD 'metabasepw'", "CREATE DATABASE metabase OWNER metabase",
		"REVOKE CONNECT ON DATABASE n8n, langflow, metabase, postgres FROM PUBLIC"} {
		if !strings.Contains(sql, want) {
			t.Errorf("no %q in initSQL", want)
		}
	}
	// a backup takes its database, without its logs and its search index
	dbs := c.Databases()
	if len(dbs) != 2 || dbs[1].Name != "metabase" || !slices.Contains(dbs[1].Logs, "query_execution*") || !slices.Equal(dbs[1].Skip, []string{"search_index__*"}) {
		t.Errorf("databases: %+v", dbs)
	}
	// its role's password from the start; the account's once it is made;
	// all in the leak check of kp pack
	s, err := EnsureSecrets(t.TempDir() + "/x.toml")
	if err != nil || s.Postgres.Metabase == "" || s.Metabase.Password != "" {
		t.Errorf("secrets: %+v %v", s.Metabase, err)
	}
	s.Metabase.KingoKey, s.Metabase.Password = "mb_abc", "Kingo2-def"
	if named := s.Named(); named["kingo-pod's key for Metabase"] != "mb_abc" || named["your password for Metabase"] != "Kingo2-def" ||
		named["Metabase's password for PostgreSQL"] != s.Postgres.Metabase {
		t.Errorf("named: %v", named)
	}
}

// Metabase's AI where the course turns it on: the project's key that the
// course gives it goes into its connections, with the model, once; a new
// key in place; without a key the connection goes (Frank, 19 Dec 2026).
func TestMetabaseAI(t *testing.T) {
	c, f, m, sec, said := metabaseCourse(t)
	ctx := context.Background()
	save := func() error { return SaveSecrets(m.Secrets, *sec) }
	setUp := appHooks["metabase"].setUp
	c.Keys = []Key{testKey("openrouter", "sk-or-v1-first", "metabase")}
	if err := setUp(ctx, m, c, sec, save); err != nil || len(f.llm) != 0 || len(*said) != 0 {
		t.Fatalf("AI off: %v %v %v", err, f.llm, *said)
	}
	c.MetabaseAI = true
	if err := setUp(ctx, m, c, sec, save); err != nil || len(*said) != 0 {
		t.Fatalf("%v %v", err, *said)
	}
	p := f.llm["openrouter"]
	if p == nil || p["name"] != metabaseAIName || fmt.Sprint(p["config"]) != "map[api-key:sk-or-v1-first]" || f.metabot != "openrouter/z-ai/glm-5.3-flash" {
		t.Errorf("the connection: %v, Metabot asks %q", f.llm, f.metabot)
	}
	puts := f.llmPuts
	if err := setUp(ctx, m, c, sec, save); err != nil || f.llmPuts != puts {
		t.Errorf("again: %v, %d puts", err, f.llmPuts-puts)
	}
	// a new key, in place; a model of the project's
	c.Keys = []Key{testKey("openrouter", "sk-or-v1-second", "metabase")}
	c.Keys[0].Model = "anthropic/claude-haiku-4.5"
	if err := setUp(ctx, m, c, sec, save); err != nil || len(f.llm) != 1 || fmt.Sprint(f.llm["openrouter"]["config"]) != "map[api-key:sk-or-v1-second]" ||
		f.metabot != "openrouter/anthropic/claude-haiku-4.5" {
		t.Errorf("a new key: %v %v %q", err, f.llm, f.metabot)
	}
	// OpenRouter's over Anthropic's, and a key not for Metabase not at all
	c.Keys = append(c.Keys, testKey("anthropic", "sk-ant-api03-x", "metabase"), testKey("deepseek", "sk-x", "n8n"))
	if err := setUp(ctx, m, c, sec, save); err != nil || len(f.llm) != 1 || f.llm["openrouter"] == nil {
		t.Errorf("two keys: %v %v", err, f.llm)
	}
	c.Keys = c.Keys[1:2]
	if err := setUp(ctx, m, c, sec, save); err != nil || len(f.llm) != 1 || f.llm["anthropic"] == nil || f.metabot != "anthropic/claude-sonnet-4-6" {
		t.Errorf("Anthropic's: %v %v %q", err, f.llm, f.metabot)
	}
	// no key for it: the student types one in Metabase's page
	c.Keys = nil
	if err := setUp(ctx, m, c, sec, save); err != nil || len(f.llm) != 0 {
		t.Errorf("no key: %v %v", err, f.llm)
	}
}

// The course turns its AI off again: the key it had goes out of
// Metabase's database (code review, 19 Dec 2026).
func TestMetabaseAIOff(t *testing.T) {
	c, f, m, sec, _ := metabaseCourse(t)
	ctx := context.Background()
	save := func() error { return SaveSecrets(m.Secrets, *sec) }
	setUp := appHooks["metabase"].setUp
	c.Keys, c.MetabaseAI = []Key{testKey("openrouter", "sk-or-v1-first", "metabase")}, true
	if err := setUp(ctx, m, c, sec, save); err != nil || len(f.llm) != 1 {
		t.Fatalf("on: %v %v", err, f.llm)
	}
	c.MetabaseAI = false
	if err := setUp(ctx, m, c, sec, save); err != nil || len(f.llm) != 0 {
		t.Errorf("off: %v %v", err, f.llm)
	}
}
