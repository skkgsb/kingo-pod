package cli

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// A key of one's own at a provider the student names by the address of
// each API it offers (plan "Anbieter mit Adresse", part D): kp keys add
// <name> --address <API>=<address> --model <ID> --context <tokens>, or the
// questions in a terminal. models.toml keeps the provider beside the key
// (keys.OwnProvider), where the sandbox cannot change where a key goes;
// the agents take it as they take the provider a course names (part C).

// ownAddresses reads --address: <API>=<address>, the address of one API
// as the provider's docs give it, or an address alone for all three
// (provider.APIs), which all is then; nil for none. Addresses on this
// laptop are a model server's there (local; provider.Local, part L2),
// where an address alone without a path is the server's (serverAPIs).
func ownAddresses(values []string) (at map[string]string, all string, local bool, err error) {
	if len(values) == 0 {
		return nil, "", false, nil
	}
	at = map[string]string{}
	for _, v := range values {
		apis, address := provider.APIs, v
		if api, rest, named := strings.Cut(v, "="); named {
			apis, address = []provider.API{provider.API(api)}, rest
		} else {
			all = v
		}
		for _, api := range apis {
			if _, twice := at[string(api)]; twice {
				return nil, "", false, fmt.Errorf("--address names the address for %s twice", api)
			}
			at[string(api)] = address
		}
	}
	check := provider.Named
	if local = slices.ContainsFunc(slices.Collect(maps.Values(at)), provider.OnLaptop); local {
		if all != "" {
			maps.Copy(at, serverAPIs(all)) // an unknown API given beside it stays, for the check
		}
		check = provider.Local
	}
	if _, err := check("own", "own", at); err != nil {
		return nil, "", false, err
	}
	return at, all, local, nil
}

// ownKind is the kind of a key of one's own at the addresses at: kind as
// given (--kind), else the kind of the key it replaces (old), else the one
// the server of its APIs makes (provider.KindOf). Never the kind of a
// provider kp knows, whose address it knows itself, and never that of a
// course's key under its name, which goes where its course says
// (courseKeyKind refuses the name of a course's OpenRouter key).
func (a *App) ownKind(ms *models, f *keys.File, name, kind string, old keys.Key, existed bool, at map[string]string) (string, error) {
	switch {
	case kind != "":
	case existed:
		kind = old.Kind
	default:
		p, _ := provider.Named("", "", at) // ownAddresses checked them
		kind = provider.KindOf(p.Host())
	}
	if keys.CheckKind(kind) != nil {
		return "", usageError{"kingo-pod cannot make a kind of key from the address. Say what the key is for: --kind <word>, such as --kind deepseek"}
	}
	if p, ok := provider.Builtin(kind); ok {
		return "", usageError{fmt.Sprintf("kingo-pod knows the address of %s itself, so a key for %s needs no --address. For another provider at that address, give the key a kind of its own: --kind <word>", p.Name, p.Name)}
	}
	switch {
	case ms.err != nil: // models.toml would not keep where the key goes
		return "", ms.err
	case namedAfterCourse(keys.Key{Name: name, Kind: kind}, ms.courses()) != "":
		return "", fmt.Errorf("the name %q is for your course's key, which goes where the course says. Nothing changed. Give your own key a name of its own: %s --address …", name, addKey(newKeyName(f, kind)))
	}
	return kind, nil
}

// ownModel is the provider of a key of one's own of the kind at the
// addresses at, with the model id there and its context (tokens), which
// kp cannot look up there: asked in a terminal when the line lacks them.
func (a *App) ownModel(kind, id string, tokens int, at map[string]string) (*keys.OwnProvider, error) {
	if (id == "" || tokens == 0) && !a.interactive() {
		return nil, usageError{fmt.Sprintf("a key at an address you give needs the model the agents take at %s, and how many tokens that model holds, as the provider's list of models says: kp keys add <name> --address <address> --model <ID> --context <tokens>", kind)}
	}
	var err error
	if id == "" {
		check := func(s string) error { return keys.CheckModelAt(s, kind) }
		if id, err = a.askText(fmt.Sprintf("The ID of the model the agents take at %s, from its list of models, such as deepseek-chat", kind), "", check); err != nil {
			return nil, err
		}
	}
	if err := keys.CheckModelAt(id, kind); err != nil { // before the question about its tokens
		return nil, usageError{err.Error()}
	}
	if tokens == 0 {
		check := func(s string) (err error) { tokens, err = contextAnswer(id, s, keys.CheckContext); return err }
		if _, err := a.askText(fmt.Sprintf("How many tokens %s holds, from its provider's list of models, such as 131072. The agents compact a session there", id), "", check); err != nil {
			return nil, err
		}
	}
	o := &keys.OwnProvider{Model: id, Context: tokens, Address: at}
	if err := o.Check(kind); err != nil { // as models.toml takes it
		return nil, usageError{err.Error()}
	}
	return o, nil
}

// contextAnswer reads an answer to a question about the tokens the model
// id holds, which check takes (keys.CheckContext).
func contextAnswer(id, s string, check func(id string, tokens int) error) (int, error) {
	tokens, err := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(s), ",", ""))
	if err != nil {
		return 0, fmt.Errorf("type how many tokens %s holds as a number, such as 131072", id)
	}
	return tokens, check(id, tokens)
}

// addressAnswer checks an answer to askProvider's question about the
// address of an API: one kp takes (provider.CheckBase), or nothing.
func addressAnswer(s string) error {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return provider.CheckBase(s)
}

// askProvider asks, in a terminal, where the agents send the new key k,
// when kp knows no provider for it: not one kp knows, and no course here
// names one of its kind (models.named). No, or no address: the key is for
// Langflow only, and nil; n8n gets no credential for it (appProvider).
func (a *App) askProvider(ms *models, k keys.Key) (*keys.OwnProvider, error) {
	if _, known := provider.Builtin(k.Kind); known || ms.named(k, nil).From != noModel {
		return nil, nil
	}
	yes, err := a.confirmWith(fmt.Sprintf("Do %s use this key for %s?", orList(shortcut.Names()), k.Kind),
		"kingo-pod then asks for the address of each API of the provider, from its docs, and the model; n8n then takes the key at that address too. Say no for a key that only Langflow uses.")
	if err != nil || !yes {
		return nil, err
	}
	at := map[string]string{}
	for _, api := range provider.APIs {
		v, err := a.askText(fmt.Sprintf("The address of %s for %s at %s, from its docs. Press Enter if it offers none", api.Title(), agentShortcut(api), k.Kind), "https://api.example.com/v1", addressAnswer)
		if err != nil {
			return nil, err
		}
		if v != "" {
			at[string(api)] = v
		}
	}
	if len(at) == 0 {
		fmt.Fprintln(a.Out, "  You gave no address, so the agents do not use the key.")
		return nil, nil
	}
	return a.ownModel(k.Kind, "", 0, at)
}

// setProvider keeps o in models.toml as where the key k goes.
func (a *App) setProvider(k keys.Key, o keys.OwnProvider) error {
	return keys.ChangeModels(a.Places.ModelsFile(), a.Places.ModelsLock(), func(f *keys.ModelsFile) {
		delete(f.Keys, k.ID())
		f.Providers[k.ID()] = o
	})
}

// ownArgs are the switches of kp keys add that give the provider o.
func ownArgs(o keys.OwnProvider) string {
	var args []string
	for _, api := range slices.Sorted(maps.Keys(o.Address)) {
		args = append(args, fmt.Sprintf("--address %s=%s", api, o.Address[api]))
	}
	return strings.Join(args, " ") + fmt.Sprintf(" --model %s --context %d", o.Model, o.Context)
}

// ownNote says which agents take a key of one's own of the kind, whose
// model km is (fromAddress): "With it, kpc and kpo take the model
// deepseek-chat at api.deepseek.com." When one address counts for all
// three APIs (all), it says so too.
func (a *App) ownNote(km keyModel, kind, all string) {
	with := agentsOf(km.Provider)
	verb := "take"
	if len(with) == 1 {
		verb = "takes"
	}
	fmt.Fprintf(a.Out, "  With it, %s %s the model %s.\n", andList(with), verb, km.which())
	if all != "" {
		fmt.Fprintf(a.Out, "  kingo-pod takes %s for all three APIs. If %s offers one at another address, or not at all, give each: --address %s.\n", all, kind, eachAddress())
	}
}

// eachAddress is how kp keys add takes the address of each API:
// "anthropic=<address> for kpc, openai-chat=<address> for kpo, …".
func eachAddress() string {
	var each []string
	for _, api := range provider.APIs {
		each = append(each, fmt.Sprintf("%s=<address> for %s", api, agentShortcut(api)))
	}
	return strings.Join(each, ", ")
}

// agentShortcut names the shortcuts of the agents that speak api first:
// "kpo and kpp" (pi takes Anthropic's Messages API only where there is
// no Chat Completions API).
func agentShortcut(api provider.API) string {
	var names []string
	for _, sc := range shortcut.All {
		if provider.AgentAPI(sc.Agent) == api {
			names = append(names, sc.Name)
		}
	}
	return andList(names)
}

// agentsSpeaking are the shortcuts and the names of the agents that speak
// api (yes) or do not, in the order of the shortcuts.
func agentsSpeaking(api provider.API, yes bool) (shortcuts, labels []string) {
	for _, sc := range shortcut.All {
		if provider.AgentSpeaks(sc.Agent, api) == yes {
			shortcuts, labels = append(shortcuts, sc.Name), append(labels, versions.Label(sc.Agent))
		}
	}
	return shortcuts, labels
}

// agentsOf are the shortcuts of the agents that speak one of p's APIs,
// in the order of the shortcuts: "kpc", "kpo", "kpp".
func agentsOf(p provider.Provider) []string {
	var out []string
	for _, sc := range shortcut.All {
		if p.APIFor(sc.Agent) != "" {
			out = append(out, sc.Name)
		}
	}
	return out
}

// sentence is err as a sentence: with a stop, unless it ends in a
// question ("Did you mean glm-5?").
func sentence(err error) string {
	s := err.Error()
	if strings.HasSuffix(s, "?") {
		return s
	}
	return s + "."
}
