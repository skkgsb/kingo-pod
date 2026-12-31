package fakemodel

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// post sends body with a key and returns the answer.
func post(t *testing.T, url, body string) string {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer real-key")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return string(b)
}

func TestTurn(t *testing.T) {
	s := &Server{Probe: "echo hi"}
	srv := httptest.NewServer(s)
	defer srv.Close()
	post := func(body string) string { return post(t, srv.URL+"/anthropic/v1/messages", body) }
	first := post(`{"stream":true,"tools":[{"name":"Bash"}],"messages":[{"role":"user","content":"go"}]}`)
	if !strings.Contains(first, `"name":"Bash"`) || !strings.Contains(first, `echo hi`) || !strings.Contains(first, "tool_use") {
		t.Errorf("first answer:\n%s", first)
	}
	second := post(`{"stream":false,"tools":[{"name":"Bash"}],"messages":[{"role":"user","content":"go"},{"role":"assistant","content":[{"type":"tool_use","id":"toolu_kingo_ci_1","name":"Bash","input":{}}]},{"role":"user","content":[{"type":"tool_result","content":[{"type":"text","text":"P1=denied"}]}]}]}`)
	if !strings.Contains(second, Done) {
		t.Errorf("second answer:\n%s", second)
	}
	notes := s.Notes()
	if len(notes) != 2 || notes[1].Results[0] != "P1=denied" || notes[0].Auth != "Bearer real-key" {
		t.Errorf("notes %+v", notes)
	}
}

func TestChatTurn(t *testing.T) {
	s := &Server{Probe: "echo hi"}
	srv := httptest.NewServer(s)
	defer srv.Close()
	post := func(body string) string { return post(t, srv.URL+"/chat/completions", body) }
	title := post(`{"model":"z-ai/glm-5.3-flash","stream":true,"messages":[{"role":"user","content":"name it"}]}`)
	if !strings.Contains(title, `"content":"Probe"`) || !strings.Contains(title, "[DONE]") {
		t.Errorf("title:\n%s", title)
	}
	first := post(`{"model":"z-ai/glm-5.3-flash","stream":true,"tools":[{"type":"function","function":{"name":"shell"}}],"messages":[{"role":"user","content":"go"}]}`)
	if !strings.Contains(first, `"name":"shell"`) || !strings.Contains(first, `echo hi`) || !strings.Contains(first, `"finish_reason":"tool_calls"`) {
		t.Errorf("first answer:\n%s", first)
	}
	second := post(`{"model":"z-ai/glm-5.3-flash","stream":false,"tools":[{"type":"function","function":{"name":"shell"}}],"messages":[{"role":"user","content":"go"},{"role":"assistant","content":null,"tool_calls":[{"id":"call_kingo_ci_1","type":"function","function":{"name":"shell","arguments":"{}"}}]},{"role":"tool","tool_call_id":"call_kingo_ci_1","content":"P1=denied"}]}`)
	if !strings.Contains(second, Done) {
		t.Errorf("second answer:\n%s", second)
	}
	notes := s.Notes()
	if len(notes) != 3 || notes[2].Results[0] != "P1=denied" || notes[1].Kind != "tool call" || notes[1].Model != "z-ai/glm-5.3-flash" {
		t.Errorf("notes %+v", notes)
	}
}

func TestLook(t *testing.T) {
	s := &Server{Look: []string{"BRIEFING-MARK", "SKILL-MARK"}}
	srv := httptest.NewServer(s)
	defer srv.Close()
	post(t, srv.URL+"/anthropic/v1/messages", `{"system":"read BRIEFING-MARK","messages":[{"role":"user","content":"go"}]}`)
	post(t, srv.URL+"/chat/completions", `{"tools":[{"type":"function","function":{"name":"skill","description":"SKILL-MARK"}}],"messages":[]}`)
	notes := s.Notes()
	if len(notes) != 2 || len(notes[0].Saw) != 1 || notes[0].Saw[0] != "BRIEFING-MARK" || len(notes[1].Saw) != 1 || notes[1].Saw[0] != "SKILL-MARK" {
		t.Errorf("notes %+v", notes)
	}
	if got := notes[0].Around("BRIEFING", 5); len(got) != 1 || got[0] != `at 16: …read BRIEFING-MARK…` {
		t.Errorf("Around: %q", got)
	}
}

// With Accept, the Messages API refuses another token with 401, as
// Anthropic does, and notes the request in the same list.
func TestAccept(t *testing.T) {
	s := &Server{Probe: "echo hi", Look: []string{"MARK"}, Accept: func(auth string) bool { return auth == "Bearer good" }}
	srv := httptest.NewServer(s)
	defer srv.Close()
	got := post(t, srv.URL+"/v1/messages", `{"system":"MARK","tools":[{"name":"Bash"}],"messages":[{"role":"user","content":"go"}]}`)
	notes := s.Notes()
	if !strings.Contains(got, "authentication_error") || len(notes) != 1 || notes[0].Kind != "refused" || notes[0].Auth != "Bearer real-key" || len(notes[0].Saw) != 1 {
		t.Errorf("answer %s, notes %+v", got, notes)
	}
	takes := httptest.NewServer(&Server{Probe: "echo hi", Accept: func(auth string) bool { return auth == "Bearer real-key" }})
	defer takes.Close()
	if got := post(t, takes.URL+"/v1/messages", `{"tools":[{"name":"Bash"}],"messages":[{"role":"user","content":"go"}]}`); !strings.Contains(got, "echo hi") {
		t.Errorf("accepted answer: %s", got)
	}
}

// With Ask, the document search's tool comes before the probe, by the name
// each agent gives it; with Browse too, the page first, and one ToolSearch
// for both when Claude Code offers neither.
func TestAsk(t *testing.T) {
	s := &Server{Probe: "echo hi", Ask: "When is the report due?"}
	srv := httptest.NewServer(s)
	defer srv.Close()
	msgs := func(body string) string { return post(t, srv.URL+"/anthropic/v1/messages", body) }
	used := func(name string) string {
		return `{"role":"assistant","content":[{"type":"tool_use","id":"x","name":"` + name + `","input":{}}]},` +
			`{"role":"user","content":[{"type":"tool_result","content":[{"type":"text","text":"report.pdf, page 2"}]}]}`
	}
	tools := `"tools":[{"name":"Bash"},{"name":"mcp__documents__read"},{"name":"mcp__documents__search"}]`
	first := msgs(`{"stream":false,` + tools + `,"messages":[{"role":"user","content":"go"}]}`)
	if !strings.Contains(first, `"name":"mcp__documents__search"`) || !strings.Contains(first, `"query":"When is the report due?"`) {
		t.Errorf("first:\n%s", first)
	}
	second := msgs(`{"stream":false,` + tools + `,"messages":[{"role":"user","content":"go"},` + used("mcp__documents__search") + `]}`)
	if !strings.Contains(second, `"name":"Bash"`) || !strings.Contains(second, "echo hi") {
		t.Errorf("second:\n%s", second)
	}
	if n := s.Notes(); len(n) != 2 || n[0].Kind != "documents call" || n[1].Kind != "tool call" || !slices.Contains(n[1].Results, "report.pdf, page 2") {
		t.Errorf("notes %+v", n)
	}
	// another search, by its server's name, also with _ for its hyphen
	s.AskAt = "documents-team"
	for _, name := range []string{"mcp__documents-team__search", "mcp__documents_team__search"} {
		if got := msgs(`{"stream":false,"tools":[{"name":"Bash"},{"name":"mcp__documents__search"},{"name":"` + name + `"}],"messages":[{"role":"user","content":"go"}]}`); !strings.Contains(got, `"name":"`+name+`"`) {
			t.Errorf("%s:\n%s", name, got)
		}
	}
	s.AskAt = ""
	// OpenCode's name
	chat := post(t, srv.URL+"/chat/completions", `{"stream":false,"tools":[{"type":"function","function":{"name":"shell"}},{"type":"function","function":{"name":"documents_search"}}],"messages":[{"role":"user","content":"go"}]}`)
	if !strings.Contains(chat, `"name":"documents_search"`) || !strings.Contains(chat, `When is the report due?`) {
		t.Errorf("chat:\n%s", chat)
	}
	// with the browser too: one ToolSearch for both, the page, the question, the probe
	s.Browse = "file:///p/page.html"
	deferred := `"tools":[{"name":"Bash"},{"name":"ToolSearch"}]`
	if got := msgs(`{"stream":false,` + deferred + `,"messages":[{"role":"user","content":"go"}]}`); !strings.Contains(got, "select:mcp__browser__browser_navigate,mcp__documents__search") {
		t.Errorf("deferred, first:\n%s", got)
	}
	both := `"tools":[{"name":"Bash"},{"name":"mcp__documents__search"},{"name":"mcp__browser__browser_navigate"}]`
	if got := msgs(`{"stream":false,` + both + `,"messages":[{"role":"user","content":"go"},` + used("ToolSearch") + `]}`); !strings.Contains(got, `"name":"mcp__browser__browser_navigate"`) {
		t.Errorf("both, first:\n%s", got)
	}
	if got := msgs(`{"stream":false,` + both + `,"messages":[{"role":"user","content":"go"},` + used("ToolSearch") + `,` + used("mcp__browser__browser_navigate") + `]}`); !strings.Contains(got, `"name":"mcp__documents__search"`) {
		t.Errorf("both, second:\n%s", got)
	}
}

// With Browse, the browser's tool opens the page first, then the probe runs,
// then the last words; Claude Code's ToolSearch first when the tool is
// deferred; without the tool offered at all, the probe comes first.
func TestBrowse(t *testing.T) {
	s := &Server{Probe: "echo hi", Browse: "file:///p/page.html"}
	srv := httptest.NewServer(s)
	defer srv.Close()
	msgs := func(body string) string { return post(t, srv.URL+"/anthropic/v1/messages", body) }
	used := func(name string) string {
		return `{"role":"assistant","content":[{"type":"tool_use","id":"x","name":"` + name + `","input":{}}]},` +
			`{"role":"user","content":[{"type":"tool_result","content":[{"type":"text","text":"PAGE"}]}]}`
	}
	tools := `"tools":[{"name":"Bash"},{"name":"mcp__browser__browser_navigate"}]`
	first := msgs(`{"stream":false,` + tools + `,"messages":[{"role":"user","content":"go"}]}`)
	if !strings.Contains(first, `"name":"mcp__browser__browser_navigate"`) || !strings.Contains(first, `"url":"file:///p/page.html"`) {
		t.Errorf("first:\n%s", first)
	}
	second := msgs(`{"stream":false,` + tools + `,"messages":[{"role":"user","content":"go"},` + used("mcp__browser__browser_navigate") + `]}`)
	if !strings.Contains(second, `"name":"Bash"`) || !strings.Contains(second, "echo hi") {
		t.Errorf("second:\n%s", second)
	}
	third := msgs(`{"stream":false,` + tools + `,"messages":[{"role":"user","content":"go"},` + used("mcp__browser__browser_navigate") + `,` + used("Bash") + `]}`)
	if !strings.Contains(third, Done) {
		t.Errorf("third:\n%s", third)
	}
	if n := s.Notes(); len(n) != 3 || n[0].Kind != "browse call" || n[1].Kind != "tool call" || n[2].Kind != "last words" {
		t.Errorf("notes %+v", n)
	}
	// deferred behind ToolSearch: ask it first, then open the page
	deferred := `"tools":[{"name":"Bash"},{"name":"ToolSearch"}]`
	if got := msgs(`{"stream":false,` + deferred + `,"messages":[{"role":"user","content":"go"}]}`); !strings.Contains(got, `"name":"ToolSearch"`) || !strings.Contains(got, "select:mcp__browser__browser_navigate") {
		t.Errorf("deferred, first:\n%s", got)
	}
	if got := msgs(`{"stream":false,` + tools + `,"messages":[{"role":"user","content":"go"},` + used("ToolSearch") + `]}`); !strings.Contains(got, `"name":"mcp__browser__browser_navigate"`) {
		t.Errorf("deferred, after the search:\n%s", got)
	}
	// the search found nothing: the probe, not the search again
	if got := msgs(`{"stream":false,` + deferred + `,"messages":[{"role":"user","content":"go"},` + used("ToolSearch") + `]}`); !strings.Contains(got, "echo hi") {
		t.Errorf("deferred, nothing found:\n%s", got)
	}
	// OpenCode's names
	chat := post(t, srv.URL+"/chat/completions", `{"stream":false,"tools":[{"type":"function","function":{"name":"shell"}},{"type":"function","function":{"name":"browser_browser_navigate"}}],"messages":[{"role":"user","content":"go"}]}`)
	if !strings.Contains(chat, `"name":"browser_browser_navigate"`) || !strings.Contains(chat, `file:///p/page.html`) {
		t.Errorf("chat:\n%s", chat)
	}
	chat2 := post(t, srv.URL+"/chat/completions", `{"stream":false,"tools":[{"type":"function","function":{"name":"shell"}},{"type":"function","function":{"name":"browser_browser_navigate"}}],"messages":[{"role":"user","content":"go"},{"role":"assistant","content":null,"tool_calls":[{"id":"c","type":"function","function":{"name":"browser_browser_navigate","arguments":"{}"}}]},{"role":"tool","tool_call_id":"c","content":"PAGE"}]}`)
	if !strings.Contains(chat2, `"name":"shell"`) {
		t.Errorf("chat, after the page:\n%s", chat2)
	}
	// no browser offered: the probe first
	if got := msgs(`{"stream":false,"tools":[{"name":"Bash"}],"messages":[{"role":"user","content":"go"}]}`); !strings.Contains(got, "echo hi") {
		t.Errorf("without the tool:\n%s", got)
	}
}

// The list of models: empty, as Anthropic's key check reads it, or the
// models of a model server on this laptop (part L3).
func TestModels(t *testing.T) {
	for models, want := range map[*Server]string{
		{}:                             `{"data":[],"has_more":false}`,
		{Models: []string{"qwen3:4b"}}: `{"data":[{"id":"qwen3:4b","object":"model"}],"has_more":false}`,
	} {
		srv := httptest.NewServer(models)
		resp, err := http.Get(srv.URL + "/v1/models")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		srv.Close()
		if strings.TrimSpace(string(b)) != want {
			t.Errorf("%v: %s", models.Models, b)
		}
	}
}

// kp's own trial of a model finds the tool used in each of the three APIs.
func TestTrial(t *testing.T) {
	srv := httptest.NewServer(&Server{Probe: "echo hi"})
	defer srv.Close()
	for _, api := range provider.APIs {
		if _, err := keys.TryTool(context.Background(), srv.Client(), api, srv.URL+api.Path(), "real-key", "@preset/my-class"); err != nil {
			t.Errorf("%s: %v", api, err)
		}
	}
}
