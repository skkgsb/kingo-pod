package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
// Kollegen teilen", steps 1 and 2): each person has a token and folders of
// their own (package share), and a service of the user's systemd keeps the
// search running for them, without an agent, after a logout and after a
// restart. The search still answers on this computer only (127.0.0.1): a
// way in from other computers is step 3.

// shareCmd is kp share.
func (a *App) shareCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "share",
		Short: "let other people search your documents",
		Long: "Lets other people search folders with documents on this computer, with agents of\n" +
			"their own. Each person gets a token, and searches only the folders you name for\n" +
			"them. The search then runs all the time: without an agent, after you log out,\n" +
			"and after a restart. It needs Linux, on a computer that is always on.\n\n" +
			"The search answers on this computer only. From another one, a person needs a\n" +
			"login here, and a tunnel through SSH.\n\n" +
			"Without a word after it, kp share shows who may search what.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return a.shareList(c.Context()) },
	}
	list := &cobra.Command{
		Use:   "list",
		Short: "show who may search what",
		Args:  cobra.NoArgs,
		RunE:  func(c *cobra.Command, _ []string) error { return a.shareList(c.Context()) },
	}
	add := &cobra.Command{
		Use:   "add <person> <documents>...",
		Short: "let a person search a folder with documents",
		Long: "Lets a person search one more folder with documents, or several. A new person\n" +
			"gets a token, which kp share add shows with the settings for their agent. Give\n" +
			"a folder only to people who may read everything in it.",
		Args: cobra.MinimumNArgs(2),
		RunE: func(c *cobra.Command, args []string) error { return a.shareAdd(c.Context(), args[0], args[1:]) },
	}
	remove := &cobra.Command{
		Use:   "remove <person> [<documents>...]",
		Short: "take a folder away from a person, or the person off the list",
		Long: "Takes folders away from a person; without a folder, the person off the list:\n" +
			"their token opens nothing any more, at once. Your documents stay as they are.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error { return a.shareRemove(c.Context(), args[0], args[1:]) },
	}
	show := &cobra.Command{
		Use:   "show <person>",
		Short: "show a person's token again, with the settings for their agent",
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
	cmd.AddCommand(add, remove, list, show, on, off, keep)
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

// sharedFolders are the folders of the people who may search now, each
// once; none for a list that cannot be read, which stops a start of the
// search anyway (searchTokens).
func (a *App) sharedFolders() []search.Folder {
	s, err := share.Load(a.Places.ShareFile())
	if err != nil {
		return nil
	}
	return foldersOf(s.Now())
}

func foldersOf(people []share.Person) []search.Folder {
	var dirs []string
	for _, p := range people {
		for _, dir := range p.Folders {
			if !slices.Contains(dirs, dir) {
				dirs = append(dirs, dir)
			}
		}
	}
	if len(dirs) == 0 {
		return nil // search.Folders gives a project without a list its default
	}
	return search.Folders("", dirs)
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
// of who: it passes the rules of a folder that agents search, holds no
// project, and is no project's own or a hidden one in it (search.Keep).
func (a *App) shareFolder(l *project.List, who, want string) (string, error) {
	res, err := folder.CheckRead(want, a.folderEnv(l))
	if err != nil {
		return "", err
	}
	dir := res.Dir
	for i := range l.Projects {
		p := &l.Projects[i]
		if err := a.holdsProject(dir, p); err != nil {
			return "", err
		}
		if _, err := search.Keep(p.Dir, dir); err != nil {
			return "", fmt.Errorf("%s cannot search %s: %w", who, a.short(dir), err)
		}
	}
	if err := search.Real("", search.Folders("", []string{dir})[0], false); err != nil {
		return "", fmt.Errorf("%s cannot search %s: %w", who, a.short(dir), err)
	}
	return dir, nil
}

// canShare is nil where the search can run all the time: under Linux, with
// Podman.
func (a *App) canShare() (*apps.Manager, error) {
	if a.GOOS != "linux" {
		return nil, errors.New("kp share needs a computer with Linux that is always on. This one is a Mac. Nothing changed")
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
		p := s.Find(name)
		if p == nil {
			s.People = append(s.People, share.Person{ID: project.NewID(), Name: name})
			p, added = &s.People[len(s.People)-1], true
		}
		for _, dir := range dirs {
			if !slices.Contains(p.Folders, dir) {
				p.Folders = append(p.Folders, dir)
			}
		}
		s.On, who = true, *p
		return nil
	})
	if err != nil {
		return err
	}
	if err := a.shareStart(ctx, m, s); err != nil {
		return fmt.Errorf("%s is on the list now, but the search does not run yet: %w. To try again: kp share on", name, err)
	}
	fmt.Fprintf(a.Out, "✓ %s can search %s.\n", name, a.searchNames(foldersOf([]share.Person{who})))
	if !added {
		fmt.Fprintf(a.Out, "  The token stays the same. To see it again: kp share show %s\n", quoteArg(name))
		return nil
	}
	return a.sayAccess(who)
}

// shareStart starts the search with the people on the list, and then the
// service that keeps it running. The start is kp's own, so that the
// download and what goes wrong show here, not in the service's log.
func (a *App) shareStart(ctx context.Context, m *apps.Manager, s *share.List) error {
	if err := m.SearchUp(ctx, a.Places.SearchAccess(), searchDoor{a: a}); err != nil {
		return err
	}
	unit := a.Places.UserUnit(share.Service)
	if err := fsx.WriteFile(unit, []byte(share.Unit(a.Places.Program(), a.shareEnv())), 0o644, 0o755); err != nil {
		return err
	}
	for _, do := range []string{"daemon-reload", "enable", "restart"} {
		if err := a.shareService(do); err != nil {
			return err
		}
	}
	return a.shareLinger(ctx, s)
}

// shareEnv are the variables that tell kingo-pod where its files are, when
// this terminal has them: the service's systemd may not.
func (a *App) shareEnv() []string {
	var out []string
	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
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
func (a *App) shareLinger(ctx context.Context, s *share.List) error {
	if a.lingers(ctx) {
		return nil
	}
	err := a.Command("loginctl", "enable-linger", strconv.Itoa(os.Getuid()))
	if err == nil && !a.lingers(ctx) {
		err = errors.New("it stayed off")
	}
	if err != nil {
		fmt.Fprintf(a.Err, "! The search ends when you log out: %v. To let it run on, type: sudo loginctl enable-linger $USER\n", err)
		return nil
	}
	if s.Linger {
		return nil
	}
	_, err = a.changeShare(func(s *share.List) error { s.Linger = true; return nil })
	return err
}

func (a *App) lingers(ctx context.Context) bool {
	if a.Output == nil {
		return false
	}
	out, err := a.Output(ctx, "loginctl", "show-user", strconv.Itoa(os.Getuid()), "--property=Linger", "--value")
	return err == nil && strings.TrimSpace(string(out)) == "yes"
}

// sayAccess says what p needs to search: for the student to pass on.
func (a *App) sayAccess(p share.Person) error {
	secret, err := search.Secret(a.Places.SearchSecret())
	if err != nil {
		return err
	}
	token := search.PersonToken(secret, p.ID)
	entry, err := json.MarshalIndent(map[string]any{"mcp": map[string]any{"servers": map[string]any{search.Server: map[string]any{
		"type": "remote", "url": apps.SearchMCP(), "oauth": false, "codemode": false,
		"headers": map[string]string{"Authorization": "Bearer " + token},
	}}}}, "  ", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "\nWhat %s needs:\n", p.Name)
	fmt.Fprintf(a.Out, "  Address  %s\n  Token    %s\n", apps.SearchMCP(), token)
	fmt.Fprintf(a.Out, "\nFor OpenCode, in opencode.jsonc:\n  %s\n", entry)
	fmt.Fprintf(a.Out, "\nFor Claude Code, one line in the terminal:\n  claude mcp add --transport http %s %s --header \"Authorization: Bearer %s\"\n", search.Server, apps.SearchMCP(), token)
	fmt.Fprintf(a.Out, "\n• The token is a password: whoever has it searches these folders. To take it back: kp share remove %s\n", quoteArg(p.Name))
	fmt.Fprintln(a.Out, "• What the agent finds goes to the provider of its model. This computer cannot see which one that is, so agree on it.")
	fmt.Fprintf(a.Out, "• The address answers on this computer only. From another one, with a login here, this line opens the way as long as it runs:\n  ssh -N -L %[1]d:127.0.0.1:%[1]d <your name>@<this computer>\n", apps.SearchPort)
	return nil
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
	fmt.Fprintf(a.Out, "%s can search %s.\n", p.Name, a.searchNames(foldersOf([]share.Person{*p})))
	if !s.On {
		fmt.Fprintln(a.Out, "  But you do not share the search now. To share it again: kp share on")
	}
	return a.sayAccess(*p)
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
				return fmt.Errorf("%s cannot search %s anyway. On the list for %s: %s", p.Name, a.short(a.full(want)), p.Name, a.searchNames(foldersOf([]share.Person{*p})))
			}
			p.Folders = slices.Delete(p.Folders, i, i+1)
		}
		if gone = len(wants) == 0 || len(p.Folders) == 0; gone {
			s.People = slices.DeleteFunc(s.People, func(q share.Person) bool { return q.ID == p.ID })
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(s.People) == 0 && s.On {
		if err := a.shareEnd(ctx); err != nil {
			return err
		}
	} else if err := a.syncSearch(ctx); err != nil {
		return err
	}
	if gone {
		fmt.Fprintf(a.Out, "✓ %s cannot search your documents any more: the token opens nothing now. Your documents stay as they are.\n", name)
	} else {
		fmt.Fprintf(a.Out, "✓ %s can search only %s now.\n", name, a.searchNames(foldersOf([]share.Person{*s.Find(name)})))
	}
	if len(s.People) == 0 {
		a.sayShareEnded(s, "Nobody is on your list now, so kingo-pod stopped sharing the search.")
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
		return nil
	})
	if err != nil {
		return err
	}
	if err := a.shareStart(ctx, m, s); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ You share the document search with %s. It runs all the time now, also after a restart of this computer. To stop: kp share off\n", sharedWith(s.People))
	return nil
}

// shareOff is kp share off.
func (a *App) shareOff(ctx context.Context) error {
	s, err := share.Load(a.Places.ShareFile())
	if err != nil {
		return err
	}
	if !s.On {
		fmt.Fprintln(a.Out, "You do not share the document search. Nothing changed.")
		return nil
	}
	if err := a.shareEnd(ctx); err != nil {
		return err
	}
	a.sayShareEnded(s, fmt.Sprintf("✓ You do not share the document search any more. The list stays, with %s. To share it again: kp share on", sharedWith(s.People)))
	return nil
}

// shareEnd ends the sharing: first nobody on the list can search any more,
// then the service goes, and last the search itself, when no project of
// this computer uses it (syncSearch). What goes wrong with the service
// does not keep the search open.
func (a *App) shareEnd(ctx context.Context) error {
	if _, err := a.changeShare(func(s *share.List) error { s.On = false; return nil }); err != nil {
		return err
	}
	_, shut := a.writeSearchList(false)
	service := a.removeShareService()
	return cmp.Or(shut, service, a.syncSearch(ctx))
}

// removeShareService takes the service away.
func (a *App) removeShareService() error {
	unit := a.Places.UserUnit(share.Service)
	if _, err := os.Lstat(unit); err != nil {
		return nil
	}
	err := a.shareService("disable", "--now")
	if err := os.Remove(unit); err != nil {
		return err
	}
	return cmp.Or(err, a.shareService("daemon-reload"))
}

func (a *App) sayShareEnded(s *share.List, line string) {
	fmt.Fprintln(a.Out, line)
	if s.Linger {
		fmt.Fprintln(a.Out, "  Programs of yours may still run on this computer after you log out, which kingo-pod turned on for the search. To turn it off: loginctl disable-linger")
	}
}

// uninstallShare ends the sharing at kp uninstall: a kingo-pod that comes
// again shares nothing until kp share on. The list of people goes with
// kingo-pod's data only.
func (a *App) uninstallShare() {
	if s, err := share.Load(a.Places.ShareFile()); err == nil && s.On {
		if _, err := a.changeShare(func(s *share.List) error { s.On = false; return nil }); err != nil {
			fmt.Fprintf(a.Err, "! %v\n", err)
		}
		a.sayShareEnded(s, fmt.Sprintf("✓ You do not share the document search with %s any more.", sharedWith(s.People)))
	}
	if err := a.removeShareService(); err != nil {
		fmt.Fprintf(a.Err, "! The service that keeps the document search running stays: %v\n", err)
	}
}

// shareList is kp share, and kp share list.
func (a *App) shareList(ctx context.Context) error {
	s, err := share.Load(a.Places.ShareFile())
	if err != nil {
		return err
	}
	if len(s.People) == 0 {
		fmt.Fprintln(a.Out, "You share the document search with nobody. To let a person search a folder: kp share add <person> <documents>")
		return nil
	}
	if s.On {
		fmt.Fprintln(a.Out, "These people can search your documents:")
	} else {
		fmt.Fprintln(a.Out, "These people are on your list, but you do not share the search now. To share it again: kp share on")
	}
	w := tabwriter.NewWriter(a.Out, 0, 0, 2, ' ', 0)
	for _, p := range s.People {
		fmt.Fprintf(w, "  %s\t%s\n", p.Name, a.searchNames(foldersOf([]share.Person{p})))
	}
	w.Flush()
	if !s.On {
		return nil
	}
	sl := a.lookAtFolders(ctx, foldersOf(s.People), 10*time.Second)
	if sl.err == nil && sl.done && !sl.running {
		fmt.Fprintln(a.Out, "! The search does not run now. To start it: kp share on")
		return nil
	}
	fmt.Fprintf(a.Out, "Documents: %s\n", a.searchText(sl))
	return nil
}

// shareKeep is kp share keep, which the service runs: it starts the search
// when it does not run as it should, with all that a start looks at
// (apps.SearchUp), and looks again each minute. So the search comes back
// after a restart of the computer, after a crash, and with a folder that
// was not there at first, such as one of a cloud that comes later. One
// that runs and does not answer, at shareSilent looks in a row, starts
// anew. It ends once the search is not shared any more.
func (a *App) shareKeep(ctx context.Context) error {
	program := a.Places.Program()
	was, _ := os.Stat(program)
	said, silent := "", 0
	for {
		s, err := share.Load(a.Places.ShareFile())
		if err == nil && len(s.Now()) == 0 {
			return nil
		}
		if err == nil {
			err = a.shareLook(ctx, &silent)
		}
		say := "The document search runs."
		if err != nil {
			say = "! " + err.Error()
		}
		if say != said {
			fmt.Fprintln(a.Err, say)
			said = say
		}
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(a.ShareEvery):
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
// answers. silent counts the looks before this one without an answer.
func (a *App) shareLook(ctx context.Context, silent *int) error {
	m, err := a.manager("")
	if err != nil {
		return err
	}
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
