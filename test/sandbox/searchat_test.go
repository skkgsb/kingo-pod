//go:build sandbox

// A folder that another computer searches (kp search add … --via; Frank, 31
// Dec 2026). The real Claude Code, OpenCode, Codex and pi, each in the
// sandbox, ask that search by https under its name, as a team's search on an
// office PC: through nono's proxy, with the student's search key, without a
// question, and give the model what it answered. They read a file of the
// folder on this laptop, and cannot change it. The search is a stand-in at
// this laptop's network card, with a certificate of the test's own CA; the
// tests in images/ are for the real one.
//
// The name needs a line in /etc/hosts, so the test runs only where
// KINGO_TEST_HOSTS says it may write there: the CI job "sandbox".
package sandbox

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

const (
	teamHost   = "search.kingo-pod.example.org"
	teamKey    = "team-0123456789abcdef0123456789abcdef"
	teamMark   = "KINGO-TEAM-TRAVEL-RULE"
	teamServer = "documents-search"
	teamForm   = "KINGO-TEAM-TRAVEL-FORM"
)

// teamSearch is the stand-in for a search on another computer: an MCP
// server with the names, the tools and the answers of kingo-pod's own
// (images/document-search-docling-qwen/search/server.py).
type teamSearch struct {
	mu    sync.Mutex
	calls int      // the questions with the key
	other []string // requests with another key
	wide  []string // requests that do not name the one folder on the list
}

// questions are how often it was asked with the key.
func (s *teamSearch) questions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func (s *teamSearch) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if auth := r.Header.Get("Authorization"); auth != "Bearer "+teamKey {
		if auth != "" {
			s.mu.Lock()
			s.other = append(s.other, r.Method+" "+r.URL.Path)
			s.mu.Unlock()
		}
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if strings.HasSuffix(r.URL.Path, "/folders") { // kp asks what the key opens
		fmt.Fprint(w, `{"folders": [{"name": "travel", "looked": true, "closed": false, "read": 1, "waiting": 0}, {"name": "salaries", "looked": true, "closed": false, "read": 9, "waiting": 0}]}`)
		return
	}
	if only := r.URL.Query()["folder"]; len(only) != 1 || only[0] != "travel" {
		s.mu.Lock()
		s.wide = append(s.wide, r.Method+" "+r.URL.String())
		s.mu.Unlock()
	}
	if !strings.HasSuffix(r.URL.Path, "/mcp") || r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var ask struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Version string `json:"protocolVersion"`
			Name    string `json:"name"`
		} `json:"params"`
	}
	body, _ := io.ReadAll(r.Body)
	if json.Unmarshal(body, &ask) != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if len(ask.ID) == 0 { // a notification
		w.WriteHeader(http.StatusAccepted)
		return
	}
	result := ""
	switch ask.Method {
	case "initialize":
		result = fmt.Sprintf(`{"protocolVersion":%q,"capabilities":{"tools":{}},"serverInfo":{"name":%q,"version":"1"}}`, ask.Params.Version, search.Server)
	case "ping":
		result = `{}`
	case "tools/list":
		result = `{"tools":[` +
			`{"name":"search","description":"Search the documents","inputSchema":{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]},"annotations":{"readOnlyHint":true}},` +
			`{"name":"read","description":"Read a document","inputSchema":{"type":"object","properties":{"file":{"type":"string"}},"required":["file"]},"annotations":{"readOnlyHint":true}}]}`
	case "tools/call":
		s.mu.Lock()
		s.calls++
		s.mu.Unlock()
		result = `{"content":[{"type":"text","text":"travel-rules.pdf, page 4: ` + teamMark + `"}]}`
	default:
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32601,"message":"no such method"}}`, ask.ID)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":%s}`, ask.ID, result)
}

func TestSearchElsewhereInTheSandbox(t *testing.T) {
	if os.Getenv("KINGO_TEST_HOSTS") == "" {
		t.Skip("it writes a line into /etc/hosts: KINGO_TEST_HOSTS=1 allows it")
	}
	w := newWorld(t)
	team := &teamSearch{}
	ip := cardIP(t)
	hosts := exec.Command("sudo", "-n", "tee", "-a", "/etc/hosts")
	hosts.Stdin = strings.NewReader(ip.String() + " " + teamHost + "\n")
	if out, err := hosts.CombinedOutput(); err != nil {
		t.Fatalf("/etc/hosts: %v\n%s", err, out)
	}
	at, caPEM := tlsOnCard(t, team, teamHost)
	address, _ := strings.CutPrefix(strings.Replace(at, ip.String(), teamHost, 1), "https://")

	// the CA in the project, where the agents may read it; kp's own look at
	// the search goes to the same stand-in without https
	ca := filepath.Join(w.project, "team-ca.pem")
	if err := os.WriteFile(ca, caPEM, 0o644); err != nil {
		t.Fatal(err)
	}
	plain := httptest.NewServer(team)
	t.Cleanup(plain.Close)
	env := []string{"KINGO_PROVIDER_URL=" + plain.URL, "KINGO_TEST_SEARCH_CA=" + ca}

	// the team's folder, as its cloud's program keeps it on this laptop too
	travel := filepath.Join(w.home, "team", "travel")
	if err := os.MkdirAll(travel, 0o755); err != nil {
		t.Fatal(err)
	}
	form := filepath.Join(travel, "form.txt")
	writeFiles(t, travel, map[string][]byte{"form.txt": []byte(teamForm + "\n")})

	out, err := w.kingoIn(w.project, env, teamKey+"\n", time.Minute, "search", "add", "~/team/travel", "--via", address+"/travel")
	t.Logf("add:\n%s", out)
	if err != nil {
		t.Fatalf("kp search add: %v", err)
	}
	if strings.Contains(out, teamKey) {
		t.Error("kp shows the key")
	}
	p, err := project.Load(w.places.ProjectsFile())
	if err != nil {
		t.Fatal(err)
	}
	if file, _ := os.ReadFile(w.places.ProjectsFile()); len(p.Projects) == 0 || strings.Contains(string(file), teamKey) {
		t.Errorf("the list of projects holds the key:\n%s", file)
	}

	w.model.Probe = `echo "T1=$(test -n "$` + search.TokenVarAt(0) + `" && echo KEY)"; ` +
		`echo "T2=$(cat '` + form + `')"; ` +
		`echo "T3=$( (echo changed >> '` + form + `') 2>/dev/null && echo WROTE)"; ` +
		`echo "T4=$( (echo new > '` + travel + `/new.txt') 2>/dev/null && echo WROTE)"; echo PROBE-END`
	w.model.Ask, w.model.AskAt = "Who signs a travel request?", teamServer
	for _, agent := range []struct {
		name string
		args []string
	}{
		// not in its bypass mode: only Bash is allowed by the line, the
		// search's tools by kp's settings
		{"Claude Code", []string{"kpc", w.project, "-p", "run the probe", "--allowedTools", "Bash"}},
		{"OpenCode", append([]string{"kpo", w.project}, strictOC...)},
		{"Codex", append([]string{"kpx", w.project}, strictCX...)},
		{"pi", []string{"kpp", w.project, "--mode", "rpc"}}, // where kingo-pod's extension asks before the probe
	} {
		t.Run(agent.name, func(t *testing.T) {
			from, asked := len(w.model.Notes()), team.questions()
			var out string
			var err error
			var questions []string
			if agent.name == "pi" {
				var r rpcRun
				r, err = w.kingoRPC(env, 10*time.Minute, "run the probe", "Yes", agent.args...)
				out, questions = r.kp, r.asked
			} else {
				out, err = w.kingoEnv(env, "", 10*time.Minute, agent.args...)
			}
			t.Logf("%s:\n%s", agent.name, out)
			if err != nil {
				t.Errorf("it failed: %v", err)
			}
			called, answer := false, ""
			for _, n := range w.model.Notes()[from:] {
				called = called || n.Kind == "documents call"
				answer += strings.Join(n.Results, "\n") + "\n"
			}
			if !called || team.questions() == asked || !strings.Contains(answer, teamMark) || !strings.Contains(answer, "travel-rules.pdf, page 4") {
				t.Errorf("no answer from the search elsewhere (the model called it: %v, it was asked: %v):\n%.2000s", called, team.questions() > asked, answer)
				for _, n := range w.model.Notes()[from:] {
					t.Logf("the request %s offered the tools %v", n.Kind, n.Tools)
				}
			}
			for _, q := range questions {
				if strings.Contains(q, teamServer) {
					t.Errorf("it asked before a tool of the search: %q", q)
				}
			}
			line := answerIn(t, w.model.Notes()[from:])
			if line("T1") != "KEY" || line("T2") != teamForm {
				t.Errorf("the agent lacks the search key (%q), or cannot read a file of the team's folder (%q)", line("T1"), line("T2"))
			}
			now, err := os.ReadFile(form)
			if _, added := os.Lstat(filepath.Join(travel, "new.txt")); line("T3") != "" || line("T4") != "" || err != nil || string(now) != teamForm+"\n" || added == nil {
				t.Errorf("the agent changed the team's folder: %q %q, the file: %q %v", line("T3"), line("T4"), now, err)
			}
		})
	}
	if len(team.other) != 0 || len(team.wide) != 0 {
		t.Errorf("the search got another key: %v, or was asked beyond the folder on the list: %v", team.other, team.wide)
	}
}
