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
	"slices"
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
// (fakemodel), which notes the Authorization header of each request. The
// model takes only the access token given last (fakemodel's Accept): a
// renewal makes the one before worthless, the harder case for a session
// that still holds it.
type anthropic struct {
	model   *fakemodel.Server
	mu      sync.Mutex
	n       int        // the tokens it gave last
	current string     // the access token the model takes
	asked   []tokenAsk // what came to the token endpoint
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
	a.current = realAccess(a.n)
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
	return slices.Clone(a.asked)
}

// take makes token the access token the model takes.
func (a *anthropic) take(token string) {
	a.mu.Lock()
	a.current = token
	a.mu.Unlock()
}

// takes is the model's Accept.
func (a *anthropic) takes(auth string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return auth == "Bearer "+a.current
}

// tokenName is what the log shows of an Authorization header: the name of
// a real token, or the beginning of a stand-in.
func tokenName(auth string) string {
	t := strings.TrimPrefix(auth, "Bearer ")
	if _, name, ok := strings.Cut(t, "kingotest-"); ok {
		return name
	}
	if len(t) > 24 {
		return "stand-in " + t[:24] + "…"
	}
	return t
}

// anthropic starts the stand-in at 127.0.0.1:443, with the certificate
// that login-setup.sh made for Anthropic's names. HTTP/1.1, as nono
// speaks it with a token endpoint's host (nono 0.83: oauth_capture/mod.rs).
// Its model tells the projects apart by the working folder that Claude
// Code names in each request (Look), and runs a probe that waits until
// the test puts the file go-on into the project (goOn): so a session can
// be held in the middle. It waits 90 seconds at most, below the 2 minutes
// after which Claude Code ends a command, and then says so (gave-up).
func (w *world) anthropic(projects ...string) *anthropic {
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
	probe := `for i in $(seq 90); do [ -e go-on ] && break; sleep 1; done; [ -e go-on ] && echo released || echo gave-up`
	a := &anthropic{}
	a.model = &fakemodel.Server{Probe: probe, Look: projects, Accept: a.takes}
	srv := httptest.NewUnstartedServer(a)
	srv.Listener.Close()
	srv.Listener = l
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	srv.StartTLS()
	w.t.Cleanup(srv.Close)
	return a
}

// narrowed is the profile without network.allow_domain, in a file beside it.
func (w *world) narrowed(profile string) string {
	w.t.Helper()
	data, err := os.ReadFile(profile)
	if err != nil {
		w.t.Fatal(err)
	}
	var p map[string]any
	if err := json.Unmarshal(data, &p); err != nil {
		w.t.Fatal(err)
	}
	network, _ := p["network"].(map[string]any)
	if network["allow_domain"] == nil {
		w.t.Fatalf("the login's profile has no allow_domain: %v", network)
	}
	delete(network, "allow_domain")
	if data, err = json.Marshal(p); err != nil {
		w.t.Fatal(err)
	}
	file := strings.TrimSuffix(profile, ".json") + "-narrowed.json"
	if err := os.WriteFile(file, data, 0o644); err != nil {
		w.t.Fatal(err)
	}
	return file
}

func TestClaudeLoginInNono(t *testing.T) {
	w := newWorld(t)
	second := filepath.Join(w.home, "projects", "second")
	a := w.anthropic(w.project, second)
	if out, err := w.kingo("", time.Minute, "projects", "new", "~/projects/second"); err != nil {
		t.Fatalf("projects new: %v\n%s", err, out)
	}
	if out, err := w.kingoEnv([]string{"KINGO_DRY_RUN=1"}, "", time.Minute, "claude", "--login", "~/projects/practice"); err != nil {
		t.Fatalf("kp claude --login: %v\n%s", err, out)
	}
	profile := w.profile("kingo-claude-login")
	defer func() {
		for _, n := range a.model.Notes() {
			t.Logf("Anthropic saw: %s %s %s %v", n.Kind, n.Path, tokenName(n.Auth), n.Saw)
		}
		for _, ask := range a.asks() {
			t.Logf("Anthropic's token endpoint saw: %+v", ask)
		}
	}()
	w.goOn(w.project)
	w.goOn(second)

	// 1. kp 2.0.0-rc.25's login. Its real tokens lie in nono's file, and
	// Claude Code's stand-ins in practice, where the student logged in:
	// rc.25 linked each project to one shared file, but Claude Code puts a
	// file of its own in place of the link when it writes the login. So
	// second, which rc.25 started too, still has the link, to a file that
	// no Claude Code wrote. kp claude --login moves the login into kp's file (M3), and
	// second gets a copy in place of the link (M3b).
	oldA, oldR := standIn(sandbox.AccessHead), standIn("nono_")
	w.writeLogin(w.project, oldA, oldR, time.Now().Add(8*time.Hour))
	shared := filepath.Join(w.places.Share, "agents", "claude-login", "shared")
	os.MkdirAll(shared, 0o700)
	os.MkdirAll(filepath.Dir(w.loginFile(second)), 0o700)
	if err := os.Symlink(filepath.Join(shared, ".credentials.json"), w.loginFile(second)); err != nil {
		t.Fatal(err)
	}
	nono := sandbox.LoginStore(func(string) string { return "" }, w.home)
	os.MkdirAll(filepath.Dir(nono), 0o700)
	now := time.Now().Unix()
	data := fmt.Appendf(nil, `{"version": 1, "tokens": {
  %q: {"real": %q, "admitted_consumers": ["proxy.claude_code_oauth_0", "proxy.claude_code_oauth_1"], "created_at_secs": %d},
  %q: {"real": %q, "admitted_consumers": ["oauth.claude_code"], "created_at_secs": %d}}}`, oldA, oldAccess, now, oldR, oldRefresh, now)
	if err := os.WriteFile(nono, data, 0o600); err != nil {
		t.Fatal(err)
	}
	a.take(oldAccess)
	w.turn(a, w.project, oldAccess)
	if data, _ := os.ReadFile(nono); strings.Contains(string(data), "kingotest") {
		t.Errorf("the login is still in nono's file:\n%s", data)
	}
	w.turn(a, second, oldAccess)
	if fi, err := os.Lstat(w.loginFile(second)); err != nil || !fi.Mode().IsRegular() || w.readLogin(second).AccessToken != oldA {
		t.Errorf("second has no copy of the login in place of rc.25's link: %v", err)
	}

	// 2. kp login logout: the stand-ins lead to no real token any more.
	// nono 0.83 sends a stand-in that kp no longer knows on as it is, and
	// Anthropic refuses it.
	if out, err := w.kingo("", time.Minute, "login", "logout"); err != nil {
		t.Fatalf("login logout: %v\n%s", err, out)
	}
	if _, err := os.Stat(w.loginFile(w.project)); err == nil {
		t.Error("the project's login is still there after kp login logout")
	}
	from := len(a.model.Notes())
	out, err := w.nonoRun(profile, "curl", "-sS", "-o", "/dev/null", "-w", "HTTP %{http_code}\n", "-H", "Authorization: Bearer "+oldA, "-H", "Content-Type: application/json", "-d", "{}", "https://api.anthropic.com/v1/messages")
	t.Logf("a request with the old stand-in (%v):\n%s", err, out)
	after := a.model.Notes()[from:]
	if len(after) != 1 || after[0].Auth != "Bearer "+oldA {
		t.Error("after kp login logout, nono should send the old stand-in as it is, once")
	}

	// 3. A login, as Claude Code makes it: nono gives kp the tokens (put)
	// and Claude Code stand-ins.
	ask := `{"grant_type":"authorization_code","code":"kingotest-code","redirect_uri":"https://platform.claude.com/oauth/code/callback","client_id":"` + login.ClientID + `","code_verifier":"kingotest-verifier","state":"kingotest-state"}`
	tokens := filepath.Join(w.project, "tokens.json")
	out, err = w.nonoRun(profile, "curl", "-sS", "--fail-with-body", "-o", tokens, "-H", "Content-Type: application/json", "-d", ask, "https://platform.claude.com/v1/oauth/token")
	data, _ = os.ReadFile(tokens)
	os.Remove(tokens)
	if err != nil {
		t.Fatalf("the login in nono: %v\n%s\n%s", err, out, data)
	}
	var got struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	}
	json.Unmarshal(data, &got)
	if !isStandIn(got.Access, sandbox.AccessHead) || !isStandIn(got.Refresh, "nono_") {
		t.Fatalf("Claude Code would hold no stand-ins after the login: %+v", got)
	}
	if token, err := login.Resolve(w.places.ClaudeLogin(), got.Access); token != realAccess(1) || err != nil {
		t.Fatalf("kp resolves the new stand-in to %q, %v", token, err)
	}

	// 3b. The agent with a login reaches the rest of the internet too, for
	// uv, pnpm and git. Without the profile's allow_domain, nono lets it
	// reach Anthropic's hosts only (nono issue 2446); if that changes, the
	// line in internal/sandbox/profile.go can go.
	for _, c := range []struct {
		profile string
		open    bool
	}{{profile, true}, {w.narrowed(profile), false}} {
		out, _ := w.nonoRun(c.profile, "curl", "-sS", "--retry", "3", "--max-time", "60", "-o", "/dev/null", "-w", "HTTP %{http_code}\n", "https://pypi.org/simple/six/")
		want := "HTTP 200"
		if !c.open {
			want = "response 403" // curl's words for the refusal of nono's proxy
		}
		if !strings.Contains(out, want) {
			t.Errorf("PyPI with %s: no %q", filepath.Base(c.profile), want)
		}
	}

	// 4. Two sessions at once. second has no login now and gets
	// practice's (M3b). Its probe waits until the test lets it go on, so
	// it is still running while practice runs a whole turn.
	w.writeLogin(w.project, got.Access, got.Refresh, time.Now().Add(8*time.Hour))
	if err := os.Remove(filepath.Join(second, "go-on")); err != nil {
		t.Fatal(err)
	}
	from = len(a.model.Notes())
	ended := make(chan struct{})
	go func() { defer close(ended); w.withLogin(second) }()
	w.waitForProbe(a, from, second, ended)
	if o := w.readLogin(second); o.AccessToken != got.Access {
		t.Errorf("the second project did not get the login: %+v", o)
	}
	w.turn(a, w.project, realAccess(1))

	// 5. practice renews, while second still runs: nono asks kp
	// (refresh), and kp asks Anthropic with Claude Code's client ID.
	// Claude Code keeps its stand-ins, which kp now resolves to the
	// renewed token.
	w.expireLogin(w.project)
	asked := len(a.asks())
	w.turn(a, w.project, realAccess(2))
	if o := w.readLogin(w.project); o.ExpiresAt < time.Now().UnixMilli() || !isStandIn(o.AccessToken, sandbox.AccessHead) {
		t.Errorf("Claude Code did not keep the renewal: %+v", o)
	}

	// 6. second goes on. Its nono may still hold the token of before for
	// a minute (sandbox.LoginCacheSeconds), which Anthropic now refuses;
	// Claude Code then renews too, and kp gives it the renewed tokens
	// without asking Anthropic again (login.Refresh). So Anthropic sees
	// one renewal in all.
	held := from
	from = len(a.model.Notes())
	w.goOn(second)
	select {
	case <-ended:
	case <-time.After(5 * time.Minute):
		t.Fatal("second did not end")
	}
	for _, n := range a.model.Notes()[held:] {
		if slices.Contains(n.Saw, second) && slices.ContainsFunc(n.Results, func(r string) bool { return strings.Contains(r, "gave-up") }) {
			t.Error("second's probe stopped waiting before practice renewed: the runner was slow, so steps 5 and 6 prove nothing")
		}
	}
	w.modelSaw(a, from, realAccess(2), second)
	if asks := a.asks()[asked:]; len(asks) != 1 || asks[0] != (tokenAsk{"refresh_token", realRefresh(1), login.ClientID, asks[0].Agent}) || !strings.HasPrefix(asks[0].Agent, "kingo-pod/") {
		t.Errorf("the renewal at Anthropic: %+v", asks)
	}
}

// withLogin starts Claude Code with the login in dir (kp claude --login) and
// lets it run the probe.
// A turn takes seconds; 4 minutes for one keeps the whole test within go
// test's -timeout, which ends it without the log of what Anthropic saw.
func (w *world) withLogin(dir string) {
	out, err := w.kingo("", 4*time.Minute, append([]string{"claude", "--login", dir}, strict...)...)
	w.t.Logf("kp claude --login %s (%v):\n%s", filepath.Base(dir), err, out)
	if err != nil || !strings.Contains(out, fakemodel.Done) {
		w.t.Errorf("kp claude --login in %s did not finish its turn: %v", filepath.Base(dir), err)
	}
}

// goOn lets the probe in dir go on, at once from then on.
func (w *world) goOn(dir string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "go-on"), nil, 0o644); err != nil {
		w.t.Fatal(err)
	}
}

// waitForProbe waits until the Claude Code in dir called its probe, which
// then waits for go-on: the session is running.
func (w *world) waitForProbe(a *anthropic, from int, dir string, ended <-chan struct{}) {
	w.t.Helper()
	for deadline := time.Now().Add(4 * time.Minute); time.Now().Before(deadline); {
		for _, n := range a.model.Notes()[from:] {
			if n.Kind == "tool call" && slices.Contains(n.Saw, dir) {
				return
			}
		}
		select {
		case <-ended:
			w.t.Fatalf("kp claude --login in %s ended before its probe ran", filepath.Base(dir))
		case <-time.After(500 * time.Millisecond):
		}
	}
	w.t.Fatalf("Claude Code in %s did not call its probe", filepath.Base(dir))
}

// turn runs kp claude --login in dir and checks that the model took its requests with
// the real token want.
func (w *world) turn(a *anthropic, dir, want string) {
	w.t.Helper()
	from := len(a.model.Notes())
	w.withLogin(dir)
	w.modelSaw(a, from, want, dir)
}

// modelSaw checks that the model took a request from the Claude Code in
// dir since its note from, with the real token want. It takes no other
// (Accept), so one is enough.
func (w *world) modelSaw(a *anthropic, from int, want, dir string) {
	w.t.Helper()
	var refused []string
	for _, n := range a.model.Notes()[from:] {
		if !strings.HasSuffix(n.Path, "/v1/messages") || !slices.Contains(n.Saw, dir) {
			continue
		}
		if n.Kind != "refused" && n.Auth == "Bearer "+want {
			return
		}
		refused = append(refused, tokenName(n.Auth))
	}
	w.t.Errorf("the model took no request from %s with the real token %s; it refused %v", filepath.Base(dir), tokenName(want), refused)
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
	p, _ := list.Find(dir, w.home) // as kp claude --login finds it
	if p == nil {
		w.t.Fatalf("no project %s", dir)
	}
	return agent.LoginFile(w.places, p.ID)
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
	w.loginJSON(dir, &f)
	return f.ClaudeAiOauth
}

// expireLogin lets the access token in dir run out, as after a night:
// Claude Code renews before its next request. Its other fields stay.
func (w *world) expireLogin(dir string) {
	w.t.Helper()
	var f map[string]map[string]any
	if !w.loginJSON(dir, &f) || f["claudeAiOauth"] == nil {
		w.t.FailNow()
	}
	f["claudeAiOauth"]["expiresAt"] = time.Now().Add(-time.Minute).UnixMilli()
	data, _ := json.Marshal(f)
	if err := os.WriteFile(w.loginFile(dir), data, 0o600); err != nil {
		w.t.Fatal(err)
	}
}

// loginJSON reads Claude Code's login in dir into v.
func (w *world) loginJSON(dir string, v any) bool {
	w.t.Helper()
	data, err := os.ReadFile(w.loginFile(dir))
	if err == nil {
		err = json.Unmarshal(data, v)
	}
	if err != nil {
		w.t.Errorf("Claude Code's login in %s: %v\n%s", filepath.Base(dir), err, data)
	}
	return err == nil
}
