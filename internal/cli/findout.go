package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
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
	// missing are the APIs kp looked for and did not find, silent those
	// whose address gave no answer
	missing, silent []provider.API
	// asked: the provider answered kp, so kp tries its model with a tool
	asked bool
	// list is the provider's list of models, which saveKey need not ask for
	// again
	list modelList
}

// ownProvider is where the agents send the new key k: to the addresses at,
// or, when the student gave one address for all APIs (all), to where its
// server offers each; and to the model id there, which holds tokens. What
// the student did not give, kp finds out or asks. With all of it given,
// kp asks nobody here: saveKey checks the key. nil: kp found no API, and
// the student named no address of one either.
func (a *App) ownProvider(ctx context.Context, k keys.Key, at map[string]string, all, id string, tokens int) (*ownFound, error) {
	found := &ownFound{OwnProvider: keys.OwnProvider{Model: id, Context: tokens, Address: at}, all: all}
	if all == "" && id != "" && tokens != 0 {
		return found, nil // newKey checked them
	}
	p, err := provider.Named(k.Kind, k.Kind, at)
	if err != nil { // ownAddresses or addressAnswer took them
		return nil, usageError{err.Error()}
	}
	lists := []string{p.ModelsURL()}
	if all != "" {
		lists = provider.GuessLists(all)
	}
	fmt.Fprintf(a.Out, "kingo-pod asks %s what it offers …\n", andList(p.Hosts()))
	found.list = a.findModels(ctx, k.Value, lists)
	if all != "" && found.list.offline == nil {
		there := a.findAPIs(ctx, k.Value, provider.Guesses(all), found.list.url)
		switch {
		case len(there.at) > 0:
			found.all, found.Address, found.asked = "", there.at, true
			found.missing, found.silent = there.missing, there.silent
		case there.refused:
			return nil, fmt.Errorf("%s does not accept this key at %s. Nothing changed. Copy all of the key, check the address, and try again", k.Kind, all)
		default:
			none := "kingo-pod found none of the agents' APIs at " + all
			if len(there.silent) > 0 {
				none = fmt.Sprintf("%s gave no clear answer about %s", all, apiTitles(there.silent))
			}
			if !a.interactive() {
				return nil, fmt.Errorf("%s. Nothing changed. Check the address, or give the one of each API: --address %s", none, eachAddress())
			}
			fmt.Fprintf(a.Out, "  %s.\n", none)
			at, err := a.askAddresses(k.Kind)
			if err != nil || len(at) == 0 {
				return nil, err
			}
			found.all, found.Address = "", at
			if p, err = found.Provider(k.Kind); err != nil {
				return nil, usageError{err.Error()}
			}
			found.list = a.findModels(ctx, k.Value, []string{p.ModelsURL()}) // maybe another server's
		}
	}
	if p, err = found.Provider(k.Kind); err != nil {
		return nil, usageError{err.Error()}
	}
	if slices.Contains(found.list.refused, p.ModelsURL()) { // the list beside the APIs; a 401 elsewhere is no word on the key
		return nil, notAccepted(k.Kind)
	}
	switch where := andList(p.Hosts()); {
	case found.list.models != nil:
		found.asked = true
	case found.list.offline == nil:
		fmt.Fprintln(a.Out, "  It gives kingo-pod no list of its models.")
	case id != "" && tokens != 0: // saveKey says that it did not answer
	case !a.interactive():
		return nil, fmt.Errorf("kingo-pod could not reach %s, so it does not know its models. Nothing changed. If the address is right, try again, or say the model: --model <ID> --context <tokens>", where)
	default:
		fmt.Fprintf(a.Out, "! kingo-pod could not reach %s. Is the address right, and is this laptop online?\n", where)
	}
	m, err := a.modelThere(p, found.list.models, id, tokens)
	if err != nil {
		return nil, err
	}
	found.Model, found.Context = m.ID, m.Context
	return found, nil
}

// notAccepted: who does not take the key that the student just pasted.
func notAccepted(who string) error {
	return fmt.Errorf("%s does not accept this key. Nothing changed. Copy all of the key and try again", who)
}

// modelList is a provider's list of models (findModels): the models and
// the address that gave them, nil and "" when none did; the addresses that
// did not take the key; and why, when no address answered at all.
type modelList struct {
	models  []keys.ModelAt
	url     string
	refused []string
	offline error
}

// findModels asks a provider with the key value for its list of models, at
// each of urls at once, and takes the first list in their order. That an
// address did not take the key (refused) is no word on the key itself: a
// server may answer so at an address it does not have.
func (a *App) findModels(ctx context.Context, value string, urls []string) modelList {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	lists, errs := make([][]keys.ModelAt, len(urls)), make([]error, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Go(func() { lists[i], errs[i] = keys.CheckModels(ctx, a.HTTP, a.providerURL(u), value, true) })
	}
	wg.Wait()
	var l modelList
	silent := 0
	for i, e := range errs {
		switch {
		case e == nil:
			return modelList{models: lists[i], url: urls[i]}
		case errors.Is(e, keys.ErrRejected):
			l.refused = append(l.refused, urls[i])
		case errors.Is(e, keys.ErrOffline):
			silent++
		}
	}
	if silent == len(urls) {
		l.offline = errs[0]
	}
	return l
}

// apisThere is what a server offers (findAPIs): the address of each API,
// by its name; of the others, those that are missing and those whose
// address gave no clear answer; refused: one did not take the key.
type apisThere struct {
	at              map[string]string
	missing, silent []provider.API
	refused         bool
}

// findAPIs asks a server for each API at all its guesses at once, with the
// key value ("" for none). The first guess that is an API counts, else one
// that may be an API but is busy: the only guess, or the one beside list,
// where the server has its models ("" for unknown). A gateway is busy too
// where it has nothing.
func (a *App) findAPIs(ctx context.Context, value string, guesses map[provider.API][]string, list string) apisThere {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	says := map[provider.API][]keys.Offer{}
	var wg sync.WaitGroup
	for api, bases := range guesses {
		offers := make([]keys.Offer, len(bases))
		says[api] = offers
		for i, base := range bases {
			wg.Go(func() {
				at := a.providerURL(base + api.Path())
				if offers[i] = keys.AskAPI(ctx, a.HTTP, at, value); offers[i] == keys.NoAnswer && ctx.Err() == nil {
					offers[i] = keys.AskAPI(ctx, a.HTTP, at, value) // a small server drops one of many at once
				}
			})
		}
	}
	wg.Wait()
	there := apisThere{at: map[string]string{}}
	for _, api := range provider.APIs {
		i := slices.Index(says[api], keys.Offered)
		for j, base := range guesses[api] {
			beside := len(guesses[api]) == 1 || list == api.List(base)
			if i < 0 && beside && says[api][j] == keys.Busy {
				i = j
			}
		}
		switch {
		case i >= 0:
			there.at[string(api)] = guesses[api][i]
		case slices.Contains(says[api], keys.NoAnswer), slices.Contains(says[api], keys.Busy):
			there.silent = append(there.silent, api)
		default:
			there.missing = append(there.missing, api)
		}
		there.refused = there.refused || slices.Contains(says[api], keys.Refused)
	}
	return there
}

// manyModels is how many models a menu shows without a search.
const manyModels = 12

// pickModel is the ID of the model the agents take at p, from models, its
// list: the only one that fits them, else the one the student picks (now:
// the one they have). Without a list, the student types it; without a
// terminal, the error names what the line lacks.
func (a *App) pickModel(p provider.Provider, models []keys.ModelAt, now string) (string, error) {
	const which = "Which model should the agents take?"
	who, least := localName(p), keys.MinContext
	if p.Local {
		least = keys.MinLocalContext
	}
	var fits, small, odd []choice
	for _, l := range models {
		c := choice{l.ID, l.ID}
		if l.Context > 0 {
			c.label = fmt.Sprintf("%s (%d tokens)", l.ID, l.Context)
		}
		switch {
		case keys.CheckModelAt(l.ID, who) != nil: // an ID models.toml does not take
			odd = append(odd, c)
		case l.Context > 0 && l.Context < least:
			small = append(small, c)
		default:
			fits = append(fits, c)
		}
	}
	switch {
	case len(fits) == 0 && len(small) > 0:
		return "", fmt.Errorf("no model of %s holds the %d tokens that the agents need: %s. Nothing changed", who, least, labels(small))
	case len(fits) == 0 && len(odd) > 0:
		return "", fmt.Errorf("%s lists no model whose ID kingo-pod takes: %s. Nothing changed", who, labels(odd))
	case len(fits) == 1:
		fmt.Fprintf(a.Out, "  Its model: %s.\n", fits[0].label)
		return fits[0].value, nil
	case len(fits) > 1 && !a.interactive():
		return "", fmt.Errorf("%s has %d models: %s. Nothing changed. Say which one the agents should take: --model <ID>", who, len(fits), labels(fits))
	case len(fits) > manyModels:
		return a.chooseSearch(which, fits)
	case len(fits) > 1:
		return a.chooseAt(which, fits, now)
	case !a.interactive():
		return "", usageError{fmt.Sprintf("kingo-pod found no list of the models of %s. Say which one the agents should take, and how many tokens it holds: --model <ID> --context <tokens>", who)}
	}
	return a.askText(fmt.Sprintf("The ID of the model the agents take at %s, from its docs, such as deepseek-chat", who), "",
		func(s string) error { return keys.CheckModelAt(s, who) })
}

// modelThere is the model the agents take at p, one of models, its list
// (nil: it gave none), and how many tokens it holds: id, else what
// pickModel says; tokens, else what the list says, else what the student
// says.
func (a *App) modelThere(p provider.Provider, models []keys.ModelAt, id string, tokens int) (keys.Model, error) {
	who := localName(p)
	m := keys.Model{ID: id, Context: tokens}
	if id == "" {
		var err error
		if m.ID, err = a.pickModel(p, models, ""); err != nil {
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
		if _, err := a.askText(fmt.Sprintf("How many tokens does %s hold at %s? Type them, from its docs, such as 131072. The agents compact a session there", m.ID, who), "", check); err != nil {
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
	_, errs := a.askTools(ctx, value, p, model)
	a.sayTools(errs)
}

// noAnswer is keys.ErrOffline in askTools' words.
type noAnswer struct{}

func (noAnswer) Error() string { return "no answer came within a minute" }
func (noAnswer) Unwrap() error { return keys.ErrOffline }

// askTools is the question of tryTools: an error for each of
// provider.APIs, nil where the model used the tool or p has no such API,
// and the model each answer names (keys.TryTool).
func (a *App) askTools(ctx context.Context, value string, p provider.Provider, model string) (answered []string, errs []error) {
	fmt.Fprintf(a.Out, "kingo-pod asks %s to use a tool, as the agents do. This may take a minute …\n", model)
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	answered, errs = make([]string, len(provider.APIs)), make([]error, len(provider.APIs))
	var wg sync.WaitGroup
	for i, api := range provider.APIs {
		if p.Speaks(api) {
			wg.Go(func() {
				answered[i], errs[i] = keys.TryTool(ctx, a.HTTP, api, a.providerURL(p.Base(api)+api.Path()), value, model)
				if errors.Is(errs[i], keys.ErrOffline) {
					errs[i] = noAnswer{}
				}
			})
		}
	}
	wg.Wait()
	return answered, errs
}

// sayTools says for which APIs the model did not use the tool (askTools).
func (a *App) sayTools(errs []error) {
	failed := false
	for i, api := range provider.APIs {
		err := errs[i]
		if err == nil {
			continue
		}
		failed = true
		fmt.Fprintf(a.Out, "! It did not work in %s: %v. The agents ask like this all the time, so %s may not work with this key.\n", api.Title(), err, agentShortcut(api))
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
	var list []keys.ModelAt // nil: the provider gives none, and the student names the model
	var err error
	if p.Local {
		if list, err = a.localModels(ctx, p); err != nil {
			return fmt.Errorf("%w. Nothing changed", err)
		}
	} else {
		if value, err = a.keyValue(ctx, f, k); err != nil {
			return err
		}
		l := a.findModels(ctx, value, []string{p.ModelsURL()})
		switch {
		case len(l.refused) > 0:
			return errors.New(rejected(k, p.Name))
		case l.offline != nil:
			return fmt.Errorf("kingo-pod could not reach %s at %s. Nothing changed", p.Name, andList(p.Hosts()))
		}
		list = l.models
	}
	if id == "" {
		if id, err = a.pickModel(p, list, km.ID); err != nil {
			return err
		}
	} else if err := keys.Listed(id, localName(p), list); err != nil {
		return fmt.Errorf("%s Nothing changed", sentence(err))
	}
	if tokens == 0 && (p.Local || id == km.ID) {
		// what the student set before, in the model server too, as far as
		// this model holds it
		tokens = km.Context
		if l, _ := keys.InList(id, list); l.Context > 0 {
			tokens = min(tokens, l.Context)
		}
	}
	m, err := a.modelThere(p, list, id, tokens)
	if err != nil {
		return err
	}
	if m.ID == km.ID && m.Context == km.Context {
		fmt.Fprintf(a.Out, "Nothing changed: with your key %q, the agents take %s already.\n", k.Name, km.which())
		return nil
	}
	if err := a.setOwnModel(k, ms.own[k.ID()], m); err != nil {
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

// setOwnModel keeps m as the model of the key k, whose provider was was
// when kp began to ask. Another terminal may have given the key another
// since: kp then changes nothing, or a new key would go to the old server.
func (a *App) setOwnModel(k keys.Key, was keys.OwnProvider, m keys.Model) error {
	same := false
	err := keys.ChangeModels(a.Places.ModelsFile(), a.Places.ModelsLock(), func(f *keys.ModelsFile) {
		o, ok := f.Providers[k.ID()]
		if same = ok && maps.Equal(o.Address, was.Address); same {
			o.Model, o.Context = m.ID, m.Context
			f.Providers[k.ID()] = o
		}
	})
	if err == nil && !same {
		return fmt.Errorf("your key %q changed while kingo-pod asked. Nothing changed. Try again: kp keys model %q", k.Name, k.Name)
	}
	return err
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

// missingNote says which APIs kp did not find at a provider (where), which
// of them gave no clear answer (silent), and which agents so do not take the key.
func (a *App) missingNote(p provider.Provider, where string, missing, silent []provider.API) {
	var line string
	switch {
	case len(silent) > 0:
		line = fmt.Sprintf("! %s gave no clear answer about %s", where, apiTitles(silent))
		if len(missing) > 0 {
			line += ", and does not offer " + apiTitles(missing)
		}
	case len(missing) > 0:
		line = fmt.Sprintf("  kingo-pod did not find %s at %s", apiTitles(missing), where)
	default:
		return
	}
	if no := agentsOf(p, false); len(no) > 0 {
		verb := "do"
		if len(no) == 1 {
			verb = "does"
		}
		line += fmt.Sprintf(", so %s %s not work with it", andList(no), verb)
	}
	if len(silent) > 0 {
		line += ". To have kingo-pod look again, add the key again with --replace"
	}
	fmt.Fprintln(a.Out, line+".")
}

// apiTitles names apis: "OpenAI's Responses API or Anthropic's …".
func apiTitles(apis []provider.API) string {
	var out []string
	for _, api := range apis {
		out = append(out, api.Title())
	}
	return orList(out)
}
