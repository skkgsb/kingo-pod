package login

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
)

const accessField, refreshField = sandbox.AccessField, sandbox.RefreshField

var (
	accessShape  = regexp.MustCompile(`^sk-ant-oat01-[0-9a-f]{64}$`)
	refreshShape = regexp.MustCompile(`^nono_[0-9a-f]{64}$`)
	now          = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
)

// login puts a login with the real tokens access and refresh into a new
// file, and gives the file and the two stand-ins.
func login(t *testing.T, access, refresh string) (path, a, r string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "state", "claude-login.json")
	got, err := Put(context.Background(), path, []Field{{accessField, access}, {refreshField, refresh}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || !accessShape.MatchString(got[0]) || !refreshShape.MatchString(got[1]) {
		t.Fatalf("stand-ins %q do not have nono's shape", got)
	}
	return path, got[0], got[1]
}

// renewer answers each refresh with new tokens, counting them; it checks
// that kp sends the real refresh token it keeps.
type renewer struct {
	calls  atomic.Int32
	want   string
	answer Answer
	err    error
}

func (r *renewer) renew(_ context.Context, refresh string) (Answer, error) {
	r.calls.Add(1)
	if refresh != r.want {
		return Answer{}, errors.New("kp sent the wrong refresh token")
	}
	return r.answer, r.err
}

// clock is a clock that stands at t.
func clock(t time.Time) func() time.Time { return func() time.Time { return t } }

func resolve(t *testing.T, path, stand string) string {
	t.Helper()
	got, err := Resolve(path, stand)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestPutAndResolve(t *testing.T) {
	path, a, r := login(t, "sk-ant-oat01-real-access", "sk-ant-ort01-real-refresh")
	if got := resolve(t, path, a); got != "sk-ant-oat01-real-access" {
		t.Errorf("the access stand-in gives %q", got)
	}
	// the refresh token never leaves kp; an unknown stand-in names nothing
	for _, s := range []string{r, "sk-ant-oat01-" + strings.Repeat("0", 64), ""} {
		if got := resolve(t, path, s); got != "" {
			t.Errorf("%q gives %q", s, got)
		}
	}
	fi, err := os.Stat(path)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the file is %v, %v; want it for the student alone", fi.Mode(), err)
	}
}

func TestNewLoginKeepsOldStandIns(t *testing.T) {
	path, a, _ := login(t, "old-access", "old-refresh")
	got, err := Put(context.Background(), path, []Field{{accessField, "new-access"}, {refreshField, "new-refresh"}})
	if err != nil {
		t.Fatal(err)
	}
	if got[0] == a {
		t.Errorf("a new login got the old stand-in")
	}
	// a session that runs still holds a: it goes on with the new login
	for _, s := range []string{a, got[0]} {
		if v := resolve(t, path, s); v != "new-access" {
			t.Errorf("%q gives %q, want the new access token", s, v)
		}
	}
	for range maxStandIns + 3 {
		if _, err := Put(context.Background(), path, []Field{{accessField, "x"}}); err != nil {
			t.Fatal(err)
		}
	}
	if v := resolve(t, path, a); v != "" {
		t.Errorf("kp keeps more than %d stand-ins", maxStandIns)
	}
}

func TestPutRefusesWhatItDoesNotKnow(t *testing.T) {
	path, a, _ := login(t, "access", "refresh")
	for _, fields := range [][]Field{
		{{"id_token", "eyJ…"}},
		{{accessField, "a"}, {accessField, "b"}},
		{{accessField, ""}},
	} {
		if _, err := Put(context.Background(), path, fields); err == nil {
			t.Errorf("Put took %v", fields)
		}
	}
	if v := resolve(t, path, a); v != "access" {
		t.Errorf("a refused login changed the file: %q", v)
	}
}

func TestRefreshRenewsOnceForAllSessions(t *testing.T) {
	path, a, r := login(t, "access-1", "refresh-1")
	ren := &renewer{want: "refresh-1", answer: Answer{AccessToken: "access-2", RefreshToken: "refresh-2", ExpiresIn: 28800, Scope: "user:inference"}}
	got, err := Refresh(context.Background(), path, r, clock(now), ren.renew)
	if err != nil {
		t.Fatal(err)
	}
	if got.StandIns[accessField] != a || got.StandIns[refreshField] != r || got.ExpiresIn != 28800 || got.Scope != "user:inference" {
		t.Errorf("refresh answered %+v; want the same stand-ins", got)
	}
	if v := resolve(t, path, a); v != "access-2" {
		t.Errorf("after the refresh the stand-in gives %q", v)
	}
	// another session asks 30 seconds later: the same tokens, no second refresh
	again, err := Refresh(context.Background(), path, r, clock(now.Add(30*time.Second)), ren.renew)
	if err != nil {
		t.Fatal(err)
	}
	if ren.calls.Load() != 1 || again.ExpiresIn != 28770 || again.StandIns[accessField] != a {
		t.Errorf("calls %d, answer %+v", ren.calls.Load(), again)
	}
	// later, kp renews again, now with the new refresh token
	ren.want, ren.answer = "refresh-2", Answer{AccessToken: "access-3", ExpiresIn: 28800}
	if _, err := Refresh(context.Background(), path, r, clock(now.Add(2*time.Minute)), ren.renew); err != nil {
		t.Fatal(err)
	}
	if v := resolve(t, path, a); v != "access-3" || ren.calls.Load() != 2 {
		t.Errorf("calls %d, stand-in gives %q", ren.calls.Load(), v)
	}
	// Anthropic sent no new refresh token: the one before stays
	ren.want = "refresh-2"
	if _, err := Refresh(context.Background(), path, r, clock(now.Add(4*time.Minute)), ren.renew); err != nil {
		t.Errorf("the kept refresh token was not sent: %v", err)
	}
}

func TestRefreshAtTheSameMoment(t *testing.T) {
	path, _, r := login(t, "access-1", "refresh-1")
	ren := &renewer{want: "refresh-1", answer: Answer{AccessToken: "access-2", RefreshToken: "refresh-2", ExpiresIn: 3600}}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := Refresh(context.Background(), path, r, clock(now), ren.renew); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := ren.calls.Load(); n != 1 {
		t.Errorf("four sessions at once renewed %d times", n)
	}
}

func TestRefreshUnknownOrLoggedOut(t *testing.T) {
	path, a, r := login(t, "access", "refresh")
	ren := &renewer{want: "refresh", err: ErrLoggedOut}
	if _, err := Refresh(context.Background(), path, a, clock(now), ren.renew); !errors.Is(err, ErrNoLogin) || ren.calls.Load() != 0 {
		t.Errorf("an access stand-in as refresh: %v, %d calls", err, ren.calls.Load())
	}
	if _, err := Refresh(context.Background(), path, r, clock(now), ren.renew); !errors.Is(err, ErrLoggedOut) {
		t.Fatalf("got %v", err)
	}
	// the sessions that run go on until the access token runs out; the
	// refresh token is gone
	if v := resolve(t, path, a); v != "access" {
		t.Errorf("after Anthropic refused the refresh token, the access stand-in gives %q", v)
	}
	if _, err := Refresh(context.Background(), path, r, clock(now), ren.renew); !errors.Is(err, ErrNoLogin) || ren.calls.Load() != 1 {
		t.Errorf("a refresh after that: %v, %d calls", err, ren.calls.Load())
	}
	// a passing failure keeps the login
	path, a, r = login(t, "access", "refresh")
	ren = &renewer{want: "refresh", err: errors.New("offline")}
	if _, err := Refresh(context.Background(), path, r, clock(now), ren.renew); err == nil {
		t.Fatal("no error")
	}
	if v := resolve(t, path, a); v != "access" {
		t.Errorf("a failure that passes lost the login: %q", v)
	}
}

func TestRenewSendsWhatClaudeCodeSends(t *testing.T) {
	var got map[string]string
	var kind, agent string
	answer, status := `{"access_token":"new-a","refresh_token":"new-r","expires_in":28800,"scope":"user:inference","token_type":"Bearer"}`, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kind, agent = r.Header.Get("Content-Type"), r.Header.Get("User-Agent")
		body, _ := io.ReadAll(r.Body)
		got = nil
		_ = json.Unmarshal(body, &got)
		w.WriteHeader(status)
		io.WriteString(w, answer)
	}))
	defer srv.Close()
	renew := Renew(srv.Client(), srv.URL)
	a, err := renew(context.Background(), "secret-refresh")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"grant_type": "refresh_token", "refresh_token": "secret-refresh", "client_id": ClientID}
	if !maps.Equal(got, want) {
		t.Errorf("sent %v, want %v", got, want)
	}
	if kind != "application/json" || !strings.HasPrefix(agent, "kingo-pod/") {
		t.Errorf("Content-Type %q, User-Agent %q", kind, agent)
	}
	if a != (Answer{AccessToken: "new-a", RefreshToken: "new-r", ExpiresIn: 28800, Scope: "user:inference"}) {
		t.Errorf("answer %+v", a)
	}
	for _, c := range []struct {
		status int
		answer string
		want   error
	}{
		{400, `{"error":"invalid_grant","error_description":"Refresh token not found or invalid"}`, ErrLoggedOut},
		{500, `{"error":"server_error"}`, nil},
		{200, `{"expires_in":3600}`, nil},
		{200, `not json`, nil},
	} {
		status, answer = c.status, c.answer
		_, err := renew(context.Background(), "secret-refresh")
		switch {
		case err == nil:
			t.Errorf("%d %s: no error", c.status, c.answer)
		case c.want != nil && !errors.Is(err, c.want), c.want == nil && errors.Is(err, ErrLoggedOut):
			t.Errorf("%d %s: %v", c.status, c.answer, err)
		case strings.Contains(err.Error(), "secret"):
			t.Errorf("the error shows the token: %v", err)
		}
	}
}

// ask sends nono's request to Serve and gives its answer.
func ask(t *testing.T, path string, req map[string]any, renew Renewer) (map[string]json.RawMessage, error) {
	t.Helper()
	full := map[string]any{"protocol": protocol, "credential_name": sandbox.LoginCapture, "provider": "claude_code",
		"route_id": "claude_code_oauth", "request_host": "", "request_path": "", "request_method": "",
		"session_id": "s1", "cache_scope": "scope", "config": nil, "interaction": map[string]any{}}
	for k, v := range req {
		full[k] = v
	}
	in, _ := json.Marshal(full)
	var out bytes.Buffer
	if err := Serve(context.Background(), bytes.NewReader(in), &out, path, clock(now), renew); err != nil {
		return nil, err
	}
	var reply map[string]json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatalf("answer %q: %v", out.String(), err)
	}
	return reply, nil
}

func TestServeSpeaksNonosProtocol(t *testing.T) {
	path := filepath.Join(t.TempDir(), "claude-login.json")
	reply, err := ask(t, path, map[string]any{"operation": "put", "payload": map[string]any{"fields": []Field{{accessField, "real-a"}, {refreshField, "real-r"}}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var put struct {
		Phantoms []string `json:"phantoms"`
	}
	if string(reply["operation"]) != `"put"` || json.Unmarshal(reply["payload"], &put) != nil || len(put.Phantoms) != 2 || len(reply) != 2 {
		t.Fatalf("put answered %v", reply)
	}
	reply, err = ask(t, path, map[string]any{"operation": "resolve", "payload": map[string]string{"phantom": put.Phantoms[0]}}, nil)
	if err != nil || string(reply["payload"]) != `{"value":"real-a"}` {
		t.Errorf("resolve answered %s, %v", reply["payload"], err)
	}
	reply, err = ask(t, path, map[string]any{"operation": "resolve", "payload": map[string]string{"phantom": put.Phantoms[1]}}, nil)
	if err != nil || string(reply["payload"]) != `{"value":null}` {
		t.Errorf("resolve of the refresh stand-in answered %s, %v", reply["payload"], err)
	}
	ren := &renewer{want: "real-r", answer: Answer{AccessToken: "real-a2", ExpiresIn: 3600}}
	reply, err = ask(t, path, map[string]any{"operation": "refresh", "payload": map[string]string{"phantom": put.Phantoms[1]}}, ren.renew)
	if err != nil {
		t.Fatal(err)
	}
	// only the names nono's OAuthRefresh knows; it refuses any other
	var refresh map[string]json.RawMessage
	if err := json.Unmarshal(reply["payload"], &refresh); err != nil {
		t.Fatal(err)
	}
	for k := range refresh {
		if k != "phantoms" && k != "expires_in" && k != "refresh_token_expires_in" && k != "token_type" && k != "scope" {
			t.Errorf("refresh answered the name %q, which nono refuses", k)
		}
	}
	want := `{"access_token":"` + put.Phantoms[0] + `","refresh_token":"` + put.Phantoms[1] + `"}`
	if string(refresh["phantoms"]) != want || string(refresh["expires_in"]) != "3600" {
		t.Errorf("refresh answered %s", reply["payload"])
	}
	for _, bad := range []map[string]any{
		{"protocol": "other.v2", "operation": "resolve", "payload": map[string]string{"phantom": put.Phantoms[0]}},
		{"provider": "codex", "operation": "resolve", "payload": map[string]string{"phantom": put.Phantoms[0]}},
		{"credential_name": "kingo_key", "operation": "resolve", "payload": map[string]string{"phantom": put.Phantoms[0]}},
		{"operation": "delete", "payload": map[string]string{}},
	} {
		if _, err := ask(t, path, bad, nil); err == nil {
			t.Errorf("Serve answered %v", bad)
		}
	}
}

func TestPutOverABrokenFile(t *testing.T) {
	for _, broken := range []string{"{not json", `{"version": 2, "tokens": {}}`} {
		path := filepath.Join(t.TempDir(), "claude-login.json")
		if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Resolve(path, "x"); err == nil {
			t.Errorf("%s: Resolve read it", broken)
		}
		// logging in again is the way out of a broken login
		got, err := Put(context.Background(), path, []Field{{accessField, "a"}})
		if err != nil {
			t.Fatalf("%s: %v", broken, err)
		}
		if v := resolve(t, path, got[0]); v != "a" {
			t.Errorf("%s: after a new login the stand-in gives %q", broken, v)
		}
	}
}

func TestRefreshGivesUpAtTheDeadline(t *testing.T) {
	path, _, r := login(t, "access", "refresh")
	unlock, err := fsx.Lock(path + ".lock") // another kp, renewing
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ren := &renewer{want: "refresh", answer: Answer{AccessToken: "new"}}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if _, err := Refresh(ctx, path, r, clock(now), ren.renew); err == nil || ren.calls.Load() != 0 {
		t.Errorf("waited past the deadline: %v, %d calls", err, ren.calls.Load())
	}
}

func TestReuseOnlyWhileTheTokenLasts(t *testing.T) {
	path, _, r := login(t, "access-1", "refresh-1")
	ren := &renewer{want: "refresh-1", answer: Answer{AccessToken: "access-2", ExpiresIn: 90, Scope: "user:inference"}}
	if _, err := Refresh(context.Background(), path, r, clock(now), ren.renew); err != nil {
		t.Fatal(err)
	}
	// 40 seconds later only 50 are left: kp renews again; Anthropic named
	// no scope this time, so the last one stays
	ren.answer = Answer{AccessToken: "access-3", ExpiresIn: 3600}
	got, err := Refresh(context.Background(), path, r, clock(now.Add(40*time.Second)), ren.renew)
	if err != nil {
		t.Fatal(err)
	}
	if ren.calls.Load() != 2 || got.ExpiresIn != 3600 || got.Scope != "user:inference" {
		t.Errorf("calls %d, answer %+v", ren.calls.Load(), got)
	}
}

// Forget takes the login away for every session, also a broken file, and
// waits for a renewal that runs (kp login logout, part M2).
func TestHasAndForget(t *testing.T) {
	path, a, _ := login(t, "real-access", "real-refresh")
	if has, err := Has(path); !has || err != nil {
		t.Fatalf("Has: %v %v", has, err)
	}
	unlock, err := fsx.Lock(path + ".lock") // a renewal
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(100*time.Millisecond, unlock)
	start := time.Now()
	if had, err := Forget(context.Background(), path); !had || err != nil {
		t.Fatalf("Forget: %v %v", had, err)
	}
	if time.Since(start) < 100*time.Millisecond {
		t.Error("Forget did not wait for the renewal")
	}
	if got := resolve(t, path, a); got != "" {
		t.Errorf("after Forget the stand-in names %q", got)
	}
	if has, err := Has(path); has || err != nil {
		t.Errorf("Has after Forget: %v %v", has, err)
	}
	if had, err := Forget(context.Background(), path); had || err != nil {
		t.Errorf("Forget of nothing: %v %v", had, err)
	}
	os.WriteFile(path, []byte("not json"), 0o600)
	if _, err := Has(path); err == nil {
		t.Error("Has read a broken file")
	}
	if had, err := Forget(context.Background(), path); !had || err != nil {
		t.Errorf("Forget of a broken file: %v %v", had, err)
	}
}

// Adopt keeps the login that nono's file holds for Claude Code's
// stand-ins, and kp then resolves and renews it as its own (part M3). Two
// projects logged in on their own: both stand-ins name the newest tokens.
func TestAdopt(t *testing.T) {
	a1, r1 := "sk-ant-oat01-"+strings.Repeat("a1", 32), "nono_"+strings.Repeat("b1", 32)
	a2, r2 := "sk-ant-oat01-"+strings.Repeat("a2", 32), "nono_"+strings.Repeat("B2", 32) // nono takes either case of hex digits
	held := []string{a1, r1, a2, r2, a1, r1, "", ""}
	reals := map[string]sandbox.LoginToken{
		a1: {Real: "access-1", Created: 1}, r1: {Real: "refresh-1", Created: 1},
		a2: {Real: "access-2", Created: 5}, r2: {Real: "refresh-2", Created: 5},
		"nono_" + strings.Repeat("c", 64): {Real: "old-access", Created: 9},
	}
	path := filepath.Join(t.TempDir(), "state", "claude-login.json")
	if err := Adopt(context.Background(), path, held, reals); err != nil {
		t.Fatalf("Adopt: %v", err)
	}
	for _, a := range []string{a1, a2} {
		if got := resolve(t, path, a); got != "access-2" {
			t.Errorf("%s gives %q", a[:16], got)
		}
	}
	ren := &renewer{want: "refresh-2", answer: Answer{AccessToken: "access-3", ExpiresIn: 28800}}
	got, err := Refresh(context.Background(), path, r1, clock(now), ren.renew)
	if err != nil || got.StandIns[accessField] != a2 || got.StandIns[refreshField] != r2 {
		t.Fatalf("refresh: %+v %v", got, err)
	}
	// kp keeps a login now: Adopt changes nothing
	before, _ := os.ReadFile(path)
	if err := Adopt(context.Background(), path, held, map[string]sandbox.LoginToken{a1: {Real: "other"}, r1: {Real: "other"}}); err != nil {
		t.Errorf("Adopt over kp's login: %v", err)
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Errorf("kp's login changed:\n%s", after)
	}
}

// Adopt keeps nothing that kp could not use as its own login.
func TestAdoptRefuses(t *testing.T) {
	a := "sk-ant-oat01-" + strings.Repeat("a", 64)
	r := "nono_" + strings.Repeat("b", 64)
	reals := map[string]sandbox.LoginToken{a: {Real: "real-access"}, r: {Real: "real-refresh"}}
	for name, held := range map[string][]string{
		"no refresh token":     {a},
		"no token in the file": {a, "nono_" + strings.Repeat("c", 64)},
		"short":                {"sk-ant-oat01-aaa", r},
		"not hex":              {"sk-ant-oat01-" + strings.Repeat("g", 64), r},
		"another shape":        {a, "sk-ant-ort01-" + strings.Repeat("b", 64)},
	} {
		path := filepath.Join(t.TempDir(), "claude-login.json")
		if err := Adopt(context.Background(), path, held, reals); err == nil || !strings.Contains(err.Error(), "does not hold the tokens that Claude Code knows") {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s: kp wrote a file", name)
		}
	}
	// a file kp cannot read may be a newer kp's: it stays
	path := filepath.Join(t.TempDir(), "claude-login.json")
	os.WriteFile(path, []byte(`{"version": 2}`), 0o600)
	if err := Adopt(context.Background(), path, []string{a, r}, reals); err == nil {
		t.Error("Adopt wrote over a file of version 2")
	}
	if got, _ := os.ReadFile(path); string(got) != `{"version": 2}` {
		t.Errorf("the file changed: %s", got)
	}
}

// Holds: both tokens, named by these stand-ins; not once Anthropic took
// the refresh token back.
func TestHolds(t *testing.T) {
	path, a, r := login(t, "real-access", "real-refresh")
	for _, c := range []struct {
		access, refresh string
		want            bool
	}{{a, r, true}, {r, a, false}, {a, "nono_x", false}, {"", r, false}} {
		if got, err := Holds(path, c.access, c.refresh); got != c.want || err != nil {
			t.Errorf("Holds(%.16s, %.16s) = %v %v", c.access, c.refresh, got, err)
		}
	}
	ren := &renewer{want: "real-refresh", err: ErrLoggedOut}
	Refresh(context.Background(), path, r, clock(now), ren.renew)
	if got, err := Holds(path, a, r); got || err != nil {
		t.Errorf("after the refresh token went: %v %v", got, err)
	}
}
