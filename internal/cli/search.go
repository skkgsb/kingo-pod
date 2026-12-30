package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

// The document search for the agents of a project (plan 3, part B; Frank,
// 30 Dec 2026): kp projects search on|off, with the folders the student
// chooses, in the project (documents, to begin with) and outside. One
// container searches for every project (apps.SearchUp); each project has
// a token of its own, and kingo-pod's list says which folders it opens
// (internal/search). A course may turn it on for its project ([agents]
// search); what the student chooses counts over it.

// searchWhat is what the search reads, for the student.
const searchWhat = "PDF, Word, PowerPoint, Excel, pictures, scans and text"

// searchGoes says where what an agent finds goes: said when the search is
// turned on, and in the guide.
const searchGoes = "What an agent finds there goes to its model's provider, as all it reads does."

// searchCmd is kp projects search: on and off as the other switches, and
// add and remove for the folders.
func (a *App) searchCmd() *cobra.Command {
	cmd := a.switchCmd("search", "let its agents search your documents, or stop it", a.setSearch)
	cmd.Long = "Lets the agents of a project search your documents: PDF, Word, PowerPoint,\n" +
		"Excel, pictures, scans and text. They ask in their own words, also in another\n" +
		"language, and get the passage, the file and the page. To begin with they\n" +
		"search the folder documents in the project; add gives them one more folder, in\n" +
		"the project or outside, and remove takes one away. The search runs in a\n" +
		"container of its own, without the internet, and reads a new or changed\n" +
		"document by itself. It needs Podman, about 3 GB on the disk and up to 4 GB of\n" +
		"memory. What an agent finds goes to its model's provider, as all it reads\n" +
		"does. A course may turn the search on for its project; what you choose here\n" +
		"counts over it."
	add := &cobra.Command{
		Use:   "add <documents> [<folder>]",
		Short: "give its agents one more folder with documents to search",
		Long: "Gives the agents of a project one more folder with documents to search, and\n" +
			"turns the search on. <documents> is that folder, in the project or outside;\n" +
			"<folder> is the project's, when you are not in it.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			l, p, err := a.switchProject(args[1:], "search add ~/papers")
			if err != nil {
				return err
			}
			return a.addSearchFolder(l, p, args[0])
		},
	}
	remove := &cobra.Command{
		Use:   "remove <documents> [<folder>]",
		Short: "take a folder with documents away from its search",
		Long: "Takes a folder away from the search of a project: its agents no longer find\n" +
			"its documents, within seconds. The documents stay as they are. The search\n" +
			"deletes what it noted of them when it runs next, unless another project\n" +
			"searches the folder.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			l, p, err := a.switchProject(args[1:], "search remove ~/papers")
			if err != nil {
				return err
			}
			return a.removeSearchFolder(cmd.Context(), l, p, args[0])
		},
	}
	cmd.AddCommand(add, remove)
	return cmd
}

// searchOn reports whether p's agents search documents: the student's
// choice, else the course's ([agents] search), in the version on this
// laptop.
func (a *App) searchOn(p *project.Project) bool {
	switch p.Search {
	case "on":
		return true
	case "off":
		return false
	}
	return a.courseAgents(p).Search
}

// searchFolders are the folders p's agents search, when its search is on.
func searchFolders(p *project.Project) []search.Folder {
	return search.Folders(p.Dir, p.SearchFolders)
}

// searchNames are the folders as the student reads them: "~/p/documents
// and ~/papers".
func (a *App) searchNames(folders []search.Folder) string {
	var out []string
	for _, f := range folders {
		out = append(out, a.short(f.Dir))
	}
	return andList(out)
}

// setSearch turns the search of p's agents on or off, from their next
// start. With on, it makes the folder in the project that the search
// begins with, so that the student sees where the documents go, and the
// project gets a new token (project.SearchRound). With off, the search
// forgets the documents (searchForgets).
func (a *App) setSearch(ctx context.Context, l *project.List, p *project.Project, on bool) error {
	had := a.searchOn(p)
	folders := searchFolders(p)
	if on {
		if err := a.searchFoldersReady(p, folders, len(p.SearchFolders) == 0); err != nil {
			return err
		}
	}
	if want := onOff(on); p.Search != want { // also the course's: the student's choice counts over a later course's
		p.Search = want
		if on && !had {
			p.SearchRound++
		}
		if err := a.saveProjects(l); err != nil {
			return err
		}
	}
	list, err := a.writeSearchListFor("")
	if err != nil {
		return err
	}
	last := len(list.byToken) == 0
	switch {
	case had && on:
		fmt.Fprintf(a.Out, "The agents of %s search your documents already, in %s.\n", p.Name, a.searchNames(folders))
	case !had && !on:
		fmt.Fprintf(a.Out, "The agents of %s search no documents. Nothing changed.\n", p.Name)
		if last && isDir(a.Places.SearchAccess()) { // what an earlier off could not delete
			if err := a.searchGone(ctx); err != nil {
				fmt.Fprintf(a.Err, "! kingo-pod could not delete what the search noted of your documents earlier: %v.\n", err)
			}
		}
	case on:
		fmt.Fprintf(a.Out, "✓ The agents of %s search your documents in %s from their next start: %s.\n", p.Name, a.searchNames(folders), searchWhat)
		a.saySearch()
	default:
		fmt.Fprintf(a.Out, "✓ The agents of %s search no documents any more. Your documents stay as they are. %s\n", p.Name, a.searchForgets(ctx, last))
		fmt.Fprintln(a.Out, "  To turn it on again: kp projects search on")
	}
	return nil
}

// searchForgets says what becomes of what the search noted of documents
// that left kingo-pod's list. While a project still searches, the search
// deletes it by itself, when it reads the list. With none left (last),
// kingo-pod deletes the search's container and its indexes now.
func (a *App) searchForgets(ctx context.Context, last bool) string {
	if !last {
		return "The search deletes what it noted of them when it runs next, unless another project searches the same folder."
	}
	if err := a.searchGone(ctx); err != nil {
		return fmt.Sprintf("kingo-pod could not delete what the search noted of them: %v. To try again: kp projects search off", err)
	}
	return "No project searches documents now, so kingo-pod deleted the search's container and what it noted of them."
}

// searchGone deletes the search's container and the volume with its
// indexes: no project searches any more. Without Podman on the laptop
// there is neither.
func (a *App) searchGone(ctx context.Context) error {
	if a.DryRun() {
		return nil
	}
	m, err := a.manager("")
	if errors.Is(err, apps.ErrNoPodman) {
		return nil
	}
	if err != nil {
		return err
	}
	return m.SearchRemove(ctx, true)
}

// saySearch says what a student should know when the search comes on.
func (a *App) saySearch() {
	fmt.Fprintln(a.Out, "  One more folder, in the project or outside: kp projects search add <folder>")
	fmt.Fprintf(a.Out, "  The search runs in a container of its own, without the internet. kingo-pod downloads it at the agent's next start (about 1.6 GB), and it takes up to 4 GB of memory while it reads. %s\n", searchGoes)
	fmt.Fprintln(a.Out, "  To turn it off again: kp projects search off")
}

// searchFoldersReady makes sure that the folders of p's search can be
// mounted (search.Real), making one in the project that is missing. The
// folder the search begins with must be right (strict): the student chose
// nothing else. A folder of the student's list that is not gets a line,
// and the search goes on without it.
func (a *App) searchFoldersReady(p *project.Project, folders []search.Folder, strict bool) error {
	for _, f := range folders {
		err := search.Real(p.Dir, f, true)
		switch {
		case err == nil:
		case strict:
			return fmt.Errorf("kingo-pod cannot let the agents search %s: %w", a.short(f.Dir), err)
		default:
			a.saySearchLeft(p, f, err)
		}
	}
	return nil
}

// saySearchLeft says that the search goes on without the folder f of p.
func (a *App) saySearchLeft(p *project.Project, f search.Folder, err error) {
	fmt.Fprintf(a.Err, "! The search of %s leaves out %s: %s. To take it off the list: kp projects search remove %s %s\n",
		p.Name, a.short(f.Dir), strings.TrimPrefix(err.Error(), "it "), quoteArg(a.short(f.Dir)), quoteArg(a.short(p.Dir)))
}

// searchFolder is the folder want, as the student typed it, for the
// search of p, as p's list keeps it (search.Keep): it must be there and
// pass the rules of a folder an agent reads (folder.CheckRead), and may
// not hold the project. A link in a project of l on the way to it is
// refused (search.LinkIn): an agent may have put it there, for the
// student to add.
func (a *App) searchFolder(l *project.List, p *project.Project, want string) (string, error) {
	var projects []string
	for i := range l.Projects {
		projects = append(projects, l.Projects[i].Dir)
	}
	if link := search.LinkIn(a.typed(want), projects); link != "" {
		return "", fmt.Errorf("the agents cannot search %s: %w", a.short(link), search.ErrLink)
	}
	res, err := folder.CheckRead(want, a.folderEnv(a.cwd()))
	if err != nil {
		return "", err
	}
	if res.Dir != p.Dir && folder.Within(p.Dir, res.Dir) {
		return "", fmt.Errorf("%s holds the project %s. Choose a folder in it or beside it", a.short(res.Dir), p.Name)
	}
	kept, err := search.Keep(p.Dir, res.Dir)
	if err != nil {
		return "", fmt.Errorf("the agents cannot search %s: %w", a.short(res.Dir), err)
	}
	f := search.Folder{Kept: kept, Dir: res.Dir}
	if err := search.Real(p.Dir, f, false); err != nil {
		return "", fmt.Errorf("the agents cannot search %s: %w", a.short(res.Dir), err)
	}
	if res.Warning != "" {
		fmt.Fprintln(a.Err, "! "+res.Warning)
	}
	return kept, nil
}

// addSearchFolder gives the search of p one more folder, and turns the
// search on. The folder the search begins with stays only when the
// student's list names it.
func (a *App) addSearchFolder(l *project.List, p *project.Project, want string) error {
	kept, err := a.searchFolder(l, p, want)
	if err != nil {
		return err
	}
	had := a.searchOn(p)
	list := slices.Clone(p.SearchFolders)
	if had && len(list) == 0 {
		list = []string{search.Default} // what they search now stays
	}
	if had && slices.Contains(list, kept) {
		fmt.Fprintf(a.Out, "The agents of %s search %s already.\n", p.Name, a.short(search.Folders(p.Dir, []string{kept})[0].Dir))
		return nil
	}
	if !slices.Contains(list, kept) {
		list = append(list, kept)
	}
	p.Search, p.SearchFolders = "on", list
	if !had {
		p.SearchRound++
	}
	if err := a.saveProjects(l); err != nil {
		return err
	}
	if err := a.writeSearchList(); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ The agents of %s search your documents in %s from their next start: %s.\n", p.Name, a.searchNames(searchFolders(p)), searchWhat)
	if !had {
		a.saySearch()
	}
	return nil
}

// removeSearchFolder takes a folder away from the search of p. want is
// the folder as the student types it, or as the list shows it: a folder
// that is gone is taken off as well, and so is one that became a link,
// by its own path, not by where the link leads.
func (a *App) removeSearchFolder(ctx context.Context, l *project.List, p *project.Project, want string) error {
	if !a.searchOn(p) {
		return fmt.Errorf("the agents of %s search no documents. Nothing changed", p.Name)
	}
	folders := searchFolders(p)
	full := a.full(want)
	i := slices.IndexFunc(folders, func(f search.Folder) bool { return f.Dir == full || f.Kept == want })
	if real, err := folder.CheckRead(want, a.folderEnv(a.cwd())); i < 0 && err == nil {
		full = real.Dir
		i = slices.IndexFunc(folders, func(f search.Folder) bool { return f.Dir == full })
	}
	if i < 0 {
		return fmt.Errorf("the agents of %s do not search %s. They search %s", p.Name, a.short(full), a.searchNames(folders))
	}
	if len(folders) == 1 {
		return fmt.Errorf("%s is the only folder the agents of %s search. To stop the search: kp projects search off", a.short(folders[i].Dir), p.Name)
	}
	gone := folders[i]
	p.SearchFolders = nil
	for _, f := range slices.Delete(folders, i, i+1) {
		p.SearchFolders = append(p.SearchFolders, f.Kept)
	}
	if err := a.saveProjects(l); err != nil {
		return err
	}
	if err := a.writeSearchList(); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ The agents of %s no longer search %s. Its documents stay as they are. %s\n", p.Name, a.short(gone.Dir), a.searchForgets(ctx, false))
	return nil
}

// searchMenu is the menu kp projects, then a project, then the search:
// its folders, one more, or the search off.
func (a *App) searchMenu(ctx context.Context, l *project.List, p *project.Project) error {
	if !a.searchOn(p) {
		return a.setSearch(ctx, l, p, true)
	}
	folders := searchFolders(p)
	list := []choice{{"+ Add a folder with documents", "+"}}
	if len(folders) > 1 {
		for _, f := range folders {
			list = append(list, choice{a.short(f.Dir) + " · take it away", f.Dir})
		}
	}
	list = append(list, choice{"Stop the search", "off"})
	picked, err := a.choose(fmt.Sprintf("The agents of %s search your documents in %s.", p.Name, a.searchNames(folders)), list)
	if err != nil {
		return err
	}
	switch picked {
	case "off":
		return a.setSearch(ctx, l, p, false)
	case "+":
		want, err := a.askText("The folder with the documents", "~/papers", nil)
		if err != nil {
			return err
		}
		if want == "" {
			return errors.New("you gave no folder. Nothing changed")
		}
		return a.addSearchFolder(l, p, want)
	}
	return a.removeSearchFolder(ctx, l, p, picked)
}

// searchList is kingo-pod's list for the document search, from the
// projects as they are on the disk now: for each project with the search
// on, its token and its folders; and mounts, each folder once that can be
// mounted now (search.Real), by its ID. A folder of the project starting
// (an ID; "": none) is made when it is missing in the project, and left
// names its folders that cannot be mounted, with why.
type searchList struct {
	byToken map[string][]search.Folder
	mounts  []apps.SearchFolder
	left    []searchLeft
}

// searchLeft is a folder the search goes on without, and why.
type searchLeft struct {
	f   search.Folder
	err error
}

// readSearchList makes the list. A folder that cannot be mounted now
// stays on the list of its token: the search keeps its index, and tells
// the agent that it cannot be opened.
func (a *App) readSearchList(starting string) (searchList, error) {
	l, err := a.loadProjects()
	if err != nil {
		return searchList{}, err
	}
	out := searchList{byToken: map[string][]search.Folder{}}
	var secret []byte
	for i := range l.Projects {
		p := &l.Projects[i]
		if !a.searchOn(p) || !project.ValidID(p.ID) {
			continue
		}
		if secret == nil {
			if secret, err = search.Secret(a.Places.SearchSecret()); err != nil {
				return searchList{}, err
			}
		}
		folders := searchFolders(p)
		out.byToken[search.Token(secret, p.ID, p.SearchRound)] = folders
		for _, f := range folders {
			if err := search.Real(p.Dir, f, p.ID == starting); err != nil {
				if p.ID == starting {
					out.left = append(out.left, searchLeft{f, err})
				}
				continue
			}
			if !slices.ContainsFunc(out.mounts, func(m apps.SearchFolder) bool { return m.ID == f.ID }) {
				root, rel := projectAbove(l, f.Dir)
				out.mounts = append(out.mounts, apps.SearchFolder{Dir: f.Dir, ID: f.ID, Root: root, Path: rel})
			}
		}
	}
	slices.SortFunc(out.mounts, func(x, y apps.SearchFolder) int { return cmp.Compare(x.ID, y.ID) })
	return out, nil
}

// projectAbove is the folder of the outermost project of l that holds the
// folder dir, and dir's path from there: agents write there, so the
// search's container is asked whether it got that folder
// (apps.SearchFolder). "" for a folder in no project.
func projectAbove(l *project.List, dir string) (root, rel string) {
	for i := range l.Projects {
		if q := l.Projects[i].Dir; q != dir && folder.Within(dir, q) && (root == "" || len(q) < len(root)) {
			root = q
		}
	}
	if root != "" {
		rel, _ = filepath.Rel(root, dir)
	}
	return root, rel
}

// writeSearchList writes kingo-pod's list for the document search anew
// (search.WriteAccess), after a change to a project's search and before
// each start of the search: under the lock of the list of projects, read
// from the disk, so that two kingo-pods that change projects at once
// leave the list of the later one. The search reads it within seconds,
// also while it runs. A laptop where no project ever searched gets no
// file.
func (a *App) writeSearchList() error {
	_, err := a.writeSearchListFor("")
	return err
}

func (a *App) writeSearchListFor(starting string) (searchList, error) {
	unlock, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return searchList{}, err
	}
	defer unlock()
	list, err := a.readSearchList(starting)
	if err != nil {
		return searchList{}, err
	}
	if len(list.byToken) == 0 && !isDir(a.Places.SearchAccess()) {
		return list, nil
	}
	return list, search.WriteAccess(a.Places.SearchAccess(), list.byToken)
}

// documentSearch is the document search at one start of an agent in a
// project that has it.
type documentSearch struct {
	folders []search.Folder // the project's
	token   string
	side    *sideStart // its container's start; nil: none (a dry run, or kingo-pod could not write its list)
}

// names are the folders as the search calls them for the agent.
func (d *documentSearch) names() []string {
	if d == nil {
		return nil
	}
	var out []string
	for _, f := range d.folders {
		out = append(out, f.Name)
	}
	return out
}

// start is the side container to start; nil for none.
func (d *documentSearch) start() *sideStart {
	if d == nil {
		return nil
	}
	return d.side
}

// searchFor gets the document search ready for a start of an agent of p:
// nil when p's agents search no documents. It writes kingo-pod's list
// anew, with p's token, and names the folders the search goes on without.
// In a dry run it writes nothing and starts nothing.
func (a *App) searchFor(p *project.Project) *documentSearch {
	if !a.searchOn(p) {
		// off without kp projects search off, as when the course's new
		// version has no search any more: the project's token leaves the list
		if !a.DryRun() && isDir(a.Places.SearchAccess()) {
			if err := a.writeSearchList(); err != nil {
				fmt.Fprintf(a.Err, "! kingo-pod could not write its list for the document search: %v.\n", err)
			}
		}
		return nil
	}
	d := &documentSearch{folders: searchFolders(p)}
	if a.DryRun() {
		return d
	}
	list, err := a.writeSearchListFor(p.ID)
	if err == nil {
		var secret []byte
		if secret, err = search.Secret(a.Places.SearchSecret()); err == nil {
			d.token = search.Token(secret, p.ID, p.SearchRound)
		}
	}
	if err != nil {
		fmt.Fprintf(a.Err, "! The document search for the agents did not start: %v. The agent starts without it.\n", err)
		return d
	}
	for _, left := range list.left {
		a.saySearchLeft(p, left.f, left.err)
	}
	access := a.Places.SearchAccess()
	d.side = &sideStart{what: "the document search", memory: apps.Search.Memory,
		// the folders as they are when the container is made, which may
		// be after a download and after another kingo-pod's change
		up: func(ctx context.Context, m *apps.Manager) error {
			return m.SearchUp(ctx, access, func() ([]apps.SearchFolder, error) {
				now, err := a.readSearchList(p.ID)
				return now.mounts, err
			})
		}}
	return d
}

// agentSearch adds the way to the document search to out, the agent's way
// to the apps: its MCP server with the project's token, and its port.
func (d *documentSearch) agentSearch(out *agent.Apps) {
	if d == nil || !d.side.answers() {
		return
	}
	if out.MCP == nil {
		out.MCP = map[string]agent.MCP{}
	}
	out.MCP[search.Server] = agent.MCP{URL: apps.SearchMCP(), TokenVar: search.TokenVar, OnlyReads: true}
	out.Env[search.TokenVar] = d.token
	out.Ports = append(out.Ports, apps.SearchPort)
}

// searchLook is what status knows of the document search of a project.
type searchLook struct {
	folders []search.Folder
	running bool
	indexes map[string]apps.SearchIndex
	err     error // apps.ErrNoPodman, or what Podman said
	done    bool  // Podman answered in time
}

// lookAtSearch asks the document search what it read of the folders of p,
// for at most wait; nil when p's agents search no documents.
func (a *App) lookAtSearch(ctx context.Context, p *project.Project, wait time.Duration) *searchLook {
	if p == nil || !a.searchOn(p) {
		return nil
	}
	sl := &searchLook{folders: searchFolders(p)}
	m, err := a.manager("")
	if err != nil {
		sl.err, sl.done = err, true
		return sl
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	sl.indexes, sl.running, sl.err = m.SearchStatus(ctx)
	sl.done = ctx.Err() == nil
	return sl
}

// searchText is the row of the document search in kp status: what it read
// of the project's folders, or when it will.
func (a *App) searchText(sl *searchLook) string {
	in := "in " + a.searchNames(sl.folders)
	switch {
	case errors.Is(sl.err, apps.ErrNoPodman):
		return in + " · the search needs Podman, which is not on this laptop"
	case !sl.done:
		return in + " · Podman did not answer in time"
	case sl.err != nil:
		return fmt.Sprintf("%s · kingo-pod could not ask the search: %v", in, sl.err)
	case !sl.running:
		return in + " · the search starts with the agent"
	}
	var sum apps.SearchIndex
	looked, closed, kinds := true, 0, 0
	for _, f := range sl.folders {
		ix, ok := sl.indexes[f.ID]
		looked = looked && ok && ix.Looked
		if _, shut := ix.Closed[""]; shut {
			closed++
		}
		sum.Read, sum.Waiting, sum.Pages = sum.Read+ix.Read, sum.Waiting+ix.Waiting, sum.Pages+ix.Pages
		sum.Errors = append(sum.Errors, ix.Errors...)
		for _, n := range ix.Unsupported {
			kinds += n
		}
	}
	parts := []string{count(sum.Read, "document") + " read"}
	if sum.Waiting > 0 {
		parts = append(parts, fmt.Sprintf("%d not read yet", sum.Waiting))
	}
	if kinds > 0 {
		parts = append(parts, fmt.Sprintf("%d of a kind it cannot read", kinds))
	}
	if n := len(sum.Errors); n > 0 {
		parts = append(parts, fmt.Sprintf("%d with a problem", n))
	}
	text := strings.Join(parts, ", ") + " " + in
	switch {
	case closed > 0:
		text += fmt.Sprintf(" · %s cannot be opened now", count(closed, "folder"))
	case !looked:
		text += " · it is looking at them now"
	}
	return text
}
