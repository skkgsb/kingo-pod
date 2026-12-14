package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/login"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
)

// nono's file of logins (nono 0.83): the Claude login's stand-ins and one
// of another login, which kp login logout leaves alone.
const nonoStore = `{"version": 1, "tokens": {
  "sk-ant-oat01-aaa": {"real": "real-access", "admitted_consumers": ["oauth.claude_code", "proxy.claude_code_oauth_0", "proxy.claude_code_oauth_1"], "created_at_secs": 1},
  "nono_bbb": {"real": "real-refresh", "admitted_consumers": ["oauth.claude_code"], "created_at_secs": 2},
  "nono_ccc": {"real": "codex", "admitted_consumers": ["oauth.openai", "proxy.codex_oauth"], "created_at_secs": 3}}}`

// loggedIn gives the laptop a Claude login as kpcl of kp 2.0.0-rc.25
// leaves it: nono's file, the shared stand-in and the link of a project
// that kpcl started in, and a project where Claude Code wrote a file in
// the link's place.
func loggedIn(t *testing.T, l *laptop) (store string) {
	t.Helper()
	dir := newProject(t, l, "practice")
	l.env["KINGO_DRY_RUN"] = "1"
	if r := l.run("", "kpc", "--login", dir); r.code != 0 {
		t.Fatalf("kpc --login: %d %s", r.code, r.err)
	}
	delete(l.env, "KINGO_DRY_RUN")
	login := filepath.Join(l.places.Share, "agents", "claude-login")
	os.MkdirAll(filepath.Join(login, "shared"), 0o700)
	os.WriteFile(filepath.Join(login, "shared", ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"sk-ant-oat01-aaa"}}`), 0o600)
	os.Symlink(filepath.Join(login, "shared", ".credentials.json"), filepath.Join(agentDir(t, l, "claude-login"), ".credentials.json"))
	os.MkdirAll(filepath.Join(login, "secondproject"), 0o700)
	os.WriteFile(filepath.Join(login, "secondproject", ".credentials.json"), []byte(`{}`), 0o600)
	store = filepath.Join(l.places.Home, ".local", "state", "nono", "oauth-capture", "providers.json")
	os.MkdirAll(filepath.Dir(store), 0o700)
	os.WriteFile(store, []byte(nonoStore), 0o600)
	return store
}

func TestLoginNone(t *testing.T) {
	l := newLaptop(t)
	if r := l.run("", "login"); r.code != 0 || !strings.Contains(r.out, "This laptop has no Claude login. kp claude --login asks you to log in when it starts.") {
		t.Errorf("login: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "login", "logout"); r.code != 0 || !strings.Contains(r.out, "This laptop had no Claude login. Nothing changed.") {
		t.Errorf("logout: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "login", "out"); r.code != 2 || !strings.Contains(r.err, `kp login takes logout, or nothing, not "out"`) {
		t.Errorf("login out: %d %q", r.code, r.err)
	}
}

func TestLogout(t *testing.T) {
	l := newLaptop(t)
	store := loggedIn(t, l)
	login := filepath.Join(l.places.Share, "agents", "claude-login")
	link := filepath.Join(agentDir(t, l, "claude-login"), ".credentials.json")

	r := l.run("", "login")
	if r.code != 0 || !strings.Contains(r.out, "This laptop has your Claude login for Claude Code.\nTo log out, run: kp login logout\n") {
		t.Fatalf("login: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "status", "--all"); !strings.Contains(r.out, "a Claude login for Claude Code · log out: kp login logout") {
		t.Errorf("status:\n%s", r.out)
	}

	r = l.run("", "login", "logout")
	if r.code != 0 || !strings.Contains(r.out, "✓ kingo-pod logged you out of Claude on this laptop. kp claude --login asks you to log in again when it starts.") {
		t.Fatalf("logout: %d %q %q", r.code, r.out, r.err)
	}
	for _, f := range []string{filepath.Join(login, "shared", ".credentials.json"), filepath.Join(login, "secondproject", ".credentials.json"), link} {
		if _, err := os.Lstat(f); err == nil {
			t.Errorf("%s is still there", f)
		}
	}
	data, _ := os.ReadFile(store)
	if strings.Contains(string(data), "real-access") || strings.Contains(string(data), "real-refresh") || !strings.Contains(string(data), "codex") {
		t.Errorf("nono's file:\n%s", data)
	}
	if _, err := os.Stat(l.places.Share); err != nil {
		t.Error(err)
	}
	if r := l.run("", "status", "--all"); !strings.Contains(r.out, "Login        no Claude login") {
		t.Errorf("status after:\n%s", r.out)
	}
	// kpc --login starts again, with a new link
	dir := filepath.Join(l.places.Home, "projects", "practice")
	l.env["KINGO_DRY_RUN"] = "1"
	if r := l.run("", "kpc", "--login", dir); r.code != 0 {
		t.Errorf("kpc --login after logout: %d %s", r.code, r.err)
	}
}

// XDG_STATE_HOME moves nono's file, as nono reads it.
func TestLogoutXDGState(t *testing.T) {
	l := newLaptop(t)
	home := loggedIn(t, l)
	state := filepath.Join(l.places.Home, "state")
	store := filepath.Join(state, "nono", "oauth-capture", "providers.json")
	os.MkdirAll(filepath.Dir(store), 0o700)
	os.Rename(home, store)
	l.env["XDG_STATE_HOME"] = state
	if r := l.run("", "login", "logout"); r.code != 0 {
		t.Fatalf("logout: %d %q", r.code, r.err)
	}
	if data, _ := os.ReadFile(store); strings.Contains(string(data), "real-refresh") {
		t.Errorf("nono's file:\n%s", data)
	}
}

// kp keeps the login since part M2: kp login sees it, and kp login logout
// forgets it (login.Forget, which waits for a renewal).
func TestLogoutOfKpsLogin(t *testing.T) {
	l := newLaptop(t)
	path := l.places.ClaudeLogin()
	if _, err := login.Put(context.Background(), path, []login.Field{{Path: sandbox.AccessField, Value: "real-access"}, {Path: sandbox.RefreshField, Value: "real-refresh"}}); err != nil {
		t.Fatal(err)
	}
	if r := l.run("", "login"); !strings.Contains(r.out, "has your Claude login") {
		t.Fatalf("login: %q", r.out)
	}
	if r := l.run("", "login", "logout"); r.code != 0 || !strings.Contains(r.out, "logged you out") {
		t.Fatalf("logout: %d %q %q", r.code, r.out, r.err)
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("kp's file of the login is still there")
	}
	if r := l.run("", "login"); !strings.Contains(r.out, "has no Claude login") {
		t.Errorf("login after: %q", r.out)
	}
}

// A kpcl of kp 2.0.0-rc.25 runs: its nono would write the tokens back
// into nono's file, so kp changes nothing (code review of M2).
func TestLogoutDuringAnOldSession(t *testing.T) {
	l := newLaptop(t)
	store := loggedIn(t, l)
	unlock, err := fsx.Lock(filepath.Join(l.places.State, oldLoginLock))
	if err != nil {
		t.Fatal(err)
	}
	r := l.run("", "login", "logout")
	if r.code != 1 || !strings.Contains(r.err, "a session of an older kingo-pod with your Claude login is open. Close it first, then log out") {
		t.Fatalf("logout: %d %q", r.code, r.err)
	}
	if data, _ := os.ReadFile(store); string(data) != nonoStore {
		t.Errorf("nono's file changed:\n%s", data)
	}
	unlock()
	if r := l.run("", "login", "logout"); r.code != 0 || !strings.Contains(r.out, "logged you out") {
		t.Errorf("logout after the old session: %d %q %q", r.code, r.out, r.err)
	}
}

// A file of nono kingo does not know: kingo logs out of nothing.
func TestLogoutUnknownStore(t *testing.T) {
	l := newLaptop(t)
	store := loggedIn(t, l)
	os.WriteFile(store, []byte(`{"version": 2, "tokens": {}}`), 0o600)
	r := l.run("", "login", "logout")
	if r.code != 1 || !strings.Contains(r.err, "has a format kingo-pod does not know (version 2). kingo-pod did not log you out. Send this line and the output of kp status --all to your teacher") {
		t.Fatalf("logout: %d %q", r.code, r.err)
	}
	if !strings.Contains(l.run("", "login").out, "has your Claude login") {
		t.Error("the login is gone")
	}
}

// Only a file with Claude Code's token is a login: {} and what Claude
// Code's own /logout leaves are none (code review of 6h).
func TestLoginOnlyWithAToken(t *testing.T) {
	l := newLaptop(t)
	shared := filepath.Join(l.places.Share, "agents", "claude-login", "shared")
	os.MkdirAll(shared, 0o700)
	for _, c := range []struct {
		file string
		want string
	}{
		{`{}`, "has no Claude login"},
		{`{"claudeAiOauth": null}`, "has no Claude login"},
		{`{"claudeAiOauth": {"accessToken": ""}}`, "has no Claude login"},
		{`{"claudeAiOauth": {"accessToken": "sk-ant-oat01-aaa"}}`, "has your Claude login"},
		{`{"claudeAiOauth": {"refreshToken": "nono_bbb"}}`, "has your Claude login"},
		{`not json`, "has your Claude login"},
	} {
		os.WriteFile(filepath.Join(shared, ".credentials.json"), []byte(c.file), 0o600)
		if r := l.run("", "login"); !strings.Contains(r.out, c.want) {
			t.Errorf("%s: %q", c.file, r.out)
		}
	}
}

// Claude Code's own /logout empties its stand-ins, but nono keeps the real
// tokens: kp login still sees the login and logs out of it (code review
// of 6o).
func TestLoginInNonosFileOnly(t *testing.T) {
	l := newLaptop(t)
	store := loggedIn(t, l)
	os.WriteFile(filepath.Join(l.places.Share, "agents", "claude-login", "shared", ".credentials.json"), []byte(`{}`), 0o600)
	if r := l.run("", "login"); !strings.Contains(r.out, "has your Claude login") {
		t.Fatalf("login: %q", r.out)
	}
	if r := l.run("", "login", "logout"); r.code != 0 {
		t.Fatalf("logout: %d %q", r.code, r.err)
	}
	if data, _ := os.ReadFile(store); strings.Contains(string(data), "real-access") {
		t.Errorf("nono's file:\n%s", data)
	}
	if r := l.run("", "login"); !strings.Contains(r.out, "has no Claude login") {
		t.Errorf("login after: %q", r.out)
	}
}

// A lock kingo-pod cannot take is no renewal: logout says what is wrong
// at once (code review of 6o).
func TestLoginLockThatCannotBeTaken(t *testing.T) {
	l := newLaptop(t)
	loggedIn(t, l)
	os.MkdirAll(l.places.ClaudeLogin()+".lock", 0o700) // a folder in its place
	r := l.run("", "login", "logout")
	if r.code == 0 || !strings.Contains(r.err, "could not take the lock of its file of the Claude login") || !strings.Contains(r.err, "kingo-pod did not log you out. Send this line") {
		t.Fatalf("logout: %d %q", r.code, r.err)
	}
}

// TestLoginStore: nono asks kp login store, one request each time, with
// kp's state folder in --state (part M). What it answers is
// internal/login's.
func TestLoginStore(t *testing.T) {
	l := newLaptop(t)
	state := filepath.Join(t.TempDir(), "elsewhere")
	ask := func(req string, args ...string) result {
		t.Helper()
		full := `{"protocol":"nono.credential-provider.v1","credential_name":"kingo_login","provider":"claude_code",` + req + `}`
		return l.run(full, append([]string{"login", "store"}, args...)...)
	}
	r := ask(`"operation":"put","payload":{"fields":[{"path":"access_token","value":"real-a"}]}`, "--state", state)
	var put struct {
		Payload struct {
			Phantoms []string `json:"phantoms"`
		} `json:"payload"`
	}
	if r.code != 0 || json.Unmarshal([]byte(r.out), &put) != nil || len(put.Payload.Phantoms) != 1 {
		t.Fatalf("put: %d %q %q", r.code, r.out, r.err)
	}
	resolve := `"operation":"resolve","payload":{"phantom":"` + put.Payload.Phantoms[0] + `"}`
	if r := ask(resolve, "--state", state); r.code != 0 || r.out != `{"operation":"resolve","payload":{"value":"real-a"}}`+"\n" {
		t.Errorf("resolve: %d %q %q", r.code, r.out, r.err)
	}
	// without --state: kp's own state folder, which has no login
	if r := ask(resolve); r.code != 0 || r.out != `{"operation":"resolve","payload":{"value":null}}`+"\n" {
		t.Errorf("resolve in kp's state folder: %d %q %q", r.code, r.out, r.err)
	}
	if r := ask(resolve, "--state", "rel/dir"); r.code != 2 || !strings.Contains(r.err, "takes a full path") {
		t.Errorf("relative --state: %d %q", r.code, r.err)
	}
}

func TestIsLoginStore(t *testing.T) {
	for args, want := range map[string]bool{"login store": true, "login store --state /x": true, "login": false, "login logout": false, "store": false, "": false} {
		if got := isLoginStore(strings.Fields(args)); got != want {
			t.Errorf("%q: %v", args, got)
		}
	}
}

// oldLogin gives the laptop a Claude login as kpcl of kp 2.0.0-rc.25
// leaves it, with stand-ins of nono's shape and another login in nono's
// file, and a project for kpcl; it gives the project, the access stand-in
// and nono's file. Claude Code 2.1.326 wrote the login into another
// project's own file, in place of kp's link to the shared one.
func oldLogin(t *testing.T, l *laptop) (dir, access, store string) {
	t.Helper()
	dir = newProject(t, l, "practice")
	installed(t, l, "nono", "claude")
	access, refresh := "sk-ant-oat01-"+strings.Repeat("a", 64), "nono_"+strings.Repeat("b", 64)
	other := filepath.Join(l.places.Share, "agents", "claude-login", "otherproject")
	os.MkdirAll(other, 0o700)
	os.WriteFile(filepath.Join(other, ".credentials.json"), fmt.Appendf(nil, `{"claudeAiOauth":{"accessToken":%q,"refreshToken":%q,"expiresAt":1}}`, access, refresh), 0o600)
	store = filepath.Join(l.places.Home, ".local", "state", "nono", "oauth-capture", "providers.json")
	os.MkdirAll(filepath.Dir(store), 0o700)
	os.WriteFile(store, fmt.Appendf(nil, `{"version": 1, "tokens": {
  %q: {"real": "real-access", "admitted_consumers": ["proxy.claude_code_oauth_0", "proxy.claude_code_oauth_1"], "created_at_secs": 1},
  %q: {"real": "real-refresh", "admitted_consumers": ["oauth.claude_code"], "created_at_secs": 2},
  "nono_ccc": {"real": "codex", "admitted_consumers": ["oauth.openai", "proxy.codex_oauth"], "created_at_secs": 3}}}`, access, refresh), 0o600)
	return dir, access, store
}

// kpc --login moves the login of kp 2.0.0-rc.25 from nono's file into kp's:
// Claude Code keeps its stand-ins, and no student logs in again (part M3).
func TestLoginMovesTheOldLogin(t *testing.T) {
	l := newLaptop(t)
	dir, access, store := oldLogin(t, l)
	if r := l.run("", "kpc", "--login", dir); r.code != 0 {
		t.Fatalf("kpc --login: %d %q", r.code, r.err)
	}
	if got, err := login.Resolve(l.places.ClaudeLogin(), access); got != "real-access" || err != nil {
		t.Errorf("kp resolves the stand-in to %q, %v", got, err)
	}
	data, _ := os.ReadFile(store)
	if strings.Contains(string(data), "real-") || !strings.Contains(string(data), "codex") {
		t.Errorf("nono's file:\n%s", data)
	}
	if r := l.run("", "login"); !strings.Contains(r.out, "has your Claude login") {
		t.Errorf("kp login: %q", r.out)
	}
	// the project of this start has the login too (part M3b)
	own := agent.LoginFile(l.places, filepath.Base(agentDir(t, l, "claude-login")))
	if _, o, err := readClaudeLogin(own); err != nil || o.AccessToken != access {
		t.Errorf("the project's login: %+v %v", o, err)
	}
}

// While a kpcl of kp 2.0.0-rc.25 runs, kpc --login does not start: that
// session's nono would renew the login behind kp's back.
func TestLoginStartDuringAnOldSession(t *testing.T) {
	l := newLaptop(t)
	dir, _, store := oldLogin(t, l)
	before, _ := os.ReadFile(store)
	unlock, err := fsx.Lock(filepath.Join(l.places.State, oldLoginLock))
	if err != nil {
		t.Fatal(err)
	}
	r := l.run("", "kpc", "--login", dir)
	if r.code != 1 || !strings.Contains(r.err, "a session of an older kingo-pod with your Claude login is open. Close it first, then start Claude Code again") || len(l.exec) != 0 {
		t.Fatalf("kpc --login: %d %q %v", r.code, r.err, l.exec)
	}
	if after, _ := os.ReadFile(store); !bytes.Equal(before, after) {
		t.Errorf("nono's file changed:\n%s", after)
	}
	if _, err := os.Stat(l.places.ClaudeLogin()); err == nil {
		t.Error("kp keeps a login")
	}
	unlock()
	// another kp of now moves the login just now: kpc --login waits for its turn
	unlock, err = fsx.Lock(filepath.Join(l.places.State, oldLoginTurn))
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, unlock)
	start := time.Now()
	if r := l.run("", "kpc", "--login", dir); r.code != 0 || time.Since(start) < 200*time.Millisecond {
		t.Fatalf("kpc --login after the old session: %d %q, after %s", r.code, r.err, time.Since(start))
	}
	if has, err := login.Has(l.places.ClaudeLogin()); !has || err != nil {
		t.Errorf("kp has no login: %v %v", has, err)
	}
}

// A file of nono that kp cannot read, or one without the tokens of Claude
// Code's stand-ins, keeps the login where it is: kpc --login says so and starts.
func TestLoginCannotMoveTheLogin(t *testing.T) {
	for store, why := range map[string]string{
		`{"version": 2, "tokens": {}}`: "has a format kingo-pod does not know (version 2)",
		nonoStore:                      "does not hold the tokens that Claude Code knows", // short stand-ins of other tokens
	} {
		l := newLaptop(t)
		dir, _, path := oldLogin(t, l)
		os.WriteFile(path, []byte(store), 0o600)
		r := l.run("", "kpc", "--login", dir)
		if r.code != 0 || !strings.Contains(r.err, "! kingo-pod could not move your Claude login: ") || !strings.Contains(r.err, why+". Claude Code may ask you to log in again.") {
			t.Errorf("%s: kpc --login: %d %q", why, r.code, r.err)
		}
		if _, err := os.Stat(l.places.ClaudeLogin()); err == nil {
			t.Errorf("%s: kp keeps a login", why)
		}
		if data, _ := os.ReadFile(path); string(data) != store {
			t.Errorf("%s: nono's file changed:\n%s", why, data)
		}
	}
}

// kpc --login gives a project without a login that works a copy of the newest
// one that kp keeps the tokens of: log in once, and every project has it
// (part M3b).
func TestLoginSharesTheLogin(t *testing.T) {
	l := newLaptop(t)
	dir := newProject(t, l, "practice")
	installed(t, l, "nono", "claude")
	withLogin := func() {
		t.Helper()
		if r := l.run("", "kpc", "--login", dir); r.code != 0 {
			t.Fatalf("kpc --login: %d %q", r.code, r.err)
		}
	}
	withLogin()
	own := filepath.Join(agentDir(t, l, "claude-login"), ".credentials.json")
	write := func(data string) {
		t.Helper()
		os.Remove(own)
		os.WriteFile(own, []byte(data), 0o600)
	}
	oldLink := func() {
		t.Helper()
		os.Remove(own)
		if err := os.Symlink(agent.LoginFile(l.places, "shared"), own); err != nil {
			t.Fatal(err)
		}
	}
	want := func(data string) {
		t.Helper()
		if got, _ := os.ReadFile(own); string(got) != data {
			t.Errorf("the project's file: %s, want %s", got, data)
		}
	}
	// no login to give: kp's old link of rc.25 goes, Claude Code's file stays
	oldLink()
	withLogin()
	if _, err := os.Lstat(own); err == nil {
		t.Error("the old link is still there")
	}
	write(`{"mcpOAuth":{}}`)
	withLogin()
	want(`{"mcpOAuth":{}}`)
	// a login in another project, and a newer file whose stand-ins kp does not know
	stands, err := login.Put(context.Background(), l.places.ClaudeLogin(), []login.Field{{Path: sandbox.AccessField, Value: "real-access"}, {Path: sandbox.RefreshField, Value: "real-refresh"}})
	if err != nil {
		t.Fatal(err)
	}
	theirs := fmt.Sprintf(`{"accessToken":%q,"refreshToken":%q,"expiresAt":1,"scopes":["user:inference"]}`, stands[0], stands[1])
	stale := `{"accessToken":"sk-ant-oat01-` + strings.Repeat("0", 64) + `","refreshToken":"nono_` + strings.Repeat("0", 64) + `"}`
	for id, data := range map[string]string{
		"otherproject": `{"claudeAiOauth":` + theirs + `,"mcpOAuth":{"server":{"accessToken":"theirs"}}}`,
		"newerproject": `{"claudeAiOauth":` + stale + `}`,
	} {
		f := agent.LoginFile(l.places, id)
		os.MkdirAll(filepath.Dir(f), 0o700)
		os.WriteFile(f, []byte(data), 0o600)
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(agent.LoginFile(l.places, "otherproject"), old, old)
	// the project's file without a login gets it, and keeps its own fields
	withLogin()
	want(`{"claudeAiOauth":` + theirs + `,"mcpOAuth":{}}` + "\n")
	if fi, err := os.Lstat(own); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the project's file: %v %v", fi, err)
	}
	// so do kp's old link and a login whose tokens kp no longer keeps
	oldLink()
	withLogin()
	want(`{"claudeAiOauth":` + theirs + "}\n")
	write(`{"claudeAiOauth":` + stale + `}`)
	withLogin()
	want(`{"claudeAiOauth":` + theirs + "}\n")
	// a login that kp keeps the tokens of stays as Claude Code wrote it
	mine := `{"claudeAiOauth":{"accessToken":"` + stands[0] + `","refreshToken":"` + stands[1] + `","expiresAt":2}}`
	write(mine)
	withLogin()
	want(mine)
}

// The sandbox can write Claude Code's file: kp reads no pipe there, no
// link out of its folder and no file that is too large, and it does not
// wait on any of them.
func TestReadClaudeLoginRefuses(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.json")
	os.WriteFile(outside, []byte(`{"claudeAiOauth":{"accessToken":"x"}}`), 0o600)
	for name, create := range map[string]func(string) error{
		"pipe":  func(p string) error { return syscall.Mkfifo(p, 0o600) },
		"link":  func(p string) error { return os.Symlink(outside, p) },
		"large": func(p string) error { return os.WriteFile(p, make([]byte, maxClaudeFile+1), 0o600) },
	} {
		path := filepath.Join(dir, name, ".credentials.json")
		os.MkdirAll(filepath.Dir(path), 0o700)
		if err := create(path); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { _, _, err := readClaudeLogin(path); done <- err }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: kp read it", name)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: kp waits on it", name)
		}
	}
}
