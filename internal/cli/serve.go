package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
	"github.com/skkgsb/kingo-pod/v2/internal/serve"
)

// The document search for other people (Frank, 31 Dec 2026: "Die Suche mit
// Kollegen teilen"; 1 Jan 2027: all of it in kp; 2 Jan: a list of folders, as
// kp search is one): for each folder, who else may search it. Each person
// has a search key (package serve), and a service of the user's systemd
// keeps the search running for them, without an agent, after a logout and
// after a restart. The search answers on this computer only (127.0.0.1); for
// the others it has an address (serveaddress.go).

// serveCmd is kp search serve. A folder without add means add.
func (a *App) serveCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "serve",
		Short: "let other people search folders on this computer",
		Long: "Lets other people search folders with documents on this computer, with agents of\n" +
			"their own. For each folder you say who may search it. Each person gets a search\n" +
			"key, and kingo-pod writes the message for you to send them.\n\n" +
			"The search then runs all the time: without an agent, after you log out, and\n" +
			"after a restart. It needs Linux, on a computer that is always on, and an address\n" +
			"at which the others reach it: kp help search serve on.\n\n" +
			"Without a word after it, kp search serve shows the list, and in a terminal lets\n" +
			"you change it.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 0 {
				return a.serveShow(c.Context())
			}
			if w := args[0]; !isPath(w) && a.serving().Called(w) == "" {
				return fmt.Errorf("kp search serve takes add, remove, on or off, not %q. Alone, it shows your list", w)
			}
			return a.serveAdd(c.Context(), args)
		},
	}
	add := &cobra.Command{
		Use:   "add [<folder>...] [<person>...]",
		Short: "let people search a folder, for example: add ~/reports kim",
		Long: "Lets people search a folder with documents on this computer:\n" +
			"  kp search serve add ~/reports kim lee\n\n" +
			"A person is one word, a folder is written with its path. A new person gets a\n" +
			"search key. Let only people search a folder who may read everything in it.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error { return a.serveAdd(c.Context(), args) },
	}
	remove := &cobra.Command{
		Use:   "remove [<folder>...] [<person>...]",
		Short: "take a folder, a person or the address off the list",
		Long: "Takes folders or people off the list:\n" +
			"  kp search serve remove ~/reports kim   kim can no longer search the folder\n" +
			"  kp search serve remove ~/reports       nobody else can search it any more\n" +
			"  kp search serve remove kim             kim can search nothing here any more\n\n" +
			"The folders stay as they are. With the address of this computer, it deletes the\n" +
			"address, its certificate and the API token of Cloudflare.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error { return a.serveRemove(c.Context(), args) },
	}
	off := &cobra.Command{
		Use:   "off",
		Short: "let nobody else search for now; your list stays",
		Args:  cobra.NoArgs,
		RunE:  func(c *cobra.Command, _ []string) error { return a.serveOff(c.Context()) },
	}
	show := &cobra.Command{ // for a script: in a terminal, the menu has it
		Use:    "show <person>",
		Short:  "show the message for a person again",
		Hidden: true,
		Args:   cobra.ExactArgs(1),
		RunE:   func(_ *cobra.Command, args []string) error { return a.showMessage(args[0]) },
	}
	keep := &cobra.Command{ // the service runs it (serve.Unit)
		Use:    "keep",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE:   func(c *cobra.Command, _ []string) error { return a.serveKeep(c.Context()) },
	}
	cmd.AddCommand(add, remove, a.serveOnCmd(), off, show, keep)
	return cmd
}

// changeServing changes the list, and hands the change on to the search under
// the same lock (searchListNow): whom it shuts out gets no answer from then
// on, whatever the command still has to wait for. Or nothing changes: what
// the search's list takes beside this one (the projects, the secret), kp
// reads first, and when it cannot write that list, the one of before is back
// here, with the API token of Cloudflare that it had. What else is left of an
// address that is not on it then goes at the next look (addressEnd).
func (a *App) changeServing(change func(*serve.List) error) (*serve.List, error) {
	unlock, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return nil, err
	}
	defer unlock()
	file := a.Places.ServeFile()
	s, err := serve.Load(file)
	if err != nil {
		return nil, err
	}
	l, err := a.loadProjects()
	if err == nil {
		_, err = search.Secret(a.Places.SearchSecret())
	}
	if err != nil {
		return nil, fmt.Errorf("%w. Nothing changed", err)
	}
	listBack, tokenBack := putBack(file, 0o600, 0o700), putBack(serve.KeyFile(a.Places.ServeAddress()), 0o600, 0o700)
	if err := change(s); err != nil {
		tokenBack() // change may have kept another one (keepAddress)
		return nil, err
	}
	if err = s.Save(file); err == nil {
		_, err = a.searchListNow(l, s, false)
	}
	if err != nil {
		if cmp.Or(listBack(), tokenBack()) == nil {
			err = fmt.Errorf("%w. Nothing changed", err)
		}
		return nil, err
	}
	// The file of a web server that started follows the list: kp search serve
	// remove finds an address there that went only halfway (serve.NameIn). If
	// kp cannot write it, the next start says so (addressFiles).
	if dir := a.Places.ServeAddress(); s.Address != nil && serve.Started(dir) {
		s.Address.Write(dir)
	}
	return s, nil
}

// putBack reads file as it is now, and returns what puts it back, or takes
// it away again when there is none.
func putBack(file string, perm, dirPerm os.FileMode) func() error {
	was, none := os.ReadFile(file)
	return func() error {
		switch {
		case none == nil:
			return fsx.WriteChanged(file, was, perm, dirPerm)
		case !errors.Is(none, fs.ErrNotExist):
			return none
		}
		if err := os.Remove(file); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
}

// errMeanwhile: what kp asked for no longer fits the list.
var errMeanwhile = errors.New("your list changed in another terminal while kingo-pod asked. Your command changed nothing. Type it again")

// serving is the list for everything beside kp search serve itself: one that
// cannot be read lets nobody in, and kp says so once.
func (a *App) serving() *serve.List {
	s, err := serve.Load(a.Places.ServeFile())
	if err != nil {
		a.serveSaid.Do(func() { fmt.Fprintf(a.Err, "! %v. Until it can, nobody on that list searches your documents.\n", err) })
		return &serve.List{Broken: true}
	}
	return s
}

// foldersOf are the folders of people, each once.
func foldersOf(people ...serve.Person) []search.Folder {
	var dirs []string
	for _, p := range people {
		dirs = append(dirs, p.Folders...)
	}
	return search.Folders("", once(dirs))
}

// shortDirs are the folders dirs in a sentence: "~/reports and ~/papers".
func (a *App) shortDirs(dirs []string) string { return andList(each(dirs, a.short)) }

// personNames names people: "kim and park", or "5 people"; "" for none.
func personNames(people []serve.Person) string {
	if len(people) > 3 {
		return fmt.Sprintf("%d people", len(people))
	}
	return andList(namesOf(people))
}

func namesOf(people []serve.Person) []string {
	return each(people, func(p serve.Person) string { return p.Name })
}

// servedFolder is the folder want, as the student typed it, for others to
// search: it passes the rules of a folder that agents read, and nothing of
// its path is hidden. It may be a project or hold one, such as a team's
// folder in which an agent works too: the search reads nothing hidden, so
// no agent's login and nothing of git, and it follows no link.
func (a *App) servedFolder(l *project.List, want string) (string, error) {
	res, err := folder.CheckRead(want, a.folderEnv(l))
	if err != nil {
		return "", err
	}
	if _, err = search.Keep(a.Places.Home, res.Dir); err == nil {
		err = search.Real("", search.Folders("", []string{res.Dir})[0], false)
	}
	if err != nil {
		return "", fmt.Errorf("nobody can search %s: %w", a.short(res.Dir), err)
	}
	return res.Dir, nil
}

// othersCould reports whether other people could search on this computer:
// under Linux on the computer itself, where the search can run all the time
// (WSL ends with its last window).
func (a *App) othersCould() bool { return a.GOOS == "linux" && !a.WSL }

// canServe is nil where others could search, with Podman.
func (a *App) canServe() (*apps.Manager, error) {
	if !a.othersCould() {
		return nil, errors.New("kp search serve needs a computer that runs Linux itself and is always on, such as an office PC. Nothing changed")
	}
	m, err := a.manager("")
	if errors.Is(err, apps.ErrNoPodman) {
		return nil, fmt.Errorf("the document search runs in Podman, which is not on this computer. Get it with %s. Nothing changed", a.podmanHow())
	}
	return m, err
}

// wordsFor sorts words into folders and people, in any order: what has a /
// or begins with ~ or . is a folder, which folderAt finds; any other word is
// a person. A word that could be either is refused: taken for the wrong one,
// it would let somebody search a folder that nobody named. To take a folder
// off the list s, its name alone does, unless a person there has it too:
// nobody new comes on the list then (adds: false).
func (a *App) wordsFor(s *serve.List, words []string, adds bool, folderAt func(string) (string, error)) (dirs, names []string, err error) {
	for _, w := range words {
		listed, person := s.Called(w), s.Find(w) != nil
		switch {
		case isPath(w):
			dir, err := folderAt(w)
			if err != nil {
				return nil, nil, err
			}
			dirs = append(dirs, dir)
		case listed != "" && person:
			return nil, nil, fmt.Errorf("%s is a person on your list, and a folder too. For the folder, type its path: %s. For the person, take the menu of kp search serve. Nothing changed", w, quoteArg(a.short(listed)))
		case listed != "" && !adds:
			dirs = append(dirs, listed)
		case adds && (listed != "" || !person && isDir(a.full(w))):
			path := "./" + w
			if listed != "" {
				path = a.short(listed)
			}
			return nil, nil, fmt.Errorf("%q would be a person here, but there is a folder of that name too. For the folder, type: %s. Nothing changed", w, quoteArg(path))
		default:
			names = append(names, w)
		}
	}
	return once(dirs), once(names), nil
}

// checkNames are names as the list keeps them.
func checkNames(names []string) ([]string, error) {
	var out []string
	for _, n := range names {
		name, err := serve.CheckName(n)
		if err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return once(out), nil
}

// serveAdd is kp search serve add: it asks for what words leave out.
func (a *App) serveAdd(ctx context.Context, words []string) error {
	const example = "for example: kp search serve add ~/reports kim"
	m, err := a.canServe()
	if err != nil {
		return err
	}
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	s, err := serve.Load(a.Places.ServeFile())
	if err != nil {
		return err
	}
	dirs, names, err := a.wordsFor(s, words, true, func(w string) (string, error) { return a.servedFolder(l, w) })
	if err == nil {
		names, err = checkNames(names)
	}
	switch {
	case err != nil:
		return err
	case len(dirs) == 0 && !a.interactive():
		return usageError{"kp search serve add needs a folder, " + example}
	case len(names) == 0 && !a.interactive():
		return usageError{"kp search serve add needs a person too, " + example}
	}
	if len(dirs) == 0 {
		want, err := a.askFolder("Which folder may "+cmp.Or(andList(names), "others")+" search?", "~/reports")
		if err != nil {
			return err
		}
		dir, err := a.servedFolder(l, want)
		if err != nil {
			return err
		}
		dirs = []string{dir}
	}
	switch {
	case len(names) > 0:
	case len(s.People) > 0 && len(dirs) == 1:
		return a.serveTicks(ctx, m, s, dirs[0])
	default:
		if names, err = a.askNames(dirs); err != nil {
			return err
		}
	}
	return a.admit(ctx, m, dirs, names, nil)
}

// askNames asks who may search dirs.
func (a *App) askNames(dirs []string) ([]string, error) {
	want, err := a.askText("Who may search "+a.shortDirs(dirs)+"? One name or more", "kim lee", nil)
	if err != nil {
		return nil, err
	}
	names, err := checkNames(strings.FieldsFunc(want, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }))
	if err == nil && len(names) == 0 {
		err = errors.New("you named nobody. Nothing changed")
	}
	return names, err
}

// serveTicks asks who may search the folder dir: a list of the people on s
// to tick, and somebody new.
func (a *App) serveTicks(ctx context.Context, m *apps.Manager, s *serve.List, dir string) error {
	var list []choice
	var was []string
	for _, p := range s.People {
		list = append(list, choice{p.Name, p.Name})
		if slices.Contains(p.Folders, dir) {
			was = append(was, p.Name)
		}
	}
	got, err := a.chooseSome("Who may search "+a.short(dir)+"?", append(list, choice{"somebody new", "+"}), was)
	if err != nil {
		return err
	}
	if i := slices.Index(got, "+"); i >= 0 {
		more, err := a.askNames([]string{dir})
		if err != nil {
			return err
		}
		got = once(append(slices.Delete(got, i, i+1), more...))
	}
	off, in := without(was, got...), without(got, was...)
	if len(off)+len(in) == 0 {
		fmt.Fprintln(a.Out, "Nothing changed.")
		return nil
	}
	if len(in) == 0 {
		return a.dismiss(ctx, []string{dir}, off)
	}
	return a.admit(ctx, m, []string{dir}, in, off)
}

// admit lets the people called names search the folders dirs too, which
// passed the rules, and takes them away from those called off in the same
// step: when somebody new comes for the only person, the serving does not
// end in between. The first time, kp asks for the address of this computer
// before anything changes, and the serving begins; after kp search serve
// off, a new person does not let the others in again.
func (a *App) admit(ctx context.Context, m *apps.Manager, dirs, names, off []string) error {
	s, err := serve.Load(a.Places.ServeFile())
	if err != nil {
		return err
	}
	clash := func(s *serve.List) error {
		if one, other := s.Clash(dirs); other != "" {
			return fmt.Errorf("others know a folder here by its name, and both %s and %s are called %s. Rename one of them. Nothing changed", a.short(one), a.short(other), filepath.Base(one))
		}
		return nil
	}
	if err := clash(s); err != nil {
		return err
	}
	if len(off) == 0 && !slices.ContainsFunc(names, func(name string) bool {
		p := s.Find(name)
		return p == nil || len(without(dirs, p.Folders...)) > 0
	}) {
		fmt.Fprintf(a.Out, "%s can search %s already.\n", andList(names), a.shortDirs(dirs))
		return nil
	}
	begins := func(s *serve.List) bool { return !s.On && s.Address == nil && len(s.People) == 0 }
	first, given := begins(s), givenAddress{}
	if first && a.interactive() {
		if given, err = a.askAddress(ctx, m, ""); err != nil {
			return err
		}
	}
	var known, fresh []serve.Person
	var gone []string
	if s, err = a.changeServing(func(s *serve.List) error {
		if err := clash(s); err != nil {
			return err
		}
		if first && !begins(s) {
			return errMeanwhile // with others on the list, who may be shut out
		}
		if s.On = s.On || first; s.On {
			if err := a.serveReady(); err != nil {
				return err
			}
		}
		if given.name != "" {
			if err := a.keepAddress(s, given); err != nil {
				return err
			}
		}
		for _, name := range names {
			if p := s.Find(name); p != nil {
				p.Folders = once(append(p.Folders, dirs...))
				known = append(known, *p)
				continue
			}
			s.People = append(s.People, serve.Person{ID: project.NewID(), Name: name, Folders: dirs})
			fresh = append(fresh, s.People[len(s.People)-1])
		}
		if len(off) > 0 {
			gone = takeAway(s, dirs, off)
		}
		return nil
	}); err != nil {
		return err
	}
	if len(off) > 0 { // also when the search does not start
		a.sayDismissed(ctx, s, dirs, off, gone)
	}
	can := fmt.Sprintf("%s can search %s", andList(names), a.shortDirs(dirs))
	if s.On {
		up, err := a.serveStart(ctx, m, s.Address, given.name != "")
		if err != nil {
			return fmt.Errorf("%s from now on, but %w. The message for each person: kp search serve, then People and their search keys", can, err)
		}
		a.sayAddressUp(ctx, s.Address, up, given.name != "")
	}
	fmt.Fprintf(a.Out, "✓ %s.\n", can)
	switch {
	case !s.On:
		fmt.Fprintln(a.Out, "  But nobody can search here now. To go on: kp search serve on")
	case s.Address == nil:
		fmt.Fprintf(a.Out, "  But only on this computer, at %s. For other computers, give it an address: kp search serve on search.example.org\n", apps.SearchMCP())
	}
	a.sayServeLeft(a.Err, serve.Person{Folders: dirs})
	if len(known) > 0 {
		who := andList(namesOf(known))
		if len(known) == 1 {
			fmt.Fprintf(a.Out, "  The search key of %s stays the same.", who)
		} else {
			fmt.Fprintf(a.Out, "  The search keys of %s stay the same.", who)
		}
		if s.Address != nil {
			types := " types: "
			if len(known) > 1 {
				types = " type: "
			}
			fmt.Fprint(a.Out, " In a project, "+who+types+addLine(s.Address, dirs))
		}
		fmt.Fprintln(a.Out)
	}
	for _, p := range fresh {
		if err := a.sayMessage(p, s.Address); err != nil {
			return err
		}
	}
	if len(fresh) > 0 {
		fmt.Fprintln(a.Out, "\nWhat their agents find goes to the providers of their models. This computer cannot see which ones, so agree on them.")
	}
	return nil
}

// serveReady makes the service that keeps the search running, before the
// list changes: without it, nothing does. While the search serves nobody,
// the service ends at once.
func (a *App) serveReady() error {
	unit := a.Places.UserUnit(serve.Service)
	back := putBack(unit, 0o644, 0o755)
	if err := fsx.WriteFile(unit, []byte(serve.Unit(a.Places.Program(), a.serveEnv())), 0o644, 0o755); err != nil {
		return err
	}
	for _, do := range []string{"daemon-reload", "enable"} {
		if err := a.serveService(do); err != nil {
			back() // the one of before keeps the search running after a restart
			return fmt.Errorf("%w. Nothing changed", err)
		}
	}
	return nil
}

// serveStart starts the search with the folders on the list, the web server
// of its address at (nil: none), and then the service that keeps both
// running: kp does the start itself, so that the downloads and what goes
// wrong show here, not in the service's log. After one that failed, the
// service tries again; err says so, or what to type. An address that does
// not answer is no error of the search: up says so. kp waits for its
// certificate, and for a new address (fresh) as long as the first one takes.
// All of this takes minutes the first time, and another terminal may end
// meanwhile what kp starts here (endedMeanwhile).
func (a *App) serveStart(ctx context.Context, m *apps.Manager, at *serve.Address, fresh bool) (up addressUp, err error) {
	err = m.SearchUp(ctx, a.Places.SearchAccess(), searchDoor{a: a})
	again := false // the web server starts anew, for a new certificate
	if err == nil && at != nil {
		if fresh {
			fmt.Fprintf(a.Err, "kingo-pod starts a web server for %s and waits for its certificate, %.0f minutes at most …\n", at.Name, addressWait.Minutes())
			// without an answer, or with a late certificate, its web server
			// starts anew: it tries at once then, with what is right by now
			was, silent := a.AskAddress(ctx, at.Name)
			again = silent != nil || a.late(was)
		}
		if up.err = m.AddressUp(ctx, a.addressFiles, again); up.err != nil {
			up.cert, _ = a.AskAddress(ctx, at.Name) // the one of before may run on
		}
	}
	if off := a.endedMeanwhile(nil); off != nil {
		// that terminal ends what started here, unless it was interrupted,
		// and no service runs yet that would
		if err := a.endIdleServing(ctx); err != nil {
			again := ". To try again: kp search serve off"
			if strings.Contains(err.Error(), "To try again: ") {
				again = ""
			}
			fmt.Fprintf(a.Err, "! %v%s\n", err, again)
		}
		return up, off
	}
	service := a.serveService("restart")
	a.serveLinger(ctx)
	switch {
	case service != nil && err != nil:
		return up, fmt.Errorf("the search did not start: %w. To try again: kp search serve on", err)
	case service != nil:
		return up, fmt.Errorf("nothing keeps the search running: %w. To try again: kp search serve on", service)
	case err != nil:
		return up, fmt.Errorf("the search did not start: %w. kingo-pod tries again every minute, and kp search serve says how it is", err)
	}
	if at != nil && up.err == nil {
		limit := 15 * time.Second
		if fresh {
			limit = addressWait
		}
		up.cert, up.err = a.addressWaits(ctx, m, at, again, limit)
	}
	if up.err != nil {
		err = a.endedMeanwhile(at)
	}
	return up, err
}

// errOffMeanwhile: a start went on for nobody.
var errOffMeanwhile = errors.New("another terminal turned the search off meanwhile. To go on: kp search serve on")

// endedMeanwhile is an error once the list says no longer what a start is
// for: that others can search here, and at the address at (nil: none). What a
// list says that cannot be read, kp does not know.
func (a *App) endedMeanwhile(at *serve.Address) error {
	s, err := serve.Load(a.Places.ServeFile())
	switch {
	case err != nil:
		return nil
	case !s.Serves():
		return errOffMeanwhile
	case at != nil && (s.Address == nil || s.Address.Name != at.Name):
		return errors.New("another terminal changed the address meanwhile. To see your list: kp search serve")
	}
	return nil
}

// serveEnv are the variables that tell kingo-pod where its files and the
// programs are, when this terminal has them: the service's systemd may not.
func (a *App) serveEnv() []string {
	var out []string
	for _, name := range []string{"PATH", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if v := a.Getenv(name); filepath.IsAbs(v) {
			out = append(out, name+"="+v)
		}
	}
	return out
}

// serveService tells the user's systemd to do something with the service.
func (a *App) serveService(do string, flags ...string) error {
	args := append([]string{"--user", do}, flags...)
	if do != "daemon-reload" {
		args = append(args, serve.Service)
	}
	if err := a.Command("systemctl", args...); err != nil {
		return fmt.Errorf("systemd did not take it (systemctl %s): %w", strings.Join(args, " "), err)
	}
	return nil
}

// serveLinger lets this user's programs run without a login: without it,
// systemd ends them, the search too, with the last session. Everybody may
// turn it on for themselves. With the user's number: without it, loginctl
// asks for the session of this terminal, and not each one has one (tried
// 31 Dec 2026: "No such device or address").
func (a *App) serveLinger(ctx context.Context) {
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

// addLine is what a person types on their laptop to search the folders dirs
// of this computer: with one folder its name too, and with several the
// address alone, for which their kingo-pod lists the folders. The name goes
// into the line only if their kingo-pod reads the same name there.
func addLine(at *serve.Address, dirs []string) string {
	line := at.Name
	if len(dirs) == 1 {
		name := search.Folders("", dirs)[0].Name
		if p, err := search.ParsePlace(line + "/" + name); err == nil && search.Names(p.Folder, name) {
			line += "/" + name
		}
	}
	return "kp search add " + quoteArg(line)
}

// sayMessage writes the message for p, for the student to send on: what
// their kingo-pod takes. at is the address of this computer, nil for none.
func (a *App) sayMessage(p serve.Person, at *serve.Address) error {
	secret, err := search.Secret(a.Places.SearchSecret())
	if err != nil {
		return err
	}
	key := search.PersonToken(secret, p.ID)
	if at == nil {
		fmt.Fprintf(a.Out, "\nThe search key of %s: %s\n", p.Name, key)
		return nil
	}
	names := each(foldersOf(p), func(f search.Folder) string { return f.Name })
	ours := "folder "
	if len(names) > 1 {
		ours = "folders "
	}
	fmt.Fprintf(a.Out, "\nSend this to %s, the way you would send a password:\n\n"+
		"    Your agent can search our %s now.\n"+
		"    1. In your project, type:  %s\n"+
		"    2. Paste your search key:  %s\n", p.Name, ours+andList(names), addLine(at, p.Folders), key)
	return nil
}

// sayServeLeft says which folders of people the search goes on without, and
// why: one that is gone, or that became a link.
func (a *App) sayServeLeft(w io.Writer, people ...serve.Person) {
	for _, f := range foldersOf(people...) {
		if err := search.Real("", f, false); err != nil {
			fmt.Fprintf(w, "! The search leaves out %s: %v.\n", a.short(f.Dir), err)
		}
	}
}

// showMessage is kp search serve show.
func (a *App) showMessage(name string) error {
	s, err := serve.Load(a.Places.ServeFile())
	if err != nil {
		return err
	}
	p := s.Find(name)
	if p == nil {
		return notListed(s, name)
	}
	if !s.On {
		fmt.Fprintln(a.Out, "Nobody can search here now. To go on: kp search serve on")
	}
	return a.sayMessage(*p, s.Address)
}

// notListed is the error for a name that is not on the list.
func notListed(s *serve.List, name string) error {
	if len(s.People) == 0 {
		return errors.New("nobody is on your list. Nothing changed")
	}
	return fmt.Errorf("%s is not on your list. On it: %s", name, andList(namesOf(s.People)))
}

// serveRemove is kp search serve remove.
func (a *App) serveRemove(ctx context.Context, words []string) error {
	s, err := serve.Load(a.Places.ServeFile())
	switch {
	case err != nil:
		return err
	case len(words) == 0 && a.interactive():
		return a.serveShow(ctx)
	case len(words) == 0:
		return usageError{"kp search serve remove needs a folder or a person of your list, for example: kp search serve remove ~/reports kim"}
	case len(words) == 1 && s.Find(words[0]) == nil:
		// without an address on the list, one that did not go all the way
		at := serve.NameIn(a.Places.ServeAddress())
		if s.Address != nil {
			at = s.Address.Name
		}
		if name, err := serve.CheckAddress(words[0]); err == nil && name == at {
			return a.forgetAddress(ctx, name)
		}
	}
	if len(s.People) == 0 {
		return notListed(s, "")
	}
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	dirs, names, err := a.wordsFor(s, words, false, func(w string) (string, error) {
		// by its full path, also one that is gone; else by what it leads to
		for _, dir := range []string{a.full(w), realFolder(w, a.folderEnv(l))} {
			if slices.ContainsFunc(s.People, func(p serve.Person) bool { return slices.Contains(p.Folders, dir) }) {
				return dir, nil
			}
		}
		return "", fmt.Errorf("nobody else searches %s. Nothing changed", a.short(a.full(w)))
	})
	if err != nil {
		return err
	}
	for i, name := range names {
		p := s.Find(name)
		if p == nil {
			return notListed(s, name)
		}
		names[i] = p.Name
		if never := without(dirs, p.Folders...); len(never) > 0 {
			return fmt.Errorf("%s cannot search %s anyway. Nothing changed", p.Name, a.shortDirs(never))
		}
	}
	return a.dismiss(ctx, dirs, names)
}

// realFolder is the folder that want leads to; "" for none that an agent may
// read.
func realFolder(want string, e folder.Env) string {
	res, _ := folder.CheckRead(want, e)
	return res.Dir
}

// takeAway takes the folders dirs away from the people on s called names:
// without names from all of them, and without dirs all that these people
// have. Who has no folder left is off the list (gone): their search key opens
// nothing any more, also when they come on it again.
func takeAway(s *serve.List, dirs, names []string) (gone []string) {
	for i := range s.People {
		p := &s.People[i]
		switch {
		case len(names) > 0 && !slices.Contains(names, p.Name):
		case len(dirs) == 0:
			p.Folders = nil
		default:
			p.Folders = without(p.Folders, dirs...)
		}
	}
	s.People = slices.DeleteFunc(s.People, func(p serve.Person) bool {
		if len(p.Folders) == 0 {
			gone = append(gone, p.Name)
		}
		return len(p.Folders) == 0
	})
	return gone
}

// dismiss takes folders away from people (takeAway). With nobody left on the
// list, and no address, the serving ends.
func (a *App) dismiss(ctx context.Context, dirs, names []string) error {
	var gone []string
	s, err := a.changeServing(func(s *serve.List) error {
		gone = takeAway(s, dirs, names)
		s.On = s.Serves()
		return nil
	})
	if err != nil {
		return err
	}
	if !s.On && len(s.People) == 0 {
		if err := a.endIdleServing(ctx); err != nil {
			return err
		}
	}
	a.sayDismissed(ctx, s, dirs, names, gone)
	return nil
}

// sayDismissed says what takeAway did, which left the list s. Somebody may
// still search a folder that they lost, when others of theirs hold it: a line
// for all people of whom the same is true says so, and what ends it. As
// nobody is in two of these lines, none spoils another.
func (a *App) sayDismissed(ctx context.Context, s *serve.List, dirs, names, gone []string) {
	still := func(name string) (open, outer []string) {
		p := s.Find(name)
		if p == nil {
			return nil, nil
		}
		for _, dir := range dirs {
			for _, f := range p.Folders {
				if holds(f, dir) {
					open, outer = append(open, dir), append(outer, f)
				}
			}
		}
		slices.Sort(outer)
		return once(open), once(outer)
	}
	who := names
	if len(names) == 0 {
		who = namesOf(s.People)
	}
	closed, lines := dirs, []string(nil)
	for _, who := range alike(who, func(name string) string {
		open, outer := still(name)
		return strings.Join(append(append(open, ""), outer...), "\x00")
	}) {
		open, outer := still(who[0])
		if out := without(dirs, open...); len(names) > 0 && len(out) > 0 {
			lines = append(lines, fmt.Sprintf("✓ %s can no longer search %s.", andList(who), a.shortDirs(out)))
		}
		if len(open) > 0 {
			lines = append(lines, fmt.Sprintf("! %s may still search %s %s", andList(who), because(each(open, a.short), each(outer, a.short), "kp search serve remove"), strings.Join(who, " ")))
		}
		closed = without(closed, open...)
	}
	switch {
	case len(names) > 0 || len(closed) == 0:
	case len(closed) == 1:
		fmt.Fprintf(a.Out, "✓ Nobody else can search %s any more. The folder stays as it is.\n", a.short(closed[0]))
	default:
		fmt.Fprintf(a.Out, "✓ Nobody else can search %s any more. The folders stay as they are.\n", a.shortDirs(closed))
	}
	for _, line := range lines {
		fmt.Fprintln(a.Out, line)
	}
	lead := "  "
	if len(dirs) == 0 {
		lead = "✓ "
	}
	if len(gone) == 1 {
		fmt.Fprintf(a.Out, "%s%s is off your list: the search key opens nothing any more.\n", lead, gone[0])
	} else if len(gone) > 1 {
		fmt.Fprintf(a.Out, "%s%s are off your list: their search keys open nothing any more.\n", lead, andList(gone))
	}
	if len(s.People) == 0 {
		fmt.Fprintln(a.Out, "  Nobody is on your list now.")
		if s.On {
			fmt.Fprintf(a.Out, "  This computer still answers at %s. To stop that: kp search serve off\n", s.Address.Name)
		} else {
			a.sayLingers(ctx)
		}
	}
}

// serveOff is kp search serve off. It does all its steps also when the list
// says that nobody can search: one before may have ended halfway.
func (a *App) serveOff(ctx context.Context) error {
	was := a.serving()
	if err := a.serveEnd(ctx); err != nil {
		return err
	}
	switch {
	case a.serving().On:
		return errors.New("another terminal turned it on again meanwhile, so others can search here. To end that: kp search serve off")
	case !was.On:
		fmt.Fprintln(a.Out, "Nobody else can search here anyway. Nothing changed.")
		return nil
	}
	stay := "Your list and the search keys stay."
	if was.Address != nil {
		stay = "Your list, the search keys and the address stay."
	}
	fmt.Fprintf(a.Out, "✓ Nobody else can search here now. %s\n  To go on: kp search serve on\n", stay)
	a.sayLingers(ctx)
	return nil
}

// serveEnd turns the serving off: nobody on the list can search any more, and
// what ran for them ends. With a list that cannot be read, too: nobody on it
// searches then.
func (a *App) serveEnd(ctx context.Context) error {
	s, err := serve.Load(a.Places.ServeFile())
	if err == nil && s.On {
		_, err = a.changeServing(func(s *serve.List) error { s.On = false; return nil })
	}
	return cmp.Or(err, a.endIdleServing(ctx)) // which ends nothing while the list says on
}

// endIdleServing ends what ran for the people of a list that is off: the
// search stops when no project uses it (syncSearch), its address does not
// answer any more, and the service ends. What goes wrong at one of these
// steps does not hold up the next, and each can be done again. Each goes by
// the list as it is by then: a step may wait for a download in another
// window, and that window may have turned the serving on again.
func (a *App) endIdleServing(ctx context.Context) error {
	return cmp.Or(a.syncSearch(ctx), a.addressEnd(ctx), a.endServeService())
}

// endServeService turns the service off unless the serving is on, under the
// lock of the list: kp search serve on makes the service under it too. So it
// does not wait for the service to stop, whose look may wait for this lock:
// with the serving off, that look starts nothing any more. The service's
// file stays until kp uninstall: systemd goes by it while the service stops
// (KillMode, serve.Unit).
func (a *App) endServeService() error {
	unlock, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return err
	}
	defer unlock()
	if s, err := serve.Load(a.Places.ServeFile()); err == nil && s.On {
		return nil
	}
	if _, err := os.Lstat(a.Places.UserUnit(serve.Service)); err != nil {
		return nil // nobody else ever searched here
	}
	return a.serveService("disable", "--now", "--no-block")
}

// removeServeService stops the service, waits for its end, and deletes its
// file.
func (a *App) removeServeService() error {
	unit := a.Places.UserUnit(serve.Service)
	if _, err := os.Lstat(unit); err != nil {
		return nil
	}
	disabled := a.serveService("disable", "--now")
	if err := os.Remove(unit); err != nil {
		return err
	}
	return cmp.Or(disabled, a.serveService("daemon-reload"))
}

// sayLingers names what may stay after the serving: kp cannot tell whether
// another program of the student needs it too.
func (a *App) sayLingers(ctx context.Context) {
	if a.lingers(ctx) {
		fmt.Fprintln(a.Out, "  Your programs may still run on this computer after you log out, as the search needed it. If nothing else of yours does: loginctl disable-linger")
	}
}

// uninstallServe ends the serving at kp uninstall: a kingo-pod that comes
// again lets nobody in until kp search serve on. The list goes with
// kingo-pod's data only.
func (a *App) uninstallServe(ctx context.Context) {
	_, noList := os.Lstat(a.Places.ServeFile())
	_, noUnit := os.Lstat(a.Places.UserUnit(serve.Service))
	if noList != nil && noUnit != nil {
		return // nobody else ever searched here
	}
	was := a.serving()
	if err := cmp.Or(a.serveEnd(ctx), a.removeServeService()); err != nil { // the service in any case
		fmt.Fprintf(a.Err, "! %v\n", err)
	}
	if was.On {
		fmt.Fprintln(a.Out, "✓ Nobody else can search on this computer any more.")
		a.sayLingers(ctx)
	}
}

// answersAt says where the search answers others: at is its address, nil
// for none.
func answersAt(at *serve.Address) string {
	if at == nil {
		return "on this computer only"
	}
	where := "at " + at.Name
	if len(at.From) > 0 {
		where += ", from " + andList(at.From) + " only"
	}
	return where
}

// servingTitle says, above the list s, who can search here.
func servingTitle(s *serve.List) string {
	switch {
	case !s.On && len(s.People) > 0:
		return "Nobody else can search here now. Your list is still there"
	case !s.On:
		return "Nobody else can search here now"
	case len(s.People) == 0:
		return "This computer answers " + answersAt(s.Address) + ", but nobody may search yet"
	}
	return "Others search here, " + answersAt(s.Address)
}

// serveShow is kp search serve alone: the list, in a terminal as a menu, and
// what is wrong now, if anything is.
func (a *App) serveShow(ctx context.Context) error {
	m, err := a.canServe()
	if err != nil {
		return err
	}
	s, err := serve.Load(a.Places.ServeFile())
	if err != nil {
		return err
	}
	if s.Address == nil { // one that did not go all the way goes now
		if err := a.addressEnd(ctx); err != nil {
			fmt.Fprintf(a.Err, "! %v.\n", upper(err.Error()))
		}
	}
	if len(s.People) == 0 && s.Address == nil {
		if !a.interactive() {
			fmt.Fprintln(a.Out, "Nobody else can search here. To let a person search a folder: kp search serve add ~/reports kim")
			return nil
		}
		fmt.Fprintln(a.Out, "Nobody else can search here yet. kingo-pod asks for a folder, the people, an address in a domain of yours, and the API token of Cloudflare for it.")
		return a.serveAdd(ctx, nil)
	}
	a.sayServeLeft(a.Out, s.People...)
	folders := foldersOf(s.People...)
	var sl *searchLook
	if s.On {
		sl = a.lookAtFolders(ctx, nil, folders, 10*time.Second)
		sl.serves = true
		if sl.err == nil && sl.done && !sl.running {
			fmt.Fprintf(a.Out, "! The search does not run now. To start it: kp search serve on. What went wrong before: journalctl --user -u %s\n", serve.Service)
			sl = nil // which says all of it
		} else {
			a.checkAddress(ctx, m, s.Address)
		}
	}
	var rows [][]string
	for _, f := range folders {
		row := []string{a.short(f.Dir)}
		if sl != nil {
			row = append(row, sl.state(f, !a.interactive()))
		}
		var who []string
		for _, p := range s.People {
			if slices.Contains(p.Folders, f.Dir) {
				who = append(who, p.Name)
			}
		}
		rows = append(rows, append(row, strings.Join(who, ", ")))
	}
	lines := columns(rows)
	if a.interactive() {
		return a.serveMenu(ctx, m, s, folders, lines)
	}
	if len(lines) == 0 {
		fmt.Fprintln(a.Out, servingTitle(s)+".")
		return nil
	}
	fmt.Fprintln(a.Out, servingTitle(s)+":")
	for _, line := range lines {
		fmt.Fprintln(a.Out, "  "+line)
	}
	return nil
}

// serveMenu is the list s as a menu: folders, each with its line.
func (a *App) serveMenu(ctx context.Context, m *apps.Manager, s *serve.List, folders []search.Folder, lines []string) error {
	var list []choice
	if !s.On {
		on := "Go on"
		if s.Address != nil {
			on += ", at " + s.Address.Name
		}
		list = append(list, choice{on, "on"})
	}
	for i, f := range folders {
		list = append(list, choice{lines[i], f.Dir})
	}
	if len(folders) > 0 {
		list = append(list, choice{"+ Add another folder", "+"}, choice{"People and their search keys", "people"})
	} else {
		list = append(list, choice{"+ Add a folder", "+"})
	}
	if s.Address == nil {
		list = append(list, choice{"Give this computer an address for the others", "address"})
	}
	if s.On {
		list = append(list, choice{"Stop for now", "off"})
	} else if s.Address != nil {
		list = append(list, choice{"Delete the address and its API token", "forget"})
	}
	picked, err := a.choose(servingTitle(s), list)
	if err != nil {
		return err
	}
	switch picked {
	case "on", "address": // without an address, it asks for one
		return a.serveOn(ctx, "", nil, s)
	case "+":
		return a.serveAdd(ctx, nil)
	case "people":
		return a.servePeople(ctx, s)
	case "off":
		return a.serveOff(ctx)
	case "forget":
		return a.forgetAddress(ctx, s.Address.Name)
	}
	return a.serveTicks(ctx, m, s, picked)
}

// servePeople is the menu of the people on s.
func (a *App) servePeople(ctx context.Context, s *serve.List) error {
	var rows [][]string
	for _, p := range s.People {
		rows = append(rows, []string{p.Name, a.shortDirs(p.Folders)})
	}
	var list []choice
	for i, line := range columns(rows) {
		list = append(list, choice{line, s.People[i].Name})
	}
	name, err := a.choose("Your people", list)
	if err != nil {
		return err
	}
	picked, err := a.choose("What do you want to do with "+name+"?", []choice{
		{"Show the message for " + name + " again", "show"},
		{"Give " + name + " a new search key", "key"},
		{"Take " + name + " off the list", "off"},
	})
	switch {
	case err != nil:
		return err
	case picked == "off":
		return a.dismiss(ctx, nil, []string{name})
	case picked == "key":
		return a.newPersonKey(name)
	}
	return a.showMessage(name)
}

// newPersonKey gives the person called name another search key.
func (a *App) newPersonKey(name string) error {
	if _, err := a.changeServing(func(s *serve.List) error {
		p := s.Find(name)
		if p == nil {
			return notListed(s, name)
		}
		p.ID = project.NewID() // which the key is made of
		return nil
	}); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ The old search key of %s opens nothing any more.\n", name)
	return a.showMessage(name)
}

// serveKeep is kp search serve keep, which the service runs: it starts the
// search when it does not run as it should, with all that a start looks at
// (apps.SearchUp), and looks again each minute, sooner after a look that
// failed. So the search comes back after a restart of the computer, after a
// crash, and with a folder that was not there at first, such as one of a
// cloud that comes later. One that runs and does not answer, at serveSilent
// looks in a row, starts anew. Each look also brings the list of who may
// search what in line: a kp search serve off that ended halfway is done then.
// It ends once the search serves nobody any more, and at systemd's word after
// the look it is at, so that no start of a container goes on behind a stop.
// While the list cannot be read, nobody on it searches, and it waits.
func (a *App) serveKeep(ctx context.Context) error {
	stop, done := signal.NotifyContext(ctx, syscall.SIGTERM)
	defer done()
	a.serveSaid.Do(func() {}) // this loop says itself what is wrong with the list
	program := a.Places.Program()
	was, _ := os.Stat(program)
	said, silent := "", 0
	soon := a.ServeEvery / 16 // to the next look after one that failed, each time twice as long
	for {
		over, err := a.serveLook(ctx, &silent)
		if over {
			return err
		}
		say := "The document search runs."
		if err != nil {
			say = "! " + err.Error()
		}
		if say != said {
			fmt.Fprintln(a.Err, say)
			said = say
		}
		wait := a.ServeEvery
		if err == nil {
			soon = a.ServeEvery / 16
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
			return a.Restart(program, append([]string{"kp"}, serve.Keep...))
		}
	}
}

// serveSilent looks in a row without an answer end a search that runs: it
// takes a while to answer after its start.
const serveSilent = 3

// serveLook is one look of the service (serveKeep). It brings the list of who
// may search what in line, and starts the search unless it runs as it should,
// is open, and answers, and then the same for its address. With none, it ends
// what is left of one (addressEnd), also when the search did not start. silent
// counts the looks before this one without an answer. over: the search serves
// nobody any more, and what ran for them ends.
func (a *App) serveLook(ctx context.Context, silent *int) (over bool, err error) {
	s, err := serve.Load(a.Places.ServeFile())
	if err == nil && !s.Serves() {
		return true, cmp.Or(a.syncSearch(ctx), a.addressEnd(ctx))
	}
	_, werr := a.writeSearchList(false) // also when the list cannot be read: then nobody on it searches
	if err = cmp.Or(err, werr); err != nil {
		return false, err
	}
	m, err := a.manager("")
	if err != nil {
		return false, err
	}
	err = a.searchLookAgain(ctx, m, silent)
	switch {
	case s.Address == nil:
		return false, cmp.Or(err, a.addressEnd(ctx))
	case err != nil:
		return false, err
	}
	return false, a.addressLook(ctx, m)
}

// searchLookAgain is serveLook for the search itself.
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
		if *silent++; *silent < serveSilent {
			return nil
		}
		if _, err := m.SearchStop(ctx); err != nil {
			return err
		}
	}
	*silent = 0
	return m.SearchUp(ctx, access, door)
}
