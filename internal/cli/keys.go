package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// keysCmd is `kingo keys`: the list is the menu; direct forms serve
// workbooks and scripts (Skizze, Runde 29).
func (a *App) keysCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:         "keys",
		Short:       "your keys: add, replace, remove, check",
		Annotations: map[string]string{levelKey: Student},
		Args:        cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return a.keysMenu(c.Context())
		},
	}
	var replace bool
	var kind, model string
	var tokens int
	var addresses []string
	add := &cobra.Command{
		Use:   "add <name>",
		Short: "add a key; kingo-pod asks you to paste it",
		Long: "Adds a key under a short name. kingo-pod asks you to paste it.\n" +
			"From a pipe, it reads one line.\n" +
			"kingo-pod knows keys of OpenRouter and Anthropic by their beginning.\n" +
			"For any other key, it asks what the key is for.\n" +
			"With an OpenRouter key, the agents take kingo-pod's model, " + keys.KingoModelName + ",\n" +
			"unless you choose another with --model.\n" +
			"For the key of another provider, give the address of its API, as its\n" +
			"docs say: --address https://api.example.com/v1. kingo-pod then asks\n" +
			"the provider for its models and finds out which agents can use it.\n" +
			"What it does not find, give yourself: the model with --model, the\n" +
			"tokens it holds with --context, and where each API is with\n" +
			"--address anthropic=<url> for kpc, openai-chat=<url> for kpo and kpp,\n" +
			"openai-responses=<url> for kpx.\n" +
			"For a model on this laptop, such as in Ollama, press Enter in place of\n" +
			"a key, or give its address: --address " + ollamaServer + ".",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return a.keysAdd(c.Context(), args[0], kind, model, tokens, addresses, replace)
		},
	}
	add.Flags().BoolVar(&replace, "replace", false, "replace a key of this name without asking")
	add.Flags().StringVar(&kind, "kind", "", "what the key is for, such as naver, if kingo-pod asks")
	add.Flags().StringVar(&model, "model", "", "the model's `ID`: an OpenRouter key's, or at --address")
	add.Flags().IntVar(&tokens, "context", 0, contextUsage)
	add.Flags().StringArrayVar(&addresses, "address", nil, "an API of its provider: `API=url`, or a url for all")
	chooseModel := &cobra.Command{
		Use:   "model <name> [<ID>|default]",
		Short: "show or choose the model the agents take with a key",
		Long: "Shows or chooses the model the agents take with a key.\n" +
			"For an OpenRouter key, copy the model's ID from openrouter.ai/models,\n" +
			"such as anthropic/claude-sonnet-5.5, or give a preset of the key's\n" +
			"account there, such as @preset/my-class.\n" +
			"default goes back to kingo-pod's model, " + keys.KingoModelName + ".\n" +
			"For a key at an address you gave, and for a model on this laptop,\n" +
			"kingo-pod shows the models that are there now.\n" +
			"The key of a course takes the course's model.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(c *cobra.Command, args []string) error {
			id := ""
			if len(args) == 2 {
				id = args[1]
			}
			return a.keysModel(c.Context(), args[0], id, tokens)
		},
	}
	chooseModel.Flags().IntVar(&tokens, "context", 0, contextUsage)
	check := &cobra.Command{
		Use:   "check [<name>]",
		Short: "ask the provider whether a key works and what it may still spend",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			name := ""
			if len(args) == 1 {
				name = args[0]
			}
			return a.keysCheck(c.Context(), name)
		},
	}
	var yes bool
	remove := &cobra.Command{
		Use:   "remove <name>",
		Short: "remove a key",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return a.keysRemove(args[0], yes)
		},
	}
	remove.Flags().BoolVar(&yes, "yes", false, "remove without asking")
	get := &cobra.Command{
		Use:    "get <name>",
		Short:  "print a key, for the sandbox (nono) only",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return a.keysGet(args[0])
		},
	}
	cmd.AddCommand(add, chooseModel, check, remove, get)
	return cmd
}

// rejected says that who, the provider of k, does not accept k any more.
func rejected(k keys.Key, who string) string {
	return fmt.Sprintf("%s does not accept your key %q any more. Replace it: kp keys add %q --replace", who, k.Name, k.Name)
}

// errUnchecked: kingo knows no way to ask the provider about a key of
// this kind; it keeps the key as the student gave it.
var errUnchecked = errors.New("kingo-pod cannot check keys of this kind")

func (a *App) loadKeys() (*keys.File, keys.Checks, error) {
	f, err := keys.Load(a.Places.KeysFile())
	if err != nil {
		return nil, nil, err
	}
	return f, keys.LoadChecks(a.checksFile()), nil
}

func (a *App) checksFile() string { return filepath.Join(a.Places.State, "checks.toml") }

// checkKey asks p, the provider of k (models.providerOf), about k and
// remembers what it said: OpenRouter also says the credit, Anthropic only
// whether it takes the key, a provider that a course or a student names
// that too, and with listed the models it lists (part D). Without a way
// to ask (p.Check), or when its answer does not tell, kp checks nothing
// (errUnchecked).
func (a *App) checkKey(ctx context.Context, f *keys.File, k keys.Key, p provider.Provider, checks keys.Checks, wait time.Duration, listed *[]keys.ModelAt) (keys.Credit, error) {
	var credit keys.Credit
	if p.Check == 0 { // also a model on this laptop, which checkLocal asks
		return credit, errUnchecked
	}
	value, err := a.keyValue(ctx, f, k) // Touch ID, if it guards the key: before the clock runs
	if err != nil {
		return credit, err
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	switch p.Check {
	case provider.CreditCheck:
		credit, err = keys.CheckOpenRouter(ctx, a.HTTP, a.OpenRouterURL, value)
	case provider.AnthropicCheck:
		err = keys.CheckAnthropic(ctx, a.HTTP, a.AnthropicURL, value)
	case provider.ModelsCheck:
		var models []keys.ModelAt
		if models, err = keys.CheckModels(ctx, a.HTTP, a.providerURL(p.ModelsURL()), value, listed != nil); errors.Is(err, keys.ErrNoList) {
			err = errUnchecked
		}
		if listed != nil {
			*listed = models
		}
	}
	switch {
	case err == nil:
		checks[k.ID()] = keys.Check{Checked: a.Now(), Credit: credit}
	case errors.Is(err, keys.ErrRejected):
		checks[k.ID()] = keys.Check{Checked: a.Now(), Rejected: true}
	case errors.Is(err, errUnchecked): // an earlier answer no longer counts
		delete(checks, k.ID())
	}
	return credit, err
}

// providerURL is u, an address of a provider that a course or a student
// names; in a test, a server on this laptop in its place
// (KINGO_PROVIDER_URL=http://127.0.0.1:…, as testURL takes it), asked
// with the provider's server and path: http://127.0.0.1:…/api.kt.example.com/v1/models.
func (a *App) providerURL(u string) string {
	v := a.Getenv("KINGO_PROVIDER_URL")
	pu, err := url.Parse(u)
	if !onThisLaptop(v, false) || err != nil || provider.OnLaptop(u) { // a model server here is asked itself
		return u
	}
	return strings.TrimRight(v, "/") + "/" + pu.Host + pu.Path
}

// keysAdd adds the key name: of the kind given (--kind), else of the kind
// its beginning says, else the student's answer. An OpenRouter key may
// take a model (modelID, tokens: --model, --context). A key of one's own
// at a provider the student names takes the addresses of its APIs
// (addresses: --address), with the model there and its context, which
// models.toml keeps beside it (plan "Anbieter mit Adresse", part D).
func (a *App) keysAdd(ctx context.Context, name, kind, modelID string, tokens int, addresses []string, replace bool) error {
	return a.newKey(ctx, name, kind, modelID, tokens, addresses, replace, a.offerProjects)
}

// newKey is keysAdd, which at its end calls added with the keys and the new
// key among them, unless it replaced one. It changes no project itself, so
// an agent's start may call it, which holds the list of the projects
// (keyAtStart).
func (a *App) newKey(ctx context.Context, name, kind, modelID string, tokens int, addresses []string, replace bool, added func(*keys.File, keys.Key)) error {
	if err := keys.CheckName(name); err != nil {
		return usageError{err.Error()}
	}
	if kind != "" {
		if err := keys.CheckKind(kind); err != nil {
			return usageError{err.Error()}
		}
	}
	at, all, local, err := ownAddresses(addresses)
	if err != nil {
		return usageError{err.Error()}
	}
	if at == nil {
		if modelID != "" {
			if err := keys.CheckModel(modelID); err != nil {
				return usageError{err.Error()}
			}
		}
		if err := checkTokens(tokens, modelID, "kp keys add <name> --model <ID> --context <tokens>"); err != nil {
			return err
		}
	}
	f, checks, err := a.loadKeys()
	if err != nil {
		return err
	}
	if err := foreignSeal(f); err != nil {
		return err
	}
	old, existed := f.Find(name)
	if at := old.Search(); at != "" { // the search looks at it, no provider
		if kind != "" || modelID != "" || tokens != 0 || len(addresses) > 0 {
			return usageError{fmt.Sprintf("your key %q is for %s. To replace it: kp keys add %q --replace", old.Name, keys.KindName(old.Kind), old.Name)}
		}
		if !replace {
			if yes, err := a.confirmReplace(old); err != nil || !yes {
				return err
			}
		}
		_, err := a.newSearchKey(ctx, f, old, true)
		return err
	}
	ms, _ := a.loadModels(nil, nil) // what a broken models.toml stops, ownKind and addLocal say
	if local {
		return a.addLocal(ctx, ms, f, name, kind, modelID, tokens, at, all, replace, added)
	}
	there := "" // the model at the address, not one at OpenRouter
	if at != nil {
		if kind, err = a.ownKind(ms, f, name, kind, old, existed, at); err != nil {
			return err
		}
		if there, modelID = modelID, ""; there != "" {
			if err := keys.CheckModelAt(there, kind); err != nil {
				return usageError{err.Error()}
			}
		}
		if tokens != 0 {
			if err := keys.CheckContext(cmp.Or(there, "at "+kind), tokens); err != nil {
				return usageError{err.Error()}
			}
		}
	}
	if err := a.courseKeyKind(f, name, kind); err != nil {
		return err
	}
	// What can be refused without the network comes before the model's
	// lookup, and the lookup before the key is pasted: nobody pastes a key
	// for a model kp then refuses (code review of 7q). A model belongs
	// only to an OpenRouter key, or to a provider at an address: with
	// --model, a pasted key of another kind is refused right after the
	// paste, without a question about its kind (final code review of 7q).
	switch {
	case modelID == "":
	case kind != "" && kind != "openrouter" || existed && old.Kind != "openrouter":
		return usageError{"--model is for an OpenRouter key, or, with --address, for the key of a provider whose address you give: the agents take its model"}
	case a.isCourseKey(name):
		return courseKeyError(name, ms.courseKey(name, nil))
	default:
		kind = "openrouter"
	}
	if existed && !replace {
		if yes, err := a.confirmReplace(old); err != nil || !yes {
			return err
		}
	}
	if existed && old.Keyless() && at == nil && modelID == "" { // a model on this laptop takes no key: its questions again
		if !a.interactive() {
			args := localLine
			if o, ok := ms.own[old.ID()]; ok {
				args = strings.TrimSpace(ownArgs(o))
			}
			return fmt.Errorf("your key %q is a model on this laptop, which takes no key. To replace it, give its address: kp keys add %q --replace %s", old.Name, old.Name, args)
		}
		return a.addLocal(ctx, ms, f, name, kind, "", 0, nil, "", true, added)
	}
	var model keys.Model
	if modelID != "" && !keys.IsPreset(modelID) { // a preset needs the key first
		if model, err = a.lookUpForKey(ctx, modelID, tokens); err != nil {
			return err
		}
		// the keys as they are after the lookup; a key of this name that
		// came or went meanwhile would skip the question above or ask it
		// for nothing
		if f, checks, err = a.loadKeys(); err != nil {
			return err
		}
		var still bool
		if old, still = f.Find(name); still != existed {
			return fmt.Errorf("your keys changed while kingo-pod asked OpenRouter. Nothing changed. Run it again: kp keys add %q --model %s%s", name, modelID, contextArg(tokens))
		}
	}
	stopDisk := func() {}
	if a.interactive() {
		// the disk's check while the student pastes the key (saveKey waits
		// for its answer)
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		stopDisk = cancel
		go a.disk(ctx)
	}
	// Enter alone: a model on this laptop, which takes no key (part L2)
	enter := at == nil && modelID == "" && a.mayBeLocal(ms, name, old, existed)
	prompt := "Paste your key, then press Enter. The key stays hidden on the screen."
	if enter {
		prompt += " For a model on this laptop, such as in Ollama, press Enter alone."
	}
	value, err := a.askSecret(prompt)
	if err != nil {
		return err
	}
	value = strings.TrimSpace(value)
	switch {
	case value == "" && enter && a.interactive():
		stopDisk() // a model on this laptop keeps no secret
		return a.addLocal(ctx, ms, f, name, kind, "", 0, nil, "", true, added)
	case value == "" && enter:
		return fmt.Errorf("you gave no key. Nothing changed. For a model on this laptop, give its address in place of a key: kp keys add %q %s", name, localLine)
	case value == "":
		return errors.New("you gave no key. Nothing changed")
	}
	if err := keys.CheckValue(value); err != nil {
		return fmt.Errorf("%w. Nothing changed", err)
	}
	if seen, _ := keys.KindOf(value); kind == "" && existed && seen == "" {
		kind = old.Kind // a new key of the kind it replaces, as its beginning tells none
	}
	if kind, err = a.keyKind(name, value, kind); err != nil {
		return err
	}
	if err := a.courseKeyKind(f, name, kind); err != nil {
		return err
	}
	if existed && old.Kind != kind {
		var other string
		if kind == "openrouter" {
			other = a.keyNameFor(f)
		} else {
			other = newKeyName(f, kind)
		}
		return fmt.Errorf("your key %q is for %s, and this one is for %s. Nothing changed. Give the new key a name of its own: %s",
			old.Name, keys.KindName(old.Kind), keys.KindName(kind), addKey(other))
	}
	k := keys.Key{Name: name, Kind: kind, Value: value, Added: a.Now()}
	var own *ownFound
	switch {
	case at != nil:
		// without an address, the new key would go to the provider that
		// the key of this name had before
		if own, err = a.ownProvider(ctx, k, at, all, there, tokens); err == nil && own == nil {
			err = fmt.Errorf("kingo-pod knows no address for the key %q. Nothing changed", name)
		}
	case keys.IsPreset(modelID):
		model, err = a.lookUpPreset(ctx, value, modelID, tokens, notAccepted(provider.OpenRouter.Name))
	case !existed && a.interactive():
		own, err = a.askProvider(ctx, ms, k)
	}
	if err != nil {
		return err
	}
	if f, checks, err = a.keysAgain(name, existed); err != nil {
		return err
	}
	if err := a.saveKey(ctx, ms, f, checks, k, existed, own); err != nil {
		return err
	}
	switch {
	case own != nil:
		km := ms.of(k, nil)
		a.ownNote(km, kind, *own)
		if own.asked {
			a.tryTools(ctx, value, km.Provider, km.ID)
		}
	case modelID != "":
		if err := a.changeModel(k.ID(), model); err != nil {
			return fmt.Errorf("kingo-pod saved your key %q, but not its model: %w. Choose it again: kp keys model %q %s%s", k.Name, err, k.Name, modelID, contextArg(tokens))
		}
		fmt.Fprintf(a.Out, "  With it, the agents take the model %s, in every project.\n", keyModel{Model: model, From: fromChoice})
		a.compactNote(tokens)
		a.retentionNote(ctx, model)
	case existed: // a key that replaces one keeps its model, and its provider
		km := ms.of(k, nil)
		if km.From == fromChoice && km.Answered != "" {
			// but not the model that a preset took with the key that is gone,
			// also when kp cannot try the preset now; tryKeysPreset writes
			// down what it takes with this key
			a.keepTook(k, km.ID, "")
			km.Answered = ""
			ms.chosen[k.ID()] = km.Model
		}
		if km.From == fromChoice || km.From == fromAddress {
			fmt.Fprintf(a.Out, "  It keeps its model, %s.\n", km.which())
		}
	}
	if !existed { // after its model: the agents' menu names it
		added(f, k)
	}
	if _, checked := checks[k.ID()]; checked && modelID == "" { // OpenRouter answered just now
		a.tryKeysPreset(ctx, f, k, ms.of(k, nil))
	}
	return nil
}

// keysAgain are the keys as they are now, to save the key name among them:
// another terminal may have added one while kp asked the student or a
// server, which the keys read before would lose. An error when the key name
// itself came or went meanwhile (existed: there was one).
func (a *App) keysAgain(name string, existed bool) (*keys.File, keys.Checks, error) {
	f, checks, err := a.loadKeys()
	if err != nil {
		return nil, nil, err
	}
	if _, still := f.Find(name); still != existed {
		return nil, nil, fmt.Errorf("your keys changed while kingo-pod asked. Nothing changed. Run it again, for the key %q", name)
	}
	return f, checks, nil
}

// keepKey saves k among the keys as they are now (keysAgain), which it
// returns; what a check found of a key of this name before goes.
func (a *App) keepKey(k keys.Key, existed bool) (*keys.File, error) {
	f, checks, err := a.keysAgain(k.Name, existed)
	if err != nil {
		return nil, err
	}
	if err := foreignSeal(f); err != nil {
		return nil, err
	}
	if err := f.Put(k); err != nil {
		return nil, err
	}
	if err := f.Save(a.Places.KeysFile()); err != nil {
		return nil, err
	}
	delete(checks, k.ID())
	checks.Save(a.checksFile())
	return f, nil
}

// confirmReplace asks whether the key old may be replaced; without a
// terminal, it may not. false: nothing changes, which it said.
func (a *App) confirmReplace(old keys.Key) (bool, error) {
	if !a.interactive() {
		return false, fmt.Errorf("you already have a key named %q. To replace it, run: kp keys add %q --replace", old.Name, old.Name)
	}
	yes, err := a.confirm(fmt.Sprintf("Replace your key %q (%s)?", old.Name, old.Masked()))
	if err == nil && !yes {
		fmt.Fprintln(a.Out, "Nothing changed.")
	}
	return yes, err
}

// courseKeyKind refuses a key of another kind under a course key's name:
// a course key is the OpenRouter key of the course, and takes its model.
// An older key of that kind under such a name keeps it, and can be
// replaced.
func (a *App) courseKeyKind(f *keys.File, name, kind string) error {
	if kind == "" || kind == "openrouter" || !a.isCourseKey(name) {
		return nil
	}
	if old, existed := f.Find(name); existed && old.Kind == kind {
		return nil
	}
	return fmt.Errorf("the name %q is for the OpenRouter key of your course, and this key is for %s. Nothing changed. Give it a name of its own: %s",
		name, keys.KindName(kind), addKey(newKeyName(f, kind)))
}

// keyKind is what a key is for: what the student said (--kind), else what
// its beginning says, else what the student answers.
func (a *App) keyKind(name, value, given string) (string, error) {
	seen, err := keys.KindOf(value)
	switch {
	case err != nil:
		return "", fmt.Errorf("%w. Nothing changed", err)
	case given != "" && seen != "" && given != seen:
		return "", fmt.Errorf("this looks like a key for %s, not for %s. Nothing changed", keys.KindName(seen), keys.KindName(given))
	case given != "":
		return given, nil
	case seen != "":
		return seen, nil
	case !a.interactive():
		return "", fmt.Errorf("kingo-pod cannot tell what this key is for. Say it: kp keys add %q --kind <what>, for example --kind naver", name)
	}
	return a.askText("What is the key for? Type one word, for example naver or openai.", "", keys.CheckKind)
}

// saveKey checks a key with its provider (ms: where it goes), where kingo
// can, and keeps it; a key the provider does not accept is not kept. For
// a key of one's own at a provider the student names (own), it says when
// the provider's list lacks the model, and models.toml keeps own beside
// the key; a new key without one takes nothing there of a key of its name
// before.
func (a *App) saveKey(ctx context.Context, ms *models, f *keys.File, checks keys.Checks, k keys.Key, existed bool, own *ownFound) error {
	if err := foreignSeal(f); err != nil { // every save of a key comes here, keepKey, keysRemove or touchID
		return err
	}
	if err := f.Accepts(k); err != nil {
		return err
	}
	if own != nil { // where it goes from now on, also for its check
		if ms.own == nil {
			ms.own = keys.OwnProviders{}
		}
		ms.own[k.ID()] = own.OwnProvider
	}
	to, who := ms.providerOf(k, nil), ms.kindName(k, nil) // "KT" for the provider a course names
	// the disk's check next to the key's, which may take seconds
	// (PowerShell under WSL), so the student waits once
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	disk := make(chan diskState, 1)
	go func() { disk <- a.disk(ctx) }()
	delete(checks, k.ID()) // what was found of a key of this name before
	var credit keys.Credit
	var cerr error
	var listed []keys.ModelAt
	switch {
	case own != nil && own.list.models != nil: // ownProvider read the list with this key
		listed, checks[k.ID()] = own.list.models, keys.Check{Checked: a.Now()}
	case own != nil && own.list.offline != nil: // nor would it answer now
		cerr = own.list.offline
	default:
		credit, cerr = a.checkKey(ctx, f, k, to, checks, 10*time.Second, &listed)
	}
	if errors.Is(cerr, keys.ErrRejected) {
		return notAccepted(who)
	}
	if err := f.Put(k); err != nil {
		return err
	}
	if err := f.Save(a.Places.KeysFile()); err != nil {
		return err
	}
	checks.Save(a.checksFile())
	switch {
	case own != nil:
		if err := a.setProvider(k, own.OwnProvider); err != nil {
			return fmt.Errorf("kingo-pod saved your key %q, but not where it goes: %w. Add it again: kp keys add %q --replace %s", k.Name, err, k.Name, ownArgs(own.OwnProvider))
		}
	case !existed:
		a.forgetModel(k)
		delete(ms.chosen, k.ID()) // or tryKeysPreset would try it, and write it down again
	}
	fmt.Fprintf(a.Out, "✓ kingo-pod saved your %s key %q (%s).\n", who, k.Name, keys.Mask(k.Value))
	switch {
	case cerr == nil && credit.Known:
		fmt.Fprintf(a.Out, "  It has %s.\n", credit)
	case cerr == nil:
		fmt.Fprintf(a.Out, "  %s accepts it.\n", who)
	case errors.Is(cerr, errUnchecked):
		fmt.Fprintf(a.Out, "  kingo-pod cannot ask %s whether the key works. It keeps the key as you gave it.\n", who)
	case errors.Is(cerr, keys.ErrOffline) && own != nil: // a server's name typed wrong shows here
		fmt.Fprintf(a.Out, "! kingo-pod could not reach %s at %s. If the address is right, it checks the key at your next start.\n", who, andList(to.Hosts()))
	case errors.Is(cerr, keys.ErrOffline):
		fmt.Fprintf(a.Out, "! kingo-pod could not reach %s. It checks the key at your next start.\n", who)
	case errors.Is(cerr, keys.ErrWorkspace):
		fmt.Fprintf(a.Out, "! %v.\n", cerr)
	default:
		fmt.Fprintf(a.Out, "! kingo-pod could not check the key. The error was: %v.\n", cerr)
	}
	if own != nil {
		if err := keys.Listed(own.Model, who, listed); err != nil {
			fmt.Fprintf(a.Out, "! %s kingo-pod keeps the model as you gave it. To change it: kp keys model %q\n", sentence(err), k.Name)
		}
	}
	if k.Kind == "anthropic" {
		// Frank, 30 Nov: "ja". Unlike the course's OpenRouter keys, which
		// require zero data retention: Anthropic deletes API inputs and
		// outputs within 30 days (privacy.claude.com, article 7996866,
		// "Standard Retention Timeframe"); zero retention only by contract.
		fmt.Fprintln(a.Out, "  Anthropic keeps what your agent sends with this key for up to 30 days.")
	}
	a.diskNote(<-disk)
	return nil
}

// keepKeys says that kp gave a new key to no project.
const keepKeys = "  Your projects keep their keys. To give a project this key, run: kp projects"

// offerProjects lets the student tick the projects that use k, a new key
// in f. With k alone, the agents of every project take it without a
// question (agentKey). Else kp asks from the first key of a kind on, as a
// project with another key keeps its agents' kind (giveKey) and would
// never use k (Frank, 13 Dec 2026: "ja, anpassen").
func (a *App) offerProjects(f *keys.File, k keys.Key) {
	l, err := a.loadProjects()
	if len(f.ForModels()) < 2 || err != nil || len(l.Projects) == 0 {
		return
	}
	if !a.interactive() {
		fmt.Fprintln(a.Out, keepKeys)
		return
	}
	switch err := a.giveProjects(l, f, k); {
	case errors.Is(err, errAborted):
		fmt.Fprintln(a.Out, keepKeys)
	case err != nil:
		fmt.Fprintf(a.Err, "! kingo-pod gave the key to no project: %v. To give a project this key, run: kp projects\n", err)
	}
}

// giveProjects asks which projects of l use k, one of f's keys. A ticked
// project whose agents can take k and a key of another kind now gets the
// question of Choose its keys: which kind they take (chooseAgents).
func (a *App) giveProjects(l *project.List, f *keys.File, k keys.Key) error {
	var list []choice
	width := nameWidth(l)
	for _, p := range l.Projects {
		list = append(list, choice{a.projectLabel(width, &p), p.ID})
	}
	picked, err := a.chooseSome(fmt.Sprintf("Which projects should use %q?", k.Name), list, nil)
	if err != nil || len(picked) == 0 {
		return err
	}
	ms, _ := a.loadModels(l, nil)
	note := "" // the first one: it names the key, not the project
	for _, id := range picked {
		p := l.ByID(id)
		note = cmp.Or(note, ms.presetNote(p, k))
		if both := ms.giveKey(f, p, k); both != nil {
			if err := a.chooseAgents(ms, f, p, both); err != nil {
				return err
			}
		}
	}
	if err := a.saveProjects(l); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ %d of your projects use %q now.\n", len(picked), k.Name)
	fmt.Fprint(a.Out, note)
	return nil
}

func (a *App) keysCheck(ctx context.Context, name string) error {
	f, checks, err := a.loadKeys()
	if err != nil {
		return err
	}
	list := f.Keys
	if name != "" {
		k, ok := f.Find(name)
		if !ok {
			return a.noKey(f, name)
		}
		list = []keys.Key{k}
	}
	if len(list) == 0 {
		fmt.Fprintln(a.Out, a.noKeysYet(f))
		return nil
	}
	failed := false
	ms, _ := a.loadModels(nil, nil) // the provider a course or the student names
	for _, k := range list {
		if k.Keyless() {
			failed = !a.checkLocalKey(ctx, ms, k) || failed
			continue
		}
		if k.Search() != "" {
			failed = !a.checkSearchKey(ctx, f, k) || failed
			continue
		}
		who := ms.kindName(k, nil)
		var listed []keys.ModelAt
		credit, err := a.checkKey(ctx, f, k, ms.providerOf(k, nil), checks, 10*time.Second, &listed)
		switch {
		case err == nil && !credit.Known:
			fmt.Fprintf(a.Out, "✓ %s accepts your key %q.\n", who, k.Name)
			if gone := modelGone(k, ms.of(k, nil), listed); gone != "" { // a list may leave out what the provider serves
				fmt.Fprintf(a.Out, "! %s\n", gone)
			}
		case err == nil && credit.Low():
			fmt.Fprintf(a.Out, "! Your key %q has only %s.\n", k.Name, credit)
		case err == nil:
			fmt.Fprintf(a.Out, "✓ Your key %q has %s.\n", k.Name, credit)
		case errors.Is(err, errUnchecked):
			fmt.Fprintf(a.Out, "· kingo-pod cannot ask %s whether your key %q works.\n", who, k.Name)
		case errors.Is(err, keys.ErrRejected):
			failed = true
			fmt.Fprintf(a.Out, "✗ %s does not accept your key %q. Replace it: kp keys add %q --replace\n", who, k.Name, k.Name)
		case errors.Is(err, keys.ErrOffline):
			fmt.Fprintf(a.Out, "! kingo-pod got no answer from %s about your key %q. Is this laptop online?\n", who, k.Name)
		case errors.Is(err, keys.ErrWorkspace):
			failed = true
			fmt.Fprintf(a.Out, "✗ kingo-pod found a problem with your key %q. %v.\n", k.Name, err)
		default:
			failed = true
			fmt.Fprintf(a.Out, "✗ kingo-pod could not check your key %q. The error was: %v.\n", k.Name, err)
		}
	}
	checks.Save(a.checksFile())
	if failed {
		return errors.New("a key does not work")
	}
	return nil
}

// checkLocalKey says whether the model on this laptop k answers there and
// has its model (localCheck); false when it does not work.
func (a *App) checkLocalKey(ctx context.Context, ms *models, k keys.Key) bool {
	km := ms.of(k, nil)
	switch km.From {
	case fromBroken:
		fmt.Fprintf(a.Out, "✗ %v.\n", ms.err)
		return false
	case fromLost:
		fmt.Fprintf(a.Out, "✗ %s\n", lostLocal(k))
		return false
	}
	f := a.localCheck(ctx, k.Name, km)
	fmt.Fprintf(a.Out, "%s %s\n", f.sign, sentence(errors.New(f.text)))
	return f.sign != bad
}

// localCheck asks the model server of km, the model on this laptop of
// the key named name, now (checkLocal): good when it answers and has the
// model; warn when nothing answers, which is no failure, as no answer from
// a provider elsewhere: the student may start the server later; else bad.
// kp keys check says it, and kp doctor.
func (a *App) localCheck(ctx context.Context, name string, km keyModel) finding {
	var off notRunning
	switch err := a.checkLocal(ctx, km); {
	case err == nil:
		return finding{good, fmt.Sprintf("Your model %q on this laptop: %s answers and has %s", name, localName(km.Provider), km.ID)}
	case errors.As(err, &off):
		return finding{warn, fmt.Sprintf("Your model %q on this laptop: %v", name, err)}
	default:
		return finding{bad, fmt.Sprintf("Your model %q on this laptop: %v", name, err)}
	}
}

func (a *App) keysRemove(name string, yes bool) error {
	f, checks, err := a.loadKeys()
	if err != nil {
		return err
	}
	k, ok := f.Find(name)
	if !ok {
		return a.noKey(f, name)
	}
	if !yes {
		if !a.interactive() {
			return fmt.Errorf("kingo-pod asks before it removes a key. To remove %q without the question, run: kp keys remove %q --yes", k.Name, k.Name)
		}
		ask := fmt.Sprintf("Remove your key %q (%s)?", k.Name, k.Masked())
		if k.Keyless() {
			ask = fmt.Sprintf("Remove %q, your model on this laptop? The model server keeps the model.", k.Name)
		}
		sure, err := a.confirm(ask)
		if err != nil {
			return err
		}
		if !sure {
			fmt.Fprintln(a.Out, "Nothing changed.")
			return nil
		}
	}
	if err := foreignSeal(f); err != nil {
		return err
	}
	f.Remove(k.Name)
	if err := f.Save(a.Places.KeysFile()); err != nil {
		return err
	}
	delete(checks, k.ID())
	checks.Save(a.checksFile())
	a.forgetModel(k)
	// an agent that took the key with --key takes the project's again
	a.changeProjects(func(p *project.Project) bool { return p.Forget(k.ID()) })
	fmt.Fprintf(a.Out, "✓ kingo-pod removed your key %q.\n", k.Name)
	return nil
}

// changeProjects runs change on each project, saves the list when it
// changed one, and reports whether it did. A list kp cannot read stays as
// it is; kp says why where it needs the list.
func (a *App) changeProjects(change func(p *project.Project) bool) bool {
	l, err := a.loadProjects()
	if err != nil {
		return false
	}
	changed := false
	for i := range l.Projects {
		changed = change(&l.Projects[i]) || changed
	}
	if changed {
		if err := a.saveProjects(l); err != nil {
			fmt.Fprintf(a.Err, "! kingo-pod could not change the list of your projects: %v.\n", err)
		}
	}
	return changed
}

// keysGet prints one key and nothing else. nono runs it outside the
// sandbox (cmd://) and puts the key into the agent's requests. When Touch
// ID guards the key, the kp that started the agent holds the opened file
// key (keys.Session), and nono's environment names that session. Without
// one, kp keys get opens no sealed key: Touch ID would ask in the middle
// of a session, from nono's command, which nono ends after 5 seconds.
func (a *App) keysGet(name string) error {
	value, err := keys.Fetch(a.Getenv, keys.ID(name))
	if errors.Is(err, keys.ErrNoSession) {
		f, ferr := keys.Load(a.Places.KeysFile())
		if ferr != nil {
			return ferr
		}
		k, ok := f.Find(name)
		switch {
		case !ok:
			return fmt.Errorf("there is no key named %q", name)
		case k.IsSealed():
			return fmt.Errorf("Touch ID guards your key %q, and kp gives it to an agent only while it runs one. Start the agent again", k.Name)
		case k.Keyless():
			// nono's route for it is never used (part L3); if a request
			// took it, nono gets no key for it
			return fmt.Errorf("%q is a model on this laptop, without a key", k.Name)
		}
		value, err = k.Value, nil
	}
	if err != nil {
		return err
	}
	_, err = io.WriteString(a.Out, value)
	return err
}

func (a *App) noKey(f *keys.File, name string) error {
	if len(f.Keys) == 0 {
		return fmt.Errorf("you have no key %q, and no keys yet. Add one: kp keys add %q", name, name)
	}
	return fmt.Errorf("you have no key %q. See your keys: kp keys", name)
}

// writeKeys prints the list, without the keys themselves, with the model
// of each OpenRouter key (ms).
func (a *App) writeKeys(w io.Writer, f *keys.File, checks keys.Checks, ms *models) {
	if len(f.Keys) == 0 {
		fmt.Fprintln(w, a.noKeysYet(f))
		return
	}
	if f.Seal != nil {
		fmt.Fprintln(w, "Your keys (Touch ID guards them)")
	} else {
		fmt.Fprintln(w, "Your keys")
	}
	width := keyNameWidth(f.Keys)
	for _, k := range f.Keys {
		fmt.Fprintf(w, "  %-*s %s\n", width, k.Name, a.keyLine(k, checks, ms))
	}
}

func (a *App) keyLine(k keys.Key, checks keys.Checks, ms *models) string {
	if k.Search() != "" {
		return "opens " + keys.KindName(k.Kind) + " · " + k.Masked()
	}
	s := k.Kind + " · " + k.Masked() + " · "
	km := ms.of(k, nil)
	switch {
	case km.From == fromLost:
		return s + lostLocal(k)
	case k.Keyless(): // kp asks its model server with kp keys check only
		return s + km.words()
	}
	if m := km.words(); m != "" {
		s += m + " · "
	}
	c, ok := checks[k.ID()]
	switch {
	case ms.providerOf(k, nil).Check == 0:
		return s + "kingo-pod does not check this kind"
	case !ok:
		return s + "not checked yet"
	}
	return s + a.checkSays(ms.kindName(k, nil), c)
}

// checkSays is what the last check of a key found, and when: the credit,
// or whether who, its provider, accepts it.
func (a *App) checkSays(who string, c keys.Check) string {
	at := " (checked " + when(c.Checked, a.Now()) + ")"
	switch {
	case c.Rejected:
		return who + " does not accept it" + at
	case !c.Credit.Known:
		return who + " accepts it" + at
	}
	return c.Credit.String() + at
}

// keyActions are what kp keys offers for a key whose model is km: a
// model to choose only for a key of one's own (a course key takes the
// course's, which kp keys shows as a line).
func keyActions(km keyModel) []choice {
	todo := []choice{{"Check it now", "check"}}
	if km.From != noModel && !km.fixed() {
		todo = append(todo, choice{fmt.Sprintf("Choose its model (now %s%s)", km, km.took()), "model"})
	}
	return append(todo, choice{"Replace it", "replace"}, choice{"Remove it", "remove"})
}

func (a *App) keysMenu(ctx context.Context) error {
	f, checks, err := a.loadKeys()
	if err != nil {
		return err
	}
	ms, err := a.loadModels(nil, nil)
	if err != nil {
		fmt.Fprintf(a.Err, "! %v.\n", err)
	}
	if !a.interactive() {
		a.writeKeys(a.Out, f, checks, ms)
		return nil
	}
	var list []choice
	width := keyNameWidth(f.Keys)
	for _, k := range f.Keys {
		list = append(list, choice{fmt.Sprintf("%-*s %s", width, k.Name, a.keyLine(k, checks, ms)), k.ID()})
	}
	list = append(list, choice{"+ Add a key", "+"})
	title := "Your keys"
	if f.Seal != nil {
		title = "Your keys, which Touch ID guards"
	}
	picked, err := a.choose(title, list)
	if err != nil {
		return err
	}
	if picked == "+" {
		suggest := a.keyNameFor(f)
		name, err := a.askText("A short name for the key", suggest, keys.CheckName)
		if err != nil {
			return err
		}
		if name == "" {
			name = suggest
		}
		return a.keysAdd(ctx, name, "", "", 0, nil, false)
	}
	k, _ := f.Find(picked)
	km := ms.of(k, nil)
	if km.fixed() {
		fmt.Fprintf(a.Out, "Its model: %s.\n", km.which())
	}
	what, err := a.choose(fmt.Sprintf("What do you want to do with your key %q?", k.Name), keyActions(km))
	if err != nil {
		return err
	}
	switch what {
	case "check":
		return a.keysCheck(ctx, k.Name)
	case "model":
		return a.keysModel(ctx, k.Name, "", 0)
	case "replace":
		return a.keysAdd(ctx, k.Name, "", "", 0, nil, true)
	default:
		return a.keysRemove(k.Name, false)
	}
}
