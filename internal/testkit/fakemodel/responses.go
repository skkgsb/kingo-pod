package fakemodel

// The Responses API, which Codex speaks (Codex 0.174: wire_api "responses"
// is the only one left), as kpx sends it to OpenRouter (POST
// <base>/responses, stream true): the browser's tool first with Browse and
// the document search's with Ask, then
// one call of Codex's tool for commands with Probe, then Done. Without
// stream, as kp's own trial asks (trialTool), the answer is one JSON.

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
		Type      string          `json:"type"`
		Name      string          `json:"name"`
		Namespace string          `json:"namespace"`
		Output    json.RawMessage `json:"output"`
	} `json:"input"`
	Tools []responsesTool `json:"tools"`
}

// offeredTool is a tool a request offers. Codex offers the tools of an
// MCP server in a namespace, "mcp__browser__" or the server's name alone
// (codex-mcp/src/tools.rs: the prefix is a setting), and a call of such a
// tool names the namespace (core/src/tools/router.rs).
type offeredTool struct{ name, namespace string }

// whole is the tool's name with its namespace, "mcp__documents__search":
// two servers may each have a tool search.
func (t offeredTool) whole() string {
	if t.namespace == "" || strings.HasSuffix(t.namespace, "__") {
		return t.namespace + t.name
	}
	return t.namespace + "__" + t.name
}

// offered are the tools a request offers.
func (req responsesRequest) offered() []offeredTool {
	var out []offeredTool
	for _, t := range req.Tools {
		if t.Type == "namespace" {
			for _, inner := range t.Tools {
				out = append(out, offeredTool{inner.Name, t.Name})
			}
			continue
		}
		out = append(out, offeredTool{name: cmp.Or(t.Name, t.Type)})
	}
	return out
}

// shellTools are Codex's tools for commands, in the order the stand-in
// takes them: one of them is offered, by the model's shell_type.
var shellTools = []string{"shell_command", "exec_command", "shell", "local_shell", trialTool}

// shellCall is the call of the first tool for commands Codex offers, as the
// item of a response, or nil.
func shellCall(offered []string, probe string) map[string]any {
	for _, n := range shellTools {
		if !slices.Contains(offered, n) {
			continue
		}
		switch n {
		case "shell_command", trialTool:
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
	offered := req.offered()
	var whole, plain []string // each tool by its whole name; those in no namespace
	for _, t := range offered {
		whole = append(whole, t.whole())
		if t.namespace == "" {
			plain = append(plain, t.name)
		}
	}
	var calls, res []string
	for _, it := range req.Input {
		switch it.Type {
		case "function_call", "custom_tool_call":
			calls = append(calls, offeredTool{it.Name, it.Namespace}.whole())
			// Codex names the namespace of the call, or leaves it out:
			// then it may be each tool of that name
			for _, t := range offered {
				if it.Namespace == "" && t.namespace != "" && t.name == it.Name {
					calls = append(calls, t.whole())
				}
			}
		case "local_shell_call":
			calls = append(calls, "local_shell")
		case "function_call_output", "custom_tool_call_output", "local_shell_call_output":
			res = append(res, texts(it.Output)...)
		}
	}
	kind, item := "last words", map[string]any{"type": "message", "role": "assistant", "id": "msg_kingo_ci", "status": "completed",
		"content": []map[string]any{{"type": "output_text", "text": Done, "annotations": []any{}}}}
	switch step, call, at, _ := s.step(whole, calls); step {
	case "call":
		kind, item = call.kind, functionCall(offered[at].name, offered[at].namespace, call.input)
	case "probe":
		if c := shellCall(plain, s.Probe); c != nil {
			kind, item = "tool call", c
		} else {
			kind = "short text"
		}
	}
	s.note(Note{Path: r.URL.Path, Model: req.Model, Kind: kind, Auth: auth, Results: res, Saw: s.saw(body), Tools: whole, body: body})
	if !req.Stream {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": "resp_kingo_ci", "object": "response", "status": "completed", "model": req.Model, "output": []any{item}})
		return
	}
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
