package keys

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"

	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// What kp finds out about a provider that a student names by one address
// (Frank, 23 Dec 2026: "spark API hinzufügen ist nicht sehr angenehm, da es
// model eigentlich lesen können sollte"): which of the three APIs it
// offers there (Offers, without a token), and whether its model uses a
// tool, as the agents need it (TryTool, one short request).

// ModelAt is a model as a provider lists it, with the tokens it holds; 0
// when the list does not say, as OpenAI's does not.
type ModelAt struct {
	ID      string
	Context int
}

// UnmarshalJSON reads one model of a list. Its tokens have another name at
// each provider: max_model_len in vLLM and SGLang (their ModelCard),
// context_length at OpenRouter (also its top provider's, as LookUpModel
// reads it) and Moonshot, context_window at DeepSeek and Groq,
// max_context_length at Mistral, max_input_tokens at Anthropic (their docs,
// 24 Dec 2026). The smallest counts if there are several.
// What is no number counts as none: a list kp can read in part is worth
// more than no list.
func (m *ModelAt) UnmarshalJSON(data []byte) error {
	var v struct {
		ID     string `json:"id"`
		VLLM   tokens `json:"max_model_len"`
		Length tokens `json:"context_length"`
		Window tokens `json:"context_window"`
		Max    tokens `json:"max_context_length"`
		Input  tokens `json:"max_input_tokens"`

		TopProvider json.RawMessage `json:"top_provider"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	var top struct {
		Length tokens `json:"context_length"`
	}
	json.Unmarshal(v.TopProvider, &top) // none, or another provider's field of this name: 0
	*m = ModelAt{ID: v.ID}
	for _, n := range []tokens{v.VLLM, v.Length, v.Window, v.Max, v.Input, top.Length} {
		if n > 0 && (m.Context == 0 || int(n) < m.Context) {
			m.Context = int(n)
		}
	}
	return nil
}

// tokens is a number of tokens, 0 for anything else.
type tokens int

func (t *tokens) UnmarshalJSON(data []byte) error {
	var n float64
	if json.Unmarshal(data, &n) == nil && n >= 1 && n <= 1e12 {
		*t = tokens(n)
	}
	return nil
}

// post sends body to url with the key value ("" for none), as an agent's
// request goes there. It follows no redirect: the key and the student's
// words go to the address they gave and to no other, and an agent's POST
// would not arrive either.
func post(ctx context.Context, client *http.Client, url, value string, body any) (*http.Response, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return send(ctx, NoRedirect(client), http.MethodPost, url, bytes.NewReader(data), append(apiHeader(value), "Content-Type", "application/json")...)
}

// NoRedirect is client without following a redirect: Go would send the key
// along to another port or a subdomain, also from https to http.
func NoRedirect(client *http.Client) *http.Client {
	c := *client
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &c
}

// Offer is what a provider's server says to an empty request at the address
// of an API (AskAPI).
type Offer int

const (
	NoAPI    Offer = iota // none there: 404, 405, a redirect, a page
	Refused               // 401: not with this key, or none there
	NoAnswer              // none in time
	Busy                  // 429, 5xx: maybe one that does not work now
	Offered               // one that misses something in the request
)

// busy reports whether a provider answers with code while it does not work
// now, but may later.
func busy(code int) bool {
	return code == http.StatusTooManyRequests || code >= 500 && code != http.StatusNotImplemented
}

// AskAPI asks whether a provider offers an API at url, the address of its
// requests, such as https://api.example.com/v1/messages, with an empty
// request, which names no model and so costs no tokens. An API answers that
// something is missing (400, 422). A 200 is none, as no API gives it to an
// empty request (LM Studio answers 200 where it has none, and so does a web
// page); nor is a 403, as the agents' requests with this key would get it.
func AskAPI(ctx context.Context, client *http.Client, url, value string) Offer {
	resp, err := post(ctx, client, url, value, struct{}{})
	if err != nil {
		return NoAnswer
	}
	resp.Body.Close()
	switch c := resp.StatusCode; {
	case c == http.StatusBadRequest, c == http.StatusUnprocessableEntity, c == http.StatusUnsupportedMediaType:
		return Offered
	case c == http.StatusUnauthorized:
		return Refused
	case busy(c):
		return Busy
	}
	return NoAPI
}

// ClaudeEffort is how much Claude Code has a model think that a provider
// elsewhere or a server on this laptop has, unless the student chooses
// another level. Without it Claude Code sends high for a model it does not
// know, which Qwen3.8 behind vLLM refuses: it takes xhigh, medium and low
// (Frank's tests with the Spark API, 19 Nov and 24 Dec 2026; kingo 1.4.31).
const ClaudeEffort = "medium"

// ErrNoTool: the model answered, but it did not use the tool.
var ErrNoTool = errors.New("the model answered without the tool")

// statusError is an answer of a provider with an error (failed).
type statusError struct {
	code  int
	text  string // errorText
	spent bool   // the budget of the key or of its account is spent
}

func (e statusError) Error() string {
	return fmt.Sprintf("the provider answered with the error %d%s", e.code, e.text)
}

// Is: OpenRouter also answers 404 when no provider of the model takes tools:
// "No endpoints found that support tool use".
func (e statusError) Is(target error) bool {
	return target == ErrNoTool && e.code == http.StatusNotFound && strings.Contains(e.text, "tool use")
}

// failed is the error in an answer with code. OpenRouter answers 200 too when
// a provider fails after it began, with the code in the body, and it names
// the limit when a budget is spent (openrouter.ai/docs/api_reference/errors-and-debugging,
// 30 Dec 2026).
func failed(code int, body []byte) error {
	var v struct {
		Error struct {
			Code     int
			Metadata struct {
				Limit string `json:"limit_source"`
			}
		}
	}
	json.Unmarshal(body, &v) // others' errors look otherwise
	if code == http.StatusOK {
		code = cmp.Or(v.Error.Code, http.StatusBadGateway)
	}
	return statusError{code, errorText(body), v.Error.Metadata.Limit != ""}
}

// NotNow reports whether err, of TryTool, says nothing about the key or the
// model: no answer came (also 408), the account has no credit (402), a
// budget is spent, or the provider is busy.
func NotNow(err error) bool {
	var s statusError
	return errors.Is(err, ErrOffline) || errors.As(err, &s) &&
		(s.spent || s.code == http.StatusPaymentRequired || s.code == http.StatusRequestTimeout || busy(s.code))
}

// TryTool asks the model at a provider's API, whose requests go to url, to
// use a tool, as the agents do in every session; nil when it does. A model
// server may offer an API and still not take tools: vLLM wants
// --enable-auto-tool-choice for them. It costs a few hundred tokens.
// answered is the model that the answer names, a stranger's text: for a
// preset, OpenRouter names the model the preset took this time (its cookbook
// "Enhance Image Generation with Presets": a request to
// @preset/image-enhancer answers with "model": "anthropic/claude-opus-4.8").
func TryTool(ctx context.Context, client *http.Client, api provider.API, url, value, model string) (answered string, err error) {
	const ask = "What is the weather in Seoul? Use the tool."
	const name, what = "weather", "Says the weather in a city."
	takes := map[string]any{"type": "object", "required": []string{"city"}, "properties": map[string]any{"city": map[string]any{"type": "string"}}}
	says := []any{map[string]any{"role": "user", "content": ask}}
	body := map[string]any{"model": model}
	switch api {
	case provider.Messages:
		body["max_tokens"], body["messages"] = 4096, says
		if !strings.Contains(model, "claude") {
			// as Claude Code asks: a server that refuses it shows here.
			// Not for Anthropic's models behind a gateway: Claude Code
			// knows which of them take an effort (Haiku 4.5 does not)
			body["output_config"] = map[string]any{"effort": ClaudeEffort}
		}
		body["tools"] = []any{map[string]any{"name": name, "description": what, "input_schema": takes}}
	case provider.Chat:
		body["messages"] = says
		body["tools"] = []any{map[string]any{"type": "function", "function": map[string]any{"name": name, "description": what, "parameters": takes}}}
	case provider.Responses:
		body["input"], body["store"] = says, false
		body["tools"] = []any{map[string]any{"type": "function", "name": name, "description": what, "parameters": takes}}
	default:
		return "", fmt.Errorf("kingo-pod knows no API %s", api)
	}
	resp, err := post(ctx, client, url, value, body)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrOffline, err)
	}
	var v struct {
		Model   string
		Error   json.RawMessage         // null in Responses when all is well
		Content []struct{ Type string } // Messages
		Choices []struct {              // Chat
			Message struct {
				Calls []json.RawMessage `json:"tool_calls"`
			}
		}
		Output []struct{ Type string } // Responses
	}
	err = json.Unmarshal(data, &v)
	switch {
	case resp.StatusCode != http.StatusOK, bytes.HasPrefix(v.Error, []byte("{")):
		return "", failed(resp.StatusCode, data)
	case err != nil:
		return "", errors.New("the provider's answer is not one of this API")
	}
	for _, c := range v.Content {
		if c.Type == "tool_use" {
			return v.Model, nil
		}
	}
	for _, c := range v.Choices {
		if len(c.Message.Calls) > 0 {
			return v.Model, nil
		}
	}
	for _, o := range v.Output {
		if o.Type == "function_call" {
			return v.Model, nil
		}
	}
	return "", ErrNoTool
}

// errorText is what a provider says in the body of an error, as the end of
// a sentence: ": the model needs …"; "" when kp finds nothing there. The
// text is a stranger's: one line of printable characters, at most 200.
func errorText(body []byte) string {
	var v struct {
		Error   json.RawMessage
		Message string
		Detail  json.RawMessage
	}
	if json.Unmarshal(body, &v) != nil {
		return ""
	}
	text := v.Message
	for _, raw := range []json.RawMessage{v.Error, v.Detail} {
		var in struct{ Message string }
		var s string
		switch {
		case text != "":
		case json.Unmarshal(raw, &s) == nil:
			text = s
		case json.Unmarshal(raw, &in) == nil:
			text = in.Message
		}
	}
	if text = Line(text); text == "" {
		return ""
	}
	return ": " + text
}

// Line is a stranger's text as the end of a sentence: one line of printable
// characters, at most 200, without the full stop.
func Line(text string) string {
	text = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, text)), " ")
	if r := []rune(text); len(r) > 200 {
		text = string(r[:200]) + "…"
	}
	return strings.TrimRight(text, ".")
}
