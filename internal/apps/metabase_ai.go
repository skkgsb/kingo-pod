package apps

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// Metabase's AI, Metabot, where the course turns it on ([apps]
// metabase-ai; Frank, 19 Dec 2026: "Kurszeile", and "optional auch mit
// einem key"). Metabase 0.64 runs it with a key the student types in its
// page (Admin, AI), or with a key of the project's that the course gives
// Metabase: kingo-pod puts that into Metabase's list of connections, as
// the page does (/api/llm/providers, llm/api/provider.clj), with the key
// itself only inside that request. Not as a variable of Metabase's
// container: a key there is Metabase's for good, and the page cannot
// change it.

// metabaseAIName is the name of the connection kingo-pod puts in.
const metabaseAIName = "kingo-pod"

// metabaseAnthropicModel is the model Metabot asks with an Anthropic key
// for which the project names none, as Hermes'.
const metabaseAnthropicModel = hermesAnthropicModel

// metabaseRouteOf is the connection type and the model of a key at the
// provider p, for the model the project names ("" for none), and its rank
// among the project's keys: OpenRouter's first, then Anthropic's. ok is
// false for a key Metabase cannot take: a provider the course or the
// student names by its address.
func metabaseRouteOf(p provider.Provider, model string) (typ, ref string, rank int, ok bool) {
	switch {
	case p.Named():
		return "", "", 0, false
	case p.Kind == provider.OpenRouter.Kind:
		return "openrouter", cmp.Or(model, keys.KingoModel), 0, true
	case p.Kind == provider.Anthropic.Kind:
		return "anthropic", cmp.Or(model, metabaseAnthropicModel), 1, true
	}
	return "", "", 0, false
}

// MetabaseTakes reports whether Metabase's AI can take a key at the
// provider p; kp course build asks it.
func MetabaseTakes(p provider.Provider) bool {
	_, _, _, ok := metabaseRouteOf(p, "")
	return ok
}

// metabaseAIKey is the project's key Metabase's AI takes, of those the
// course gives it, with its connection type and model.
func metabaseAIKey(c Course) (k Key, typ, model string, ok bool) {
	best := 0
	for _, each := range c.Keys {
		if !slices.Contains(each.Apps, "metabase") {
			continue
		}
		if t, m, rank, can := metabaseRouteOf(each.Provider, each.Model); can && (!ok || rank < best) {
			best, k, typ, model, ok = rank, each, t, m, true
		}
	}
	return k, typ, model, ok
}

// metabaseAI puts the project's key into Metabase's AI, and the model
// Metabot asks; again only when the key or the model changed. Without
// such a key, or with the AI off, it takes out the connection it put in
// before: the student may then type one in Metabase's page.
func (m *Manager) metabaseAI(ctx context.Context, c Course, sec *Secrets, save func() error) error {
	slotName := slot("metabase", "ai")
	if !c.MetabaseAI && sec.Sums[slotName] == "" {
		return nil // never put one in
	}
	// with the AI off Metabase may refuse: then the next start tries again
	quiet := func(err error) error {
		if !c.MetabaseAI {
			return nil
		}
		return err
	}
	key := m.metabaseAPI(c, *sec)
	var list any
	if err := key.do(ctx, "GET", "/api/llm/providers", nil, &list); err != nil {
		return quiet(err)
	}
	had, hadType := "", ""
	for _, p := range objects(list, "key", "name", "type") {
		if p["name"] == metabaseAIName {
			had, hadType = p["key"], p["type"]
		}
	}
	k, typ, model, ok := metabaseAIKey(c)
	ok = ok && c.MetabaseAI
	sum := sumOf(typ, k.Sum, model)
	switch {
	case !ok && had == "":
		if sec.Sums[slotName] == "" {
			return nil
		}
		delete(sec.Sums, slotName)
		return save()
	case ok && had != "" && hadType == typ && sec.Sums[slotName] == sum:
		return nil
	case had != "" && (!ok || hadType != typ):
		if err := key.do(ctx, "DELETE", "/api/llm/providers/"+had, nil, nil); err != nil {
			return quiet(fmt.Errorf("Metabase did not take out the key for its AI: %w", err))
		}
		delete(sec.Sums, slotName)
		if err := save(); err != nil || !ok {
			return err
		}
		had = ""
	}
	value, err := k.Open(ctx)
	if err != nil {
		return err
	}
	config := map[string]string{"api-key": value}
	if had == "" {
		var made struct {
			Key string `json:"key"`
		}
		body := map[string]any{"type": typ, "name": metabaseAIName, "config": config, "model": model}
		if err := key.do(ctx, "POST", "/api/llm/providers", body, &made); err != nil {
			return fmt.Errorf("Metabase did not take the key for its AI: %w", err)
		}
		had = made.Key
	} else if err := key.do(ctx, "PUT", "/api/llm/providers/"+had, map[string]any{"config": config}, nil); err != nil {
		return fmt.Errorf("Metabase did not take the new key for its AI: %w", err)
	}
	if had == "" {
		return fmt.Errorf("Metabase did not name the connection for its AI")
	}
	// Metabot keeps the model it had when there was a connection before
	// (select-model-for-new-connection!): so always
	if err := key.do(ctx, "PUT", "/api/setting/llm-metabot-provider", map[string]any{"value": had + "/" + model}, nil); err != nil {
		return fmt.Errorf("Metabase did not take the model for its AI: %w", err)
	}
	return sec.note(slotName, sum, save)
}
