package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

// The folders of a project's list that another computer searches (kp search
// add … --via; search/elsewhere.go; Frank, 31 Dec 2026: the search of a
// team, on an office PC). Nothing starts for them on this laptop: the agents
// ask that computer's search, as one more MCP server, which searches only
// the folders on the list. The key for it lies with the student's keys, one
// for each computer and all projects.

// How long kp waits for a connection to a search (search.Ask): at the
// student's word, over a slow VPN too; and at a start and for a list, which
// a search that does not answer holds up each time.
const (
	searchViaAsked = 4 * time.Second
	searchViaStart = 2 * time.Second
)

// viaName is v as an address: search.example.org/reports.
func viaName(v project.Via) string { return search.Show(v.At) + "/" + v.Folder }

// errAddress is the error of askSearchAt for an address that kingo-pod did
// not write.
var errAddress = errors.New("gets no key, because kingo-pod does not write an address like that. Take the folder off the list, and add it again")

// errNoSearchKey and errGuarded are why kp did not ask a search for its
// folders: the student has no key for it, or Touch ID guards it, and kp only
// looked whether the search is there.
var (
	errNoSearchKey = errors.New("you have no search key for it")
	errGuarded     = errors.New("Touch ID guards its search key")
)

// askSearchAt asks the search at address which folders key opens
// (search.Ask): search.ErrKey, or why no search answers there. An address
// from a file changed by hand gets no key unless kingo-pod would have
// written it so (search.Kept: https, and no way to this laptop): errAddress.
func (a *App) askSearchAt(ctx context.Context, address, key string, wait time.Duration) ([]search.Opened, error) {
	if !search.Kept(address) {
		return nil, fmt.Errorf("the address %q %w", address, errAddress)
	}
	opens, err := search.Ask(ctx, a.HTTP, a.providerURL(search.FoldersAt(address)), key, wait)
	if err == nil || errors.Is(err, search.ErrKey) {
		return opens, err
	}
	return nil, fmt.Errorf("the search at %s does not answer: %w. It may answer only in its own network, or over a VPN", search.Show(address), err)
}

// viaWanted is a folder that another computer is to search, as the student
// asks for it.
type viaWanted struct {
	place search.Place
	here  string // the same folder on this laptop, as typed; "": not said
	typed string // the address as typed, when it may have been meant as a folder here
}

// viaFor is what comes on p's list for w, one row for each folder. kp asks
// for what is missing: the search key, which folders there, and where they
// are on this laptop.
func (a *App) viaFor(ctx context.Context, l *project.List, p *project.Project, w viaWanted) ([]project.Via, error) {
	here := ""
	if w.here != "" {
		var err error
		if here, err = a.hereFolder(l, p, w.here); err != nil {
			return nil, err
		}
	}
	at := search.Show(w.place.At)
	opens, err := a.opensAt(ctx, w.place.At)
	switch {
	case errors.Is(err, search.ErrNoHost) && w.typed != "" && !strings.Contains(w.typed, "://"):
		return nil, fmt.Errorf("kingo-pod finds no computer called %s. Its name may be known only in its own network, or over a VPN. There is no folder %s on this laptop either. Nothing changed", at, a.short(a.full(w.typed)))
	case err != nil:
		return nil, err
	case len(opens) == 0:
		return nil, fmt.Errorf("your search key opens no folder at %s now. Ask the person who runs the search there. The list stays as it is", at)
	}
	names, err := a.foldersAt(w, here, opens)
	if err != nil {
		return nil, err
	}
	var out []project.Via
	for _, name := range names {
		v := project.Via{At: w.place.At, Folder: name, Here: here}
		known := slices.ContainsFunc(p.SearchVia, func(o project.Via) bool { return o.At == v.At && o.Folder == v.Folder })
		if here == "" && !known {
			if v.Here, err = a.askHere(l, p, v); err != nil {
				return nil, err
			}
		}
		out = append(out, v)
	}
	return out, nil
}

// foldersAt are the names of the folders that w means, of those that the
// student's key opens there: the one that w names; the one named as the
// folder here, or the only one; else the student picks.
func (a *App) foldersAt(w viaWanted, here string, opens []search.Opened) ([]string, error) {
	at := search.Show(w.place.At)
	var names []string
	for _, o := range opens {
		names = append(names, o.Name)
	}
	if want := w.place.Folder; want != "" {
		if o, ok := search.Find(opens, want); ok {
			return []string{o.Name}, nil
		}
		return nil, fmt.Errorf("your search key opens no folder %s at %s. It opens %s. The list stays as it is", want, at, andList(names))
	}
	if here != "" {
		if o, ok := search.Find(opens, filepath.Base(here)); ok {
			return []string{o.Name}, nil
		}
	}
	if len(opens) == 1 {
		return names, nil
	}
	var list []choice
	for i, line := range openedLines(opens) {
		list = append(list, choice{line, names[i]})
	}
	switch {
	case here != "" && !a.interactive():
		return nil, fmt.Errorf("your search key opens several folders at %s: %s. Name the one that is %s: kp search add %s --via %s/%s", at, andList(names), a.short(here), quoteArg(a.short(here)), at, quoteArg(names[0]))
	case here != "":
		picked, err := a.choose(fmt.Sprintf("Which folder at %s is %s?", at, a.short(here)), list)
		return []string{picked}, err
	case !a.interactive():
		return names, nil
	}
	picked, err := a.chooseSome(fmt.Sprintf("Which folders at %s?", at), list, names)
	if err == nil && len(picked) == 0 {
		err = errors.New("you ticked no folder. Nothing changed")
	}
	return picked, err
}

// openedLines are the folders at another computer as lines of a menu, with
// how far its search is.
func openedLines(opens []search.Opened) []string {
	var rows []searchRow
	for _, o := range opens {
		rows = append(rows, searchRow{name: o.Name, state: openedState(o)})
	}
	return searchLines(rows)
}

// askHere asks where the folder v is on this laptop, when one of its name
// lies in a cloud folder here: then the agents can open its files too. ""
// when it is not here. Without such a folder kp asks nothing: the student can
// name any with --via, or in the menu of the list.
func (a *App) askHere(l *project.List, p *project.Project, v project.Via) (string, error) {
	if a.WSL || !a.interactive() {
		return "", nil
	}
	guess := folder.InCloud(v.Folder, a.Places.Home)
	if guess == "" {
		return "", nil
	}
	picked, err := a.choose(fmt.Sprintf("Is the folder %s on this laptop too? Then the agents can open its files.", v.Folder), []choice{
		{"Yes, in " + a.short(guess), "yes"}, {"Yes, in another folder", "other"}, {"No", "no"},
	})
	if err != nil || picked == "no" {
		return "", err
	}
	if picked == "other" {
		if guess, err = a.askFolder("Which folder?", "~/Documents/"+v.Folder); err != nil {
			return "", err
		}
	}
	return a.hereFolder(l, p, guess)
}

// opensAt are the folders that the student's key opens at address. kp asks
// for the key only when there is none yet that the search takes, and only
// after it saw a search there, so that nobody pastes a key for nothing.
func (a *App) opensAt(ctx context.Context, address string) ([]search.Opened, error) {
	f, k, known, err := a.searchKeyFor(address)
	if err != nil {
		return nil, err
	}
	key := ""
	if known {
		if key, err = a.keyValue(ctx, f, k); err != nil {
			return nil, err
		}
	}
	opens, err := a.askSearchAt(ctx, address, key, searchViaAsked)
	switch {
	case errors.Is(err, search.ErrKey):
		if known {
			fmt.Fprintf(a.Err, "! %s does not accept your search key any more. Ask the person who runs the search there for a new one.\n", search.Show(address))
		}
		return a.newSearchKey(ctx, f, k, known)
	case err != nil:
		return nil, fmt.Errorf("%w. Nothing changed", err)
	}
	return opens, nil
}

// replaceSearchKey asks for another key for the search at address.
func (a *App) replaceSearchKey(ctx context.Context, address string) error {
	f, k, known, err := a.searchKeyFor(address)
	if err != nil {
		return err
	}
	_, err = a.newSearchKey(ctx, f, k, known)
	return err
}

// searchKeyFor is the key for the search at address; without one (known),
// its name and kind for a new one.
func (a *App) searchKeyFor(address string) (f *keys.File, k keys.Key, known bool, err error) {
	if f, _, err = a.loadKeys(); err != nil {
		return nil, k, false, err
	}
	if err := foreignSeal(f); err != nil {
		return nil, k, false, err
	}
	if k, known = f.ForSearch(address); !known {
		k = keys.Key{Name: freeName(f, "search at "+search.Label(address)), Kind: keys.SearchKind(address)}
	}
	return f, k, known, nil
}

// newSearchKey asks for the value of k, a search key, and keeps it once the
// search took it; it returns the folders that the key opens. A key that is
// for something else, by its beginning or because it is one of f, never
// leaves the laptop: a slip of the paste. existed: there is a key of this
// name, which it replaces.
func (a *App) newSearchKey(ctx context.Context, f *keys.File, k keys.Key, existed bool) ([]search.Opened, error) {
	at := search.Show(k.Search())
	value, err := a.askSecret(fmt.Sprintf("Paste your search key for %s, then press Enter. It stays hidden on the screen.", at))
	if err != nil {
		return nil, err
	}
	k = keys.Key{Name: k.Name, Kind: k.Kind, Value: strings.TrimSpace(value), Added: a.Now()}
	if k.Value == "" {
		return nil, errors.New("you gave no search key. Nothing changed")
	}
	if err := (&keys.File{}).Accepts(k); err != nil {
		return nil, fmt.Errorf("%w. Nothing changed", err)
	}
	for _, other := range f.Keys {
		if found, _ := f.FoundIn(other, []byte(k.Value)); found && other.Kind != k.Kind {
			moved := ""
			if other.Search() != "" {
				moved = fmt.Sprintf(". If that search moved here, remove the key first: kp keys remove %q", other.Name)
			}
			return nil, fmt.Errorf("this is your key %q, which is for %s. Nothing changed%s", other.Name, keys.KindName(other.Kind), moved)
		}
	}
	opens, err := a.askSearchAt(ctx, k.Search(), k.Value, searchViaAsked)
	switch {
	case errors.Is(err, search.ErrKey):
		return nil, fmt.Errorf("%s does not accept this search key. Ask the person who runs the search there for a new one. Nothing changed", at)
	case err != nil:
		return nil, fmt.Errorf("%w. Nothing changed", err)
	}
	if _, err := a.keepKey(k, existed); err != nil {
		return nil, err
	}
	if !existed {
		a.forgetModel(k)
	}
	fmt.Fprintf(a.Out, "✓ %s accepts your search key. kingo-pod keeps it with your keys, as %q.\n", at, k.Name)
	a.diskNote(a.disk(ctx))
	return opens, nil
}

// sayKeysStay names the search keys that no project of l needs any more,
// after rows left a list: the student may come back to them.
func (a *App) sayKeysStay(l *project.List, gone []searchRow) {
	f, _, err := a.loadKeys()
	if err != nil {
		return
	}
	var said []string
	for _, r := range gone {
		if r.far == nil || slices.Contains(said, r.far.At) || slices.ContainsFunc(l.Projects, func(p project.Project) bool {
			return slices.ContainsFunc(p.SearchVia, func(v project.Via) bool { return v.At == r.far.At })
		}) {
			continue
		}
		said = append(said, r.far.At)
		if k, ok := f.ForSearch(r.far.At); ok {
			fmt.Fprintf(a.Out, "  Your search key for %s stays with your keys. To remove it too: kp keys remove %q\n", search.Show(r.far.At), k.Name)
		}
	}
}

// searchesVia are the other computers that search folders of a project's
// list, each asked which folders the student's key opens there.
type searchesVia struct {
	at    []searchVia
	asked sync.WaitGroup
}

type searchVia struct {
	address string
	server  string          // the name of its MCP server for the agent
	folders []project.Via   // those of the list
	key     string          // opens them
	opens   []search.Opened // what the key opens there, once asked
	err     error           // why kp does not know that: search.ErrKey, errNoSearchKey …
}

// askSearchesVia asks the other computers on p's list, at the same time and
// beside the caller's work, which folders the key for each in f opens, which
// open opens; wait as for search.Ask.
func (a *App) askSearchesVia(ctx context.Context, f *keys.File, p *project.Project, wait time.Duration, open func(keys.Key) (string, error)) *searchesVia {
	s := &searchesVia{at: make([]searchVia, 0, len(p.SearchVia))}
	var addresses []string
	for _, v := range p.SearchVia {
		i := slices.Index(addresses, v.At)
		if i < 0 {
			i, addresses = len(addresses), append(addresses, v.At)
			s.at = append(s.at, searchVia{address: v.At})
		}
		s.at[i].folders = append(s.at[i].folders, v)
	}
	for i, server := range search.Servers(addresses) {
		one := &s.at[i]
		one.server = server
		k, ok := f.ForSearch(one.address)
		if !ok {
			one.err = errNoSearchKey
			continue
		}
		if one.key, one.err = open(k); one.err != nil {
			continue
		}
		s.asked.Go(func() {
			one.opens, one.err = a.askSearchAt(ctx, one.address, one.key, wait)
			if one.key == "" && k.IsSealed() && errors.Is(one.err, search.ErrKey) {
				one.err = errGuarded
			}
		})
	}
	return s
}

// said is what one's answer means for the student: bad when they have to
// act. When no search answers, that is a warning only: outside of its
// network, nothing answers, or something else does.
func (one *searchVia) said() finding {
	at := search.Show(one.address)
	switch {
	case one.err == nil:
		return finding{good, "The search at " + at + " accepts your search key"}
	case errors.Is(one.err, errGuarded):
		return finding{good, "The search at " + at + " answers. Touch ID guards your search key for it, so kingo-pod did not try the key"}
	case errors.Is(one.err, search.ErrKey):
		return finding{bad, "The search at " + at + " does not accept your search key any more. Ask the person who runs it for a new one, and then type: kp search"}
	case errors.Is(one.err, errNoSearchKey):
		return finding{bad, "You have no search key for the search at " + at + ". To enter it, type: kp search"}
	case errors.Is(one.err, errAddress):
		return finding{bad, upper(one.err.Error())}
	}
	return finding{warn, upper(one.err.Error())}
}

// split are the folders of the list at one that its search opens to the
// student now, by the names it has for them, and the others.
func (one *searchVia) split() (open, shut []project.Via) {
	for _, v := range one.folders {
		o, ok := search.Find(one.opens, v.Folder)
		if one.err != nil || !ok {
			shut = append(shut, v)
			continue
		}
		v.Folder = o.Name
		open = append(open, v)
	}
	return open, shut
}

// closed says which folders a search that answers does not open to the
// student any more; "" for none.
func (one *searchVia) closed() string {
	_, shut := one.split()
	if one.err != nil || len(shut) == 0 {
		return ""
	}
	var names []string
	for _, v := range shut {
		names = append(names, v.Folder)
	}
	return fmt.Sprintf("The search at %s does not let you search %s any more", search.Show(one.address), andList(names))
}

// findings are what the answers mean for the student, one for each computer,
// and one more for folders that are closed to them.
func (s *searchesVia) findings() []finding {
	if s == nil {
		return nil
	}
	var out []finding
	for i := range s.at {
		out = append(out, s.at[i].said())
		if text := s.at[i].closed(); text != "" {
			out = append(out, finding{bad, text})
		}
	}
	return out
}

// state is how far the search of the other computer is with v, in a few
// words.
func (s *searchesVia) state(v project.Via) string {
	if s == nil {
		return "no answer now"
	}
	i := slices.IndexFunc(s.at, func(one searchVia) bool { return one.address == v.At })
	if i < 0 {
		return "no answer now"
	}
	one := &s.at[i]
	switch {
	case errors.Is(one.err, errNoSearchKey):
		return "no search key"
	case errors.Is(one.err, errGuarded):
		return "answers"
	case errors.Is(one.err, search.ErrKey):
		return "key refused"
	case one.err != nil:
		return "no answer now"
	}
	o, ok := search.Find(one.opens, v.Folder)
	if !ok {
		return "closed to you"
	}
	return openedState(o)
}

// openedState is how far the search of another computer is with its folder o.
func openedState(o search.Opened) string {
	if o.Closed {
		return "cannot be opened now"
	}
	return docsRead(o.Looked, o.Read, o.Waiting)
}

// searchViaFor asks the other computers on p's list at a start, beside its
// other work (wait); nil when there are none, and in a dry run, which asks
// nobody. A key that Touch ID guards opens as the model's did.
func (a *App) searchViaFor(ctx context.Context, p *project.Project) *searchesVia {
	if len(p.SearchVia) == 0 || a.DryRun() {
		return nil
	}
	f, _, err := a.loadKeys()
	if err != nil {
		fmt.Fprintf(a.Err, "! %s. So the agent cannot ask the search of another computer.\n", upper(err.Error()))
		return nil
	}
	return a.askSearchesVia(ctx, f, p, searchViaStart, func(k keys.Key) (string, error) { return a.keyValue(ctx, f, k) })
}

// wait waits for the answers, and says which searches and folders the agent
// does without.
func (s *searchesVia) wait(a *App) {
	if s == nil {
		return
	}
	s.asked.Wait()
	for _, f := range s.findings() {
		if f.sign != good {
			fmt.Fprintf(a.Err, "! %s. The agent starts without it.\n", f.text)
		}
	}
}

// forAgent is what the agent learns of the other computers on p's list, and
// of its folders there: those it can search, and those it cannot this time.
// It may open the files in those that are on this laptop too (may).
func (s *searchesVia) forAgent(p *project.Project, may func(dir string) bool) []agent.SearchedAt {
	named := func(list []project.Via) []agent.Searched {
		var out []agent.Searched
		for _, v := range list {
			out = append(out, searchedIn(v.Folder, v.Here, may))
		}
		return out
	}
	if s == nil { // not asked: a dry run
		var out []agent.SearchedAt
		for _, v := range p.SearchVia {
			at := search.Show(v.At)
			i := slices.IndexFunc(out, func(o agent.SearchedAt) bool { return o.At == at })
			if i < 0 {
				i, out = len(out), append(out, agent.SearchedAt{At: at})
			}
			out[i].Shut = append(out[i].Shut, named([]project.Via{v})...)
		}
		return out
	}
	var out []agent.SearchedAt
	for i := range s.at {
		open, shut := s.at[i].split()
		out = append(out, agent.SearchedAt{At: search.Show(s.at[i].address), Server: s.at[i].server, Folders: named(open), Shut: named(shut)})
	}
	return out
}

// agentSearch adds the searches that answered to out, each as an MCP server
// with its key, for the folders of the list alone. The sandbox opens no port
// for them: the agent reaches them as it reaches the internet.
func (s *searchesVia) agentSearch(out *agent.Apps) {
	if s == nil {
		return
	}
	for i := range s.at {
		open, _ := s.at[i].split()
		if len(open) == 0 {
			continue // without a name, it would search all that the key opens
		}
		var names []string
		for _, v := range open {
			names = append(names, v.Folder)
		}
		if out.MCP == nil {
			out.MCP = map[string]agent.MCP{}
		}
		out.MCP[s.at[i].server] = agent.MCP{URL: search.MCP(s.at[i].address, names...), TokenVar: search.TokenVarAt(i), OnlyReads: true, Direct: true}
		out.Env[search.TokenVarAt(i)] = s.at[i].key
	}
}

// lookAtSearchVia asks the other computers on p's list, for kp search, kp
// status and kp doctor, for at most wait; nil when there are none. It opens
// no key that Touch ID guards.
func (a *App) lookAtSearchVia(ctx context.Context, f *keys.File, p *project.Project, wait time.Duration) *searchesVia {
	if p == nil || len(p.SearchVia) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	s := a.askSearchesVia(ctx, f, p, min(wait, searchViaAsked), func(k keys.Key) (string, error) { return k.Value, nil })
	s.asked.Wait()
	return s
}

// checkSearchKey says whether the search that k is for takes it, and what it
// opens there; false when it does not.
func (a *App) checkSearchKey(ctx context.Context, f *keys.File, k keys.Key) bool {
	key, err := a.keyValue(ctx, f, k)
	if err != nil {
		fmt.Fprintf(a.Out, "✗ kingo-pod could not check your key %q. The error was: %v.\n", k.Name, err)
		return false
	}
	one := searchVia{address: k.Search()}
	one.opens, one.err = a.askSearchAt(ctx, k.Search(), key, searchViaAsked)
	said := one.said()
	if one.err == nil {
		var names []string
		for _, o := range one.opens {
			names = append(names, o.Name)
		}
		said.text += ", which opens " + cmp.Or(andList(names), "no folder now")
	}
	fmt.Fprintf(a.Out, "%s %s\n", said.sign, sentence(errors.New(said.text)))
	return said.sign != bad
}
