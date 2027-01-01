package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
	"github.com/skkgsb/kingo-pod/v2/internal/share"
)

// The document search for other people (Frank, 31 Dec 2026: "Die Suche mit
// Kollegen teilen"; 1 Jan 2027: all of it in kp): each person has a search
// key and folders of their own (package share), and a service of the user's
// systemd keeps the search running for them, without an agent, after a
// logout and after a restart. The search answers on this computer only
// (127.0.0.1); for others it has an address (shareaddress.go).

// shareCmd is kp share.
func (a *App) shareCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "share",
		Short: "let other people search your documents",
		Long: "Lets other people search folders with documents on this computer, with agents of\n" +
			"their own. Each person gets a search key, and searches only the folders you name\n" +
			"for them. The search then runs all the time: without an agent, after you log\n" +
			"out, and after a restart. It needs Linux, on a computer that is always on.\n\n" +
			"At first the search answers on this computer only. For other computers, give it\n" +
			"an address: kp share address.\n\n" +
			"Without a word after it, kp share shows who may search what.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return a.shareList(c.Context()) },
	}
	add := &cobra.Command{
		Use:   "add <person> <documents>...",
		Short: "let a person search a folder with documents",
		Long: "Lets a person search one more folder with documents, or several. A new person\n" +
			"gets a search key, which kp share add shows. Give a folder only to people who\n" +
			"may read everything in it.",
		Args: cobra.MinimumNArgs(2),
		RunE: func(c *cobra.Command, args []string) error { return a.shareAdd(c.Context(), args[0], args[1:]) },
	}
	remove := &cobra.Command{
		Use:   "remove <person> [<documents>...]",
		Short: "take a folder away from a person, or the person off the list",
		Long: "Takes folders away from a person; without a folder, the person off the list:\n" +
			"their search key opens nothing any more, at once. Your documents stay as they\n" +
			"are.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error { return a.shareRemove(c.Context(), args[0], args[1:]) },
	}
	show := &cobra.Command{
		Use:   "show <person>",
		Short: "show a person's search key again",
		Args:  cobra.ExactArgs(1),
		RunE:  func(_ *cobra.Command, args []string) error { return a.shareShow(args[0]) },
	}
	on := &cobra.Command{
		Use:   "on",
		Short: "share the search again with the people on the list",
		Args:  cobra.NoArgs,
		RunE:  func(c *cobra.Command, _ []string) error { return a.shareOn(c.Context()) },
	}
	off := &cobra.Command{
		Use:   "off",
		Short: "stop sharing; the list of people stays",
		Args:  cobra.NoArgs,
		RunE:  func(c *cobra.Command, _ []string) error { return a.shareOff(c.Context()) },
	}
	keep := &cobra.Command{ // the service runs it (share.Unit)
		Use:    "keep",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE:   func(c *cobra.Command, _ []string) error { return a.shareKeep(c.Context()) },
	}
	cmd.AddCommand(add, remove, show, a.addressCmd(), on, off, keep)
	return cmd
}

// changeShare changes the list of people under the lock of the projects,
// which the search's list is made under too (writeSearchList).
func (a *App) changeShare(change func(*share.List) error) (*share.List, error) {
	unlock, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return nil, err
	}
	defer unlock()
	s, err := share.Load(a.Places.ShareFile())
	if err != nil {
		return nil, err
	}
	if err := change(s); err != nil {
		return nil, err
	}
	return s, s.Save(a.Places.ShareFile())
}

// shared is the list of people for everything beside kp share itself: one
// that cannot be read lets nobody in, and kp says so once.
func (a *App) shared() *share.List {
	s, err := share.Load(a.Places.ShareFile())
	if err != nil {
		a.shareSaid.Do(func() { fmt.Fprintf(a.Err, "! %v. Until it can, nobody on that list searches your documents.\n", err) })
		return &share.List{Broken: true}
	}
	return s
}

// foldersOf are the folders of people, each once.
func foldersOf(people ...share.Person) []search.Folder {
	var dirs []string
	for _, p := range people {
		dirs = append(dirs, p.Folders...)
	}
	return search.Folders("", once(dirs))
}

// sharedWith names people: "kim and park", or "5 people".
func sharedWith(people []share.Person) string {
	if len(people) > 3 {
		return fmt.Sprintf("%d people", len(people))
	}
	var names []string
	for _, p := range people {
		names = append(names, p.Name)
	}
	return andList(names)
}

// shareFolder is the folder want, as the student typed it, for the search
// of who: it passes the rules of a folder that agents read, and nothing of
// its path is hidden. It may be a project or hold one, such as a team's
// folder in which an agent works too: the search reads nothing hidden, so
// no agent's login and nothing of git, and it follows no link.
func (a *App) shareFolder(l *project.List, who, want string) (string, error) {
	res, err := folder.CheckRead(want, a.folderEnv(l))
	if err != nil {
		return "", err
	}
	if _, err = search.Keep(a.Places.Home, res.Dir); err == nil {
		err = search.Real("", search.Folders("", []string{res.Dir})[0], false)
	}
	if err != nil {
		return "", fmt.Errorf("%s cannot search %s: %w", who, a.short(res.Dir), err)
	}
	return res.Dir, nil
}

// canShare is nil where the search can run all the time: under Linux on
// the computer itself (WSL ends with its last window), with Podman.
func (a *App) canShare() (*apps.Manager, error) {
	if a.GOOS != "linux" || a.WSL {
		return nil, errors.New("kp share needs a computer that runs Linux itself and is always on, such as an office PC. Nothing changed")
	}
	m, err := a.manager("")
	if errors.Is(err, apps.ErrNoPodman) {
		return nil, fmt.Errorf("the document search runs in Podman, which is not on this computer. Get it with %s. Nothing changed", a.podmanHow())
	}
	return m, err
}

// shareAdd is kp share add.
func (a *App) shareAdd(ctx context.Context, name string, wants []string) error {
	m, err := a.canShare()
	if err != nil {
		return err
	}
	if name, err = share.CheckName(name); err != nil {
		return err
	}
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	var dirs []string
	for _, want := range wants {
		dir, err := a.shareFolder(l, name, want)
		if err != nil {
			return err
		}
		dirs = append(dirs, dir)
	}
	var who share.Person
	added := false
	s, err := a.changeShare(func(s *share.List) error {
		// the first person turns the sharing on; after kp share off, a new
		// one must not let the others in again
		if s.On = s.On || len(s.People) == 0; s.On {
			if err := a.shareReady(); err != nil {
				return err
			}
		}
		p := s.Find(name)
		if p == nil {
			s.People = append(s.People, share.Person{ID: project.NewID(), Name: name})
			p, added = &s.People[len(s.People)-1], true
		}
		p.Folders = once(append(p.Folders, dirs...))
		who = *p
		return nil
	})
	if err != nil {
		return err
	}
	folders := a.searchNames(foldersOf(who))
	if !s.On {
		fmt.Fprintf(a.Out, "✓ %s is on your list, for %s. You do not share the search now. To share it again: kp share on\n", name, folders)
		return nil
	}
	if err := a.shareStart(ctx, m, s.Address); err != nil {
		return fmt.Errorf("%s is on your list now, but the search does not run yet: %w. kingo-pod tries again every minute, and kp share says how it is. %s's search key: kp share show %s", name, err, name, quoteArg(name))
	}
	fmt.Fprintf(a.Out, "✓ %s can search %s.\n", name, folders)
	a.sayShareLeft(a.Err, who)
	if !added {
		fmt.Fprintf(a.Out, "  The search key stays the same. To see it again: kp share show %s\n", quoteArg(name))
		return nil
	}
	return a.sayAccess(who, s.Address)
}

// shareReady makes the service that keeps the search running, before the
// list of people changes: without it, nothing does. While nobody is on the
// list, the service ends at once.
func (a *App) shareReady() error {
	unit := a.Places.UserUnit(share.Service)
	was, none := os.ReadFile(unit)
	if err := fsx.WriteFile(unit, []byte(share.Unit(a.Places.Program(), a.shareEnv())), 0o644, 0o755); err != nil {
		return err
	}
	for _, do := range []string{"daemon-reload", "enable"} {
		if err := a.shareService(do); err != nil {
			if none != nil {
				os.Remove(unit)
			} else { // the one of before keeps the search running after a restart
				fsx.WriteFile(unit, was, 0o644, 0o755)
			}
			return fmt.Errorf("%w. Nothing changed", err)
		}
	}
	return nil
}

// shareStart starts the search with the people on the list, its address at
// (nil: none), and then the service that keeps both running: kp does the
// start itself, so that the download and what goes wrong show here, not in
// the service's log. After one that failed, the service tries again. An
// address that does not answer is no error: the search runs all the same.
// One whose web server runs goes on waiting for its certificate.
func (a *App) shareStart(ctx context.Context, m *apps.Manager, at *share.Address) error {
	err := m.SearchUp(ctx, a.Places.SearchAccess(), searchDoor{a: a})
	if err == nil && at != nil {
		if _, silent := a.addressStart(ctx, m, at.Name, false, 15*time.Second); silent != nil {
			fmt.Fprintf(a.Err, "! The search does not answer at %s yet: %v. kingo-pod goes on trying, and kp share says how it is.\n", at.URL(), silent)
		}
	}
	service := a.shareService("restart")
	a.shareLinger(ctx)
	return cmp.Or(err, service)
}

// shareEnv are the variables that tell kingo-pod where its files and the
// programs are, when this terminal has them: the service's systemd may not.
func (a *App) shareEnv() []string {
	var out []string
	for _, name := range []string{"PATH", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if v := a.Getenv(name); filepath.IsAbs(v) {
			out = append(out, name+"="+v)
		}
	}
	return out
}

// shareService tells the user's systemd to do something with the service.
func (a *App) shareService(do string, flags ...string) error {
	args := append([]string{"--user", do}, flags...)
	if do != "daemon-reload" {
		args = append(args, share.Service)
	}
	if err := a.Command("systemctl", args...); err != nil {
		return fmt.Errorf("systemd did not take it (systemctl %s): %w", strings.Join(args, " "), err)
	}
	return nil
}

// shareLinger lets this user's programs run without a login: without it,
// systemd ends them, the search too, with the last session. Everybody may
// turn it on for themselves. With the user's number: without it, loginctl
// asks for the session of this terminal, and not each one has one (tried
// 31 Dec 2026: "No such device or address").
func (a *App) shareLinger(ctx context.Context) {
	if a.lingers(ctx) {
		return
	}
	err := a.Command("loginctl", "enable-linger", strconv.Itoa(os.Getuid()))
	if err == nil && !a.lingers(ctx) {
		err = errors.New("it stayed off")
	}
	if err != nil {
		fmt.Fprintf(a.Err, "! The search ends when you log out: %v. To let it run on, type: sudo loginctl enable-linger $USER\n", err)
	}
}

func (a *App) lingers(ctx context.Context) bool {
	if a.Output == nil {
		return false
	}
	out, err := a.Output(ctx, "loginctl", "show-user", strconv.Itoa(os.Getuid()), "--property=Linger", "--value")
	return err == nil && strings.TrimSpace(string(out)) == "yes"
}

// sayAccess says what p needs to search, for the student to pass on: what
// kp projects search add takes, and any other program for MCP. at is the
// search's address for other computers, nil for none.
func (a *App) sayAccess(p share.Person, at *share.Address) error {
	secret, err := search.Secret(a.Places.SearchSecret())
	if err != nil {
		return err
	}
	mcp := apps.SearchMCP()
	if at != nil {
		mcp = search.MCP(at.URL())
	}
	fmt.Fprintf(a.Out, "\nWhat %s needs:\n", p.Name)
	fmt.Fprintf(a.Out, "  Address     %s\n  Search key  %s\n\n", mcp, search.PersonToken(secret, p.ID))
	if at != nil {
		fmt.Fprintf(a.Out, "• With kingo-pod: kp projects search add %s. It asks for the search key.\n", at.URL())
		fmt.Fprintln(a.Out, "• With another program: the address is an MCP server (HTTP). It takes the key in the header Authorization, after the word Bearer.")
	} else {
		fmt.Fprintln(a.Out, "• The address is an MCP server (HTTP). It takes the key in the header Authorization, after the word Bearer. It answers on this computer only. For other computers, give the search an address: kp share address")
	}
	fmt.Fprintf(a.Out, "• The search key is a password: whoever has it searches these folders. To take it back: kp share remove %s\n", quoteArg(p.Name))
	fmt.Fprintln(a.Out, "• What the agent finds goes to the provider of its model. This computer cannot see which one that is, so agree on it.")
	return nil
}

// sayShareLeft says which folders of people the search goes on without,
// and why: one that is gone, or that became a link.
func (a *App) sayShareLeft(w io.Writer, people ...share.Person) {
	for _, f := range foldersOf(people...) {
		if err := search.Real("", f, false); err != nil {
			fmt.Fprintf(w, "! The search leaves out %s: %v.\n", a.short(f.Dir), err)
		}
	}
}

// shareShow is kp share show.
func (a *App) shareShow(name string) error {
	s, err := share.Load(a.Places.ShareFile())
	if err != nil {
		return err
	}
	p := s.Find(name)
	if p == nil {
		return notShared(s, name)
	}
	fmt.Fprintf(a.Out, "%s can search %s.\n", p.Name, a.searchNames(foldersOf(*p)))
	if !s.On {
		fmt.Fprintln(a.Out, "  But you do not share the search now. To share it again: kp share on")
	}
	return a.sayAccess(*p, s.Address)
}

// notShared is the error for a name that is not on the list.
func notShared(s *share.List, name string) error {
	if len(s.People) == 0 {
		return errors.New("you share the search with nobody. To let a person search a folder: kp share add <person> <documents>")
	}
	var names []string
	for _, p := range s.People {
		names = append(names, p.Name)
	}
	return fmt.Errorf("%s is not on your list. On it: %s", name, andList(names))
}

// shareRemove is kp share remove.
func (a *App) shareRemove(ctx context.Context, name string, wants []string) error {
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	gone := false
	s, err := a.changeShare(func(s *share.List) error {
		p := s.Find(name)
		if p == nil {
			return notShared(s, name)
		}
		for _, want := range wants {
			i := slices.Index(p.Folders, a.full(want))
			if real, err := folder.CheckRead(want, a.folderEnv(l)); i < 0 && err == nil {
				i = slices.Index(p.Folders, real.Dir)
			}
			if i < 0 {
				return fmt.Errorf("%s cannot search %s anyway. On the list for %s: %s", p.Name, a.short(a.full(want)), p.Name, a.searchNames(foldersOf(*p)))
			}
			p.Folders = slices.Delete(p.Folders, i, i+1)
		}
		if gone = len(wants) == 0 || len(p.Folders) == 0; gone {
			s.People = slices.DeleteFunc(s.People, func(q share.Person) bool { return q.ID == p.ID })
		}
		s.On = s.On && len(s.People) > 0
		return nil
	})
	if err != nil {
		return err
	}
	if len(s.People) == 0 {
		err = a.shareEnd(ctx)
	} else {
		err = a.syncSearch(ctx)
	}
	if err != nil {
		return err
	}
	if gone {
		fmt.Fprintf(a.Out, "✓ %s cannot search your documents any more: the search key opens nothing now. Your documents stay as they are.\n", name)
	} else {
		fmt.Fprintf(a.Out, "✓ %s can search only %s now.\n", name, a.searchNames(foldersOf(*s.Find(name))))
	}
	if len(s.People) == 0 {
		fmt.Fprintln(a.Out, "Nobody is on your list now, so kingo-pod stopped sharing the search.")
		a.sayAddressStays(s.Address)
		a.sayLingers(ctx)
	}
	return nil
}

// shareOn is kp share on.
func (a *App) shareOn(ctx context.Context) error {
	m, err := a.canShare()
	if err != nil {
		return err
	}
	s, err := a.changeShare(func(s *share.List) error {
		if len(s.People) == 0 {
			return notShared(s, "")
		}
		s.On = true
		return a.shareReady()
	})
	if err != nil {
		return err
	}
	if err := a.shareStart(ctx, m, s.Address); err != nil {
		return fmt.Errorf("you share the search again, but it does not run yet: %w. kingo-pod tries again every minute, and kp share says how it is", err)
	}
	fmt.Fprintf(a.Out, "✓ You share the document search with %s. It runs all the time now, also after a restart of this computer. To stop: kp share off\n", sharedWith(s.People))
	a.sayShareLeft(a.Err, s.People...)
	return nil
}

// shareOff is kp share off. It does all its steps also when the list says
// that the search is not shared: one before may have ended halfway.
func (a *App) shareOff(ctx context.Context) error {
	was := a.shared()
	if err := a.shareEnd(ctx); err != nil {
		return err
	}
	if !was.On {
		fmt.Fprintln(a.Out, "You do not share the document search.")
		return nil
	}
	fmt.Fprintf(a.Out, "✓ You do not share the document search any more. The list stays, with %s, and so does what the search noted of the documents. To share it again: kp share on\n", sharedWith(was.People))
	a.sayLingers(ctx)
	return nil
}

// shareEnd ends the sharing: nobody on the list can search any more, the
// search stops when no project uses it (syncSearch), its address does not
// answer any more, and the service goes.
// What goes wrong at one step does not hold up the next, and each can be
// done again.
func (a *App) shareEnd(ctx context.Context) error {
	var off error
	if s, err := share.Load(a.Places.ShareFile()); err != nil || s.On {
		_, off = a.changeShare(func(s *share.List) error { s.On = false; return nil })
	}
	return cmp.Or(off, a.syncSearch(ctx), a.addressEnd(ctx), a.removeShareService())
}

// removeShareService takes the service away.
func (a *App) removeShareService() error {
	unit := a.Places.UserUnit(share.Service)
	if _, err := os.Lstat(unit); err != nil {
		return nil
	}
	disabled := a.shareService("disable", "--now")
	if err := os.Remove(unit); err != nil {
		return err
	}
	return cmp.Or(disabled, a.shareService("daemon-reload"))
}

// sayLingers names what may stay after the sharing: kp cannot tell whether
// another program of the student needs it too.
func (a *App) sayLingers(ctx context.Context) {
	if a.lingers(ctx) {
		fmt.Fprintln(a.Out, "  Your programs may still run on this computer after you log out, as the search needed it. If nothing else of yours does: loginctl disable-linger")
	}
}

// uninstallShare ends the sharing at kp uninstall: a kingo-pod that comes
// again shares nothing until kp share on. The list of people goes with
// kingo-pod's data only.
func (a *App) uninstallShare(ctx context.Context) {
	_, noList := os.Lstat(a.Places.ShareFile())
	_, noUnit := os.Lstat(a.Places.UserUnit(share.Service))
	if noList != nil && noUnit != nil {
		return // it never shared
	}
	was := a.shared()
	if err := a.shareEnd(ctx); err != nil {
		fmt.Fprintf(a.Err, "! %v\n", err)
	}
	if was.On {
		fmt.Fprintf(a.Out, "✓ You do not share the document search with %s any more.\n", sharedWith(was.People))
		a.sayLingers(ctx)
	}
}

// shareList is kp share.
func (a *App) shareList(ctx context.Context) error {
	s, err := share.Load(a.Places.ShareFile())
	if err != nil {
		return err
	}
	if len(s.People) == 0 {
		fmt.Fprintln(a.Out, "You share the document search with nobody. To let a person search a folder: kp share add <person> <documents>")
		a.sayAddressStays(s.Address)
		return nil
	}
	if s.On {
		fmt.Fprintln(a.Out, "These people can search your documents:")
	} else {
		fmt.Fprintln(a.Out, "These people are on your list, but you do not share the search now. To share it again: kp share on")
	}
	w := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
	for _, p := range s.People {
		fmt.Fprintf(w, "  %s\t%s\n", p.Name, a.searchNames(foldersOf(p)))
	}
	w.Flush()
	a.sayShareLeft(a.Out, s.People...)
	if !s.On {
		return nil
	}
	a.sayAddress(s.Address)
	sl := a.lookAtFolders(ctx, foldersOf(s.People...), 10*time.Second)
	if sl.err == nil && sl.done && !sl.running {
		fmt.Fprintf(a.Out, "! The search does not run now. To start it: kp share on. What went wrong before: journalctl --user -u %s\n", share.Service)
		return nil
	}
	a.checkAddress(ctx, s.Address)
	fmt.Fprintf(a.Out, "Documents: %s\n", a.searchText(sl))
	return nil
}

// shareKeep is kp share keep, which the service runs: it starts the search
// when it does not run as it should, with all that a start looks at
// (apps.SearchUp), and looks again each minute, sooner after a look that
// failed. So the search comes back after a restart of the computer, after a
// crash, and with a folder that was not there at first, such as one of a
// cloud that comes later. One that runs and does not answer, at shareSilent
// looks in a row, starts anew. Each look also brings the list of who may
// search what in line: a kp share off that ended halfway is done then. It
// ends once the search is not shared any more, and at systemd's word after
// the look it is at, so that no start of a container goes on behind a stop.
// While the list cannot be read, nobody on it searches, and it waits.
func (a *App) shareKeep(ctx context.Context) error {
	stop, done := signal.NotifyContext(ctx, syscall.SIGTERM)
	defer done()
	a.shareSaid.Do(func() {}) // this loop says itself what is wrong with the list
	program := a.Places.Program()
	was, _ := os.Stat(program)
	said, silent := "", 0
	soon := a.ShareEvery / 16 // to the next look after one that failed, each time twice as long
	for {
		people, err := share.Load(a.Places.ShareFile())
		if err == nil && len(people.Now()) == 0 {
			return cmp.Or(a.syncSearch(ctx), a.addressEnd(ctx))
		}
		_, werr := a.writeSearchList(false) // also when the list cannot be read: then nobody on it searches
		if err = cmp.Or(err, werr); err == nil {
			err = a.shareLook(ctx, people.Address != nil, &silent)
		}
		say := "The document search runs."
		if err != nil {
			say = "! " + err.Error()
		}
		if say != said {
			fmt.Fprintln(a.Err, say)
			said = say
		}
		wait := a.ShareEvery
		if err == nil {
			soon = a.ShareEvery / 16
		} else if soon < wait {
			wait, soon = soon, 2*soon
		}
		select {
		case <-stop.Done():
			return nil
		case <-time.After(wait):
		}
		// another kp is there, after kp update: it goes on in this one's place
		if now, err := os.Stat(program); err == nil && was != nil && !os.SameFile(was, now) {
			return a.Restart(program, []string{"kp", "share", "keep"})
		}
	}
}

// shareSilent looks in a row without an answer end a search that runs: it
// takes a while to answer after its start.
const shareSilent = 3

// shareLook starts the search unless it runs as it should, is open, and
// answers, and then the same for its address, when it has one. silent
// counts the looks before this one without an answer.
func (a *App) shareLook(ctx context.Context, address bool, silent *int) error {
	m, err := a.manager("")
	if err != nil {
		return err
	}
	if err := a.searchLookAgain(ctx, m, silent); err != nil || !address {
		return err
	}
	return a.addressLook(ctx, m)
}

// searchLookAgain is shareLook for the search itself.
func (a *App) searchLookAgain(ctx context.Context, m *apps.Manager, silent *int) error {
	access, door := a.Places.SearchAccess(), searchDoor{a: a}
	runs, err := m.SearchRuns(ctx, access, door)
	if err != nil {
		return err
	}
	if runs && search.IsOpen(access) {
		if m.SearchAnswers(ctx) {
			*silent = 0
			return nil
		}
		if *silent++; *silent < shareSilent {
			return nil
		}
		if _, err := m.SearchStop(ctx); err != nil {
			return err
		}
	}
	*silent = 0
	return m.SearchUp(ctx, access, door)
}
