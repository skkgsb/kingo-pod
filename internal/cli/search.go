package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
	"github.com/skkgsb/kingo-pod/v2/internal/share"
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
		"counts over it. add also takes the address of a document search on another\n" +
		"computer, such as your team's, with the key you got for it."
	add := &cobra.Command{
		Use:   "add <documents> [<folder>]",
		Short: "give its agents one more folder, or a search elsewhere",
		Long: "Gives the agents of a project one more folder with documents to search, and\n" +
			"turns the search on. <documents> is that folder, in the project or outside;\n" +
			"<folder> is the project's, when you are not in it.\n\n" +
			"<documents> may also be the https address of a document search on another\n" +
			"computer, such as https://search.example.org. kingo-pod then asks for your\n" +
			"key for it, and nothing starts on this laptop.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(c *cobra.Command, args []string) error {
			l, p, err := a.switchProject(args[1:], "search add ~/papers")
			if err != nil {
				return err
			}
			if search.IsAddress(args[0]) {
				return a.addSearchAt(c.Context(), p, args[0])
			}
			return a.addSearchFolder(l, p, args[0])
		},
	}
	remove := &cobra.Command{
		Use:   "remove <documents> [<folder>]",
		Short: "take a folder, or a search elsewhere, away from it",
		Long: "Takes a folder away from the search of a project: its agents no longer find\n" +
			"its documents, within seconds. The documents stay as they are. The search\n" +
			"deletes what it noted of them when it runs next, unless another project\n" +
			"searches the folder. With the address of a search on another computer, the\n" +
			"agents no longer ask there.",
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			l, p, err := a.switchProject(args[1:], "search remove ~/papers")
			if err != nil {
				return err
			}
			if search.IsAddress(args[0]) {
				return a.removeSearchAt(l, p, args[0])
			}
			return a.removeSearchFolder(l, p, args[0])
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
// project gets a new token (project.SearchRound). With off in the last
// project that searched, the search's container and what it noted go
// (searchEnd).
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
	list, err := a.writeSearchList(false)
	if err != nil {
		return err
	}
	idle := !anyoneSearches(list) && isDir(a.Places.SearchAccess()) // the search's container may be there, for nobody
	last := idle && len(list) == 0                                  // and what the search noted goes too: nobody searches it again
	switch {
	case had && on:
		fmt.Fprintf(a.Out, "The agents of %s search your documents already, in %s.\n", p.Name, a.searchNames(folders))
	case !had && !on:
		fmt.Fprintf(a.Out, "The agents of %s search no documents%s. Nothing changed.\n", p.Name, here(p))
		a.saySearchAt(p)
		if idle { // what an earlier off could not do
			if err := a.searchEnd(ctx); err != nil {
				fmt.Fprintf(a.Err, "! kingo-pod could not delete what the search noted of your documents earlier: %v.\n", err)
			}
		}
	case on:
		a.saySearchOn(p, true)
	default:
		note := searchLater
		if last {
			note = "No project searches documents now, so kingo-pod deleted the search's container and what it noted of them."
			if err := a.searchEnd(ctx); err != nil {
				note = fmt.Sprintf("kingo-pod could not delete what the search noted of them: %v. To try again: kp projects search off", err)
			}
		} else if idle {
			if err := a.searchEnd(ctx); err != nil {
				fmt.Fprintf(a.Err, "! kingo-pod could not stop the document search: %v.\n", err)
			}
		} else if len(list) == 0 {
			note = ""
		}
		fmt.Fprintln(a.Out, strings.TrimSpace(fmt.Sprintf("✓ The agents of %s search no documents%s any more. Your documents stay as they are. %s", p.Name, here(p), note)))
		a.saySearchAt(p)
		fmt.Fprintln(a.Out, "  To turn it on again: kp projects search on")
	}
	return nil
}

// here ends a sentence on the search on this laptop, for a project whose
// agents ask another elsewhere.
func here(p *project.Project) string {
	if len(p.SearchAt) > 0 {
		return " on this laptop"
	}
	return ""
}

// searchLater says what becomes of what the search noted of documents
// that left kingo-pod's list while a project still searches: the search
// deletes it by itself, when it reads the list.
const searchLater = "The search deletes what it noted of them when it runs next, unless another project searches the same folder."

// searchEnd deletes the search's container and the volume with its
// indexes, and then kingo-pod's folder for its list: no project searches
// any more. With people on the list of kp share, who search again after
// kp share on, it only stops the container. It takes the lock of the apps
// and then that of the projects, in the order of a start (apps.SearchUp),
// and does this only when still nobody searches: another kingo-pod may
// have turned a search on, and started it, meanwhile. Without Podman on
// the laptop there is no container.
func (a *App) searchEnd(ctx context.Context) error {
	if a.DryRun() {
		return nil
	}
	m, err := a.manager("")
	if err != nil && !errors.Is(err, apps.ErrNoPodman) {
		return err
	}
	if m != nil {
		release, err := m.Hold()
		if err != nil {
			return err
		}
		defer release()
	}
	unlock, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return err
	}
	defer unlock()
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	list, err := a.searchTokens(l)
	if err != nil || anyoneSearches(list) {
		return err
	}
	if len(list) > 0 {
		if m != nil {
			_, err = m.SearchStop(ctx)
		}
		return err
	}
	if m != nil {
		if err := m.SearchRemove(ctx, true); err != nil {
			return err
		}
	}
	return os.RemoveAll(a.Places.SearchAccess())
}

// searchRests reports whether the search only waits for kp share on: kp share
// off left people on the list, and its container does not run. Then an
// agent's start has nothing to end, and must not wait for the lock of the
// apps, which a download in another window holds for minutes (searchEnd).
func (a *App) searchRests(ctx context.Context) bool {
	if s := a.shared(); s.On || len(s.People) == 0 {
		return false
	}
	m, err := a.manager("")
	if err != nil {
		return false
	}
	on, err := m.SearchOn(ctx)
	return err == nil && !on
}

// syncSearch brings kingo-pod's list for the document search in line with
// the projects and with kp share, after a change that may have taken a
// search away without kp projects search off: its token leaves the list,
// and with nobody left who searches, the search ends (searchEnd).
func (a *App) syncSearch(ctx context.Context) error {
	list, err := a.writeSearchList(false)
	if err != nil {
		return fmt.Errorf("kingo-pod could not write its list for the document search: %w", err)
	}
	if anyoneSearches(list) || !isDir(a.Places.SearchAccess()) {
		return nil
	}
	if err := a.searchEnd(ctx); err != nil && len(list) > 0 {
		return fmt.Errorf("kingo-pod could not stop the document search: %w. To try again: kp share off", err)
	} else if err != nil {
		return fmt.Errorf("kingo-pod could not delete what the document search noted of your documents, which no project searches any more: %w. To try again: kp projects search off", err)
	}
	return nil
}

// saySearchOn says that p's agents search its folders from their next
// start, and with first, what a student should know when the search
// comes on.
func (a *App) saySearchOn(p *project.Project, first bool) {
	fmt.Fprintf(a.Out, "✓ The agents of %s search your documents in %s from their next start: %s.\n", p.Name, a.searchNames(searchFolders(p)), searchWhat)
	if !first {
		return
	}
	fmt.Fprintln(a.Out, "  One more folder, in the project or outside: kp projects search add <folder>")
	fmt.Fprintf(a.Out, "  The search runs in a container of its own, without the internet. kingo-pod downloads it at the agent's next start (about 1.6 GB), and it takes up to 4 GB of memory while it reads. %s\n", searchGoes)
	fmt.Fprintln(a.Out, "  To turn it off again: kp projects search off")
}

// errCloud is why the search cannot have a cloud folder on a Mac: not
// even a file that is there (apps.searchStart).
var errCloud = errors.New("it is in a cloud folder, and macOS does not let Podman, where the search runs, open those")

// inCloud reports whether dir is in a cloud folder, on a Mac: under Linux
// Podman opens those as any other.
func (a *App) inCloud(dir string) bool {
	return a.GOOS == "darwin" && folder.Cloud(dir, a.Places.Home) != ""
}

// searchReal is search.Real for the folder f of p, and refuses a cloud
// folder on a Mac.
func (a *App) searchReal(p *project.Project, f search.Folder, make bool) error {
	if a.inCloud(f.Dir) {
		return errCloud
	}
	if f.Inside() {
		if err := a.ownFolder(p.Dir); err != nil {
			return err
		}
	}
	return search.Real(p.Dir, f, make)
}

// searchFoldersReady makes sure that the folders of p's search can be
// mounted (search.Real), making one in the project that is missing. The
// folder the search begins with must be right (strict): the student chose
// nothing else. A folder of the student's list that is not gets a line,
// and the search goes on without it.
func (a *App) searchFoldersReady(p *project.Project, folders []search.Folder, strict bool) error {
	for _, f := range folders {
		err := a.searchReal(p, f, true)
		switch {
		case err == nil:
		case strict && errors.Is(err, errCloud):
			return fmt.Errorf("kingo-pod cannot let the agents search %s: %w. Give them a folder outside the cloud: kp projects search add <folder>", a.short(f.Dir), err)
		case strict:
			return fmt.Errorf("kingo-pod cannot let the agents search %s: %w", a.short(f.Dir), err)
		default:
			fmt.Fprintln(a.Err, a.searchLeftOut(p, f, strings.TrimPrefix(err.Error(), "it ")))
		}
	}
	return nil
}

// searchLeftOut says that the search goes on without the folder f of p,
// and why. The only folder cannot be taken off the list.
func (a *App) searchLeftOut(p *project.Project, f search.Folder, why string) string {
	todo := "To take it off the list: kp projects search remove " + quoteArg(a.short(f.Dir)) + " " + quoteArg(a.short(p.Dir))
	if len(searchFolders(p)) == 1 {
		todo = "To search another folder: kp projects search add <folder> " + quoteArg(a.short(p.Dir))
	}
	return fmt.Sprintf("! The search of %s leaves out %s: %s. %s", p.Name, a.short(f.Dir), why, todo)
}

// holdsProject is the error for the folder dir when it holds the project p.
func (a *App) holdsProject(dir string, p *project.Project) error {
	if rel, in := folder.Inside(p.Dir, dir); in && rel != "" {
		return fmt.Errorf("%s holds the project %s. Choose a folder in it or beside it", a.short(dir), p.Name)
	}
	return nil
}

// searchFolder is the folder want, as the student typed it, for the
// search of p: it must be there and pass the rules of a folder an agent
// reads (folder.CheckRead), and may not hold the project. What the rules
// warn of in a cloud folder, sessions that break, does not happen in a
// folder of documents; but on a Mac, macOS lets Podman open none
// (apps.searchStart).
func (a *App) searchFolder(l *project.List, p *project.Project, want string) (search.Folder, error) {
	res, err := folder.CheckRead(want, a.folderEnv(l))
	if err != nil {
		return search.Folder{}, err
	}
	dir := res.Dir
	if a.inCloud(dir) {
		to := "a folder outside the cloud, then add that one"
		if !a.inCloud(p.Dir) {
			to = a.short(filepath.Join(p.Dir, search.Default)) + ", or to another folder outside the cloud"
		}
		return search.Folder{}, fmt.Errorf("the agents cannot search %s: %w. Copy the documents to %s", a.short(dir), errCloud, to)
	}
	if err := a.holdsProject(dir, p); err != nil {
		return search.Folder{}, err
	}
	kept, err := search.Keep(p.Dir, dir)
	if err != nil {
		return search.Folder{}, fmt.Errorf("the agents cannot search %s: %w", a.short(dir), err)
	}
	f := search.Folders(p.Dir, []string{kept})[0]
	if err := search.Real(p.Dir, f, false); err != nil {
		return search.Folder{}, fmt.Errorf("the agents cannot search %s: %w", a.short(f.Dir), err)
	}
	return f, nil
}

// addSearchFolder gives the search of p one more folder, and turns the
// search on. The folder the search begins with stays only when the
// student's list names it.
func (a *App) addSearchFolder(l *project.List, p *project.Project, want string) error {
	f, err := a.searchFolder(l, p, want)
	if err != nil {
		return err
	}
	had := a.searchOn(p)
	list := slices.Clone(p.SearchFolders)
	if had && len(list) == 0 {
		list = []string{search.Default} // what they search now stays
	}
	if had && slices.Contains(list, f.Kept) {
		fmt.Fprintf(a.Out, "The agents of %s search %s already.\n", p.Name, a.short(f.Dir))
		return nil
	}
	if !slices.Contains(list, f.Kept) {
		list = append(list, f.Kept)
	}
	p.Search, p.SearchFolders = "on", list
	if !had {
		p.SearchRound++
	}
	if err := a.saveProjects(l); err != nil {
		return err
	}
	if _, err := a.writeSearchList(false); err != nil {
		return err
	}
	a.saySearchOn(p, !had)
	return nil
}

// removeSearchFolder takes a folder away from the search of p. want is
// the folder as the student types it, or as the list shows it: a folder
// that is gone is taken off as well, and so is one that became a link,
// by its own path, not by where the link leads. A full path counts
// before a name of the list: papers, typed in the home folder, is
// ~/papers.
func (a *App) removeSearchFolder(l *project.List, p *project.Project, want string) error {
	if !a.searchOn(p) {
		return fmt.Errorf("the agents of %s search no documents%s. Nothing changed", p.Name, here(p))
	}
	folders := searchFolders(p)
	full := a.full(want)
	i := slices.IndexFunc(folders, func(f search.Folder) bool { return f.Dir == full })
	if i < 0 {
		i = slices.IndexFunc(folders, func(f search.Folder) bool { return f.Kept == want })
	}
	if real, err := folder.CheckRead(want, a.folderEnv(l)); i < 0 && err == nil {
		full = real.Dir
		i = slices.IndexFunc(folders, func(f search.Folder) bool { return f.Dir == full })
	}
	if i < 0 {
		return fmt.Errorf("the agents of %s do not search %s. They search %s", p.Name, a.short(full), a.searchNames(folders))
	}
	if len(folders) == 1 {
		return fmt.Errorf("%s is the only folder the agents of %s search. To stop the search: kp projects search off", a.short(folders[i].Dir), p.Name)
	}
	// with two folders or more, the project's list names each
	p.SearchFolders = slices.Delete(p.SearchFolders, i, i+1)
	if err := a.saveProjects(l); err != nil {
		return err
	}
	if _, err := a.writeSearchList(false); err != nil {
		return err
	}
	fmt.Fprintf(a.Out, "✓ The agents of %s no longer search %s. Its documents stay as they are. %s\n", p.Name, a.short(folders[i].Dir), searchLater)
	return nil
}

// searchChoices are the lines of the search's menu (searchMenu), for a
// project whose agents search folders, ask searches elsewhere, or both.
func (a *App) searchChoices(folders []search.Folder, elsewhere []string) []choice {
	list := []choice{{"+ Add a folder with documents", "+"}, {"+ Add a search on another computer", "+at"}}
	for _, at := range elsewhere {
		list = append(list, choice{at + " · stop asking there", at})
	}
	if len(folders) == 0 { // only elsewhere
		return list
	}
	if len(folders) > 1 {
		for _, f := range folders {
			list = append(list, choice{a.short(f.Dir) + " · take it away", f.Dir})
		}
	}
	if a.GOOS == "darwin" {
		list = append(list, choice{moreMemoryChoice, "memory"})
	}
	list = append(list, choice{"Stop the search", "off"})
	return list
}

// searchMenu is the menu kp projects, then a project, then the search: its
// folders and the searches elsewhere, one more of either, or the search off;
// for a project without any, which of the two comes first.
func (a *App) searchMenu(ctx context.Context, l *project.List, p *project.Project) error {
	var folders []search.Folder
	var in []string
	if a.searchOn(p) {
		folders = searchFolders(p)
		in = append(in, "search your documents in "+a.searchNames(folders))
	}
	at := p.SearchAt
	if len(at) > 0 {
		in = append(in, "ask the document search at "+andList(at))
	}
	title := "The agents of " + p.Name + " " + strings.Join(in, ", and ") + "."
	list := a.searchChoices(folders, at)
	if len(in) == 0 {
		title = "Where should the agents of " + p.Name + " search documents?"
		list = []choice{{"In a folder on this laptop, to begin with " + search.Default + " in the project", "on"}, {"With a search on another computer, such as your team's", "+at"}}
	}
	picked, err := a.choose(title, list)
	if err != nil {
		return err
	}
	if search.IsAddress(picked) {
		return a.removeSearchAt(l, p, picked)
	}
	switch picked {
	case "on":
		return a.setSearch(ctx, l, p, true)
	case "+at":
		want, err := a.askText("The address of the search", "https://search.example.org", nil)
		if err != nil {
			return err
		}
		if want == "" {
			return errors.New("you gave no address. Nothing changed")
		}
		return a.addSearchAt(ctx, p, want)
	case "off":
		return a.setSearch(ctx, l, p, false)
	case "memory":
		m, err := a.manager("")
		if errors.Is(err, apps.ErrNoPodman) {
			return fmt.Errorf("%w. Get it with %s", err, a.podmanHow())
		}
		if err != nil {
			return err
		}
		var own *apps.Course // the project's apps, when it has some
		if c, err := a.projectApps(p); err == nil {
			own = &c
		}
		return a.moreMemory(ctx, m, l, own)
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
	return a.removeSearchFolder(l, p, picked)
}

// searchToken is a project whose agents search, or a person on the list of
// kp share, with the token and the folders: a row of kingo-pod's list of
// who may search what.
type searchToken struct {
	project string // its ID; "" for a person
	// token opens the folders; "" opens nothing: a person's, while the
	// search is not shared (kp share off). The search then keeps what it
	// noted of the folders, for kp share on.
	token   string
	folders []search.Folder
}

// anyoneSearches reports whether a row of list opens folders.
func anyoneSearches(list []searchToken) bool {
	return slices.ContainsFunc(list, func(t searchToken) bool { return t.token != "" })
}

// searchTokens are the projects of l whose agents search, and the people
// on the list of kp share. A folder that cannot be mounted now stays with
// its token: the search keeps its index, and tells the agent that it
// cannot be opened.
func (a *App) searchTokens(l *project.List) ([]searchToken, error) {
	shared := a.shared()
	var out []searchToken
	if shared.Broken { // it does not say whose folders they are: the search keeps what it noted of all
		out = append(out, searchToken{folders: search.Listed(a.Places.SearchAccess())})
	}
	var secret []byte
	add := func(id string, token func() string, folders []search.Folder) (err error) {
		if secret == nil {
			if secret, err = search.Secret(a.Places.SearchSecret()); err != nil {
				return err
			}
		}
		out = append(out, searchToken{id, token(), folders})
		return nil
	}
	for i := range l.Projects {
		p := &l.Projects[i]
		if !a.searchOn(p) || !project.ValidID(p.ID) {
			continue
		}
		if err := add(p.ID, func() string { return search.Token(secret, p.ID, p.SearchRound) }, searchFolders(p)); err != nil {
			return nil, err
		}
	}
	for _, who := range shared.People {
		token := func() string { return "" }
		if shared.On {
			token = func() string { return search.PersonToken(secret, who.ID) }
		}
		if err := add("", token, search.Folders("", who.Folders)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// searchLeft is a folder the search goes on without, and why.
type searchLeft struct {
	f   search.Folder
	err error
}

// searchMounts are the folders that the search's container mounts: of
// every project of l whose agents search, and of the people the search is
// shared with, each folder once that can be mounted now (search.Real), by
// its ID. A folder of the project starting (an ID; "": none, kp share) is
// made when it is missing in the project, and left names its folders that
// cannot be mounted, with why; for kp share, those of the people.
func (a *App) searchMounts(l *project.List, starting string) (mounts []apps.SearchFolder, left []searchLeft) {
	write := a.agentsWrite(l)
	add := func(f search.Folder) {
		if !slices.ContainsFunc(mounts, func(m apps.SearchFolder) bool { return m.ID == f.ID }) {
			m := apps.SearchFolder{Dir: f.Dir, ID: f.ID}
			if m.Root, m.Path = writtenAbove(write, f.Dir); m.Root == "" {
				m.Is = folder.Number(f.Dir)
			}
			mounts = append(mounts, m)
		}
	}
	for _, f := range foldersOf(a.shared().Now()) {
		if err := search.Real("", f, false); err == nil {
			add(f)
		} else if starting == "" {
			left = append(left, searchLeft{f, err})
		}
	}
	for i := range l.Projects {
		p := &l.Projects[i]
		if !a.searchOn(p) || !project.ValidID(p.ID) {
			continue
		}
		for _, f := range searchFolders(p) {
			if err := a.searchReal(p, f, p.ID == starting); err != nil {
				if p.ID == starting {
					left = append(left, searchLeft{f, err})
				}
				continue
			}
			add(f)
		}
	}
	slices.SortFunc(mounts, func(x, y apps.SearchFolder) int { return cmp.Compare(x.ID, y.ID) })
	return mounts, left
}

// writtenAbove is the outermost folder of write (agentsWrite) that holds
// the folder dir, and dir's path from there: the search's container is
// asked whether it got that folder (apps.SearchFolder). "" for a folder in
// none, and for such a folder itself: an agent cannot write beside it. A
// folder holds another by the folders themselves (folder.Inside): on a
// Mac, a path written with other capitals leads into the project all the
// same.
func writtenAbove(write []string, dir string) (root, rel string) {
	for _, top := range write {
		if r, in := folder.Inside(dir, top); in && len(r) > len(rel) {
			root, rel = top, r
		}
	}
	return root, rel
}

// writeSearchList writes kingo-pod's list of who may search what anew
// (search.WriteAccess), after a change to a project's search and at each
// start of the search: under the lock of the list of projects, read from
// the disk, so that two kingo-pods that change projects at once leave the
// list of the later one. The search reads it within seconds, also while
// it runs. It returns the projects whose agents search.
//
// Only a list that is there is written anew, unless open says to write
// it in any case: it is not there on a laptop where no project ever
// searched, and from the start of the search's container until
// kingo-pod has looked at the folders it got (apps.SearchUp), which
// alone opens it.
func (a *App) writeSearchList(open bool) ([]searchToken, error) {
	unlock, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return nil, err
	}
	defer unlock()
	l, err := a.loadProjects()
	if err != nil {
		return nil, err
	}
	list, err := a.searchTokens(l)
	if err != nil || !open && !search.IsOpen(a.Places.SearchAccess()) {
		return list, err
	}
	byToken, kept := map[string][]search.Folder{}, []search.Folder(nil)
	for _, t := range list {
		if t.token == "" {
			kept = append(kept, t.folders...)
		} else {
			byToken[t.token] = t.folders
		}
	}
	return list, search.WriteAccess(a.Places.SearchAccess(), byToken, kept)
}

// searchDoor is kingo-pod's list for the document search at the start of
// an agent of the project starting, as apps.SearchUp asks for it; "": kp
// share starts it.
type searchDoor struct {
	a        *App
	starting string
}

// Folders stops a start once nobody searches any more: another
// kingo-pod turned the last one's search off since this one looked, and
// deleted the container with what it noted, or will (searchEnd, which
// waits for the lock of the apps that this start holds). Without the list
// of kp share, none begins either: a start makes the search's list anew,
// and the search would delete what it noted for the people.
func (d searchDoor) Folders() ([]apps.SearchFolder, error) {
	if _, err := share.Load(d.a.Places.ShareFile()); err != nil {
		return nil, err
	}
	l, err := d.a.loadProjects()
	if err != nil {
		return nil, err
	}
	list, err := d.a.searchTokens(l)
	if err != nil {
		return nil, err
	}
	if !anyoneSearches(list) {
		return nil, errors.New("no project searches documents any more")
	}
	mounts, _ := d.a.searchMounts(l, d.starting)
	return mounts, nil
}

// Shut takes the list away under the lock of the projects, so that no
// other kingo-pod that found it there writes it back.
func (d searchDoor) Shut() error {
	unlock, err := fsx.Lock(d.a.Places.ProjectsLock())
	if err != nil {
		return err
	}
	defer unlock()
	return search.Shut(d.a.Places.SearchAccess())
}

func (d searchDoor) Open() error {
	_, err := d.a.writeSearchList(true)
	return err
}

// Left names those of the folders that the project starting searches; the
// start of another project names that one's. kp share names those of the
// people. Another try takes a new container, for which the search has to
// stop first: with people it is shared with, kp down alone does not stop
// it.
func (d searchDoor) Left(ids []string) []string {
	if d.starting == "" {
		var out []string
		for _, f := range foldersOf(d.a.shared().Now()) {
			if slices.Contains(ids, f.ID) {
				out = append(out, fmt.Sprintf("! The search leaves out %s: Podman, where it runs, may not open it", d.a.short(f.Dir)))
			}
		}
		return out
	}
	l, err := d.a.loadProjects()
	if err != nil {
		return nil
	}
	p := l.ByID(d.starting)
	if p == nil {
		return nil
	}
	why := "Podman, where the search runs, may not open it"
	if d.a.GOOS == "darwin" {
		why = "macOS does not let Podman, where the search runs, open it"
	}
	again := "kp down, then start the agent"
	if len(d.a.shared().Now()) > 0 {
		again = "kp down --all, then kp share on"
	}
	var out []string
	for _, f := range searchFolders(p) {
		if slices.Contains(ids, f.ID) {
			out = append(out, d.a.searchLeftOut(p, f, why+". Copy the documents to another folder. To try this one again: "+again))
		}
	}
	return out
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
// anew, gives p's token, and names the folders the search goes on
// without. In a dry run it writes nothing and starts nothing.
func (a *App) searchFor(ctx context.Context, p *project.Project) *documentSearch {
	if !a.searchOn(p) {
		// off without kp projects search off, as when the course's new
		// version has no search any more
		if !a.DryRun() && isDir(a.Places.SearchAccess()) && !a.searchRests(ctx) {
			// quiet while Podman's machine stands still: a later start tries again
			if err := a.syncSearch(ctx); err != nil && !errors.Is(err, apps.ErrMachineStopped) {
				fmt.Fprintf(a.Err, "! %v\n", err)
			}
		}
		return nil
	}
	d := &documentSearch{folders: searchFolders(p)}
	if a.DryRun() {
		return d
	}
	list, err := a.writeSearchList(false)
	i := slices.IndexFunc(list, func(t searchToken) bool { return t.project == p.ID })
	var left []searchLeft
	if err == nil && i >= 0 {
		var l *project.List
		if l, err = a.loadProjects(); err == nil {
			_, left = a.searchMounts(l, p.ID)
		}
	}
	switch {
	case err != nil:
		fmt.Fprintf(a.Err, "! The document search for the agents did not start: %v. The agent starts without it.\n", err)
		return d
	case i < 0: // another kingo-pod turned it off just now
		return nil
	}
	d.token = list[i].token
	for _, left := range left {
		fmt.Fprintln(a.Err, a.searchLeftOut(p, left.f, strings.TrimPrefix(left.err.Error(), "it ")))
	}
	if len(left) == len(d.folders) { // nothing to search: no download for it either
		return d
	}
	access := a.Places.SearchAccess()
	d.side = &sideStart{what: "the document search",
		up: func(ctx context.Context, m *apps.Manager) error {
			return m.SearchUp(ctx, access, searchDoor{a, p.ID})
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
	out.MCP[search.Server] = agent.MCP{URL: apps.SearchMCP(), TokenVar: search.TokenVar, OnlyReads: true, Direct: true}
	out.Env[search.TokenVar] = d.token
	out.Ports = append(out.Ports, apps.SearchPort)
}

// searchLook is what status knows of the document search of a project.
type searchLook struct {
	folders []search.Folder
	running bool
	indexes map[string]apps.SearchIndex
	err     error         // apps.ErrNoPodman, or what Podman said
	done    bool          // Podman answered in time
	machine *apps.Machine // a Mac's, where the search runs; nil: none, or not known
}

// lookAtSearch asks the document search what it read of the folders of p,
// for at most wait; nil when p's agents search no documents.
func (a *App) lookAtSearch(ctx context.Context, p *project.Project, wait time.Duration) *searchLook {
	if p == nil || !a.searchOn(p) {
		return nil
	}
	return a.lookAtFolders(ctx, searchFolders(p), wait)
}

// lookAtFolders is lookAtSearch for folders of any project, or of none.
func (a *App) lookAtFolders(ctx context.Context, folders []search.Folder, wait time.Duration) *searchLook {
	sl := &searchLook{folders: folders}
	m, err := a.manager("")
	if err != nil {
		sl.err, sl.done = err, true
		return sl
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	var wg sync.WaitGroup
	if a.GOOS == "darwin" {
		wg.Go(func() {
			if list, err := m.Machines(ctx); err == nil {
				sl.machine = apps.TheMachine(list)
			}
		})
	}
	sl.indexes, sl.running, sl.err = m.SearchStatus(ctx)
	wg.Wait()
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
	looked, closed, read, waiting, kinds, problems := true, 0, 0, 0, 0, 0
	for _, f := range sl.folders {
		ix, ok := sl.indexes[f.ID]
		looked = looked && ok && ix.Looked
		if _, shut := ix.Closed[""]; shut {
			closed++
		}
		read, waiting, problems = read+ix.Read, waiting+ix.Waiting, problems+len(ix.Errors)
		for _, n := range ix.Unsupported {
			kinds += n
		}
	}
	parts := []string{count(read, "document") + " read"}
	if waiting > 0 {
		parts = append(parts, fmt.Sprintf("%d not read yet", waiting))
	}
	if kinds > 0 {
		parts = append(parts, fmt.Sprintf("%d of a kind it cannot read", kinds))
	}
	if problems > 0 {
		parts = append(parts, fmt.Sprintf("%d with a problem", problems))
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
