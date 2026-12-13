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
)

// A key of one's own at a provider the student names by the address of
// each API it offers (plan "Anbieter mit Adresse", part D): kp keys add
// <name> --address <API>=<address> --model <ID> --context <tokens>, or the
// questions in a terminal. models.toml keeps the provider beside the key
// (keys.OwnProvider), where the sandbox cannot change where a key goes;
// the agents take it as they take the provider a course names (part C).

// ownAddresses reads --address: <API>=<address>, the address of one API
// as the provider's docs give it, or an address alone for all three
// (provider.APIs), which all is then; nil for none.
func ownAddresses(values []string) (at map[string]string, all string, err error) {
	if len(values) == 0 {
		return nil, "", nil
	}
	at = map[string]string{}
	set := func(api, address string) error {
		if _, twice := at[api]; twice {
			return fmt.Errorf("--address names the address for %s twice", api)
		}
		at[api] = address
		return nil
	}
	for _, v := range values {
		api, address, named := strings.Cut(v, "=")
		if named {
			err = set(api, address)
		} else {
			all = v
			for _, a := range provider.APIs {
				if err = set(string(a), v); err != nil {
					break
				}
			}
		}
		if err != nil {
			return nil, "", err
		}
	}
	if _, err := provider.Named("own", "own", at); err != nil {
		return nil, "", err
	}
	return at, all, nil
}

// firstAddress is the address of the first API in at, in the order of
// provider.APIs.
func firstAddress(at map[string]string) string {
	for _, a := range provider.APIs {
		if v, ok := at[string(a)]; ok {
			return v
		}
	}
	return ""
}

// ownKind is the kind of a key of one's own at the addresses at: kind as
// given (--kind), else the kind of the key it replaces (old), else the one
// its first address makes (provider.KindOf). Never the kind of a provider
// kp knows, whose address it knows itself, and never under the name of a
// course's key, which goes where its course says.
func (a *App) ownKind(f *keys.File, name, kind string, old keys.Key, existed bool, at map[string]string) (string, error) {
	switch {
	case kind != "":
	case existed:
		kind = old.Kind
	default:
		kind = provider.KindOf(firstAddress(at))
	}
	if keys.CheckKind(kind) != nil {
		return "", usageError{"kingo-pod cannot make a kind of key from the address. Say what the key is for: --kind <word>, such as --kind deepseek"}
	}
	if p, ok := provider.Builtin(kind); ok {
		return "", usageError{fmt.Sprintf("kingo-pod knows the address of %s itself, so a key for %s needs no --address. For another provider at that address, give the key a kind of its own: --kind <word>", p.Name, p.Name)}
	}
	ms, _ := a.loadModels(nil, nil)
	if a.isCourseKey(name) || namedAfterCourse(keys.Key{Name: name, Kind: kind}, ms.courses()) != "" {
		return "", fmt.Errorf("the name %q is for your course's key, which goes where the course says. Nothing changed. Give your own key a name of its own: %s --address …", name, addKey(newKeyName(f, kind)))
	}
	return kind, nil
}

// ownModel is the provider of a key of one's own of the kind at the
// addresses at, with the model id there and its context (tokens), which
// kp cannot look up there: asked in a terminal when the line lacks them.
func (a *App) ownModel(kind, id string, tokens int, at map[string]string) (*keys.OwnProvider, error) {
	line := "kp keys add <name> --address <address> --model <ID> --context <tokens>"
	if (id == "" || tokens == 0) && !a.interactive() {
		return nil, usageError{fmt.Sprintf("a key at an address you give needs the model the agents take at %s, and how many tokens that model holds, as the provider's list of models says: %s", kind, line)}
	}
	var err error
	if id == "" {
		check := func(s string) error { return keys.CheckModelAt(s, kind) }
		if id, err = a.askText(fmt.Sprintf("The ID of the model the agents take at %s, from its list of models, such as deepseek-chat", kind), "", check); err != nil {
			return nil, err
		}
	}
	if err := keys.CheckModelAt(id, kind); err != nil {
		return nil, usageError{err.Error()}
	}
	if tokens == 0 {
		answer, err := a.askText(fmt.Sprintf("How many tokens %s holds, from its provider's list of models, such as 131072. The agents compact a session there", id), "", func(s string) error {
			_, err := contextAnswer(id, s)
			return err
		})
		if err != nil {
			return nil, err
		}
		tokens, _ = contextAnswer(id, answer)
	}
	if err := keys.CheckContext(id, tokens); err != nil {
		return nil, usageError{err.Error()}
	}
	return &keys.OwnProvider{Model: id, Context: tokens, Address: at}, nil
}

// contextAnswer reads an answer to ownModel's question about the tokens
// the model id holds.
func contextAnswer(id, s string) (int, error) {
	tokens, err := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(s), ",", ""))
	if err != nil {
		return 0, fmt.Errorf("type how many tokens %s holds as a number, such as 131072", id)
	}
	return tokens, keys.CheckContext(id, tokens)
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
// n8n or Langflow only, and nil.
func (a *App) askProvider(k keys.Key) (*keys.OwnProvider, error) {
	if _, known := provider.Builtin(k.Kind); known {
		return nil, nil
	}
	if ms, _ := a.loadModels(nil, nil); ms.named(k, nil).From != noModel {
		return nil, nil
	}
	yes, err := a.confirmWith(fmt.Sprintf("Do kpc, kpo or kpx use this key for %s?", k.Kind),
		"kingo-pod then asks for the address of each API of the provider, from its docs, and the model. Say no for a key that n8n or Langflow use.")
	if err != nil || !yes {
		return nil, err
	}
	at := map[string]string{}
	for _, api := range provider.APIs {
		v, err := a.askText(fmt.Sprintf("The address of %s for %s at %s, from its docs. Press Enter if it offers none", api.Title(), shortcut.Plain(provider.AgentOf(api)), k.Kind), "https://api.example.com/v1", addressAnswer)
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

// keepProvider writes what models.toml says of the key k that saveKey
// saved just now: where it goes, for a key of one's own at a provider the
// student names (own); nothing for a new key without one, so that nothing
// of a key of that name before counts; and for a key that replaces one,
// what it said before.
func (a *App) keepProvider(k keys.Key, existed bool, own *keys.OwnProvider) error {
	_, known := provider.Builtin(k.Kind)
	if own == nil && (existed || known && k.Kind != provider.OpenRouter.Kind) {
		return nil // models.toml names nothing for Anthropic's keys
	}
	return keys.ChangeModels(a.Places.ModelsFile(), a.Places.ModelsLock(), func(f *keys.ModelsFile) {
		delete(f.Keys, k.ID())
		delete(f.Providers, k.ID())
		if own != nil {
			f.Providers[k.ID()] = *own
		}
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

// ownNote says which agents take a key of one's own of the kind at the
// provider o, and its model: "With it, kpc and kpo take the model
// deepseek-chat at api.deepseek.com." When one address counts for all
// three APIs (all), it says so too.
func (a *App) ownNote(o keys.OwnProvider, kind, all string) {
	p, _ := o.Provider(kind)
	var with []string
	for _, api := range provider.APIs {
		if p.Speaks(api) {
			with = append(with, shortcut.Plain(provider.AgentOf(api)))
		}
	}
	verb := "take"
	if len(with) == 1 {
		verb = "takes"
	}
	fmt.Fprintf(a.Out, "  With it, %s %s the model %s at %s.\n", andList(with), verb, o.Model, strings.Join(p.Hosts(), " and "))
	if all != "" {
		fmt.Fprintf(a.Out, "  kingo-pod takes %s for all three APIs. If %s offers one at another address, or not at all, give each: --address anthropic=<address> for kpc, openai-chat=<address> for kpo, openai-responses=<address> for kpx.\n", all, kind)
	}
}
