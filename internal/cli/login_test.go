package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/login"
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
	if r := l.run("", "kpcl", dir); r.code != 0 {
		t.Fatalf("kpcl: %d %s", r.code, r.err)
	}
	delete(l.env, "KINGO_DRY_RUN")
	login := filepath.Join(l.places.Share, "agents", "claude-login")
	os.WriteFile(filepath.Join(login, "shared", ".credentials.json"), []byte(`{"claudeAiOauth":{"accessToken":"sk-ant-oat01-aaa"}}`), 0o600)
	os.MkdirAll(filepath.Join(login, "secondproject"), 0o700)
	os.WriteFile(filepath.Join(login, "secondproject", ".credentials.json"), []byte(`{}`), 0o600)
	store = filepath.Join(l.places.Home, ".local", "state", "nono", "oauth-capture", "providers.json")
	os.MkdirAll(filepath.Dir(store), 0o700)
	os.WriteFile(store, []byte(nonoStore), 0o600)
	return store
}

func TestLoginNone(t *testing.T) {
	l := newLaptop(t)
	if r := l.run("", "login"); r.code != 0 || !strings.Contains(r.out, "This laptop has no Claude login for kpcl. kpcl asks you to log in when it starts.") {
		t.Errorf("login: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "login", "logout"); r.code != 0 || !strings.Contains(r.out, "This laptop had no Claude login for kpcl. Nothing changed.") {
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
	if r.code != 0 || !strings.Contains(r.out, "This laptop has your Claude login for kpcl and the other shortcuts with l.\nTo log out, run: kp login logout\n") {
		t.Fatalf("login: %d %q %q", r.code, r.out, r.err)
	}
	if r := l.run("", "status", "--all"); !strings.Contains(r.out, "a Claude login for kpcl · log out: kp login logout") {
		t.Errorf("status:\n%s", r.out)
	}

	r = l.run("", "login", "logout")
	if r.code != 0 || !strings.Contains(r.out, "✓ kingo-pod logged you out of Claude on this laptop. kpcl asks you to log in again when it starts.") {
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
	// kpcl starts again, with a new link
	dir := filepath.Join(l.places.Home, "projects", "practice")
	l.env["KINGO_DRY_RUN"] = "1"
	if r := l.run("", "kpcl", dir); r.code != 0 {
		t.Errorf("kpcl after logout: %d %s", r.code, r.err)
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
// forgets it after a renewal that runs, while the sessions run on (they
// lose the login once their nono asks kp again).
func TestLogoutOfKpsLogin(t *testing.T) {
	l := newLaptop(t)
	path := filepath.Join(l.places.State, "claude-login.json")
	if _, err := login.Put(context.Background(), path, []login.Field{{Path: "access_token", Value: "real-access"}, {Path: "refresh_token", Value: "real-refresh"}}); err != nil {
		t.Fatal(err)
	}
	if r := l.run("", "login"); !strings.Contains(r.out, "has your Claude login") {
		t.Fatalf("login: %q", r.out)
	}
	unlock, err := fsx.Lock(path + ".lock") // a renewal
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, unlock)
	start := time.Now()
	if r := l.run("", "login", "logout"); r.code != 0 || !strings.Contains(r.out, "logged you out") {
		t.Fatalf("logout: %d %q %q", r.code, r.out, r.err)
	}
	if time.Since(start) < 200*time.Millisecond {
		t.Error("logout did not wait for the renewal")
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
	unlock, err := fsx.Lock(filepath.Join(l.places.State, "claude-login.lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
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
	store := loggedIn(t, l)
	os.MkdirAll(filepath.Join(l.places.State, "claude-login.json.lock"), 0o700) // a folder in its place
	r := l.run("", "login", "logout")
	if r.code == 0 || !strings.Contains(r.err, "could not take the lock of its file of the Claude login") || !strings.Contains(r.err, "kingo-pod did not log you out. Send this line") {
		t.Fatalf("logout: %d %q", r.code, r.err)
	}
	if data, _ := os.ReadFile(store); string(data) != nonoStore {
		t.Errorf("nono's file changed:\n%s", data) // nothing, as it says (code review of M2)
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
