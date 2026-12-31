package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

// A document search on another computer (search/elsewhere.go; Frank, 31
// Dec 2026: the search of a team, on an office PC): kp projects search
// add takes its address as it takes a folder. It is apart from the search
// on this laptop: no container starts for it, and on and off do not touch
// it.

// How long kp waits for a connection to a search (search.Ask): at the
// student's word, over a slow VPN too, and at a start, which a search that
// does not answer holds up each time.
const (
	searchAtAsked = 4 * time.Second
	searchAtStart = 2 * time.Second
)

// errAddress is the error of askSearchAt for an address that kingo-pod did
// not write.
var errAddress = errors.New("gets no key, because kingo-pod does not write the address of a document search like that. Remove it and add it again")

// askSearchAt asks the document search at address with key (search.Ask):
// nil, search.ErrKey, or why no search answers there. An address from a file
// changed by hand gets no key unless kingo-pod would have written it so
// (search.Kept: https, and no way to this laptop): errAddress.
func (a *App) askSearchAt(ctx context.Context, address, key string, wait time.Duration) error {
	if !search.Kept(address) {
		return fmt.Errorf("the address %q %w", address, errAddress)
	}
	err := search.Ask(ctx, a.HTTP, a.providerURL(search.MCP(address)), key, wait)
	if err == nil || errors.Is(err, search.ErrKey) {
		return err
	}
	return fmt.Errorf("the document search at %s does not answer: %w. It may answer only in its own network, or over a VPN", address, err)
}

// searchAtSays is the answer err of k's search to key, for kp keys check,
// kp status, kp doctor and a start: bad when the student has to act. When no
// search answers, that is a warning only: outside of its network, nothing
// answers, or something else does. No key for one that Touch ID guards: kp
// only looked whether the search is there.
func searchAtSays(k keys.Key, key string, err error) finding {
	switch who := upper(keys.KindName(k.Kind)); {
	case err == nil:
		return finding{good, fmt.Sprintf("%s accepts your key %q", who, k.Name)}
	case errors.Is(err, search.ErrKey) && key == "" && k.IsSealed():
		return finding{good, who + " answers. Touch ID guards its key, so kingo-pod did not try the key"}
	case errors.Is(err, search.ErrKey):
		return finding{bad, fmt.Sprintf("%s does not accept your key %q. Ask the person who runs it for a new one, then: kp keys add %q --replace", who, k.Name, k.Name)}
	case errors.Is(err, errAddress):
		return finding{bad, upper(err.Error())}
	}
	return finding{warn, upper(err.Error())}
}

// newSearchKey asks for the value of k, a key for a document search, and
// keeps it once the search took it. A key that is for something else, by its
// beginning or because it is one of f, never leaves the laptop: a slip of
// the paste. existed: there is a key of this name, which it replaces.
func (a *App) newSearchKey(ctx context.Context, f *keys.File, k keys.Key, existed bool) error {
	value, err := a.askSecret(fmt.Sprintf("Paste your search key for %s, then press Enter. The key stays hidden on the screen.", k.Search()))
	if err != nil {
		return err
	}
	k = keys.Key{Name: k.Name, Kind: k.Kind, Value: strings.TrimSpace(value), Added: a.Now()}
	if k.Value == "" {
		return errors.New("you gave no key. Nothing changed")
	}
	if err := (&keys.File{}).Accepts(k); err != nil {
		return fmt.Errorf("%w. Nothing changed", err)
	}
	for _, other := range f.Keys {
		if found, _ := f.FoundIn(other, []byte(k.Value)); found && other.Kind != k.Kind {
			moved := ""
			if other.Search() != "" {
				moved = fmt.Sprintf(". If that search moved here, remove the key first: kp keys remove %q", other.Name)
			}
			return fmt.Errorf("this is your key %q, which is for %s. Nothing changed%s", other.Name, keys.KindName(other.Kind), moved)
		}
	}
	switch err := a.askSearchAt(ctx, k.Search(), k.Value, searchAtAsked); {
	case errors.Is(err, search.ErrKey):
		return fmt.Errorf("%w, or ask the person who runs the search for a new one", notAccepted(keys.KindName(k.Kind)))
	case err != nil:
		return fmt.Errorf("%w. Nothing changed", err)
	}
	if _, err := a.keepKey(k, existed); err != nil {
		return err
	}
	if !existed {
		a.forgetModel(k)
	}
	fmt.Fprintf(a.Out, "✓ kingo-pod saved your key %q. %s accepts it.\n", k.Name, upper(keys.KindName(k.Kind)))
	a.diskNote(a.disk(ctx))
	return nil
}

// addSearchAt lets p's agents ask the document search at want too. The key
// is the same for all projects: kp asks the student for it only when there
// is none yet that the search takes, and only after it saw a search there,
// so that nobody pastes a key for nothing.
func (a *App) addSearchAt(ctx context.Context, p *project.Project, want string) error {
	address := want
	if !slices.Contains(p.SearchAt, want) { // one that p has stays as it is: Address cuts /mcp off each time
		var err error
		if address, err = search.Address(want); err != nil {
			return err
		}
	}
	f, _, err := a.loadKeys()
	if err != nil {
		return err
	}
	if err := foreignSeal(f); err != nil {
		return err
	}
	k, known := f.ForSearch(address)
	key := ""
	if known {
		if key, err = a.keyValue(ctx, f, k); err != nil {
			return err
		}
	} else {
		k = keys.Key{Name: freeName(f, "search at "+search.Label(address)), Kind: keys.SearchKind(address)}
	}
	switch err := a.askSearchAt(ctx, address, key, searchAtAsked); {
	case errors.Is(err, search.ErrKey):
		if known {
			fmt.Fprintf(a.Err, "! The document search at %s does not accept your key %q any more. Ask the person who runs it for a new one.\n", address, k.Name)
		}
		if err := a.newSearchKey(ctx, f, k, known); err != nil {
			return err
		}
	case err != nil:
		return fmt.Errorf("%w. Nothing changed", err)
	}
	// the projects as they are now: another terminal may have changed this
	// one while the student looked for the key
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	if p = l.ByID(p.ID); p == nil {
		return errors.New("another kingo-pod removed the project meanwhile. The key stays with your keys")
	}
	if slices.Contains(p.SearchAt, address) {
		fmt.Fprintf(a.Out, "The agents of %s ask the document search at %s already.\n", p.Name, address)
		return nil
	}
	p.SearchAt = append(p.SearchAt, address)
	if err := a.saveProjects(l); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ The agents of %s ask the document search at %s from their next start.\n", p.Name, address)
	fmt.Fprintf(a.Out, "  It runs on another computer, so nothing starts for it here. The person who runs it can see what an agent asks. %s\n", searchGoes)
	fmt.Fprintf(a.Out, "  To stop asking there: kp projects search remove %s\n", address)
	return nil
}

// removeSearchAt stops p's agents asking the document search at want. The
// key stays: another project may have it, or the student may come back.
func (a *App) removeSearchAt(l *project.List, p *project.Project, want string) error {
	address := want
	i := slices.Index(p.SearchAt, want) // as it stands there, also one that kingo-pod would not take
	if i < 0 {
		var err error
		if address, err = search.Address(want); err != nil {
			return err
		}
		i = slices.Index(p.SearchAt, address)
	}
	if i < 0 {
		return fmt.Errorf("the agents of %s do not ask a document search at %s. Nothing changed", p.Name, address)
	}
	p.SearchAt = slices.Delete(p.SearchAt, i, i+1)
	if err := a.saveProjects(l); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ The agents of %s no longer ask the document search at %s, from their next start.\n", p.Name, address)
	if slices.ContainsFunc(l.Projects, func(p project.Project) bool { return slices.Contains(p.SearchAt, address) }) {
		return nil
	}
	if f, _, err := a.loadKeys(); err == nil {
		if k, ok := f.ForSearch(address); ok {
			fmt.Fprintf(a.Out, "  Its key stays with your keys. To remove it too: kp keys remove %q\n", k.Name)
		}
	}
	return nil
}

// checkSearchKey says whether the document search that k is for takes it;
// false when it does not.
func (a *App) checkSearchKey(ctx context.Context, f *keys.File, k keys.Key) bool {
	key, err := a.keyValue(ctx, f, k)
	if err != nil {
		fmt.Fprintf(a.Out, "✗ kingo-pod could not check your key %q. The error was: %v.\n", k.Name, err)
		return false
	}
	said := searchAtSays(k, key, a.askSearchAt(ctx, k.Search(), key, searchAtAsked))
	fmt.Fprintf(a.Out, "%s %s\n", said.sign, sentence(errors.New(said.text)))
	return said.sign != bad
}

// saySearchAt says, after a change to the search on this laptop, that p's
// agents ask others elsewhere all the same.
func (a *App) saySearchAt(p *project.Project) {
	if len(p.SearchAt) > 0 {
		fmt.Fprintf(a.Out, "  They still ask the document search at %s. To stop that: kp projects search remove %s\n", andList(p.SearchAt), p.SearchAt[0])
	}
}

// searchesAt are the document searches elsewhere of a project, each asked
// whether it answers.
type searchesAt struct {
	at    []searchAt
	asked sync.WaitGroup
}

type searchAt struct {
	server  string  // the name of its MCP server for the agent
	address string  // where it is
	key     string  // opens it
	said    finding // what it said, once asked
}

// askSearchesAt asks the searches elsewhere of p, at the same time and
// beside the caller's work, whether they take their key in f, which open
// opens; wait as for search.Ask.
func (a *App) askSearchesAt(ctx context.Context, f *keys.File, p *project.Project, wait time.Duration, open func(keys.Key) (string, error)) *searchesAt {
	s := &searchesAt{at: make([]searchAt, len(p.SearchAt))}
	for i, server := range search.Servers(p.SearchAt) {
		one := &s.at[i]
		one.server, one.address = server, p.SearchAt[i]
		k, ok := f.ForSearch(one.address)
		if !ok {
			one.said = finding{bad, fmt.Sprintf("There is no key for the document search at %s. To give it one: kp projects search add %s %s", one.address, one.address, quoteArg(a.short(p.Dir)))}
			continue
		}
		var err error
		if one.key, err = open(k); err != nil {
			one.said = finding{bad, upper(err.Error())}
			continue
		}
		s.asked.Go(func() { one.said = searchAtSays(k, one.key, a.askSearchAt(ctx, one.address, one.key, wait)) })
	}
	return s
}

// searchAtFor asks the searches elsewhere of p at a start, beside its other
// work (wait); nil when p has none, and in a dry run, which asks nobody. A
// key that Touch ID guards opens as the model's did.
func (a *App) searchAtFor(ctx context.Context, p *project.Project) *searchesAt {
	if len(p.SearchAt) == 0 || a.DryRun() {
		return nil
	}
	f, _, err := a.loadKeys()
	if err != nil {
		fmt.Fprintf(a.Err, "! %s. The agent starts without the document search at %s.\n", upper(err.Error()), andList(p.SearchAt))
		return nil
	}
	return a.askSearchesAt(ctx, f, p, searchAtStart, func(k keys.Key) (string, error) { return a.keyValue(ctx, f, k) })
}

// wait waits for the answers, and says which search the agent does without.
func (s *searchesAt) wait(a *App) {
	if s == nil {
		return
	}
	s.asked.Wait()
	for _, one := range s.at {
		if one.said.sign != good {
			fmt.Fprintf(a.Err, "! %s. The agent starts without it.\n", one.said.text)
		}
	}
}

// agentSearch adds the searches that answered to out, each as an MCP
// server with its key. The sandbox opens no port for them: the agent
// reaches them as it reaches the internet.
func (s *searchesAt) agentSearch(out *agent.Apps) {
	if s == nil {
		return
	}
	for i, one := range s.at {
		if one.said.sign != good {
			continue
		}
		if out.MCP == nil {
			out.MCP = map[string]agent.MCP{}
		}
		out.MCP[one.server] = agent.MCP{URL: search.MCP(one.address), TokenVar: search.TokenVarAt(i), OnlyReads: true, Direct: true}
		out.Env[search.TokenVarAt(i)] = one.key
	}
}

// lookAtSearchAt says for kp status and kp doctor, for each search
// elsewhere of p, whether it answers, for at most wait. It opens no key that
// Touch ID guards.
func (a *App) lookAtSearchAt(ctx context.Context, f *keys.File, p *project.Project, wait time.Duration) []finding {
	if p == nil || len(p.SearchAt) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	s := a.askSearchesAt(ctx, f, p, searchAtAsked, func(k keys.Key) (string, error) { return k.Value, nil })
	s.asked.Wait()
	var out []finding
	for _, one := range s.at {
		out = append(out, one.said)
	}
	return out
}
