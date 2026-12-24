package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
)

// What kp finds out itself about a provider that a student names for a key
// (Frank, 23 Dec 2026: kp should read the model, at every provider): one
// address is enough. With the key, kp asks the provider's server, and no
// other, for its list of models, which at many providers says how many
// tokens each holds; where each API is; and, once the key is kept, whether
// the model uses a tool. What kp cannot find out, it asks in a terminal,
// or takes from the line's switches.

// ownFound is where a key of one's own goes, with what kp found out.
type ownFound struct {
	keys.OwnProvider
	// all is the student's one address, when it counts for all three APIs
	// because kp could not find out where they are; "" else
	all string
	// missing are the APIs kp looked for and did not find
	missing []provider.API
	// asked: the provider answered kp, so kp tries its model with a tool
	asked bool
}

// ownProvider is where the agents send the new key k: to the addresses at,
// or, when the student gave one address for all APIs (all), to where its
// server offers each; and to the model id there, which holds tokens. What
// the student did not give, kp finds out or asks. With all of it given,
// kp asks nobody here: saveKey checks the key. nil: the student named no
// address, so the agents do not use the key.
func (a *App) ownProvider(ctx context.Context, k keys.Key, at map[string]string, all, id string, tokens int) (*ownFound, error) {
	found := &ownFound{OwnProvider: keys.OwnProvider{Model: id, Context: tokens, Address: at}, all: all}
	if all == "" && id != "" && tokens != 0 {
		return found, found.usable(k.Kind)
	}
	p, err := provider.Named(k.Kind, k.Kind, at)
	if err != nil { // ownAddresses or addressAnswer took them
		return nil, usageError{err.Error()}
	}
	where, lists := andList(p.Hosts()), []string{p.ModelsURL()}
	if all != "" {
		lists = provider.GuessLists(all)
	}
	fmt.Fprintf(a.Out, "kingo-pod asks %s what it offers …\n", where)
	models, err := a.findModels(ctx, k.Value, lists)
	switch {
	case errors.Is(err, keys.ErrRejected):
		return nil, notAccepted(k.Kind)
	case errors.Is(err, keys.ErrOffline):
		if !a.interactive() && (id == "" || tokens == 0) {
			return nil, fmt.Errorf("kingo-pod could not reach %s, so it does not know its models. Nothing changed. If the address is right, try again, or say the model: --model <ID> --context <tokens>", where)
		}
		fmt.Fprintf(a.Out, "! kingo-pod could not reach %s. Is the address right, and is this laptop online?\n", where)
	case err != nil:
		fmt.Fprintln(a.Out, "  It gives kingo-pod no list of its models.")
	default:
		found.asked = true
	}
	if all != "" && !errors.Is(err, keys.ErrOffline) {
		apis := a.findAPIs(ctx, k.Value, provider.Guesses(all), a.providerURL)
		if len(apis) == 0 && a.interactive() {
			fmt.Fprintf(a.Out, "  kingo-pod found none of the agents' APIs at %s.\n", all)
			if apis, err = a.askAddresses(k.Kind); err != nil || len(apis) == 0 {
				return nil, err
			}
			found.all, found.Address = "", apis
		} else if len(apis) > 0 {
			found.all, found.Address, found.asked = "", apis, true
			found.missing = missingAPIs(apis)
		}
	}
	if p, err = found.Provider(k.Kind); err != nil {
		return nil, usageError{err.Error()}
	}
	m, err := a.modelThere(p, models, id, tokens, "")
	if err != nil {
		return nil, err
	}
	found.Model, found.Context = m.ID, m.Context
	return found, found.usable(k.Kind)
}

// usable is an error when models.toml would not take o for a key of the
// kind.
func (o ownFound) usable(kind string) error {
	if err := o.Check(kind); err != nil {
		return usageError{err.Error()}
	}
	return nil
}

// notAccepted: who does not take the key that the student just pasted.
func notAccepted(who string) error {
	return fmt.Errorf("%s does not accept this key. Nothing changed. Copy all of the key and try again", who)
}

// missingAPIs are the APIs that at names no address for.
func missingAPIs(at map[string]string) []provider.API {
	return slices.DeleteFunc(slices.Clone(provider.APIs), func(api provider.API) bool { _, ok := at[string(api)]; return ok })
}

// findModels asks a provider with the key value for its list of models: at
// each of urls until one answers with a list. A 401 at one is no word on
// the key while another may still give the list.
func (a *App) findModels(ctx context.Context, value string, urls []string) ([]keys.ModelAt, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	err := keys.ErrNoList
	for _, u := range urls {
		models, e := keys.CheckModels(ctx, a.HTTP, a.providerURL(u), value, true)
		switch {
		case e == nil:
			return models, nil
		case errors.Is(e, keys.ErrOffline):
			return nil, e
		case errors.Is(e, keys.ErrRejected):
			err = e
		}
	}
	return nil, err
}

// findAPIs asks a server for each API at its guesses, in their order,
// with the key value ("" for none), and returns the address of each API it
// offers (keys.Offers); asked says where a test asks in place of an
// address (providerURL).
func (a *App) findAPIs(ctx context.Context, value string, guesses map[provider.API][]string, asked func(string) string) map[string]string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	found := make([]string, len(provider.APIs))
	var wg sync.WaitGroup
	for i, api := range provider.APIs {
		wg.Go(func() {
			for _, base := range guesses[api] {
				if ok, _ := keys.Offers(ctx, a.HTTP, asked(base+api.Path()), value); ok {
					found[i] = base
					return
				}
			}
		})
	}
	wg.Wait()
	at := map[string]string{}
	for i, api := range provider.APIs {
		if found[i] != "" {
			at[string(api)] = found[i]
		}
	}
	return at
}

// manyModels is how many models a menu shows without a search.
const manyModels = 12

// modelThere is the model the agents take at p, one of models, its list
// (nil: it gave none), and how many tokens it holds: id, else the only
// one of the list, else the one the student picks (now: the one they have);
// tokens, else what the list says, else what the student says. Without a
// terminal, the error names what the line lacks.
func (a *App) modelThere(p provider.Provider, models []keys.ModelAt, id string, tokens int, now string) (keys.Model, error) {
	who, least := p.Name, keys.MinContext
	if p.Local {
		who, least = localName(p), keys.MinLocalContext
	}
	m := keys.Model{ID: id, Context: tokens}
	if id == "" {
		var fits, small []choice
		for _, l := range models {
			c := choice{l.ID, l.ID}
			if l.Context > 0 {
				c.label = fmt.Sprintf("%s (%d tokens)", l.ID, l.Context)
			}
			switch {
			case keys.CheckModelAt(l.ID, who) != nil: // an ID models.toml does not take
			case l.Context > 0 && l.Context < least:
				small = append(small, c)
			default:
				fits = append(fits, c)
			}
		}
		var err error
		switch {
		case len(fits) == 0 && len(small) > 0:
			return m, fmt.Errorf("no model of %s holds the %d tokens that the agents need: %s. Nothing changed", who, least, labels(small))
		case len(fits) == 1:
			m.ID = fits[0].value
			fmt.Fprintf(a.Out, "  Its model: %s.\n", fits[0].label)
		case len(fits) > 1 && !a.interactive():
			return m, fmt.Errorf("%s has %d models: %s. Nothing changed. Say which one the agents should take: --model <ID>", who, len(fits), labels(fits))
		case len(fits) > manyModels:
			m.ID, err = a.chooseSearch("Which model should the agents take?", fits)
		case len(fits) > 1:
			m.ID, err = a.chooseAt("Which model should the agents take?", fits, now)
		case !a.interactive():
			return m, usageError{fmt.Sprintf("kingo-pod found no list of the models of %s. Say which one the agents should take, and how many tokens it holds: --model <ID> --context <tokens>", who)}
		default:
			m.ID, err = a.askText(fmt.Sprintf("The ID of the model the agents take at %s, from its docs, such as deepseek-chat", who), "",
				func(s string) error { return keys.CheckModelAt(s, who) })
		}
		if err != nil {
			return m, err
		}
	}
	listed, _ := keys.InList(m.ID, models)
	switch {
	case tokens != 0 && listed.Context > 0 && tokens > listed.Context:
		return m, fmt.Errorf("%s holds %d tokens at %s, so --context must not be %d. Nothing changed", m.ID, listed.Context, who, tokens)
	case tokens != 0:
	case listed.Context > 0:
		m.Context = listed.Context
	case !a.interactive():
		return m, usageError{fmt.Sprintf("%s does not say how many tokens %s holds. Give them too, from its docs: --context <tokens>", who, m.ID)}
	default:
		check := func(s string) (err error) {
			m.Context, err = contextAnswer(m.ID, s, func(id string, n int) error { return keys.Model{ID: id, Context: n}.CheckFor(p) })
			return err
		}
		if _, err := a.askText(fmt.Sprintf("%s does not say how many tokens %s holds. Type them, from its docs, such as 131072. The agents compact a session there", who, m.ID), "", check); err != nil {
			return m, err
		}
	}
	if err := m.CheckFor(p); err != nil {
		return m, fmt.Errorf("%w. Nothing changed", err)
	}
	return m, nil
}

// labels are the first of a menu's choices, in a sentence.
func labels(cs []choice) string {
	var out []string
	for _, c := range cs[:min(len(cs), manyModels)] {
		out = append(out, c.label)
	}
	if more := len(cs) - len(out); more > 0 {
		out = append(out, fmt.Sprintf("%d more", more))
	}
	return andList(out)
}

// tryTools has the model at p use a tool in each API p offers, with the
// key value, as the agents do in every session, and says for which of
// them it did not: a model server may list a model and offer an API, and
// yet refuse tools (keys.TryTool). The key stays either way.
func (a *App) tryTools(ctx context.Context, value string, p provider.Provider, model string) {
	fmt.Fprintf(a.Out, "kingo-pod asks %s to use a tool, as the agents do. This may take a minute …\n", model)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	errs := make([]error, len(provider.APIs))
	var wg sync.WaitGroup
	for i, api := range provider.APIs {
		if p.Speaks(api) {
			wg.Go(func() {
				errs[i] = keys.TryTool(ctx, a.HTTP, api, a.providerURL(p.Base(api)+api.Path()), value, model)
			})
		}
	}
	wg.Wait()
	failed := false
	for i, api := range provider.APIs {
		err := errs[i]
		if err == nil {
			continue
		}
		failed = true
		if errors.Is(err, keys.ErrOffline) {
			err = errors.New("no answer came within a minute")
		}
		fmt.Fprintf(a.Out, "! It did not work in %s: %v. The agents need tools, so %s may not work with this key.\n", api.Title(), err, agentShortcut(api))
	}
	if !failed {
		fmt.Fprintln(a.Out, "✓ It did.")
	}
}

// ownKeyModel is keysModel for the key k at an address the student gave,
// or a model on this laptop, with the model km now: it shows it, or takes
// another of the provider's list (id, tokens; "": the student picks one
// in a terminal).
func (a *App) ownKeyModel(ctx context.Context, ms *models, f *keys.File, k keys.Key, km keyModel, id string, tokens int) error {
	p := km.Provider
	switch {
	case id == "default":
		return usageError{fmt.Sprintf("default is for an OpenRouter key. For your key %q, give the ID of a model: kp keys model %q <ID>", k.Name, k.Name)}
	case id == "" && !a.interactive():
		goes := "goes to the provider you gave with it"
		if p.Local {
			goes = "is a model on this laptop"
		}
		fmt.Fprintf(a.Out, "Your key %q %s. Its agents take the model %s.\n", k.Name, goes, km.which())
		fmt.Fprintf(a.Out, "To choose another model there, run: kp keys model %q <ID>\n", k.Name)
		return nil
	case id != "":
		if err := keys.CheckModelAt(id, p.Name); err != nil {
			return usageError{err.Error()}
		}
	}
	var value string
	var list []keys.ModelAt
	var err error
	if p.Local {
		tokens = cmp.Or(tokens, km.Context) // what the student set in the model server
		if list, err = a.localModels(ctx, p); err != nil {
			return fmt.Errorf("%w. Nothing changed", err)
		}
	} else {
		if value, err = a.keyValue(ctx, f, k); err != nil {
			return err
		}
		list, err = a.findModels(ctx, value, []string{p.ModelsURL()})
		switch {
		case errors.Is(err, keys.ErrRejected):
			return errors.New(rejected(k, p.Name))
		case errors.Is(err, keys.ErrOffline):
			return fmt.Errorf("kingo-pod could not reach %s at %s. Nothing changed", p.Name, andList(p.Hosts()))
		}
		// ErrNoList: the student names the model and its tokens
	}
	if id != "" {
		who := p.Name
		if p.Local {
			who = localName(p)
		}
		if err := keys.Listed(id, who, list); err != nil {
			return fmt.Errorf("%s Nothing changed", sentence(err))
		}
	}
	m, err := a.modelThere(p, list, id, tokens, km.ID)
	if err != nil {
		return err
	}
	if m.ID == km.ID && m.Context == km.Context {
		fmt.Fprintf(a.Out, "Nothing changed: with your key %q, the agents take %s already.\n", k.Name, km.which())
		return nil
	}
	o := ms.own[k.ID()]
	o.Model, o.Context = m.ID, m.Context
	if err := a.setProvider(k, o); err != nil {
		return err
	}
	km.Model = m
	fmt.Fprintf(a.Out, "✓ With your key %q, the agents take the model %s now, in every project.\n", k.Name, km.which())
	if p.Local {
		a.cloudNote(m.ID)
		return nil
	}
	a.tryTools(ctx, value, p, m.ID)
	return nil
}

// modelGone says that the provider's list has the model of the key k, at
// an address the student gave (km), no more, and how to choose another;
// "" while it has it, or gave no list. A school's own server changes its
// models often.
func modelGone(k keys.Key, km keyModel, list []keys.ModelAt) string {
	if km.From != fromAddress {
		return ""
	}
	if err := keys.Listed(km.ID, km.Provider.Name, list); err != nil {
		return fmt.Sprintf("%s Choose another for your key %q: kp keys model %q", sentence(err), k.Name, k.Name)
	}
	return ""
}

// agentsWithout are the shortcuts of the agents that p gives no API: "kpx".
func agentsWithout(p provider.Provider) []string {
	var out []string
	for _, sc := range shortcut.All {
		if p.APIFor(sc.Agent) == "" {
			out = append(out, sc.Name)
		}
	}
	return out
}

// missingNote says which APIs kp did not find at a provider (where), and
// which agents so do not take the key.
func (a *App) missingNote(p provider.Provider, where string, missing []provider.API) {
	if len(missing) == 0 {
		return
	}
	var titles []string
	for _, api := range missing {
		titles = append(titles, api.Title())
	}
	line := fmt.Sprintf("  kingo-pod did not find %s at %s", orList(titles), where)
	if no := agentsWithout(p); len(no) > 0 {
		verb := "do"
		if len(no) == 1 {
			verb = "does"
		}
		line += fmt.Sprintf(", so %s %s not work with it", andList(no), verb)
	}
	fmt.Fprintln(a.Out, strings.TrimSuffix(line, ".")+".")
}
