package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/url"
	"os"
	"path/filepath"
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

// ollamaKind is the kind of a model in Ollama, which kp knows by its
// answer (keys.AskOllama); any other model server here is localKindName.
const (
	ollamaKind    = provider.OllamaKind
	localKindName = "local"
)

// localLine is the switches of kp keys add for a model on this laptop.
var localLine = fmt.Sprintf("--address %s --model <ID> --context %d", ollamaServer, localContext)

// addLocal adds the model on this laptop name, with what kp keys add
// read already: f, the keys, and ms, where they go. at are the addresses
// (--address; nil: kp asks in a terminal, with Ollama's address as the
// proposal), all the one that counts for all three APIs; kind the kind
// given (--kind); modelID the model there (--model; "": the student picks
// one of its list in a terminal); tokens what a session holds (--context;
// 0: asked in a terminal). replace: replace a key of this name without
// asking, or kp keys add asked already. It returns what newKey does.
func (a *App) addLocal(ctx context.Context, ms *models, f *keys.File, name, kind, modelID string, tokens int, at map[string]string, all string, replace bool) (_ *keys.File, k keys.Key, _ error) {
	if !a.interactive() && (modelID == "" || tokens == 0) {
		return nil, k, usageError{"a model on this laptop needs its ID, from the model server's list, and how many tokens a session holds: kp keys add <name> " + localLine}
	}
	if modelID != "" {
		if err := keys.CheckModelAt(modelID, "the model server"); err != nil {
			return nil, k, usageError{err.Error()}
		}
	}
	if tokens != 0 {
		if err := keys.CheckLocalContext(cmp.Or(modelID, "on this laptop"), tokens); err != nil {
			return nil, k, usageError{err.Error()}
		}
	}
	if ms.err != nil {
		return nil, k, ms.err // models.toml would not keep where the model is
	}
	old, existed := f.Find(name)
	if existed && !replace {
		if yes, err := a.confirmReplace(old); err != nil || !yes {
			return nil, k, err
		}
	}
	p, at, forAll, err := a.localServer(ctx, ms, f, name, kind, at, all)
	if err != nil {
		return nil, k, err
	}
	o := keys.OwnProvider{Address: at}
	place := a.contextPlace(ctx, p)
	if o.Model, o.Context, err = a.localModel(ctx, p, modelID, tokens, place); err != nil {
		return nil, k, err
	}
	if err := o.Check(p.Kind); err != nil { // as models.toml takes it
		return nil, k, usageError{err.Error()}
	}
	f, k, err = a.saveLocal(name, existed, p.Kind, o)
	if err != nil {
		return nil, k, err
	}
	a.localNotes(name, o, p, forAll, place)
	if existed {
		return nil, k, nil
	}
	return f, k, nil
}

// localServer asks the model server at the addresses at, or at all, or at
// the one the student gives in a terminal, what it is: p, as the agents
// reach it, of the kind name takes there (localKind), with the addresses
// of its APIs as models.toml keeps them: where it offers them (findAPIs),
// or, as forAll, the address alone in a line that counts for all three,
// when kp could not find out. It refuses a port of the course's apps and
// a server where nothing answers.
func (a *App) localServer(ctx context.Context, ms *models, f *keys.File, name, kind string, at map[string]string, all string) (p provider.Provider, _ map[string]string, forAll string, err error) {
	if at == nil {
		address, err := a.askText("The address of the model server on this laptop. Press Enter for Ollama's, "+ollamaServer, ollamaServer, localAnswer)
		if err != nil {
			return p, nil, "", err
		}
		all = cmp.Or(address, ollamaServer)
	}
	given := at
	if all != "" {
		given = serverAPIs(all)
	}
	// the ports the sandbox opens for it (part L3), never one of the apps'
	asked, _ := provider.Local("", "", given) // the line's checked, the answer too
	if port, ok := ms.appPortOf(asked); ok {
		return p, nil, "", fmt.Errorf("the port %d %s. Let the model server listen at another port. Nothing changed", port, appPortWhy)
	}
	server := laptopServer(slices.Min(slices.Collect(maps.Values(given))))
	asking, cancel := context.WithTimeout(ctx, 10*time.Second)
	version, err := keys.AskOllama(asking, a.HTTP, server)
	cancel()
	if errors.Is(err, keys.ErrOffline) {
		who := "the model server, such as Ollama"
		if kind == ollamaKind {
			who = "Ollama"
		}
		return p, nil, "", fmt.Errorf("%v. Nothing changed", notRunning{at: shownServer(server), who: who})
	}
	old, existed := f.Find(name)
	switch {
	case kind != "":
	case existed: // as a key that replaces one: projects find it by its kind
		kind = old.Kind
	case version != "":
		kind = ollamaKind
	default:
		kind = localKindName
	}
	var missing []provider.API
	switch {
	case all == "": // each API by its address in the line
	case version != "": // Ollama's APIs where it offers them, as far as its version does
		at = a.ollamaOffers(version, serverAPIs(all))
	default:
		guesses := map[provider.API][]string{}
		for api, base := range asked.Bases {
			guesses[api] = []string{base}
		}
		there := a.findAPIs(ctx, "", guesses, func(u string) string { return u })
		switch {
		case len(there) > 0:
			at, missing = there, missingAPIs(there)
		case at != nil:
			forAll = all
		default:
			if at, err = a.askAPIs(all); err != nil {
				return p, nil, "", err
			}
		}
	}
	if err := a.localKind(ms, f, name, kind, old, existed); err != nil {
		return p, nil, "", err
	}
	if p, err = (keys.OwnProvider{Address: at}).Provider(kind); err != nil {
		return p, nil, "", usageError{err.Error()}
	}
	if version != "" {
		fmt.Fprintf(a.Out, "Ollama %s answers at %s.\n", version, shownServer(server))
	}
	a.missingNote(p, shownServer(server), missing)
	return p, at, forAll, nil
}

// localModel is the model the agents take at the model server p on this
// laptop, with the tokens a session holds: modelID, which p must list,
// else the one the student picks of its list in a terminal; tokens, else
// the student's answer to a question that names place (contextPlace).
func (a *App) localModel(ctx context.Context, p provider.Provider, modelID string, tokens int, place string) (string, int, error) {
	models, err := a.localModels(ctx, p)
	if err != nil {
		return "", 0, fmt.Errorf("%v. Nothing changed", err)
	}
	who := localName(p)
	if modelID != "" {
		if err := keys.Listed(modelID, who, models); err != nil {
			return "", 0, fmt.Errorf("%s Nothing changed", sentence(err))
		}
	} else {
		var list []choice
		for _, m := range models {
			if keys.CheckModelAt(m.ID, who) == nil { // an ID that models.toml takes
				list = append(list, choice{m.ID, m.ID})
			}
		}
		if len(list) == 0 {
			return "", 0, fmt.Errorf("%s lists no model whose ID kingo-pod takes. Nothing changed", who)
		}
		if modelID, err = a.choose("Which model should the agents take?", list); err != nil {
			return "", 0, err
		}
	}
	if tokens == 0 {
		check := func(s string) (err error) { tokens, err = localContextAnswer(modelID, s); return err }
		if _, err := a.askText(fmt.Sprintf("How many tokens may a session hold? At least %d. Set the same number in %s. Press Enter for %d", keys.MinLocalContext, place, localContext), strconv.Itoa(localContext), check); err != nil {
			return "", 0, err
		}
	}
	return modelID, tokens, nil
}

// saveLocal keeps the model on this laptop name of the kind: a key k
// without a value in keys.toml, which f is then, and o, where its model
// server is, in models.toml. It reads keys.toml again first: a key of this
// name that came or went while kp asked (existed: there was one) would
// skip the question about replacing it, or would have asked it for
// nothing.
func (a *App) saveLocal(name string, existed bool, kind string, o keys.OwnProvider) (f *keys.File, k keys.Key, err error) {
	f, checks, err := a.loadKeys()
	if err != nil {
		return nil, k, err
	}
	if err := foreignSeal(f); err != nil {
		return nil, k, err
	}
	if _, still := f.Find(name); still != existed {
		return nil, k, fmt.Errorf("your keys changed while kingo-pod asked the model server. Nothing changed. Run it again: kp keys add %q %s", name, ownArgs(o))
	}
	k = keys.Key{Name: name, Kind: kind, Added: a.Now()}
	if err := f.Put(k); err != nil {
		return nil, k, err
	}
	if err := f.Save(a.Places.KeysFile()); err != nil {
		return nil, k, err
	}
	delete(checks, k.ID())
	checks.Save(a.checksFile())
	if err := a.setProvider(k, o); err != nil {
		return nil, k, fmt.Errorf("kingo-pod saved %q, but not where its model is: %w. Add it again: kp keys add %q --replace %s", k.Name, err, k.Name, ownArgs(o))
	}
	return f, k, nil
}

// localNotes say what the agents take with the model on this laptop name
// (o, at p) and what the student sets in the model server: the context,
// which kp cannot set there (in place, for Ollama: contextPlace); for one
// of Ollama's cloud models, that it does not run here; for all, an
// address alone for a server that is not Ollama, that kp took the three
// APIs where such servers offer them.
func (a *App) localNotes(name string, o keys.OwnProvider, p provider.Provider, all, place string) {
	fmt.Fprintf(a.Out, "✓ %s: %s on this laptop, without a key.\n", name, o.Model)
	a.ownNote(keyModel{Model: o.ModelOf(), From: fromAddress, Provider: p}, p.Kind, ownFound{})
	if all != "" {
		fmt.Fprintf(a.Out, "  kingo-pod takes it that the model server offers all three APIs at %s, as Ollama, LM Studio and llama.cpp do. If it offers one at another address, or not at all, give each: --address %s.\n", all, eachAddress())
	}
	if p.Kind == ollamaKind {
		fmt.Fprintf(a.Out, "  Ollama must hold %d tokens too: set it in %s. kingo-pod cannot set it there.\n", o.Context, place)
	} else {
		fmt.Fprintf(a.Out, "  The model server must hold %d tokens too. Set it there: kingo-pod cannot.\n", o.Context)
	}
	a.cloudNote(o.Model)
}

// cloudNote says that the model id in Ollama does not run here, when it is
// one of Ollama's cloud models.
func (a *App) cloudNote(id string) {
	if cloudModel(id) {
		fmt.Fprintf(a.Out, "! %s runs at ollama.com, not on this laptop: what your agent sends goes there, through your Ollama account.\n", id)
	}
}

// mayBeLocal says whether a model on this laptop may take the name, so
// that kp keys add offers Enter alone in place of its key: not a course
// key's name, nor that of a key of a provider kp knows or of a course
// (localKind refuses them).
func (a *App) mayBeLocal(ms *models, name string, old keys.Key, existed bool) bool {
	_, known := provider.Builtin(old.Kind)
	return !a.isCourseKey(name) && !(existed && (known || namedAfterCourse(old, ms.courses()) != ""))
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

// localAnswer checks an answer to the question about the address: one on
// this laptop (provider.CheckLocalBase), or nothing for Ollama's.
func localAnswer(s string) error {
	if s = strings.TrimSpace(s); s == "" {
		return nil
	}
	return provider.CheckLocalBase(s)
}

// localContextAnswer reads an answer to the question about the tokens a
// session with the model id holds: nothing for localContext.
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
// offers, when it is not Ollama, whose APIs kp knows, and did not answer
// kp's own question (findAPIs): each where Ollama,
// LM Studio and llama.cpp offer it (serverAPIs).
func (a *App) askAPIs(address string) (map[string]string, error) {
	offered := serverAPIs(address)
	at := map[string]string{}
	for _, api := range provider.APIs {
		yes, err := a.confirmAsked(fmt.Sprintf("Does the model server offer %s, for %s?", api.Title(), agentShortcut(api)),
			fmt.Sprintf("Then the requests of %s go to %s%s.", agentShortcut(api), provider.CleanBase(api, offered[string(api)]), api.Path()))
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
func (a *App) localModels(ctx context.Context, p provider.Provider) ([]keys.ModelAt, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	models, err := keys.CheckModels(ctx, a.HTTP, p.ModelsURL(), "", true)
	at := shownServer(p.ModelsURL())
	switch {
	case errors.Is(err, keys.ErrOffline):
		return nil, notRunning{at: at, who: localName(p)}
	case err != nil:
		return nil, fmt.Errorf("%s answers at %s, but with no list of models (%v)", localName(p), at, err)
	case len(models) == 0 && p.Kind == ollamaKind:
		return nil, errors.New("Ollama has no model yet. Load one with ollama pull <model>, then try again")
	case len(models) == 0:
		return nil, fmt.Errorf("the model server at %s lists no model yet. Load one there, then try again", at)
	}
	return models, nil
}

// checkLocal says whether the model server on this laptop of km, the model
// of a key without a value, answers and lists its model; else why not, in
// a sentence (localModels). kp keys check asks it, and the start (part
// L3).
func (a *App) checkLocal(ctx context.Context, km keyModel) error {
	models, err := a.localModels(ctx, km.Provider)
	if err != nil {
		return err
	}
	return keys.Listed(km.ID, localName(km.Provider), models)
}

// appPortWhy is why kp refuses a model server at a port of the apps.
const appPortWhy = "is one of the course's apps (n8n, Langflow and others), and kingo-pod never opens those to the agents"

// appPortOf is the first port of the model server p on this laptop where
// the apps of a course on this laptop answer (appPorts); the sandbox
// would open that app to the agent.
func (m *models) appPortOf(p provider.Provider) (int, bool) {
	taken := appPorts(m.courses())
	ports := p.Ports()
	if i := slices.IndexFunc(ports, func(n int) bool { return slices.Contains(taken, n) }); i >= 0 {
		return ports[i], true
	}
	return 0, false
}

// localAtStart checks km, the model on this laptop of the key named name
// that the agent takes, before the agent starts, and before the course's apps do (part
// L3), in a few seconds, as checkAtStart asks a provider elsewhere: none
// of its ports is an app's, which a course installed since kp keys add may
// have; its server lists the model (checkLocal); and something answers at
// the address of the agent's API, which may be another server's.
func (a *App) localAtStart(ctx context.Context, ms *models, name string, km keyModel, agent string) error {
	if port, ok := ms.appPortOf(km.Provider); ok {
		return fmt.Errorf("your model %q has the port %d on this laptop, which %s. Let the model server listen at another port, then: kp keys add %q --replace", name, port, appPortWhy, name)
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := a.checkLocal(ctx, km); err != nil {
		return err
	}
	api := km.Provider.APIFor(agent)
	if api == "" {
		return nil // Build says what the server does not offer
	}
	base := km.Provider.Base(api)
	port, listed := laptopPort(base), laptopPort(km.Provider.ModelsURL())
	if port == listed {
		return nil
	}
	c, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		return notRunning{at: shownServer(base), who: localName(km.Provider)}
	}
	return c.Close()
}

// lostLocal says that models.toml no longer says where the model of k,
// a key without a value, is (fromLost): an older kp writes the file
// without [local].
func lostLocal(k keys.Key) string {
	return fmt.Sprintf("kingo-pod no longer knows where the model of %q is on this laptop (an older kingo-pod may have rewritten models.toml). Add it again: kp keys add %q --replace", k.Name, k.Name)
}

// localName is how kp names the model server p on this laptop in a
// sentence: Ollama, or the model server.
func localName(p provider.Provider) string {
	if p.Kind == ollamaKind {
		return "Ollama"
	}
	return "the model server"
}

// contextPlace is where the student sets the context in the model server
// p. Ollama's app has it in its Settings, on a Mac and in Windows. Under
// Linux, and so in Ubuntu on Windows, Ollama has no app: its service takes
// OLLAMA_CONTEXT_LENGTH (the guide for students has the line). But Ubuntu
// reaches the app in Windows at localhost too, when WSL mirrors Windows'
// network (networkingMode=mirrored in .wslconfig). Then no program of
// Ubuntu listens at Ollama's port, and the app in Windows answers there.
// kp asks after Ollama answered at that port (localServer).
func (a *App) contextPlace(ctx context.Context, p provider.Provider) string {
	switch {
	case p.Kind != ollamaKind:
		return "the model server"
	case a.GOOS == "darwin":
		return "Ollama's Settings (Context length)"
	case a.WSL && !a.listens(laptopPort(p.ModelsURL())) && a.mirrored(ctx):
		return "the Settings of Ollama's app in Windows (Context length)"
	}
	return "Ollama's setting OLLAMA_CONTEXT_LENGTH"
}

// mirrored says whether WSL mirrors Windows' network, within 3 s: wslinfo
// --networking-mode prints mirrored then, else nat, and wsl1 under WSL 1
// (WSL's source, src/linux/init/wslinfo.cpp). An older WSL has neither
// the mode nor wslinfo.
func (a *App) mirrored(ctx context.Context) bool {
	if a.Output == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	out, err := a.Output(ctx, "wslinfo", "--networking-mode")
	return err == nil && strings.TrimSpace(string(out)) == "mirrored"
}

// listens says whether a program of this Linux listens at the TCP port,
// by the kernel's tables of sockets (tcp and tcp6 in a.ProcNet; man 5
// proc): a line whose local address ends in the port, in four hex digits
// (:2CAA for 11434), and whose state is 0A (LISTEN). It says yes when it
// cannot tell, without a port or with neither table: Ollama runs in
// Ubuntu then, as the guide has it.
func (a *App) listens(port string) bool {
	n, err := strconv.ParseUint(port, 10, 16)
	if a.ProcNet == "" || err != nil {
		return true
	}
	want := fmt.Sprintf(":%04X", n)
	read := false
	for _, table := range []string{"tcp", "tcp6"} {
		data, err := os.ReadFile(filepath.Join(a.ProcNet, table))
		if err != nil {
			continue
		}
		read = true
		for line := range strings.Lines(string(data)) {
			if f := strings.Fields(line); len(f) >= 4 && f[3] == "0A" && strings.HasSuffix(f[1], want) {
				return true
			}
		}
	}
	return !read
}

// laptopPort is the port of address, an address on this laptop.
func laptopPort(address string) string {
	u, _ := url.Parse(address)
	return u.Port()
}

// laptopServer is the server of address, an address on this laptop, as
// the agents reach it: http://127.0.0.1:11434 (provider.Local).
func laptopServer(address string) string { return "http://127.0.0.1:" + laptopPort(address) }

// shownServer is the server of address, an address on this laptop, as the
// student knows it: http://localhost:11434.
func shownServer(address string) string { return "http://localhost:" + laptopPort(address) }

// cloudModel reports whether id is one of Ollama's cloud models, which
// run at ollama.com: gpt-oss:120b-cloud, glm-4.6:cloud.
func cloudModel(id string) bool {
	return strings.HasSuffix(id, "-cloud") || strings.HasSuffix(id, ":cloud")
}
