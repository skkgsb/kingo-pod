//go:build sandbox && login

// The Claude login with the real nono and the real Claude Code (part M4):
// kp keeps the login (part M2) for several sessions at once, a login of
// kp 2.0.0-rc.25 moves into kp's file (M3), a project without a login gets
// the newest (M3b), and kp renews it with Claude Code's client ID. A
// stand-in plays Anthropic at Anthropic's own names, platform.claude.com
// and api.anthropic.com, which login-setup.sh sends to this runner: kp's
// profile stays as a student gets it. Only in the CI job sandbox-login,
// on Linux (.github/workflows/kingo2.yml).
package sandbox

import (
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/login"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakemodel"
)

// The stand-in's tokens: the n-th login or renewal gives realAccess(n) and
// realRefresh(n). oldAccess and oldRefresh are the login of rc.25, which
// lies in nono's file.
func realAccess(n int) string  { return fmt.Sprintf("sk-ant-oat01-kingotest-real-access-%d", n) }
func realRefresh(n int) string { return fmt.Sprintf("sk-ant-ort01-kingotest-real-refresh-%d", n) }

const (
	oldAccess  = "sk-ant-oat01-kingotest-old-access"
	oldRefresh = "sk-ant-ort01-kingotest-old-refresh"
)

// scopes are those of a login with claude.ai (Claude Code 2.1.326).
var scopes = []string{"user:profile", "user:inference", "user:sessions:claude_code", "user:mcp_servers", "user:file_upload", "user:plugins"}

// anthropic is the stand-in for Anthropic: the token endpoint
// (sandbox.ClaudeTokenPath), and every other address is the model's
// (fakemodel), which notes the Authorization header of each request.
type anthropic struct {
	model *fakemodel.Server
	mu    sync.Mutex
	n     int        // the tokens it gave last
	asked []tokenAsk // what came to the token endpoint
}

type tokenAsk struct{ Grant, Refresh, ClientID, Agent string }

func (a *anthropic) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != sandbox.ClaudeTokenPath {
		a.model.ServeHTTP(w, r)
		return
	}
	var ask struct {
		Grant    string `json:"grant_type"`
		Refresh  string `json:"refresh_token"`
		ClientID string `json:"client_id"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&ask)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, tokenAsk{ask.Grant, ask.Refresh, ask.ClientID, r.UserAgent()})
	switch {
	case ask.Grant == "authorization_code":
	case ask.Grant == "refresh_token" && ask.Refresh == realRefresh(a.n) && ask.ClientID == login.ClientID:
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error":"invalid_grant"}`)
		return
	}
	a.n++
	// no id_token: nono refuses an answer with a token it does not
	// replace (nono 0.83: oauth_capture/rewrite.rs)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"token_type": "Bearer", "access_token": realAccess(a.n), "refresh_token": realRefresh(a.n),
		"expires_in": 28800, "scope": strings.Join(scopes, " "),
	})
}

func (a *anthropic) asks() []tokenAsk {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]tokenAsk(nil), a.asked...)
}

// anthropic starts the stand-in at 127.0.0.1:443, with the certificate
// that login-setup.sh made for Anthropic's names. HTTP/1.1, as nono
// speaks it with a token endpoint's host (nono 0.83: oauth_capture/mod.rs).
func (w *world) anthropic() *anthropic {
	w.t.Helper()
	dir := os.Getenv("KINGO_TEST_LOGIN_TLS")
	if dir == "" {
		w.t.Fatal("no KINGO_TEST_LOGIN_TLS: test/sandbox/login-setup.sh runs first, in the CI only")
	}
	cert, err := tls.LoadX509KeyPair(filepath.Join(dir, "server.pem"), filepath.Join(dir, "server.key"))
	if err != nil {
		w.t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:443")
	if err != nil {
		w.t.Fatal(err)
	}
	a := &anthropic{model: &fakemodel.Server{Probe: "echo inside"}}
	srv := httptest.NewUnstartedServer(a)
	srv.Listener.Close()
	srv.Listener = l
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	w.t.Cleanup(srv.Close)
	return a
}

func TestClaudeLoginInNono(t *testing.T) {
	w := newWorld(t)
	a := w.anthropic()
	if out, err := w.kingo("", time.Minute, "projects", "new", "~/projects/second"); err != nil {
		t.Fatalf("projects new: %v\n%s", err, out)
	}
	second := filepath.Join(w.home, "projects", "second")
	if out, err := w.kingoEnv([]string{"KINGO_DRY_RUN=1"}, "", time.Minute, "kpcl", "~/projects/practice"); err != nil {
		t.Fatalf("kpcl: %v\n%s", err, out)
	}
	profile := w.profile("kingo-claude-login")
	defer func() {
		for _, n := range a.model.Notes() {
			t.Logf("Anthropic saw: %s %s %q", n.Kind, n.Path, n.Auth)
		}
		for _, ask := range a.asks() {
			t.Logf("Anthropic's token endpoint saw: %+v", ask)
		}
	}()

	// 1. kp 2.0.0-rc.25's login: the real tokens in nono's file, Claude
	// Code's stand-ins in the project. kpcl moves it into kp's file (M3).
	oldA, oldR := standIn(sandbox.AccessHead), standIn("nono_")
	w.writeLogin(w.project, oldA, oldR, time.Now().Add(8*time.Hour))
	nono := sandbox.LoginStore(func(string) string { return "" }, w.home)
	os.MkdirAll(filepath.Dir(nono), 0o700)
	now := time.Now().Unix()
	data := fmt.Appendf(nil, `{"version": 1, "tokens": {
  %q: {"real": %q, "admitted_consumers": ["proxy.claude_code_oauth_0", "proxy.claude_code_oauth_1"], "created_at_secs": %d},
  %q: {"real": %q, "admitted_consumers": ["oauth.claude_code"], "created_at_secs": %d}}}`, oldA, oldAccess, now, oldR, oldRefresh, now)
	if err := os.WriteFile(nono, data, 0o600); err != nil {
		t.Fatal(err)
	}
	from := len(a.model.Notes())
	w.kpcl(w.project)
	w.modelSaw(a, from, oldAccess)
	if data, _ := os.ReadFile(nono); strings.Contains(string(data), "kingotest") {
		t.Errorf("the login is still in nono's file:\n%s", data)
	}

	// 2. kp login logout: the stand-ins lead to no real token any more
	if out, err := w.kingo("", time.Minute, "login", "logout"); err != nil {
		t.Fatalf("login logout: %v\n%s", err, out)
	}
	if _, err := os.Stat(w.loginFile(w.project)); err == nil {
		t.Error("the project's login is still there after kp login logout")
	}
	from = len(a.model.Notes())
	out, err := w.nonoRun(profile, "sh", "-c", `curl -sS -o /dev/null -w 'HTTP %{http_code}\n' -H "Authorization: Bearer `+oldA+`" -H 'Content-Type: application/json' -d '{}' https://api.anthropic.com/v1/messages`)
	t.Logf("a request with the old stand-in (%v):\n%s", err, out)
	for _, n := range a.model.Notes()[from:] {
		if strings.Contains(n.Auth, "kingotest") {
			t.Errorf("after kp login logout, nono still put a real token into a request: %q", n.Auth)
		}
	}

	// 3. A login, as Claude Code makes it: nono gives kp the tokens (put)
	// and Claude Code stand-ins.
	ask := `{"grant_type":"authorization_code","code":"kingotest-code","redirect_uri":"https://platform.claude.com/oauth/code/callback","client_id":"` + login.ClientID + `","code_verifier":"kingotest-verifier","state":"kingotest-state"}`
	out, err = w.nonoRun(profile, "sh", "-c", `printf 'TOKENS=%s\n' "$(curl -sS --fail-with-body -H 'Content-Type: application/json' -d '`+ask+`' https://platform.claude.com/v1/oauth/token)"`)
	if err != nil {
		t.Fatalf("the login in nono: %v", err)
	}
	var got struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	for _, l := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(l, "TOKENS="); ok {
			json.Unmarshal([]byte(v), &got)
		}
	}
	if !isStandIn(got.Access, sandbox.AccessHead) || !isStandIn(got.Refresh, "nono_") {
		t.Fatalf("Claude Code would hold no stand-ins after the login: %+v", got)
	}
	if token, err := login.Resolve(w.places.ClaudeLogin(), got.Access); token != realAccess(1) || err != nil {
		t.Fatalf("kp resolves the new stand-in to %q, %v", token, err)
	}

	// 4. Two sessions at once, the second in a project without a login,
	// which gets the first's (M3b).
	w.writeLogin(w.project, got.Access, got.Refresh, time.Now().Add(8*time.Hour))
	from = len(a.model.Notes())
	var wg sync.WaitGroup
	for _, dir := range []string{w.project, second} {
		wg.Add(1)
		go func() { defer wg.Done(); w.kpcl(dir) }()
	}
	wg.Wait()
	w.modelSaw(a, from, realAccess(1))
	if o := w.readLogin(second); o.AccessToken != got.Access {
		t.Errorf("the second project did not get the login: %+v", o)
	}

	// 5. Claude Code renews: nono asks kp (refresh), and kp asks
	// Anthropic with Claude Code's client ID. Claude Code keeps its
	// stand-ins, which kp now resolves to the renewed token.
	w.expireLogin(w.project)
	asked, from := len(a.asks()), len(a.model.Notes())
	w.kpcl(w.project)
	if asks := a.asks()[asked:]; len(asks) != 1 || asks[0] != (tokenAsk{"refresh_token", realRefresh(1), login.ClientID, asks[0].Agent}) || !strings.HasPrefix(asks[0].Agent, "kingo-pod/") {
		t.Errorf("the renewal at Anthropic: %+v", asks)
	}
	w.modelSaw(a, from, realAccess(2))
	if o := w.readLogin(w.project); o.ExpiresAt < time.Now().UnixMilli() || !isStandIn(o.AccessToken, sandbox.AccessHead) {
		t.Errorf("Claude Code did not keep the renewal: %+v", o)
	}

	// 6. The other session goes on with the same stand-ins, which lead to
	// the renewed token in its nono too.
	from = len(a.model.Notes())
	w.kpcl(second)
	w.modelSaw(a, from, realAccess(2))
}

// kpcl starts Claude Code with the login in dir and lets it run the probe.
func (w *world) kpcl(dir string) {
	out, err := w.kingo("", 10*time.Minute, append([]string{"kpcl", dir}, strict...)...)
	w.t.Logf("kpcl %s (%v):\n%s", filepath.Base(dir), err, out)
	if err != nil || !strings.Contains(out, fakemodel.Done) {
		w.t.Errorf("kpcl in %s did not finish its turn: %v", filepath.Base(dir), err)
	}
}

// modelSaw checks that the model got requests since its note from, each
// with the real token want, never a stand-in.
func (w *world) modelSaw(a *anthropic, from int, want string) {
	w.t.Helper()
	asked := false
	for _, n := range a.model.Notes()[from:] {
		if !strings.HasSuffix(n.Path, "/v1/messages") {
			continue
		}
		asked = true
		if n.Auth != "Bearer "+want {
			w.t.Errorf("the model got %q, not the real token %s", n.Auth, want)
		}
	}
	if !asked {
		w.t.Errorf("the model got no request; wanted one with %s", want)
	}
}

// standIn is a stand-in as nono makes it: head and 64 hex digits.
func standIn(head string) string {
	b := make([]byte, 32)
	rand.Read(b)
	return head + hex.EncodeToString(b)
}

func isStandIn(s, head string) bool {
	body, ok := strings.CutPrefix(s, head)
	_, err := hex.DecodeString(body)
	return ok && len(body) == 64 && err == nil
}

// claudeOauth is Claude Code's login in its .credentials.json.
type claudeOauth struct {
	AccessToken      string   `json:"accessToken"`
	RefreshToken     string   `json:"refreshToken"`
	ExpiresAt        int64    `json:"expiresAt"`
	Scopes           []string `json:"scopes"`
	SubscriptionType string   `json:"subscriptionType"`
	RateLimitTier    string   `json:"rateLimitTier"`
}

// loginFile is Claude Code's file of the login in the project dir.
func (w *world) loginFile(dir string) string {
	w.t.Helper()
	list, err := project.Load(w.places.ProjectsFile())
	if err != nil {
		w.t.Fatal(err)
	}
	for _, p := range list.Projects {
		if p.Dir == dir {
			return agent.LoginFile(w.places, p.ID)
		}
	}
	w.t.Fatalf("no project %s", dir)
	return ""
}

// writeLogin writes the login that Claude Code writes after a login.
func (w *world) writeLogin(dir, access, refresh string, expires time.Time) {
	w.t.Helper()
	data, _ := json.Marshal(map[string]claudeOauth{"claudeAiOauth": {access, refresh, expires.UnixMilli(), scopes, "pro", "default_claude_ai"}})
	path := w.loginFile(dir)
	os.MkdirAll(filepath.Dir(path), 0o700)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) readLogin(dir string) claudeOauth {
	w.t.Helper()
	var f struct{ ClaudeAiOauth claudeOauth }
	data, err := os.ReadFile(w.loginFile(dir))
	if err == nil {
		err = json.Unmarshal(data, &f)
	}
	if err != nil {
		w.t.Errorf("Claude Code's login in %s: %v", filepath.Base(dir), err)
	}
	return f.ClaudeAiOauth
}

// expireLogin lets the access token in dir run out, as after a night:
// Claude Code renews before its next request. Its other fields stay.
func (w *world) expireLogin(dir string) {
	w.t.Helper()
	path := w.loginFile(dir)
	var f map[string]map[string]any
	data, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(data, &f)
	}
	if err != nil || f["claudeAiOauth"] == nil {
		w.t.Fatalf("Claude Code's login in %s: %v\n%s", filepath.Base(dir), err, data)
	}
	f["claudeAiOauth"]["expiresAt"] = time.Now().Add(-time.Minute).UnixMilli()
	data, _ = json.Marshal(f)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		w.t.Fatal(err)
	}
}
