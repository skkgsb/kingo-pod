package keys

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// The model of a key (part 7q; Frank, 6 Dec 2026: "Am Key"): a student
// may choose another OpenRouter model for a key of their own. kp looks it
// up in OpenRouter's list of models, which anyone may read: the request
// carries no key and nothing of the student. The choices live in
// models.toml beside keys.toml, not in it: an older kp reads keys.toml
// with DisallowUnknownFields and would read no key at all (see Stamp).

// OpenRouterModelsURL lists OpenRouter's models (openrouter.ai/openapi.json,
// GET /models: "Lists the models available to the caller with their
// pricing, context length, modalities, and supported parameters"; without
// offset and limit, the whole list).
var OpenRouterModelsURL = provider.OpenRouter.Address + "/v1/models"

// The tokens a model must hold for the agents: at least MinContext, so
// that Claude Code always takes kp's window for compacting
// (CLAUDE_CODE_AUTO_COMPACT_WINDOW counts from 100000, kingo 1.4,
// claude_key_window) and a long session never outgrows a small model
// (final code review of 7q); at most maxContext, as kingo 1.4 took it
// (claude_key_context_ok).
const (
	MinContext = 100_000
	maxContext = 10_000_000
)

// MinLocalContext is the fewest tokens of a model on this laptop (part
// L1; Frank, 13 Dec 2026): what Ollama asks for agents
// (docs.ollama.com/context-length: "agents, and coding tools should be set
// to at least 64000 tokens"), as a laptop seldom has the memory for
// MinContext.
const MinLocalContext = 64_000

// ZDREndpointsURL lists the endpoints of OpenRouter's models that keep
// nothing of what they get (openrouter.ai/docs/guides/features/zdr:
// "this list is also available programmatically via
// https://openrouter.ai/api/v1/endpoints/zdr"), for anyone. It includes
// endpoints with Safety Retention, "used only if you allow Safety
// Retention" (safety_retention).
var ZDREndpointsURL = provider.OpenRouter.Address + "/v1/endpoints/zdr"

// MinOutput is the fewest tokens a model must write in one answer: OpenCode
// asks for up to 32000 from a model it knows no limit of (2.4.3,
// schema/src/model.ts, Model.Info.default: limit output 32_000), so kp
// gives OpenCode no limit of its own for the answer.
const MinOutput = 32000

// KingoModel is kingo-pod's model, through OpenRouter (Entscheidungen,
// 2 Nov 2026: GLM 5.3 Flash; it passes the zero-data-retention rule), and
// KingoModelName the model as students read it (kingo status). A course
// may name another for its key, a student for a key of their own. Here,
// not in package agent, so that a course can name it (part 8c).
//
// KingoContext is how many tokens it holds (OpenRouter, /api/v1/models,
// context_length of z-ai/glm-5.3-flash, 8 Dec 2026; all its providers
// that keep nothing too). A session compacts there, with no cap of kp's
// own (Frank, 8 Dec: "Deckel 200.000 aufheben"; until then 200000, as in
// kingo 1.4), unless the course or the student set a smaller context. A
// course's context alone was checked against it by kp course build.
const (
	KingoModel     = "z-ai/glm-5.3-flash"
	KingoModelName = "GLM 5.3 Flash"
	KingoContext   = 1_048_576
)

// Model is a model as OpenRouter lists it, with what kp keeps of it; the
// zero Model is kingo-pod's own, as is one with the ID KingoModel (a
// course's context alone).
type Model struct {
	ID   string `toml:"model"` // "openai/gpt-oss-20b"
	Name string `toml:"name"`  // "OpenAI: gpt-oss-20b"
	// Context is where the agents compact a session: what the model
	// holds, or fewer, as the course or the student chose (part 8c)
	Context int `toml:"context"`
	// Answered is the model that answered when kp tried a preset
	// (TryTool), as kp keys shows it beside the preset; "" for a model,
	// and for a preset whose answers named none
	Answered string `toml:"answered,omitempty"`
}

// Check says whether m can be a model of the agents: an ID as OpenRouter
// writes them ("openai/gpt-oss-20b", "z-ai/glm-5.3-flash:tee"), its maker,
// a slash and its name, in letters, digits and . _ : @ -, at most 100
// characters, as it goes into JSON and into the agents' environment
// (kingo 1.4, claude_key_model_ok); and a context from MinContext to
// maxContext.
func (m Model) Check() error {
	if err := CheckModel(m.ID); err != nil {
		return err
	}
	return CheckContext(m.ID, m.Context)
}

// CheckAt says whether m can be a model of the agents at the provider
// named, one a course names by its address: an ID as CheckModelAt takes
// it, and a context as Check does.
func (m Model) CheckAt(named string) error { return m.checkAt(named, MinContext) }

// CheckFor says whether m can be a model of the agents at p: as CheckAt at
// a provider that a course or a student names, but from MinLocalContext at
// one on this laptop; else as Check.
func (m Model) CheckFor(p provider.Provider) error {
	switch {
	case p.Local:
		return m.checkAt(p.Name, MinLocalContext)
	case p.Named():
		return m.CheckAt(p.Name)
	}
	return m.Check()
}

// checkAt is CheckAt with a context of least tokens or more.
func (m Model) checkAt(named string, least int) error {
	if err := CheckModelAt(m.ID, named); err != nil {
		return err
	}
	return checkContext(m.ID, m.Context, least)
}

// CheckContext says whether tokens can be the context of the model id.
func CheckContext(id string, tokens int) error { return checkContext(id, tokens, MinContext) }

// CheckLocalContext says whether tokens can be the context of the model
// id on this laptop: from MinLocalContext.
func CheckLocalContext(id string, tokens int) error {
	return checkContext(id, tokens, MinLocalContext)
}

// checkContext says whether tokens, from least to maxContext, can be the
// context of the model id.
func checkContext(id string, tokens, least int) error {
	if tokens < least || tokens > maxContext {
		return fmt.Errorf("the context of the model %s must be between %d and %d tokens, not %d", id, least, maxContext, tokens)
	}
	return nil
}

// CheckModel says whether id can be the ID of a model at OpenRouter
// (Check): with its maker first.
func CheckModel(id string) error {
	if modelChars(id) && strings.Count(id, "/") == 1 {
		return nil
	}
	return fmt.Errorf("%q is not the ID of a model. Copy it from openrouter.ai/models, with its maker first, such as anthropic/claude-sonnet-5.5", id)
}

// IsPreset reports whether id is a preset at OpenRouter, such as
// @preset/my-class: a name for a choice of models, providers and settings
// that an account keeps there, in place of a model's ID
// (openrouter.ai/docs/guides/features/presets). Only that account sees it,
// so OpenRouter's public list, which LookUpModel asks, has none.
func IsPreset(id string) bool { return strings.HasPrefix(id, "@preset/") }

// CheckModelAt says whether id can be the ID of a model at the provider
// named (one a course names by its address): its own IDs need no maker in
// front (DeepSeek's deepseek-chat), but the same characters, as the ID
// goes into JSON, TOML and a command line too.
func CheckModelAt(id, named string) error {
	if modelChars(id) {
		return nil
	}
	return fmt.Errorf("%q is not the ID of a model. Copy it from the list of models of %s. An ID has at most 100 letters, digits and . _ : / @ -", id, named)
}

// modelChars: id is at most 100 letters, digits and . _ : / @ -, starts
// with neither / nor -, and does not end in /.
func modelChars(id string) bool {
	ok := id != "" && len(id) <= 100 && !strings.HasPrefix(id, "/") && !strings.HasPrefix(id, "-") && !strings.HasSuffix(id, "/")
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._:/@-", r)) {
			ok = false
		}
	}
	return ok
}

// agentEndpoints are the ways the agents reach a model through OpenRouter,
// as its entry names them ("endpoints"): Claude Code takes Anthropic's
// Messages API, OpenCode the chat API (OpenCode 2.4.3,
// packages/ai/src/providers/openrouter.ts: /chat/completions), Codex
// OpenAI's Responses API (Codex 0.174: wire_api "responses"). On 8 Dec
// 2026 OpenRouter named all three for each of its 379 models with the chat
// API.
var agentEndpoints = []string{"/api/v1/messages", "/api/v1/chat/completions", "/api/v1/responses"}

// errUnknownModel means OpenRouter lists no model of that ID.
var errUnknownModel = errors.New("OpenRouter has no model of this ID")

// listedModel holds the fields of an entry in OpenRouter's list that kp
// reads.
type listedModel struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Context     int    `json:"context_length"`
	TopProvider struct {
		Context int `json:"context_length"`
		Output  int `json:"max_completion_tokens"`
	} `json:"top_provider"`
	Parameters []string `json:"supported_parameters"`
	Endpoints  []string `json:"endpoints"`
}

// context is how many tokens m holds: the smaller of the model's and its
// top provider's, where OpenRouter names both.
func (m listedModel) context() int {
	if tp := m.TopProvider.Context; tp > 0 && (m.Context == 0 || tp < m.Context) {
		return tp
	}
	return m.Context
}

// reachable reports whether every agent reaches m; an entry that names no
// endpoints counts as reachable.
func (m listedModel) reachable() bool {
	return len(m.Endpoints) == 0 || !slices.ContainsFunc(agentEndpoints, func(e string) bool { return !slices.Contains(m.Endpoints, e) })
}

// shortAnswers reports whether m writes fewer than MinOutput tokens in one
// answer, where OpenRouter says how many.
func (m listedModel) shortAnswers() bool {
	return m.TopProvider.Output > 0 && m.TopProvider.Output < MinOutput
}

// fits reports whether the agents can work with m.
func (m listedModel) fits() bool {
	return slices.Contains(m.Parameters, "tools") && m.reachable() && m.context() >= MinContext && !m.shortAnswers()
}

// LookUpModel asks OpenRouter about the model id, for at most 30 seconds
// (the whole list, about 1 MB), and says whether the agents can work with
// it: OpenRouter lists it, it can use tools, every agent can reach it, it
// holds MinContext tokens and writes MinOutput in one answer.
func LookUpModel(ctx context.Context, client *http.Client, url, id string) (Model, error) {
	if err := CheckModel(id); err != nil {
		return Model{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := get(ctx, client, url)
	if err != nil {
		return Model{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Model{}, fmt.Errorf("OpenRouter answered with the error %d", resp.StatusCode)
	}
	var list struct {
		Data []listedModel `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&list); err != nil {
		return Model{}, fmt.Errorf("OpenRouter's list of models is not what kingo-pod expects: %w", err)
	}
	i := slices.IndexFunc(list.Data, func(m listedModel) bool { return m.ID == id })
	if i < 0 {
		var ids []string // the models the agents could take
		for _, m := range list.Data {
			if m.fits() {
				ids = append(ids, m.ID)
			}
		}
		if like := didYouMean(id, ids); like != "" {
			return Model{}, fmt.Errorf("%w: %s. %s", errUnknownModel, id, like)
		}
		return Model{}, fmt.Errorf("%w: %s. Copy the ID from openrouter.ai/models", errUnknownModel, id)
	}
	m := list.Data[i]
	switch {
	case !slices.Contains(m.Parameters, "tools"):
		return Model{}, fmt.Errorf("%s cannot use tools, and the agents work with tools. Choose another model", id)
	case !m.reachable(): // one key serves every agent
		return Model{}, fmt.Errorf("the agents cannot talk with %s through OpenRouter: kpc, kpo, kpx and kpp need %s, and it serves only %s. Choose another model",
			id, strings.Join(agentEndpoints, " and "), strings.Join(m.Endpoints, ", "))
	case m.context() < MinContext:
		return Model{}, fmt.Errorf("%s holds only %d tokens, and the agents need at least %d. Choose another model", id, m.context(), MinContext)
	case m.shortAnswers():
		return Model{}, fmt.Errorf("%s writes at most %d tokens in one answer, and the agents may ask for %d. Choose another model", id, m.TopProvider.Output, MinOutput)
	}
	return Model{ID: id, Name: cmp.Or(m.Name, id), Context: m.context()}, nil
}

// KeepsNothing reports whether OpenRouter has an endpoint for the model
// id that keeps nothing of what it gets, without Safety Retention, and
// takes tools: kp keys model says so for a model a student chooses. At
// most 30 seconds.
func KeepsNothing(ctx context.Context, client *http.Client, url, id string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resp, err := get(ctx, client, url)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("OpenRouter answered with the error %d", resp.StatusCode)
	}
	var list struct {
		Data []struct {
			Model      string   `json:"model_id"`
			Safety     bool     `json:"safety_retention"`
			Parameters []string `json:"supported_parameters"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<20)).Decode(&list); err != nil {
		return false, fmt.Errorf("OpenRouter's list of endpoints without data retention is not what kingo-pod expects: %w", err)
	}
	for _, e := range list.Data {
		if e.Model == id && !e.Safety && slices.Contains(e.Parameters, "tools") {
			return true, nil
		}
	}
	return false, nil
}

// didYouMean asks after up to three of ids that differ least from id
// (closest): "Did you mean deepseek-chat?"; "" for none.
func didYouMean(id string, ids []string) string {
	if like := closest(id, ids, 3); len(like) > 0 {
		return "Did you mean " + strings.Join(like, ", ") + "?"
	}
	return ""
}

// closest are up to n of ids that differ least from id, by the letters to
// change; none that differs in more than a third of its letters.
func closest(id string, ids []string, n int) []string {
	type near struct {
		id   string
		dist int
	}
	var all []near
	for _, other := range ids {
		if d := distance(id, other); d <= max(2, len(id)/3) {
			all = append(all, near{other, d})
		}
	}
	slices.SortStableFunc(all, func(a, b near) int { return cmp.Compare(a.dist, b.dist) })
	var out []string
	for _, x := range all[:min(len(all), n)] {
		out = append(out, x.id)
	}
	return out
}

// distance is how many letters to add, remove or change to make a into b
// (Levenshtein).
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			change := prev[j-1]
			if a[i-1] != b[j-1] {
				change++
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, change)
		}
		prev = cur
	}
	return prev[len(b)]
}

// Choices are the models the student chose for their OpenRouter keys, by
// the key's ID (Key.ID). A key without an entry takes the course's model,
// or kingo-pod's.
type Choices map[string]Model

// OwnProviders are the providers the student named for keys of their own,
// by the key's ID, those on this laptop too.
type OwnProviders map[string]OwnProvider

// ModelsFile is models.toml, in kp's config folder beside keys.toml, where
// the sandbox can neither read nor write, so no agent changes the model,
// what it costs, or where a key goes: the models of the OpenRouter keys
// ([key.<ID>]) and the providers of keys of other kinds ([provider.<ID>],
// part D). An older kp reads the first table only: it reads no field it
// does not know. A provider is not in keys.toml, which an older kp reads
// with DisallowUnknownFields, and would read no key at all (see Stamp).
type ModelsFile struct {
	Keys      Choices      `toml:"key"`
	Providers OwnProviders `toml:"provider,omitempty"`
}

// modelsOnDisk is models.toml as kp writes it: a model server on this
// laptop ([local.<ID>], part L1; its key in keys.toml has no value) in a
// table of its own, since an older kp refuses the whole file for an
// address of [provider.<ID>] it does not take. An older kp reads such a
// key, finds no provider for it and gives it to no agent; but it drops the
// table when it changes the file, and then kp says to add it again (L2).
type modelsOnDisk struct {
	Keys      Choices      `toml:"key"`
	Providers OwnProviders `toml:"provider,omitempty"`
	Local     OwnProviders `toml:"local,omitempty"`
}

// onDisk is f as kp writes it.
func (f ModelsFile) onDisk() modelsOnDisk {
	d := modelsOnDisk{Keys: f.Keys, Providers: OwnProviders{}, Local: OwnProviders{}}
	for id, o := range f.Providers {
		if o.Local() {
			d.Local[id] = o
		} else {
			d.Providers[id] = o
		}
	}
	return d
}

const choicesHeader = "# The models of your OpenRouter keys, the providers you named for your keys, and your models on this laptop ([local]), by the key's name. kingo-pod writes this file.\n# Change them with: kp keys model <name> <ID>, and kp keys add <name> --replace\n\n"

// LoadModels reads models.toml at path; a missing file means no choices.
// Unknown fields stay unread, so that a later kp may add some.
func LoadModels(path string) (ModelsFile, error) {
	var d modelsOnDisk
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		data, err = nil, nil
	}
	if err != nil {
		return ModelsFile{}, err
	}
	if err := toml.Unmarshal(data, &d); err != nil {
		return ModelsFile{}, fmt.Errorf("there is a mistake in it: %w", err)
	}
	f := ModelsFile{Keys: d.Keys, Providers: d.Providers}
	if f.Providers == nil {
		f.Providers = OwnProviders{}
	}
	for id, o := range d.Local {
		if _, twice := f.Providers[id]; twice {
			return ModelsFile{}, fmt.Errorf("it names two providers for the key %s", id)
		}
		f.Providers[id] = o
	}
	for id, m := range f.Keys {
		if m.Check() != nil {
			return ModelsFile{}, fmt.Errorf("it names no model kingo-pod can use for the key %s", id)
		}
	}
	for id, o := range f.Providers {
		if err := o.Check(id); err != nil {
			return ModelsFile{}, fmt.Errorf("it names no provider kingo-pod can use for the key %s: %w", id, err)
		}
	}
	if f.Keys == nil {
		f.Keys = Choices{}
	}
	return f, nil
}

// ChangeModels changes models.toml at path in one step: under the lock in
// lockFile it reads it, lets change change it, and writes it, readable by
// the user only, unless nothing changed. keys.toml stays as it is.
func ChangeModels(path, lockFile string, change func(*ModelsFile)) error {
	unlock, err := fsx.Lock(lockFile)
	if err != nil {
		return err
	}
	defer unlock()
	f, err := LoadModels(path)
	if err != nil {
		return err
	}
	was, err := toml.Marshal(f.onDisk())
	if err != nil {
		return err
	}
	change(&f)
	body, err := toml.Marshal(f.onDisk())
	if err != nil || bytes.Equal(was, body) {
		return err
	}
	return fsx.WriteFile(path, append([]byte(choicesHeader), body...), 0o600, 0o700)
}

// ChangeChoices is ChangeModels for the models of the OpenRouter keys.
func ChangeChoices(path, lockFile string, change func(Choices)) error {
	return ChangeModels(path, lockFile, func(f *ModelsFile) { change(f.Keys) })
}
