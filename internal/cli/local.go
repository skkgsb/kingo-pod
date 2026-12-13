package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// A model on this laptop (plan "Modelle auf dem eigenen Laptop", part
// L2): kp keys add <name>, then Enter in place of a key, or --address
// http://localhost:<port> in a line. It takes no key: keys.toml keeps a
// key without a value (keys.Key.Keyless), and models.toml where its model
// server is, with the model and its context ([local], part L1). kp asks
// the server which models it has, so the server must answer while kp
// adds it.

// ollamaServer is where Ollama listens unless told otherwise (its FAQ).
const ollamaServer = "http://localhost:11434"

// localContext is the context kp proposes for a model on this laptop:
// 64K, from keys.MinLocalContext, which Ollama recommends for agents
// (docs.ollama.com/context-length).
const localContext = 65536

// addLocal adds the model on this laptop name: at the addresses at
// (--address; nil: kp asks in a terminal, with Ollama's address as the
// proposal), all when one address counts for all three APIs, of the kind
// given (--kind), else ollama when Ollama answers there, else local; the
// model modelID there (--model; "": the student picks one of its list in
// a terminal) and the tokens a session holds (--context; 0: asked in a
// terminal). replace: replace a key of this name without asking.
func (a *App) addLocal(ctx context.Context, name, kind, modelID string, tokens int, at map[string]string, all string, replace bool) error {
	lined := at != nil // the addresses come from the line, not from questions
	if !a.interactive() && (modelID == "" || tokens == 0) {
		return usageError{fmt.Sprintf("a model on this laptop needs its ID, from the model server's list, and how many tokens a session holds: kp keys add <name> --address %s --model <ID> --context %d", ollamaServer, localContext)}
	}
	if modelID != "" {
		if err := keys.CheckModelAt(modelID, "the model server"); err != nil {
			return usageError{err.Error()}
		}
	}
	if tokens != 0 {
		if err := keys.CheckLocalContext(cmp.Or(modelID, "on this laptop"), tokens); err != nil {
			return usageError{err.Error()}
		}
	}
	f, _, err := a.loadKeys()
	if err != nil {
		return err
	}
	if err := foreignSeal(f); err != nil {
		return err
	}
	ms, err := a.loadModels(nil, nil)
	if err != nil {
		return err // models.toml would not keep where the model is
	}
	old, existed := f.Find(name)
	if existed && !replace {
		if yes, err := a.confirmReplace(old); err != nil || !yes {
			return err
		}
	}
	if at == nil {
		address, err := a.askText("The address of the model server on this laptop. Press Enter for Ollama's, "+ollamaServer, ollamaServer, localAnswer)
		if err != nil {
			return err
		}
		all = cmp.Or(address, ollamaServer)
	}
	given := slices.Sorted(maps.Values(at))
	if all != "" {
		given = []string{all}
	}
	if n := appPort(appPorts(ms.courses()), given); n != 0 {
		return fmt.Errorf("the port %d is one of the course's apps (n8n, Langflow and others), and kingo-pod never opens those to the agents. Let the model server listen at another port. Nothing changed", n)
	}
	server := laptopServer(given[0])
	asking, cancel := context.WithTimeout(ctx, 10*time.Second)
	version, err := keys.AskOllama(asking, a.HTTP, server)
	cancel()
	if errors.Is(err, keys.ErrOffline) {
		who := "the model server, such as Ollama"
		if kind == "ollama" {
			who = "Ollama"
		}
		return fmt.Errorf("%v. Nothing changed", notRunning{at: shownServer(server), who: who})
	}
	switch {
	case kind != "":
	case existed: // as a key that replaces one: projects find it by its kind
		kind = old.Kind
	case version != "":
		kind = "ollama"
	default:
		kind = "local"
	}
	switch {
	case at != nil:
	case version != "":
		at = serverAPIs(all)
	default:
		if at, err = a.askAPIs(all); err != nil {
			return err
		}
	}
	if version != "" && all != "" {
		at = a.ollamaOffers(version, at)
	}
	if err := a.localKind(ms, f, name, kind, old, existed); err != nil {
		return err
	}
	o := keys.OwnProvider{Address: at}
	p, err := o.Provider(kind)
	if err != nil {
		return usageError{err.Error()}
	}
	ids, err := a.localModels(ctx, p)
	if err != nil {
		return fmt.Errorf("%v. Nothing changed", err)
	}
	who := localName(p)
	if modelID == "" {
		if version != "" {
			fmt.Fprintf(a.Out, "Ollama %s answers at %s.\n", version, shownServer(server))
		}
		var list []choice
		for _, id := range ids {
			if keys.CheckModelAt(id, who) == nil { // an ID that models.toml takes
				list = append(list, choice{id, id})
			}
		}
		if len(list) == 0 {
			return fmt.Errorf("%s lists no model whose ID kingo-pod takes. Nothing changed", who)
		}
		if modelID, err = a.choose("Which model should the agents take?", list); err != nil {
			return err
		}
	} else if err := keys.Listed(modelID, who, ids); err != nil {
		return fmt.Errorf("%s Nothing changed", sentence(err))
	}
	if tokens == 0 {
		check := func(s string) (err error) { tokens, err = localContextAnswer(modelID, s); return err }
		if _, err := a.askText(fmt.Sprintf("How many tokens may a session hold? At least %d. Set the same number in %s. Press Enter for %d", keys.MinLocalContext, contextPlace(p), localContext), strconv.Itoa(localContext), check); err != nil {
			return err
		}
	}
	o.Model, o.Context = modelID, tokens
	if err := o.Check(kind); err != nil { // as models.toml takes it
		return usageError{err.Error()}
	}
	// the keys as they are after the questions; a key of this name that
	// came or went meanwhile would skip the question about replacing it, or
	// ask it for nothing
	f, checks, err := a.loadKeys()
	if err != nil {
		return err
	}
	if _, still := f.Find(name); still != existed {
		return fmt.Errorf("your keys changed while kingo-pod asked the model server. Nothing changed. Run it again: kp keys add %q %s", name, ownArgs(o))
	}
	k := keys.Key{Name: name, Kind: kind, Added: a.Now()}
	if err := f.Put(k); err != nil {
		return err
	}
	if err := f.Save(a.Places.KeysFile()); err != nil {
		return err
	}
	delete(checks, k.ID())
	checks.Save(a.checksFile())
	if err := a.setProvider(k, o); err != nil {
		return fmt.Errorf("kingo-pod saved %q, but not where its model is: %w. Add it again: kp keys add %q --replace %s", k.Name, err, k.Name, ownArgs(o))
	}
	fmt.Fprintf(a.Out, "✓ %s: %s on this laptop, without a key.\n", k.Name, o.Model)
	a.ownNote(keyModel{Model: o.ModelOf(), From: fromAddress, Provider: p}, kind, "")
	if lined && all != "" && version == "" { // as ownNote says it for a provider elsewhere
		var each []string
		for _, api := range provider.APIs {
			each = append(each, fmt.Sprintf("%s=<address> for %s", api, agentShortcut(api)))
		}
		fmt.Fprintf(a.Out, "  kingo-pod takes it that the model server offers all three APIs at %s, as Ollama, LM Studio and llama.cpp do. If it offers one at another address, or not at all, give each: --address %s.\n", all, strings.Join(each, ", "))
	}
	if p.Kind == "ollama" {
		fmt.Fprintf(a.Out, "  Ollama must hold %d tokens too: set it in Ollama's Settings (Context length), or start Ollama with OLLAMA_CONTEXT_LENGTH=%d. kingo-pod cannot set it there.\n", o.Context, o.Context)
	} else {
		fmt.Fprintf(a.Out, "  The model server must hold %d tokens too. Set it there: kingo-pod cannot.\n", o.Context)
	}
	if cloudModel(o.Model) {
		fmt.Fprintf(a.Out, "! %s runs at ollama.com, not on this laptop: what your agent sends goes there, through your Ollama account.\n", o.Model)
	}
	if !existed {
		a.offerProjects(f, k)
	}
	return nil
}

// localKind refuses the kind of a model on this laptop under name, as
// kp keys add does a key's: the kind of a provider kp knows, which goes to
// its own address; another kind than the key of that name has; the name of
// a course's key, which goes where the course says.
func (a *App) localKind(ms *models, f *keys.File, name, kind string, old keys.Key, existed bool) error {
	if err := keys.CheckKind(kind); err != nil {
		return usageError{err.Error()}
	}
	if p, ok := provider.Builtin(kind); ok {
		return usageError{fmt.Sprintf("%s is the kind of %s's keys, which go to %s itself. Give the model on this laptop a kind of its own: --kind <word>, such as --kind ollama", kind, p.Name, p.Name)}
	}
	if existed && old.Kind != kind {
		return fmt.Errorf("your key %q is for %s, and this model is on this laptop. Nothing changed. Give it a name of its own: %s",
			old.Name, keys.KindName(old.Kind), addKey(newKeyName(f, kind)))
	}
	if err := a.courseKeyKind(f, name, kind); err != nil {
		return err
	}
	if namedAfterCourse(keys.Key{Name: name, Kind: kind}, ms.courses()) != "" {
		return fmt.Errorf("the name %q is for your course's key, which goes where the course says. Nothing changed. Give the model on this laptop a name of its own: %s", name, addKey(newKeyName(f, kind)))
	}
	return nil
}

// appPort is the first port of addresses, each on this laptop, that is
// one of taken, the ports of the course's apps (appPorts); else 0. The
// sandbox opens the port of a model server here (part L3), and never one
// of theirs.
func appPort(taken []int, addresses []string) int {
	for _, address := range addresses {
		if u, err := url.Parse(address); err == nil {
			if n, ok := provider.LaptopPort(u.Port()); ok && slices.Contains(taken, n) {
				return n
			}
		}
	}
	return 0
}

// localAnswer checks an answer to addLocal's question about the address:
// one on this laptop (provider.CheckLocalBase), or nothing for Ollama's.
func localAnswer(s string) error {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return provider.CheckLocalBase(s)
}

// localContextAnswer reads an answer to addLocal's question about the
// tokens a session with the model id holds: nothing for localContext.
func localContextAnswer(id, s string) (int, error) {
	if strings.TrimSpace(s) == "" {
		return localContext, nil
	}
	return contextAnswer(id, s, keys.CheckLocalContext)
}

// serverAPIs are the addresses of the three APIs of a model server on
// this laptop at address. Without a path, the address is the server's:
// Anthropic's API is there and OpenAI's are under /v1, where Ollama, LM
// Studio and llama.cpp offer them. With a path, it counts for all three,
// as an address alone does for a provider elsewhere.
func serverAPIs(address string) map[string]string {
	u, err := url.Parse(address)
	bare := err == nil && strings.Trim(u.Path, "/") == ""
	at := map[string]string{}
	for _, api := range provider.APIs {
		switch {
		case !bare:
			at[string(api)] = address
		case api == provider.Messages:
			at[string(api)] = strings.TrimRight(address, "/")
		default:
			at[string(api)] = strings.TrimRight(address, "/") + "/v1"
		}
	}
	return at
}

// askAPIs asks, in a terminal, which APIs the model server at address
// offers, when it is not Ollama, whose APIs kp knows: each where Ollama,
// LM Studio and llama.cpp offer it (serverAPIs).
func (a *App) askAPIs(address string) (map[string]string, error) {
	offered := serverAPIs(address)
	at := map[string]string{}
	for _, api := range provider.APIs {
		yes, err := a.confirmAsked(fmt.Sprintf("Does the model server offer %s, for %s?", api.Title(), agentShortcut(api)),
			fmt.Sprintf("Then %s sends its requests to %s%s.", agentShortcut(api), strings.TrimRight(provider.CleanBase(api, offered[string(api)]), "/"), api.Path()))
		if err != nil {
			return nil, err
		}
		if yes {
			at[string(api)] = offered[string(api)]
		}
	}
	if len(at) == 0 {
		return nil, errors.New("you chose no API, so no agent could use the model server. Nothing changed")
	}
	return at, nil
}

// ollamaOffers are the addresses at without those of the APIs that Ollama
// in its version does not offer yet (keys.OllamaAPIs), which kp says.
func (a *App) ollamaOffers(version string, at map[string]string) map[string]string {
	has := keys.OllamaAPIs(version)
	for _, api := range provider.APIs {
		if _, ok := at[string(api)]; ok && !slices.Contains(has, api) {
			delete(at, string(api))
			fmt.Fprintf(a.Out, "! Ollama %s does not offer %s yet, so %s cannot use it. To use it, update Ollama, then add the model again.\n", version, api.Title(), agentShortcut(api))
		}
	}
	return at
}

// notRunning: nothing answers where a model server on this laptop should
// be (at), so who should be started.
type notRunning struct{ at, who string }

func (e notRunning) Error() string {
	return fmt.Sprintf("nothing answers at %s. Start %s, then try again", e.at, e.who)
}

// localModels are the models the model server p on this laptop lists
// (keys.CheckModels, without a key); the error says in a sentence what is
// wrong: notRunning when nothing answers.
func (a *App) localModels(ctx context.Context, p provider.Provider) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	ids, err := keys.CheckModels(ctx, a.HTTP, p.ModelsURL(), "", true)
	at := shownServer(laptopServer(p.ModelsURL()))
	switch {
	case errors.Is(err, keys.ErrOffline):
		return nil, notRunning{at: at, who: localName(p)}
	case err != nil:
		return nil, fmt.Errorf("%s answers at %s, but with no list of models (%v)", localName(p), at, err)
	case len(ids) == 0 && p.Kind == "ollama":
		return nil, errors.New("Ollama has no model yet. Load one with ollama pull <model>, then try again")
	case len(ids) == 0:
		return nil, fmt.Errorf("the model server at %s lists no model yet. Load one there, then try again", at)
	}
	return ids, nil
}

// checkLocal says whether the model server on this laptop of km, the model
// of a key without a value, answers and lists its model; else why not, in
// a sentence (localModels).
func (a *App) checkLocal(ctx context.Context, km keyModel) error {
	ids, err := a.localModels(ctx, km.Provider)
	if err != nil {
		return err
	}
	return keys.Listed(km.ID, localName(km.Provider), ids)
}

// lostLocal says that models.toml no longer says where the model of k,
// a key without a value, is: an older kp writes the file without [local].
func lostLocal(k keys.Key) string {
	return fmt.Sprintf("kingo-pod no longer knows where the model of %q is on this laptop (an older kingo-pod may have rewritten models.toml). Add it again: kp keys add %q --replace", k.Name, k.Name)
}

// localName is how kp names the model server p on this laptop in a
// sentence: Ollama, or the model server.
func localName(p provider.Provider) string {
	if p.Kind == "ollama" {
		return "Ollama"
	}
	return "the model server"
}

// contextPlace is where the student sets the context in the model server p.
func contextPlace(p provider.Provider) string {
	if p.Kind == "ollama" {
		return "Ollama: Settings, Context length"
	}
	return "the model server"
}

// laptopServer is the server of address, an address on this laptop, as
// the agents reach it: http://127.0.0.1:11434 (provider.Local).
func laptopServer(address string) string {
	u, _ := url.Parse(address)
	return "http://127.0.0.1:" + u.Port()
}

// shownServer is server as the student knows it: http://localhost:11434.
func shownServer(server string) string {
	return strings.Replace(server, "://127.0.0.1:", "://localhost:", 1)
}

// cloudModel reports whether id is one of Ollama's cloud models, which
// run at ollama.com: gpt-oss:120b-cloud, glm-4.6:cloud.
func cloudModel(id string) bool {
	return strings.HasSuffix(id, "-cloud") || strings.HasSuffix(id, ":cloud")
}
