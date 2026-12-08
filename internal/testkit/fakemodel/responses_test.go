package fakemodel

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResponsesTurn(t *testing.T) {
	s := &Server{Probe: "echo hi", Look: []string{"MARK"}}
	srv := httptest.NewServer(s)
	defer srv.Close()
	post := func(body string) string { return post(t, srv.URL+"/api/v1/responses", body) }
	first := post(`{"model":"m","stream":true,"tools":[{"type":"function","name":"shell"},{"type":"web_search"}],"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"MARK go"}]}]}`)
	if !strings.Contains(first, `"type":"function_call"`) || !strings.Contains(first, `"name":"shell"`) || !strings.Contains(first, `echo hi`) || !strings.Contains(first, "response.completed") {
		t.Errorf("first answer:\n%s", first)
	}
	second := post(`{"model":"m","stream":true,"tools":[{"type":"function","name":"shell"}],"input":[{"type":"function_call","name":"shell","call_id":"c"},{"type":"function_call_output","call_id":"c","output":"P1=denied"}]}`)
	if !strings.Contains(second, Done) || !strings.Contains(second, `"type":"message"`) {
		t.Errorf("second answer:\n%s", second)
	}
	notes := s.Notes()
	if len(notes) != 2 || notes[0].Kind != "tool call" || notes[1].Results[0] != "P1=denied" || notes[0].Saw[0] != "MARK" || notes[0].Auth != "Bearer real-key" {
		t.Errorf("notes %+v", notes)
	}
	exec := post(`{"tools":[{"type":"function","name":"exec_command"}],"input":[]}`)
	if !strings.Contains(exec, `"name":"exec_command"`) || !strings.Contains(exec, `\"cmd\":\"echo hi\"`) {
		t.Errorf("exec_command answer:\n%s", exec)
	}
}

// With Browse: the browser's tool first, in its MCP server's namespace,
// then the probe, then Done.
func TestResponsesBrowse(t *testing.T) {
	s := &Server{Probe: "echo hi", Browse: "https://example.org/"}
	srv := httptest.NewServer(s)
	defer srv.Close()
	post := func(body string) string { return post(t, srv.URL+"/api/v1/responses", body) }
	tools := `"tools":[{"type":"function","name":"exec_command"},{"type":"namespace","name":"mcp__browser__","tools":[{"type":"function","name":"browser_navigate"}]}]`
	first := post(`{` + tools + `,"input":[]}`)
	if !strings.Contains(first, `"name":"browser_navigate"`) || !strings.Contains(first, `"namespace":"mcp__browser__"`) || !strings.Contains(first, "https://example.org/") {
		t.Errorf("first answer:\n%s", first)
	}
	second := post(`{` + tools + `,"input":[{"type":"function_call","name":"browser_navigate"},{"type":"function_call_output","output":"page"}]}`)
	if !strings.Contains(second, `"name":"exec_command"`) {
		t.Errorf("second answer:\n%s", second)
	}
	third := post(`{` + tools + `,"input":[{"type":"function_call","name":"browser_navigate"},{"type":"function_call","name":"exec_command"},{"type":"function_call_output","output":"P1=x"}]}`)
	if !strings.Contains(third, Done) {
		t.Errorf("third answer:\n%s", third)
	}
	if kinds := s.Notes(); kinds[0].Kind != "browse call" || kinds[1].Kind != "tool call" || kinds[2].Kind != "last words" {
		t.Errorf("notes %+v", kinds)
	}
}
