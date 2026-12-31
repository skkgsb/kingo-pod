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

// searchAtWait is how long a start, or kp status, waits for a search
// elsewhere: outside of its network it never answers.
const searchAtWait = 4 * time.Second

// askSearchAt asks the search at address with key (search.Ask), for at
// most wait.
func (a *App) askSearchAt(ctx context.Context, address, key string, wait time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	err := search.Ask(ctx, a.HTTP, a.providerURL(search.MCP(address)), key)
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("it did not answer in time")
	}
	return err
}

// notReached says that the search at address did not answer, and what the
// student can look at.
func notReached(address string, err error) string {
	return fmt.Sprintf("the document search at %s does not answer: %v. It may answer only in its own network, or over a VPN", address, err)
}

// searchKeyName is the name of a new key for the search at address:
// "search at team", with a number when a key has it.
func searchKeyName(f *keys.File, address string) string {
	return freeName(f, "search at "+search.Label(address))
}

// newSearchKey asks for the key of the search at address and keeps it
// under name, once the search took it. A key that is for a provider, by its
// beginning, never leaves the laptop: a slip of the paste.
func (a *App) newSearchKey(ctx context.Context, address, name string, existed bool) error {
	value, err := a.askSecret(fmt.Sprintf("Paste your search key for %s, then press Enter. The key stays hidden on the screen.", address))
	if err != nil {
		return err
	}
	k := keys.Key{Name: name, Kind: keys.SearchKind(address), Value: strings.TrimSpace(value), Added: a.Now()}
	if k.Value == "" {
		return errors.New("you gave no key. Nothing changed")
	}
	if err := (&keys.File{}).Accepts(k); err != nil {
		return fmt.Errorf("%w. Nothing changed", err)
	}
	switch err := a.askSearchAt(ctx, address, k.Value, 2*searchAtWait); {
	case errors.Is(err, search.ErrKey):
		return fmt.Errorf("the search at %s does not take this key. Copy the whole key and try again, or ask the person who runs the search for a new one. Nothing changed", address)
	case err != nil:
		return fmt.Errorf("%s. Nothing changed", notReached(address, err))
	}
	f, checks, err := a.keysAgain(name, existed)
	if err != nil {
		return err
	}
	if err := f.Put(k); err != nil {
		return err
	}
	if err := f.Save(a.Places.KeysFile()); err != nil {
		return err
	}
	delete(checks, k.ID()) // of a key of this name before
	checks.Save(a.checksFile())
	if !existed {
		a.forgetModel(k)
	}
	return nil
}

// replaceSearchKey is kp keys add for old, the key of a document search:
// the search must take the new one.
func (a *App) replaceSearchKey(ctx context.Context, old keys.Key, replace bool) error {
	if !replace {
		if yes, err := a.confirmReplace(old); err != nil || !yes {
			return err
		}
	}
	if err := a.newSearchKey(ctx, old.Search(), old.Name, true); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ kingo-pod saved your key %q. The document search at %s accepts it.\n", old.Name, old.Search())
	return nil
}

// addSearchAt lets p's agents ask the document search at want too. It
// asks for the key once for all projects, and keeps nothing before the
// search took the key: whether it is there at all, it looks first, so
// that nobody pastes a key for nothing.
func (a *App) addSearchAt(ctx context.Context, p *project.Project, want string) error {
	address, err := search.Address(want)
	if err != nil {
		return err
	}
	f, _, err := a.loadKeys()
	if err != nil {
		return err
	}
	if err := foreignSeal(f); err != nil {
		return err
	}
	if err := a.askSearchAt(ctx, address, "", 2*searchAtWait); !errors.Is(err, search.ErrKey) {
		if err == nil { // it opens without a key: not kingo-pod's
			err = search.ErrNoSearch
		}
		return fmt.Errorf("%s. Nothing changed", notReached(address, err))
	}
	old, known := f.ForSearch(address)
	name, fresh := old.Name, true
	if known {
		value, err := a.keyValue(ctx, f, old)
		if err != nil {
			return err
		}
		switch err := a.askSearchAt(ctx, address, value, 2*searchAtWait); {
		case err == nil:
			fresh = false
		case errors.Is(err, search.ErrKey):
			fmt.Fprintf(a.Err, "! The search at %s does not take your key %q any more. Ask the person who runs it for a new one.\n", address, old.Name)
		default:
			return fmt.Errorf("%s. Nothing changed", notReached(address, err))
		}
	} else {
		name = searchKeyName(f, address)
	}
	if fresh {
		if err := a.newSearchKey(ctx, address, name, known); err != nil {
			return err
		}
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
	if there := slices.Contains(p.SearchAt, address); there && !fresh {
		fmt.Fprintf(a.Out, "The agents of %s ask the document search at %s already.\n", p.Name, address)
		return nil
	} else if !there {
		p.SearchAt = append(p.SearchAt, address)
		if err := a.saveProjects(l); err != nil {
			return err
		}
	}
	fmt.Fprintf(a.Out, "✓ The agents of %s ask the document search at %s from their next start.\n", p.Name, address)
	fmt.Fprintf(a.Out, "  It runs on another computer, so nothing starts for it here. The person who runs it can see what an agent asks. %s\n", searchGoes)
	fmt.Fprintf(a.Out, "  Its key is with your other keys, as %q. To stop asking there: kp projects search remove %s\n", name, address)
	return nil
}

// removeSearchAt stops p's agents asking the document search at want. The
// key stays: another project may have it, or the student may come back.
func (a *App) removeSearchAt(l *project.List, p *project.Project, want string) error {
	address, err := search.Address(want)
	if err != nil {
		return err
	}
	i := slices.Index(p.SearchAt, address)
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
	value, err := a.keyValue(ctx, f, k)
	if err != nil {
		fmt.Fprintf(a.Out, "✗ kingo-pod could not check your key %q. The error was: %v.\n", k.Name, err)
		return false
	}
	switch err := a.askSearchAt(ctx, k.Search(), value, 2*searchAtWait); {
	case err == nil:
		fmt.Fprintf(a.Out, "✓ The document search at %s accepts your key %q.\n", k.Search(), k.Name)
	case errors.Is(err, search.ErrKey):
		fmt.Fprintf(a.Out, "✗ The document search at %s does not accept your key %q. Ask the person who runs it for a new one, then: kp keys add %q --replace\n", k.Search(), k.Name, k.Name)
		return false
	default:
		fmt.Fprintf(a.Out, "! %s.\n", upper(notReached(k.Search(), err)))
	}
	return true
}

// saySearchAt says, after a change to the search on this laptop, that p's
// agents ask others elsewhere all the same.
func (a *App) saySearchAt(p *project.Project) {
	if len(p.SearchAt) > 0 {
		fmt.Fprintf(a.Out, "  They still ask the document search at %s. To stop that: kp projects search remove %s\n", andList(p.SearchAt), p.SearchAt[0])
	}
}

// searchesAt are the document searches elsewhere at one start of an agent.
type searchesAt struct {
	list   []agent.SearchAt
	tokens []string
	errs   []error // why one does not answer; nil: it does
	asked  sync.WaitGroup
	testCA string // the CI's CA, which signed the certificate of its search (test/sandbox/searchat_test.go)
}

// searchAtFor asks the searches elsewhere of p whether they answer, beside
// the rest of the start (wait); nil when p has none. A key that Touch ID
// guards opens as the model's did. In a dry run it asks nobody.
func (a *App) searchAtFor(ctx context.Context, p *project.Project) *searchesAt {
	if len(p.SearchAt) == 0 {
		return nil
	}
	at := p.SearchAt
	s := &searchesAt{tokens: make([]string, len(at)), errs: make([]error, len(at)), testCA: a.Getenv("KINGO_TEST_SEARCH_CA")}
	for i, name := range search.Servers(at) {
		s.list = append(s.list, agent.SearchAt{Server: name, Address: at[i]})
	}
	if a.DryRun() {
		return s
	}
	f, _, err := a.loadKeys()
	for i := range at {
		if err != nil {
			s.errs[i] = err
			continue
		}
		k, ok := f.ForSearch(at[i])
		if !ok {
			s.errs[i] = fmt.Errorf("there is no key for the document search at %s any more. To give it one: kp projects search add %s %s", at[i], at[i], quoteArg(a.short(p.Dir)))
			continue
		}
		if s.tokens[i], s.errs[i] = a.keyValue(ctx, f, k); s.errs[i] != nil {
			continue
		}
		s.asked.Go(func() {
			switch err := a.askSearchAt(ctx, at[i], s.tokens[i], searchAtWait); {
			case errors.Is(err, search.ErrKey):
				s.errs[i] = fmt.Errorf("the document search at %s does not take your key %q any more. Ask the person who runs it for a new one, then: kp keys add %q --replace", at[i], k.Name, k.Name)
			case err != nil:
				s.errs[i] = errors.New(notReached(at[i], err))
			}
		})
	}
	return s
}

// wait waits for the answers, says which search does not answer, and
// gives the searches for the agent's note.
func (s *searchesAt) wait(a *App) []agent.SearchAt {
	if s == nil {
		return nil
	}
	s.asked.Wait()
	for _, err := range s.errs {
		if err != nil {
			fmt.Fprintf(a.Err, "! %s. The agent starts without it.\n", strings.TrimSuffix(upper(err.Error()), "."))
		}
	}
	return s.list
}

// agentSearch adds the searches that answered to out, each as an MCP
// server with its key. The sandbox opens no port for them: the agent
// reaches them as it reaches the internet.
func (s *searchesAt) agentSearch(out *agent.Apps) {
	if s == nil {
		return
	}
	for i, at := range s.list {
		if s.errs[i] != nil || s.tokens[i] == "" {
			continue
		}
		if out.MCP == nil {
			out.MCP = map[string]agent.MCP{}
		}
		out.MCP[at.Server] = agent.MCP{URL: search.MCP(at.Address), TokenVar: search.TokenVarAt(i), OnlyReads: true, Direct: true}
		out.Env[search.TokenVarAt(i)] = s.tokens[i]
	}
	if s.testCA != "" {
		for _, name := range []string{"NODE_EXTRA_CA_CERTS", "SSL_CERT_FILE", "CODEX_CA_CERTIFICATE"} {
			out.Env[name] = s.testCA
		}
	}
}

// lookAtSearchAt says for kp status, for each search elsewhere of p,
// whether it answers, for at most wait. It opens no key that Touch ID
// guards: then it asks without the key.
func (a *App) lookAtSearchAt(ctx context.Context, p *project.Project, wait time.Duration) []string {
	if p == nil || len(p.SearchAt) == 0 {
		return nil
	}
	out := make([]string, len(p.SearchAt))
	f, _, err := a.loadKeys()
	var wg sync.WaitGroup
	for i, at := range p.SearchAt {
		wg.Go(func() {
			k, ok := keys.Key{}, false
			if err == nil {
				k, ok = f.ForSearch(at)
			}
			if !ok {
				out[i] = at + " · there is no key for it. To give it one: kp projects search add " + at
				return
			}
			said := "answers"
			switch err := a.askSearchAt(ctx, at, k.Value, wait); {
			case errors.Is(err, search.ErrKey) && k.IsSealed():
			case errors.Is(err, search.ErrKey):
				said = fmt.Sprintf("does not take your key any more. With a new one: kp keys add %q --replace", k.Name)
			case err != nil:
				said = "does not answer now. It may answer only in its own network, or over a VPN"
			}
			out[i] = at + " · " + said
		})
	}
	wg.Wait()
	return out
}
