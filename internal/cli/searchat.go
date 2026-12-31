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

// searchAtKey is the key for the search at address: this project's, else
// another project's of l, so that nobody pastes it twice.
func searchAtKey(l *project.List, f *keys.File, p *project.Project, address string) (keys.Key, bool) {
	of := func(p *project.Project) (keys.Key, bool) {
		i := slices.IndexFunc(p.SearchAt, func(s project.SearchAt) bool { return s.Address == address })
		if i < 0 {
			return keys.Key{}, false
		}
		k, ok := f.Find(p.SearchAt[i].Key)
		return k, ok && k.Kind == search.KeyKind
	}
	if k, ok := of(p); ok {
		return k, true
	}
	for i := range l.Projects {
		if k, ok := of(&l.Projects[i]); ok {
			return k, true
		}
	}
	return keys.Key{}, false
}

// searchKeyName is the name of a new key for the search at address:
// "search at team", with a number when a key has it.
func searchKeyName(f *keys.File, address string) string {
	base := "search at " + search.Label(address)
	name := base
	for n := 2; ; n++ {
		if _, taken := f.Find(name); !taken {
			return name
		}
		name = fmt.Sprintf("%s %d", base, n)
	}
}

// addSearchAt lets p's agents ask the document search at want too. It
// asks for the key once for all projects, and keeps nothing before the
// search took the key: whether it is there at all, it looks first, so
// that nobody pastes a key for nothing.
func (a *App) addSearchAt(ctx context.Context, l *project.List, p *project.Project, want string) error {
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
	old, known := searchAtKey(l, f, p, address)
	if known {
		value, err := a.keyValue(ctx, f, old)
		if err != nil {
			return err
		}
		switch err := a.askSearchAt(ctx, address, value, 2*searchAtWait); {
		case err == nil:
			return a.keepSearchAt(l, p, address, old, false)
		case !errors.Is(err, search.ErrKey):
			return fmt.Errorf("%s. Nothing changed", notReached(address, err))
		}
		fmt.Fprintf(a.Err, "! The search at %s does not take your key %q any more. Ask the person who runs it for a new one.\n", address, old.Name)
	}
	value, err := a.askSecret(fmt.Sprintf("Paste your search key for %s, then press Enter. The key stays hidden on the screen.", address))
	if err != nil {
		return err
	}
	if value = strings.TrimSpace(value); value == "" {
		return errors.New("you gave no key. Nothing changed")
	}
	if err := keys.CheckValue(value); err != nil {
		return fmt.Errorf("%w. Nothing changed", err)
	}
	if err := a.askSearchAt(ctx, address, value, 2*searchAtWait); err != nil {
		if errors.Is(err, search.ErrKey) {
			return fmt.Errorf("the search at %s does not take this key. Copy the whole key and try again, or ask the person who runs the search for a new one. Nothing changed", address)
		}
		return fmt.Errorf("%s. Nothing changed", notReached(address, err))
	}
	// the keys as they are now: the student may have changed one meanwhile
	if f, _, err = a.loadKeys(); err != nil {
		return err
	}
	k := keys.Key{Name: old.Name, Kind: search.KeyKind, Value: value, Added: a.Now()}
	if !known {
		k.Name = searchKeyName(f, address)
	}
	if err := f.Put(k); err != nil {
		return err
	}
	if err := f.Save(a.Places.KeysFile()); err != nil {
		return err
	}
	return a.keepSearchAt(l, p, address, k, true)
}

// keepSearchAt notes the search at address, which takes the key k, in p;
// fresh: the student gave the key just now.
func (a *App) keepSearchAt(l *project.List, p *project.Project, address string, k keys.Key, fresh bool) error {
	s := project.SearchAt{Address: address, Key: k.ID()}
	i := slices.IndexFunc(p.SearchAt, func(s project.SearchAt) bool { return s.Address == address })
	if i >= 0 && p.SearchAt[i] == s && !fresh {
		fmt.Fprintf(a.Out, "The agents of %s ask the document search at %s already.\n", p.Name, address)
		return nil
	}
	if i >= 0 {
		p.SearchAt[i] = s
	} else {
		p.SearchAt = append(p.SearchAt, s)
	}
	if err := a.saveProjects(l); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ The agents of %s ask the document search at %s from their next start.\n", p.Name, address)
	fmt.Fprintf(a.Out, "  It runs on another computer, so nothing starts for it here. The person who runs it can see what an agent asks. %s\n", searchGoes)
	fmt.Fprintf(a.Out, "  Its key is with your other keys, as %q. To stop asking there: kp projects search remove %s\n", k.Name, address)
	return nil
}

// removeSearchAt stops p's agents asking the document search at want. The
// key stays: another project may have it, or the student may come back.
func (a *App) removeSearchAt(l *project.List, p *project.Project, want string) error {
	address, err := search.Address(want)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(p.SearchAt, func(s project.SearchAt) bool { return s.Address == address })
	if i < 0 {
		return fmt.Errorf("the agents of %s do not ask a document search at %s. Nothing changed", p.Name, address)
	}
	key := p.SearchAt[i].Key
	p.SearchAt = slices.Delete(p.SearchAt, i, i+1)
	if err := a.saveProjects(l); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ The agents of %s no longer ask the document search at %s, from their next start.\n", p.Name, address)
	if used := slices.ContainsFunc(l.Projects, func(p project.Project) bool {
		return slices.ContainsFunc(p.SearchAt, func(s project.SearchAt) bool { return s.Key == key })
	}); !used {
		if f, _, err := a.loadKeys(); err == nil {
			if k, ok := f.Find(key); ok {
				fmt.Fprintf(a.Out, "  Its key stays with your keys. To remove it too: kp keys remove %q\n", k.Name)
			}
		}
	}
	return nil
}

// modelKeys are the keys of f that open a model: all but those of
// document searches, which only kp projects search gives to a project.
func modelKeys(f *keys.File) []keys.Key {
	return slices.DeleteFunc(slices.Clone(f.Keys), func(k keys.Key) bool { return k.Kind == search.KeyKind })
}

// opensAt are the searches that the projects of l ask with the key k.
func opensAt(l *project.List, k keys.Key) []string {
	var out []string
	for _, p := range l.Projects {
		for _, s := range p.SearchAt {
			if s.Key == k.ID() && !slices.Contains(out, s.Address) {
				out = append(out, s.Address)
			}
		}
	}
	return out
}

// checkSearchKey says whether the searches of k, a key of a document
// search, take it; false when one does not.
func (a *App) checkSearchKey(ctx context.Context, f *keys.File, k keys.Key) bool {
	l, err := a.loadProjects()
	if err != nil {
		fmt.Fprintf(a.Out, "✗ kingo-pod could not check your key %q. The error was: %v.\n", k.Name, err)
		return false
	}
	at := opensAt(l, k)
	if len(at) == 0 {
		fmt.Fprintf(a.Out, "· No project uses your key %q for a document search. To remove it: kp keys remove %q\n", k.Name, k.Name)
		return true
	}
	value, err := a.keyValue(ctx, f, k)
	if err != nil {
		fmt.Fprintf(a.Out, "✗ kingo-pod could not check your key %q. The error was: %v.\n", k.Name, err)
		return false
	}
	fine := true
	for _, address := range at {
		switch err := a.askSearchAt(ctx, address, value, 2*searchAtWait); {
		case err == nil:
			fmt.Fprintf(a.Out, "✓ The document search at %s accepts your key %q.\n", address, k.Name)
		case errors.Is(err, search.ErrKey):
			fine = false
			fmt.Fprintf(a.Out, "✗ The document search at %s does not accept your key %q. Ask the person who runs it for a new one, then: kp projects search add %s\n", address, k.Name, address)
		default:
			fmt.Fprintf(a.Out, "! %s.\n", upper(notReached(address, err)))
		}
	}
	return fine
}

// addresses are the document searches elsewhere that p's agents ask.
func addresses(p *project.Project) []string {
	var out []string
	for _, s := range p.SearchAt {
		out = append(out, s.Address)
	}
	return out
}

// saySearchAt says, after a change to the search on this laptop, that p's
// agents ask others elsewhere all the same.
func (a *App) saySearchAt(p *project.Project) {
	if at := addresses(p); len(at) > 0 {
		fmt.Fprintf(a.Out, "  They still ask the document search at %s. To stop that: kp projects search remove %s\n", andList(at), at[0])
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
	at := addresses(p)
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
		k, ok := f.Find(p.SearchAt[i].Key)
		if !ok || k.Kind != search.KeyKind {
			s.errs[i] = fmt.Errorf("there is no key for the document search at %s any more. To give it one: kp projects search add %s %s", at[i], at[i], quoteArg(a.short(p.Dir)))
			continue
		}
		if s.tokens[i], s.errs[i] = a.keyValue(ctx, f, k); s.errs[i] != nil {
			continue
		}
		s.asked.Go(func() {
			switch err := a.askSearchAt(ctx, at[i], s.tokens[i], searchAtWait); {
			case errors.Is(err, search.ErrKey):
				s.errs[i] = fmt.Errorf("the document search at %s does not take your key %q any more. Ask the person who runs it for a new one, then: kp projects search add %s %s", at[i], k.Name, at[i], quoteArg(a.short(p.Dir)))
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
	for i, s := range p.SearchAt {
		wg.Go(func() {
			k, ok := keys.Key{}, false
			if err == nil {
				k, ok = f.Find(s.Key)
			}
			said := "answers"
			switch err := a.askSearchAt(ctx, s.Address, k.Value, wait); {
			case !ok || k.Kind != search.KeyKind:
				said = "its key is gone. To give it one: kp projects search add " + s.Address
			case errors.Is(err, search.ErrKey) && k.IsSealed():
			case errors.Is(err, search.ErrKey):
				said = "does not take your key any more. With a new one: kp projects search add " + s.Address
			case err != nil:
				said = "does not answer now. It may answer only in its own network, or over a VPN"
			}
			out[i] = s.Address + " · " + said
		})
	}
	wg.Wait()
	return out
}
