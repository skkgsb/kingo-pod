package fakemodel

// The Responses API, which Codex speaks (Codex 0.174: wire_api "responses"
// is the only one left), as kpx sends it to OpenRouter (POST
// <base>/responses, stream true): the browser's tool first with Browse, then
// one call of Codex's tool for commands with Probe, then Done.

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

type responsesTool struct {
	Type  string          `json:"type"`
	Name  string          `json:"name"`
	Tools []responsesTool `json:"tools"` // of a namespace (an MCP server's)
}

type responsesRequest struct {
	Model  string `json:"model"`
	Stream bool   `json:"stream"`
	Input  []struct {
		Type    string          `json:"type"`
		Role    string          `json:"role"`
		Name    string          `json:"name"`
		Output  json.RawMessage `json:"output"`
		Content json.RawMessage `json:"content"`
	} `json:"input"`
	Tools []responsesTool `json:"tools"`
}

// offered are the tools a request offers, by name, and the namespace of
// each tool of an MCP server that Codex offers in one ("mcp__browser__"):
// such a call names its namespace (core/src/tools/router.rs).
func (req responsesRequest) offered() (names []string, namespace map[string]string) {
	namespace = map[string]string{}
	for _, t := range req.Tools {
		if t.Type == "namespace" {
			for _, inner := range t.Tools {
				names = append(names, inner.Name)
				namespace[inner.Name] = t.Name
			}
			continue
		}
		names = append(names, cmp.Or(t.Name, t.Type))
	}
	return names, namespace
}

// outputText is the text of a tool's output: a string, or a list of parts.
func outputText(raw json.RawMessage) []string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []string{s}
	}
	var parts []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return nil
	}
	var out []string
	for _, p := range parts {
		out = append(out, p.Text)
	}
	return out
}

// shellTools are Codex's tools for commands, in the order the stand-in
// takes them: one of them is offered, by the model's shell_type.
var shellTools = []string{"shell_command", "exec_command", "shell", "local_shell"}

// shellCall is the call of the first tool for commands Codex offers, as the
// item of a response, or nil.
func shellCall(offered []string, probe string) map[string]any {
	for _, n := range shellTools {
		if !slices.Contains(offered, n) {
			continue
		}
		switch n {
		case "shell_command":
			return functionCall(n, "", map[string]any{"command": probe})
		case "exec_command":
			// long enough for the probe to end before Codex hands back a
			// session that still runs (the apps' probe waits on curl)
			return functionCall(n, "", map[string]any{"cmd": probe, "yield_time_ms": 30000, "max_output_tokens": 20000})
		case "shell":
			return functionCall(n, "", map[string]any{"command": []string{"bash", "-c", probe}})
		case "local_shell":
			return map[string]any{"type": "local_shell_call", "id": "lsh_kingo_ci_1", "call_id": "call_kingo_ci_1", "status": "completed",
				"action": map[string]any{"type": "exec", "command": []string{"bash", "-c", probe}}}
		}
	}
	return nil
}

func functionCall(name, namespace string, args any) map[string]any {
	a, _ := json.Marshal(args)
	call := map[string]any{"type": "function_call", "id": "fc_kingo_ci_" + name, "call_id": "call_kingo_ci_" + name, "name": name, "arguments": string(a)}
	if namespace != "" {
		call["namespace"] = namespace
	}
	return call
}

func (s *Server) responses(w http.ResponseWriter, r *http.Request, auth string) {
	body := s.read(r)
	var req responsesRequest
	json.Unmarshal(body, &req)
	offered, namespace := req.offered()
	var calls, res []string
	for _, it := range req.Input {
		switch it.Type {
		case "function_call", "custom_tool_call":
			calls = append(calls, it.Name)
		case "local_shell_call":
			calls = append(calls, "local_shell")
		case "function_call_output", "custom_tool_call_output", "local_shell_call_output":
			res = append(res, outputText(it.Output)...)
		}
	}
	// step knows Claude Code's Bash and OpenCode's shell as the probe
	probed := slices.ContainsFunc(calls, func(n string) bool { return slices.Contains(shellTools, n) })
	if probed {
		calls = append(calls, "shell")
	}
	kind, item := "last words", map[string]any{"type": "message", "role": "assistant", "id": "msg_kingo_ci", "status": "completed",
		"content": []map[string]any{{"type": "output_text", "text": Done, "annotations": []any{}}}}
	switch s.step(offered, calls) {
	case "browse":
		nav := navigate(offered)
		kind, item = "browse call", functionCall(nav, namespace[nav], map[string]string{"url": s.Browse})
	case "probe":
		if c := shellCall(offered, s.Probe); c != nil {
			kind, item = "tool call", c
		} else {
			kind = "short text"
		}
	}
	s.note(Note{Path: r.URL.Path, Model: req.Model, Kind: kind, Auth: auth, Results: res, Saw: s.saw(body), Tools: offered, body: body})
	var b strings.Builder
	event := func(data map[string]any) {
		j, _ := json.Marshal(data)
		fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", data["type"], j)
	}
	event(map[string]any{"type": "response.created", "response": map[string]any{"id": "resp_kingo_ci"}})
	event(map[string]any{"type": "response.output_item.added", "output_index": 0, "item": item})
	if item["type"] == "message" {
		event(map[string]any{"type": "response.output_text.delta", "output_index": 0, "content_index": 0, "item_id": "msg_kingo_ci", "delta": Done})
	}
	event(map[string]any{"type": "response.output_item.done", "output_index": 0, "item": item})
	event(map[string]any{"type": "response.completed", "response": map[string]any{"id": "resp_kingo_ci", "status": "completed",
		"usage": map[string]any{"input_tokens": 10, "input_tokens_details": map[string]int{"cached_tokens": 0},
			"output_tokens": 5, "output_tokens_details": map[string]int{"reasoning_tokens": 0}, "total_tokens": 15}}})
	w.Header().Set("Content-Type", "text/event-stream")
	io.WriteString(w, b.String())
}
