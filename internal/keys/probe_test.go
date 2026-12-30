package keys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// The tokens a model holds, by the name each provider gives them; what is
// no number counts as none, and the rest of the list still counts.
func TestModelAt(t *testing.T) {
	var got []ModelAt
	err := json.Unmarshal([]byte(`[{"id":"vllm","max_model_len":262144},{"id":"openrouter","context_length":131072},
{"id":"deepseek","context_window":1048576},{"id":"mistral","max_context_length":32768},{"id":"anthropic","max_input_tokens":200000},
{"id":"two","context_length":262144,"max_model_len":65536},{"id":"openai","owned_by":"openai"},{"id":"null","max_model_len":null},
{"id":"odd","max_model_len":"lots","context_length":{"max":1}},{"id":"negative","max_model_len":-1},
{"id":"top","context_length":262144,"top_provider":{"context_length":131072}},{"id":"none","context_length":262144,"top_provider":"x"}]`), &got)
	want := []ModelAt{{"vllm", 262144}, {"openrouter", 131072}, {"deepseek", 1048576}, {"mistral", 32768}, {"anthropic", 200000},
		{"two", 65536}, {"openai", 0}, {"null", 0}, {"odd", 0}, {"negative", 0}, {"top", 131072}, {"none", 262144}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%v %v", got, err)
	}
}

// Whether an API is at an address, by its answer to an empty request; a
// redirect is not followed, so the key stays with the server.
func TestAskAPI(t *testing.T) {
	var followed bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || string(body) != "{}" || r.Header.Get("Authorization") != "Bearer good" {
			t.Errorf("%s %s with %q", r.Method, r.URL.Path, body)
		}
		var status int
		fmt.Sscanf(r.URL.Path, "/%d", &status)
		switch status {
		case 307:
			http.Redirect(w, r, "/followed", status)
		case 0:
			followed = true
		default:
			w.WriteHeader(status)
			fmt.Fprint(w, `{"error":"Unexpected endpoint"}`)
		}
	}))
	defer srv.Close()
	for status, want := range map[int]Offer{400: Offered, 422: Offered, 415: Offered, 429: Busy, 500: Busy, 503: Busy, 401: Refused,
		200: NoAPI, 307: NoAPI, 403: NoAPI, 404: NoAPI, 405: NoAPI, 501: NoAPI} {
		if got := AskAPI(context.Background(), srv.Client(), fmt.Sprintf("%s/%d", srv.URL, status), "good"); got != want {
			t.Errorf("%d: %v", status, got)
		}
	}
	if followed {
		t.Error("kp followed a redirect with the key")
	}
	if got := AskAPI(context.Background(), srv.Client(), "http://127.0.0.1:1/400", "good"); got != NoAnswer {
		t.Errorf("offline: %v", got)
	}
}

// The list of models is not asked at another server that the first one
// names: Go would send the key along to another port, or to a subdomain.
func TestCheckModelsStays(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("%s got %q", r.URL.Path, r.Header.Get("Authorization"))
		fmt.Fprint(w, `{"data":[{"id":"m"}]}`)
	}))
	defer other.Close()
	srv := httptest.NewServer(http.RedirectHandler(other.URL+"/models", http.StatusMovedPermanently))
	defer srv.Close()
	if list, err := CheckModels(context.Background(), srv.Client(), srv.URL+"/models", "good", true); !errors.Is(err, ErrNoList) || list != nil {
		t.Errorf("%v %v", list, err)
	}
}

// A model uses the tool, in the words of each API, or it does not, and
// then the provider's own words say why, on one line.
func TestTryTool(t *testing.T) {
	answer, status := "", http.StatusOK
	var asked map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = nil
		if json.NewDecoder(r.Body).Decode(&asked) != nil || r.Header.Get("Authorization") != "Bearer good" || r.Header.Get("anthropic-version") == "" {
			t.Errorf("the request: %v", r.Header)
		}
		w.WriteHeader(status)
		fmt.Fprint(w, answer)
	}))
	defer srv.Close()
	try := func(api provider.API) error {
		_, err := TryTool(context.Background(), srv.Client(), api, srv.URL, "good", "qwen")
		return err
	}
	for api, good := range map[provider.API]string{
		provider.Messages:  `{"type":"message","content":[{"type":"thinking","thinking":"x"},{"type":"tool_use","name":"weather","input":{"city":"Seoul"}}],"stop_reason":"tool_use"}`,
		provider.Chat:      `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"1","type":"function"}]},"finish_reason":"tool_calls"}]}`,
		provider.Responses: `{"output":[{"type":"reasoning"},{"type":"function_call","name":"weather"}]}`,
	} {
		if answer = good; try(api) != nil {
			t.Errorf("%s: %v", api, try(api))
		}
		if tools, _ := asked["tools"].([]any); asked["model"] != "qwen" || len(tools) != 1 {
			t.Errorf("%s asked %v", api, asked)
		}
		// Claude Code's level of thinking, only in its API
		if out, _ := asked["output_config"].(map[string]any); (out["effort"] == ClaudeEffort) != (api == provider.Messages) {
			t.Errorf("%s, the effort: %v", api, asked)
		}
	}
	if TryTool(context.Background(), srv.Client(), provider.Messages, srv.URL, "good", "claude-haiku-4-5"); asked["output_config"] != nil {
		t.Errorf("an effort for a model of Anthropic's: %v", asked)
	}
	// the model that the answer names: for a preset, the one it took
	for api, good := range map[provider.API]string{
		provider.Messages:  `{"model":"maker/took","content":[{"type":"tool_use","name":"weather"}]}`,
		provider.Chat:      `{"model":"maker/took","choices":[{"message":{"tool_calls":[{"id":"1"}]}}]}`,
		provider.Responses: `{"model":"maker/took","output":[{"type":"function_call"}]}`,
	} {
		answer = good
		if answered, err := TryTool(context.Background(), srv.Client(), api, srv.URL, "good", "@preset/my-class"); answered != "maker/took" || err != nil {
			t.Errorf("%s: the answer's model %q, %v", api, answered, err)
		}
	}
	answer = `{"model":"maker/took","choices":[{"message":{"content":"Sunny."}}]}`
	if answered, err := TryTool(context.Background(), srv.Client(), provider.Chat, srv.URL, "good", "qwen"); answered != "" || !errors.Is(err, ErrNoTool) {
		t.Errorf("no tool: %q, %v", answered, err)
	}
	for _, words := range []string{`{"content":[{"type":"text","text":"Sunny."}]}`, `{"choices":[{"message":{"content":"Sunny."}}]}`, `{"output":[{"type":"message"}]}`} {
		if answer = words; !errors.Is(try(provider.Chat), ErrNoTool) {
			t.Errorf("%s: %v", words, try(provider.Chat))
		}
	}
	if answer = "<html>"; try(provider.Chat) == nil {
		t.Error("a web page")
	}
	// what says nothing about the key and the model
	for code, now := range map[int]bool{402: true, 429: true, 502: true, 400: false, 403: false, 404: false} {
		if status = code; NotNow(try(provider.Chat)) != now {
			t.Errorf("%d: %v", code, try(provider.Chat))
		}
	}
	if !NotNow(fmt.Errorf("a trial: %w", ErrOffline)) || NotNow(ErrNoTool) || NotNow(nil) {
		t.Error("NotNow without an answer")
	}
	// what OpenRouter says in the body (its docs: Errors and Debugging)
	for _, c := range []struct {
		status      int
		body, want  string
		now, noTool bool
	}{
		{403, `{"error":{"code":403,"message":"Budget limit exceeded (weekly limit).","metadata":{"limit_source":"openrouter_key_limit"}}}`, "the error 403: Budget limit exceeded (weekly limit)", true, false},
		{200, `{"error":{"code":502,"message":"Provider returned error"}}`, "the error 502: Provider returned error", true, false},
		{200, `{"error":{"message":"Provider returned error"},"choices":[]}`, "the error 502: Provider returned error", true, false},
		{404, `{"error":{"code":404,"message":"No endpoints found that support tool use. Try another model."}}`, "the error 404: No endpoints found that support tool use", false, true},
		{404, `{"error":{"code":404,"message":"No endpoints found"}}`, "the error 404: No endpoints found", false, false},
		{200, `{"error":null,"output":[{"type":"message"}]}`, "the model answered without the tool", false, true},
	} {
		status, answer = c.status, c.body
		if err := try(provider.Responses); err == nil || !strings.Contains(err.Error(), c.want) || NotNow(err) != c.now || errors.Is(err, ErrNoTool) != c.noTool {
			t.Errorf("%s: %v, not now %v, no tool %v", c.body, err, NotNow(err), errors.Is(err, ErrNoTool))
		}
	}
	status = http.StatusBadRequest
	for body, want := range map[string]string{
		`{"error":{"message":"\"auto\" tool choice requires --enable-auto-tool-choice.\n\u001b[31mand more","type":"BadRequestError"}}`: `the error 400: "auto" tool choice requires --enable-auto-tool-choice. [31mand more`,
		`{"object":"error","message":"no tools here."}`: "the error 400: no tools here",
		`{"error":"no tools"}`:                          "the error 400: no tools",
		`{"detail":"Not allowed"}`:                      "the error 400: Not allowed",
		`{"detail":[{"loc":["body"],"msg":"x"}]}`:       "the error 400",
		`<html>`: "the error 400",
	} {
		if answer = body; try(provider.Chat) == nil || !strings.HasSuffix(try(provider.Chat).Error(), want) {
			t.Errorf("%s: %v, want %q", body, try(provider.Chat), want)
		}
	}
	if answer = `{"error":"` + strings.Repeat("ä", 500) + `"}`; len([]rune(try(provider.Chat).Error())) > 260 {
		t.Error("a long error")
	}
}
