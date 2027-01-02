// Package fakemodel stands in for OpenRouter in kingo's sandbox tests,
// after kingo 1.4's .github/scripts/fake_model.py. It speaks enough of the
// Messages API for Claude Code, of the Chat Completions API for OpenCode and
// of the Responses API for Codex (responses.go), and of Chat Completions
// for pi too, to finish one turn, and
// answers OpenRouter's key check.
//
// A request that offers the agent's tool for commands (Claude Code: Bash;
// OpenCode 2: shell; pi: bash; Codex: exec_command or another of
// shellTools) and
// holds no result yet is answered with a call of
// that tool, running Probe. The request that brings the
// result back is answered with Done. Every request is noted, with the text
// of the tool results: there the test reads what the probe printed inside
// the sandbox. A request that holds one of the words in Look anywhere
// (the system prompt, the tools, the messages) notes it: there the test sees
// what the agent read before it asked. No request leaves the laptop.
//
// With Browse, the stand-in first opens Browse with the browser's tool
// (browser_navigate of the MCP server browser: Claude Code's
// mcp__browser__browser_navigate, OpenCode's browser_browser_navigate,
// Codex's browser_navigate in the namespace mcp__browser__ or flat);
// Claude Code may offer that tool only through its ToolSearch, which the
// stand-in then asks for it first, as a model does. The probe comes after,
// and Done after the probe's result (part 7c).
//
// With Ask, the stand-in asks the document search that question before
// the probe, in the same way: the tool search of the MCP server documents
// (plan 3, part B).
package fakemodel

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Done is the model's last words.
const Done = "KINGO-PROBE-DONE"

// Note is one request the stand-in saw.
type Note struct {
	At      time.Time // when it came
	Path    string
	Model   string
	Kind    string // "key check", "tool call", "last words", "short text", "count", "unknown", "refused", "both headers"
	Auth    string // the Authorization header as it arrived, else "x-api-key <its value>"
	Results []string
	Saw     []string // the words of Look in the request
	Tools   []string // the names of the tools the request offered
	Effort  string   // how much the model should think, in a request to the Messages API
	body    []byte
}

// Around shows each place of word in the request, with width bytes on each
// side: what a test prints when the agent did not read what it should have.
func (n Note) Around(word string, width int) []string {
	var out []string
	for rest, at := n.body, 0; ; {
		i := bytes.Index(rest, []byte(word))
		if i < 0 || len(out) == 10 {
			return out
		}
		from, to := max(0, i-width), min(len(rest), i+len(word)+width)
		out = append(out, fmt.Sprintf("at %d: …%s…", at+i, rest[from:to]))
		rest, at = rest[i+len(word):], at+i+len(word)
	}
}

// Server is the stand-in.
type Server struct {
	Probe  string
	Look   []string
	Browse string // a page for the browser's tool to open first; "" none
	Ask    string // a question for the document search's tool, before the probe; "" none
	AskAt  string // the MCP server that Ask asks; "" for documents, the search on this laptop
	// Models are the IDs its list of models names, as a model server on
	// this laptop lists its own (part L3); none for Anthropic's key check
	Models []string
	// Accept, if set, says which Authorization headers the Messages API
	// takes. It answers any other as Anthropic answers a token that ran
	// out (401), and notes the request with the kind "refused": in the
	// same list as the rest, so a test sees the order (part M4).
	Accept func(auth string) bool
	mu     sync.Mutex
	notes  []Note
}

// Notes returns what the stand-in saw so far.
func (s *Server) Notes() []Note {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Note(nil), s.notes...)
}

func (s *Server) note(n Note) {
	n.At = time.Now()
	s.mu.Lock()
	s.notes = append(s.notes, n)
	s.mu.Unlock()
}

type block struct {
	Type    string          `json:"type"`
	Text    string          `json:"text,omitempty"`
	Name    string          `json:"name,omitempty"` // of a tool_use
	Content json.RawMessage `json:"content,omitempty"`
}

type message struct {
	Role      string          `json:"role"`
	Content   json.RawMessage `json:"content"`
	ToolCalls []struct {      // the Chat Completions API's
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tool_calls"`
}

// called are the tools the conversation called so far, by name.
func called(msgs []message) []string {
	var out []string
	for _, m := range msgs {
		if m.Role != "assistant" {
			continue
		}
		for _, c := range m.ToolCalls {
			out = append(out, c.Function.Name)
		}
		var blocks []block
		if json.Unmarshal(m.Content, &blocks) == nil {
			for _, b := range blocks {
				if b.Type == "tool_use" {
					out = append(out, b.Name)
				}
			}
		}
	}
	return out
}

type request struct {
	Model    string    `json:"model"`
	Stream   bool      `json:"stream"`
	Messages []message `json:"messages"`
	Tools    []struct {
		Name string `json:"name"`
	} `json:"tools"`
	Output struct {
		Effort string `json:"effort"`
	} `json:"output_config"`
}

// texts returns the text in a content: a string, or a list of blocks.
func texts(raw json.RawMessage) []string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []string{s}
	}
	var blocks []block
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	var out []string
	for _, b := range blocks {
		switch b.Type {
		case "text", "input_text", "output_text": // the last two: the Responses API's
			out = append(out, b.Text)
		case "tool_result":
			out = append(out, texts(b.Content)...)
		}
	}
	return out
}

// commandTools are the agents' tools for a command in the Messages and
// the Chat Completions API: Claude Code's Bash, OpenCode's shell, pi's
// bash (Codex's: shellTools); and the tool of kp's own trial.
var commandTools = []string{"Bash", "shell", "bash", trialTool}

// trialTool is the tool that kp has a model use before it takes a preset
// (keys.TryTool); the call names the probe, which nobody runs then.
const trialTool = "weather"

// mcpCall is a call of an MCP server's tool that the stand-in makes
// before the probe.
type mcpCall struct {
	kind  string            // of its Note: "browse call", "documents call"
	is    func(string) bool // the tool, by its name as any agent offers it
	name  string            // its name for Claude Code's ToolSearch
	input map[string]string
}

// isNavigate: the browser's tool to open a page (Claude Code's
// mcp__browser__browser_navigate, OpenCode's browser_browser_navigate).
func isNavigate(n string) bool { return strings.HasSuffix(n, "browser_navigate") }

// isSearch: the tool search of the document search named server (Claude
// Code's and pi's mcp__documents__search, OpenCode's documents_search). An
// agent may write _ for a hyphen in the server's name.
func isSearch(server string) func(string) bool {
	flat := func(s string) string { return strings.ReplaceAll(s, "-", "_") }
	return func(n string) bool {
		return strings.HasSuffix(flat(n), flat(server)+"__search") || strings.HasSuffix(flat(n), flat(server)+"_search")
	}
}

// before are the calls the stand-in makes before the probe, in their
// order.
func (s *Server) before() []mcpCall {
	var out []mcpCall
	if s.Browse != "" {
		out = append(out, mcpCall{"browse call", isNavigate, "mcp__browser__browser_navigate", map[string]string{"url": s.Browse}})
	}
	if s.Ask != "" {
		server := cmp.Or(s.AskAt, "documents")
		out = append(out, mcpCall{"documents call", isSearch(server), "mcp__" + server + "__search", map[string]string{"query": s.Ask}})
	}
	return out
}

// step says what the stand-in does next, by the tools offered and those the
// conversation called: "call" for one of before, with the tool's place in
// offered; "search" for Claude Code's ToolSearch, when that is how it
// offers such a tool, with what to ask it; "probe"; or "done" for its last
// words.
func (s *Server) step(offered, calls []string) (what string, call mcpCall, at int, query string) {
	did := func(match func(string) bool) bool { return slices.ContainsFunc(calls, match) }
	var load []string
	for _, c := range s.before() {
		if did(c.is) {
			continue
		}
		if i := slices.IndexFunc(offered, c.is); i >= 0 {
			return "call", c, i, ""
		}
		load = append(load, c.name)
	}
	// Claude Code's ToolSearch loads a deferred tool by its name with "select:"
	if len(load) > 0 && slices.Contains(offered, "ToolSearch") && !did(func(n string) bool { return n == "ToolSearch" }) {
		return "search", mcpCall{}, 0, "select:" + strings.Join(load, ",")
	}
	if did(func(n string) bool { return slices.Contains(commandTools, n) || slices.Contains(shellTools, n) }) {
		return "done", mcpCall{}, 0, ""
	}
	return "probe", mcpCall{}, 0, ""
}

func results(req request) []string {
	var out []string
	for _, m := range req.Messages {
		if m.Role != "user" {
			continue
		}
		var blocks []block
		if json.Unmarshal(m.Content, &blocks) != nil {
			continue
		}
		for _, b := range blocks {
			if b.Type == "tool_result" {
				out = append(out, texts(b.Content)...)
			}
		}
	}
	return out
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	if k := r.Header.Get("X-Api-Key"); auth == "" && k != "" {
		auth = "x-api-key " + k // Anthropic's own header for a key
	}
	path := r.URL.Path
	switch {
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/api/v1/key"):
		s.note(Note{Path: path, Kind: "key check", Auth: auth})
		fmt.Fprint(w, `{"data":{"usage":0.5,"effective_budget":{"limit_usd":10,"remaining_usd":9.5,"reset_interval":"weekly","spend_usd":0.5}}}`)
		return
	case r.Method == http.MethodGet && strings.HasSuffix(path, "/v1/models"): // Anthropic's key check, a model server's list
		s.note(Note{Path: path, Kind: "key check", Auth: auth})
		data := []map[string]string{}
		for _, id := range s.Models {
			data = append(data, map[string]string{"id": id, "object": "model"})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data, "has_more": false})
		return
	case strings.HasSuffix(path, "/count_tokens"):
		s.note(Note{Path: path, Kind: "count", Auth: auth})
		fmt.Fprint(w, `{"input_tokens":10}`)
		return
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/chat/completions"):
		s.chat(w, r, auth)
		return
	case r.Method == http.MethodPost && strings.HasSuffix(path, "/responses"):
		s.responses(w, r, auth)
		return
	case r.Method != http.MethodPost || !strings.HasSuffix(path, "/v1/messages"):
		s.note(Note{Path: path, Kind: "unknown", Auth: auth})
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, `{"type":"error","error":{"type":"not_found_error","message":"not here"}}`)
		return
	}
	var req request
	body := s.read(r)
	json.Unmarshal(body, &req)
	res := results(req)
	if r.Header.Get("Authorization") != "" && r.Header.Get("X-Api-Key") != "" {
		// as Anthropic answers a request with a key in both headers
		s.note(Note{Path: path, Model: req.Model, Kind: "both headers", Auth: auth, Results: res, body: body})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"type":"error","error":{"type":"invalid_request_error","message":"a key in both x-api-key and Authorization"}}`)
		return
	}
	if s.Accept != nil && !s.Accept(auth) {
		s.note(Note{Path: path, Model: req.Model, Kind: "refused", Auth: auth, Results: res, Saw: s.saw(body), body: body})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"type":"error","error":{"type":"authentication_error","message":"OAuth token has expired. Please obtain a new token or refresh your existing token."}}`)
		return
	}
	kind, blocks, stop := "short text", []map[string]any{{"type": "text", "text": "ok"}}, "end_turn"
	bash := "" // Claude Code's Bash, pi's bash
	var names []string
	for _, t := range req.Tools {
		if slices.Contains(commandTools, t.Name) {
			bash = t.Name
		}
		names = append(names, t.Name)
	}
	switch step, call, at, query := s.step(names, called(req.Messages)); {
	case step == "done":
		kind, blocks = "last words", []map[string]any{{"type": "text", "text": Done}}
	case step == "call":
		kind, stop = call.kind, "tool_use"
		blocks = []map[string]any{{"type": "tool_use", "id": "toolu_kingo_ci_mcp_" + fmt.Sprint(len(req.Messages)), "name": names[at], "input": call.input}}
	case step == "search":
		kind, stop = "search call", "tool_use"
		blocks = []map[string]any{{"type": "tool_use", "id": "toolu_kingo_ci_search", "name": "ToolSearch",
			"input": map[string]any{"query": query, "max_results": 5}}}
	case bash != "":
		kind, stop = "tool call", "tool_use"
		blocks = []map[string]any{{"type": "tool_use", "id": "toolu_kingo_ci_1", "name": bash,
			"input": map[string]string{"command": s.Probe, "description": "Run the probe of the CI"}}}
	}
	s.note(Note{Path: path, Model: req.Model, Kind: kind, Auth: auth, Results: res, Saw: s.saw(body), Tools: names, Effort: req.Output.Effort, body: body})
	model := req.Model
	if model == "" {
		model = "stand-in"
	}
	if req.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, events(model, blocks, stop))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"id": "msg_kingo_ci", "type": "message", "role": "assistant", "model": model, "content": blocks,
		"stop_reason": stop, "stop_sequence": nil, "usage": map[string]int{"input_tokens": 10, "output_tokens": 12},
	})
}

func (s *Server) read(r *http.Request) []byte {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 32<<20))
	return body
}

// saw are the words of Look in a request's body, as JSON has them.
func (s *Server) saw(body []byte) []string {
	var out []string
	for _, w := range s.Look {
		if bytes.Contains(body, []byte(w)) {
			out = append(out, w)
		}
	}
	return out
}

// events writes the answer as the events of a stream.
func events(model string, blocks []map[string]any, stop string) string {
	var b strings.Builder
	event := func(name string, data map[string]any) {
		data["type"] = name
		j, _ := json.Marshal(data)
		fmt.Fprintf(&b, "event: %s\ndata: %s\n\n", name, j)
	}
	usage := map[string]int{"input_tokens": 10, "output_tokens": 1, "cache_creation_input_tokens": 0, "cache_read_input_tokens": 0}
	event("message_start", map[string]any{"message": map[string]any{
		"id": "msg_kingo_ci", "type": "message", "role": "assistant", "model": model, "content": []any{},
		"stop_reason": nil, "stop_sequence": nil, "usage": usage}})
	for i, bl := range blocks {
		if bl["type"] == "text" {
			event("content_block_start", map[string]any{"index": i, "content_block": map[string]any{"type": "text", "text": ""}})
			event("content_block_delta", map[string]any{"index": i, "delta": map[string]any{"type": "text_delta", "text": bl["text"]}})
		} else {
			start := map[string]any{}
			for k, v := range bl {
				start[k] = v
			}
			start["input"] = map[string]any{}
			input, _ := json.Marshal(bl["input"])
			event("content_block_start", map[string]any{"index": i, "content_block": start})
			event("content_block_delta", map[string]any{"index": i, "delta": map[string]any{"type": "input_json_delta", "partial_json": string(input)}})
		}
		event("content_block_stop", map[string]any{"index": i})
	}
	event("message_delta", map[string]any{"delta": map[string]any{"stop_reason": stop, "stop_sequence": nil}, "usage": map[string]int{"output_tokens": 12}})
	event("message_stop", map[string]any{})
	return b.String()
}

// The Chat Completions API, as OpenCode 2.4.3 sends it to OpenRouter
// (POST <base>/chat/completions, stream true; seen on 30 Nov 2026).
type chatRequest struct {
	Model    string    `json:"model"`
	Stream   bool      `json:"stream"`
	Messages []message `json:"messages"`
	Tools    []struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	} `json:"tools"`
}

func (s *Server) chat(w http.ResponseWriter, r *http.Request, auth string) {
	var req chatRequest
	body := s.read(r)
	json.Unmarshal(body, &req)
	var res []string
	for _, m := range req.Messages {
		if m.Role == "tool" {
			res = append(res, texts(m.Content)...)
		}
	}
	shell := "" // OpenCode's shell, pi's bash
	var names []string
	for _, t := range req.Tools {
		if n := t.Function.Name; slices.Contains(commandTools, n) {
			shell = n
		}
		names = append(names, t.Function.Name)
	}
	kind, text, finish := "short text", "Probe", "stop"
	var calls []map[string]any
	switch step, call, at, _ := s.step(names, called(req.Messages)); {
	case step == "done":
		kind, text = "last words", Done
	case step == "call":
		args, _ := json.Marshal(call.input)
		kind, text, finish = call.kind, "", "tool_calls"
		calls = []map[string]any{{"index": 0, "id": "call_kingo_ci_mcp_" + fmt.Sprint(len(req.Messages)), "type": "function",
			"function": map[string]any{"name": names[at], "arguments": string(args)}}}
	case shell != "":
		// the shell tool takes only command (and workdir, timeout,
		// background); no other field: "additionalProperties": false
		args, _ := json.Marshal(map[string]string{"command": s.Probe})
		kind, text, finish = "tool call", "", "tool_calls"
		calls = []map[string]any{{"index": 0, "id": "call_kingo_ci_1", "type": "function",
			"function": map[string]any{"name": shell, "arguments": string(args)}}}
	}
	s.note(Note{Path: r.URL.Path, Model: req.Model, Kind: kind, Auth: auth, Results: res, Saw: s.saw(body), Tools: names, body: body})
	usage := map[string]int{"prompt_tokens": 10, "completion_tokens": 12, "total_tokens": 22}
	if !req.Stream {
		msg := map[string]any{"role": "assistant", "content": text}
		if calls != nil {
			msg["content"], msg["tool_calls"] = nil, calls
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"id": "chatcmpl-kingo-pod", "object": "chat.completion", "created": 0,
			"model": req.Model, "choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": finish}}, "usage": usage})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	chunk := func(choices []any, extra map[string]any) {
		c := map[string]any{"id": "chatcmpl-kingo-pod", "object": "chat.completion.chunk", "created": 0, "model": req.Model, "choices": choices}
		for k, v := range extra {
			c[k] = v
		}
		j, _ := json.Marshal(c)
		fmt.Fprintf(w, "data: %s\n\n", j)
	}
	delta := map[string]any{"role": "assistant", "content": text}
	if calls != nil {
		delta = map[string]any{"role": "assistant", "tool_calls": calls}
	}
	chunk([]any{map[string]any{"index": 0, "delta": delta, "finish_reason": nil}}, nil)
	chunk([]any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": finish}}, nil)
	chunk([]any{}, map[string]any{"usage": usage})
	io.WriteString(w, "data: [DONE]\n\n")
}
