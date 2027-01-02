package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mattn/go-runewidth"
	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
	"github.com/skkgsb/kingo-pod/v2/internal/serve"
)

// The document search for the agents of a project (plan 3, part B; Frank,
// 30 Dec 2026). A project has one list of folders, which kp search shows
// and changes (Frank, 2 Jan 2027): some this laptop searches itself, the
// others another computer does (searchvia.go). An empty list is no search.
//
// On this laptop one container searches for every project (apps.SearchUp);
// each project has a token of its own, and kingo-pod's list says which
// folders it opens (internal/search). A course may turn the search on for
// its project ([agents] search): then its list begins with the folder
// documents. What the student chooses counts over it.

// searchWhat is what the search reads, for the student.
const searchWhat = "PDF, Word, PowerPoint, Excel, pictures, scans and text"

// searchGoes says where what the agents find goes: after each folder that
// comes on the list.
const searchGoes = "What they find goes to the provider of their model."

// noProjectYet is the error of a command that needs a project, on a laptop
// without one.
const noProjectYet = "you have no project yet. Type kpc: it makes your playground, " + playground + ", and opens it"

// searchCmd is kp search: alone, the list of a project, in a terminal as a
// menu; add and remove change it in one step, and serve is the list of this
// computer, of who else may search here (serve.go). A folder without add
// means add.
func (a *App) searchCmd() *cobra.Command {
	var via []string
	const viaUse = "another `computer` searches it: search.example.org/reports"
	cmd := &cobra.Command{
		Use:   "search",
		Short: "choose the folders your agents search (RAG)",
		Long: "Shows the folders with documents that the agents of a project search, and in a\n" +
			"terminal lets you change them: PDF, Word, PowerPoint, Excel, pictures, scans\n" +
			"and text. The agents ask in their own words, also in another language, and get\n" +
			"the passage, the file and the page: retrieval-augmented generation (RAG). The\n" +
			"agents may open the files in these folders, and change only those in the\n" +
			"project. What they find goes to the provider of their model.\n\n" +
			"This laptop searches a folder itself, in a container without the internet. That\n" +
			"needs Podman, about 3 GB on the disk and up to 4 GB of memory. Or another\n" +
			"computer searches it, such as your team's: then nothing runs here.\n\n" +
			"The project is the one whose folder you are in. Outside a project's folder,\n" +
			"with two projects or more, kingo-pod asks which.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			switch {
			case len(args)+len(via) == 0:
				return a.searchShow(c.Context())
			case len(args) > 0 && !isPath(args[0]) && !search.IsAddress(args[0]):
				return fmt.Errorf("kp search takes add, remove or serve, not %q. To find something in your documents, ask your agent", args[0])
			}
			return a.searchAdd(c.Context(), args, via)
		},
	}
	add := &cobra.Command{
		Use:   "add [<folder>...]",
		Short: "let the agents search a folder",
		Long: "Lets the agents of a project search a folder with documents, in the project or\n" +
			"outside, or several. kp search add documents makes the folder documents in the\n" +
			"project, if there is none.\n\n" +
			"With --via, another computer searches the folder, such as your team's. Name that\n" +
			"computer and its folder:\n" +
			"  kp search add ~/OneDrive/reports --via search.example.org/reports\n\n" +
			"When the folder is not on this laptop, name only the other computer's:\n" +
			"  kp search add search.example.org/reports\n\n" +
			"kingo-pod asks for the search key that you got for that computer, and for\n" +
			"everything else that the line leaves out.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if len(args)+len(via) == 0 {
				return a.searchAddAsked(c.Context())
			}
			return a.searchAdd(c.Context(), args, via)
		},
	}
	for _, c := range []*cobra.Command{cmd, add} {
		c.Flags().StringArrayVar(&via, "via", nil, viaUse)
	}
	remove := &cobra.Command{
		Use:   "remove [<folder>...]",
		Short: "stop searching a folder",
		Long: "Takes folders off the list of a project: its agents no longer search them. The\n" +
			"folders stay as they are. The address of another computer alone, such as\n" +
			"search.example.org, takes off all folders that it searches.",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error { return a.searchRemove(c.Context(), args) },
	}
	cmd.AddCommand(add, remove, a.serveCmd())
	return cmd
}

// formerSearchCmd is kp projects search of kingo-pod 2.0.0-rc.41 and rc.42.
func formerSearchCmd() *cobra.Command {
	return &cobra.Command{
		Use: "search", Hidden: true, DisableFlagParsing: true,
		RunE: func(*cobra.Command, []string) error {
			return usageError{"this is kp search now, for example: kp search add ~/papers"}
		},
	}
}

// isPath reports whether the word w is written as a path. Only that is a
// folder without add: reports alone may be a question for the search, or a
// person.
func isPath(w string) bool {
	return strings.Contains(w, "/") || strings.HasPrefix(w, "~") || strings.HasPrefix(w, ".")
}

// searchProject is the project whose list kp search shows and changes.
func (a *App) searchProject() (*project.List, *project.Project, error) {
	return a.wantProject("", noProjectYet, a.asking("The search of which project?", a.pick, nil))
}

// searchOn reports whether this laptop searches folders for p's agents: the
// student's choice, else the course's ([agents] search), in the version on
// this laptop.
func (a *App) searchOn(p *project.Project) bool {
	switch p.Search {
	case "on":
		return true
	case "off":
		return false
	}
	return a.courseAgents(p).Search
}

// searchFolders are the folders this laptop searches for p's agents, when
// it searches some: without a list, search.Default in the project.
func searchFolders(p *project.Project) []search.Folder {
	if len(p.SearchFolders) == 0 {
		return search.Folders(p.Dir, []string{search.Default})
	}
	return search.Folders(p.Dir, p.SearchFolders)
}

// searchRow is a folder on a project's list.
type searchRow struct {
	name string // as the student reads it: ~/papers, else search.example.org/reports
	dir  string // where it is on this laptop; "" when it is not here
	via  string // the other computer that searches it, when name does not say so
	// near: this laptop searches it; else far: another computer does
	near  *search.Folder
	far   *project.Via
	state string // how far its search is, once asked: "28 documents"
}

// same reports whether r and o are one entry of a project's list.
func (r searchRow) same(o searchRow) bool {
	if r.near != nil && o.near != nil {
		return r.near.Kept == o.near.Kept
	}
	return r.far != nil && o.far != nil && r.far.At == o.far.At && r.far.Folder == o.far.Folder
}

// searched is p's list: the folders this laptop searches, then those that
// other computers do.
func (a *App) searched(p *project.Project) []searchRow {
	var rows []searchRow
	if a.searchOn(p) {
		for _, f := range searchFolders(p) {
			rows = append(rows, searchRow{name: a.short(f.Dir), dir: f.Dir, near: &f})
		}
	}
	for _, v := range p.SearchVia {
		rows = append(rows, a.viaRow(v))
	}
	return rows
}

// viaRow is v as a row. The other computer's name for the folder shows only
// when it is another than the one here.
func (a *App) viaRow(v project.Via) searchRow {
	r := searchRow{name: viaName(v), dir: v.Here, far: &v}
	if v.Here != "" {
		r.name, r.via = a.short(v.Here), viaName(v)
		if search.Names(filepath.Base(v.Here), v.Folder) {
			r.via = search.Show(v.At)
		}
	}
	return r
}

// rowNames are the names of rows in a sentence: "~/papers and ~/reports".
func rowNames(rows []searchRow) string {
	return andList(each(rows, func(r searchRow) string { return r.name }))
}

// lookAtSearched is searched with the state of each folder, from what the
// search on this laptop (sl) and the other computers (at) said; details
// adds what the search cannot read.
func (a *App) lookAtSearched(p *project.Project, sl *searchLook, at *searchesVia, details bool) []searchRow {
	rows := a.searched(p)
	for i, r := range rows {
		if r.near != nil {
			rows[i].state = sl.state(*r.near, details)
		} else {
			rows[i].state = at.state(*r.far)
		}
	}
	return rows
}

// searchLines are rows as lines of a table: the name, the state and the
// other computer.
func searchLines(rows []searchRow) []string {
	var table [][]string
	for _, r := range rows {
		row := []string{r.name, r.state}
		if r.via != "" {
			row = append(row, "via "+r.via)
		}
		table = append(table, row)
	}
	return columns(table)
}

// columns are rows as lines of a table. A column is as wide as a terminal
// shows its widest text: a letter of Korean takes two places.
func columns(rows [][]string) []string {
	var width []int
	for _, r := range rows {
		for i, text := range r {
			if i == len(width) {
				width = append(width, 0)
			}
			width[i] = max(width[i], runewidth.StringWidth(text))
		}
	}
	var out []string
	for _, r := range rows {
		last, line := len(r)-1, ""
		for i, text := range r[:last] {
			line += runewidth.FillRight(text, width[i]) + "   "
		}
		out = append(out, line+r[last])
	}
	return out
}

// searchShow is kp search alone.
func (a *App) searchShow(ctx context.Context) error {
	l, p, err := a.searchProject()
	if err != nil {
		return err
	}
	if a.interactive() {
		return a.searchMenu(ctx, l, p)
	}
	rows := a.askSearched(ctx, p)
	if len(rows) == 0 {
		fmt.Fprintf(a.Out, "The agents of %s search no documents. To let them search a folder: kp search add ~/papers\n", p.Name)
		return nil
	}
	fmt.Fprintf(a.Out, "The agents of %s search here:\n", p.Name)
	for _, line := range searchLines(rows) {
		fmt.Fprintln(a.Out, "  "+line)
	}
	return nil
}

// askSearched is p's list, with the state of each folder now: kp asks all
// searches at the same time, and waits for none longer than for a start.
func (a *App) askSearched(ctx context.Context, p *project.Project) []searchRow {
	f, _, err := a.loadKeys()
	if err != nil {
		fmt.Fprintf(a.Err, "! %s.\n", upper(err.Error()))
		f = &keys.File{}
	}
	var sl *searchLook
	var at *searchesVia
	var wg sync.WaitGroup
	wg.Go(func() { sl = a.lookAtSearch(ctx, p, searchViaStart) })
	wg.Go(func() { at = a.lookAtSearchVia(ctx, f, p, searchViaStart) })
	wg.Wait()
	return a.lookAtSearched(p, sl, at, false)
}

// searchMenu is the menu of p's list: kp search in a terminal, and kp
// projects, then a project, then its documents. Each folder opens a menu of
// its own.
func (a *App) searchMenu(ctx context.Context, l *project.List, p *project.Project) error {
	rows := a.askSearched(ctx, p)
	if len(rows) == 0 {
		return a.searchWhere(ctx, p)
	}
	var list []choice
	for i, line := range searchLines(rows) {
		list = append(list, choice{line, strconv.Itoa(i)})
	}
	list = append(list, choice{"+ Add a folder on this laptop", "+"}, choice{"+ Add a folder that another computer searches", "+via"})
	if a.GOOS == "darwin" && a.searchOn(p) {
		list = append(list, choice{moreMemoryChoice, "memory"})
	}
	picked, err := a.choose("The agents of "+p.Name+" search here", list)
	if err != nil {
		return err
	}
	switch picked {
	case "+", "+via":
		return a.searchAddTyped(ctx, p, picked)
	case "memory":
		return a.searchMemory(ctx, l, p)
	}
	i, _ := strconv.Atoi(picked)
	return a.searchRowMenu(ctx, l, p, rows[i])
}

// searchRowMenu asks what to do with the folder r of p's list.
func (a *App) searchRowMenu(ctx context.Context, l *project.List, p *project.Project, r searchRow) error {
	var list []choice
	if r.dir != "" {
		list = append(list, choice{"Show the folder", "show"})
	} else if !a.WSL { // where the cloud's folders are Windows folders, which kp does not take
		list = append(list, choice{"Say where it is on this laptop", "here"})
	}
	if r.far != nil {
		list = append(list, choice{"Enter a new search key for " + search.Show(r.far.At), "key"})
	}
	picked, err := a.choose("What do you want to do with "+r.name+"?", append(list, choice{"Stop searching it", "off"}))
	if err != nil {
		return err
	}
	switch picked {
	case "show":
		fmt.Fprintln(a.Out, r.dir)
		if err := a.Open(r.dir); err != nil {
			fmt.Fprintf(a.Err, "! kingo-pod could not open the folder: %v\n", err)
		}
		return nil
	case "here":
		want, err := a.askFolder("Which folder on this laptop?", "~/OneDrive/"+r.far.Folder)
		if err != nil {
			return err
		}
		v := *r.far
		if v.Here, err = a.hereFolder(l, p, want); err != nil {
			return err
		}
		return a.keepSearched(ctx, p, nil, []project.Via{v})
	case "key":
		return a.replaceSearchKey(ctx, r.far.At)
	}
	return a.dropSearched(ctx, p, []searchRow{r})
}

// searchMemory gives Podman's machine on a Mac more memory for the search.
func (a *App) searchMemory(ctx context.Context, l *project.List, p *project.Project) error {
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
}

// searchAddAsked is kp search add with nothing after it.
func (a *App) searchAddAsked(ctx context.Context) error {
	if !a.interactive() {
		return usageError{"kp search add needs a folder, for example: kp search add ~/papers"}
	}
	_, p, err := a.searchProject()
	if err != nil {
		return err
	}
	return a.searchWhere(ctx, p)
}

// searchWhere asks where the next folder of p's list is.
func (a *App) searchWhere(ctx context.Context, p *project.Project) error {
	picked, err := a.choose("Where should the agents of "+p.Name+" search?", []choice{
		{"In a folder on this laptop", "+"},
		{"In a folder that another computer searches, such as your team's", "+via"},
	})
	if err != nil {
		return err
	}
	return a.searchAddTyped(ctx, p, picked)
}

// searchAddTyped asks for a folder on this laptop, or for another computer
// ("+via"), and puts it on p's list. What the student types is one folder,
// also with a space in its name.
func (a *App) searchAddTyped(ctx context.Context, p *project.Project, where string) error {
	l, err := a.loadProjects()
	if err != nil {
		return err
	}
	if where == "+via" {
		want, err := a.askText("The address of the other computer", "search.example.org", nil)
		if err != nil {
			return err
		}
		if want == "" {
			return errors.New("you gave no address. Nothing changed")
		}
		place, err := search.ParsePlace(want)
		if err != nil {
			return err
		}
		return a.addSearched(ctx, l, p, nil, []viaWanted{{place: place}})
	}
	want, err := a.askFolder("Which folder? For one in the project, type "+search.Default, "~/papers")
	if err != nil {
		return err
	}
	return a.addSearched(ctx, l, p, []string{want}, nil)
}

// askFolder asks for a folder.
func (a *App) askFolder(title, example string) (string, error) {
	want, err := a.askText(title, example, nil)
	if err == nil && want == "" {
		err = errors.New("you gave no folder. Nothing changed")
	}
	return want, err
}

// searchAdd is kp search add: words are folders on this laptop, or other
// computers with a folder there; with via, one folder that the other
// computer named there searches.
func (a *App) searchAdd(ctx context.Context, words, via []string) error {
	var near []string
	var far []viaWanted
	switch {
	case len(via) > 1 || len(via) == 1 && len(words) > 1:
		return usageError{"--via goes with one folder. Take one line for each"}
	case len(via) == 1:
		if !search.IsAddress(via[0]) {
			return usageError{"--via takes the other computer and its folder, for example: --via search.example.org/reports"}
		}
		place, err := search.ParsePlace(via[0])
		if err != nil {
			return err
		}
		far = append(far, viaWanted{place: place, here: firstArg(words)})
	default:
		for _, w := range words {
			if !a.isElsewhere(w) {
				near = append(near, w)
				continue
			}
			place, err := search.ParsePlace(w)
			if err != nil {
				return err
			}
			far = append(far, viaWanted{place: place, typed: w})
		}
	}
	l, p, err := a.searchProject()
	if err != nil {
		return err
	}
	return a.addSearched(ctx, l, p, near, far)
}

// isElsewhere reports whether the word w names another computer, not a
// folder on this laptop: it looks like an address (search.IsAddress), and
// no folder or file here has that name.
func (a *App) isElsewhere(w string) bool {
	if strings.Contains(w, "://") {
		return true
	}
	if strings.HasPrefix(w, ".") || !search.IsAddress(w) {
		return false
	}
	_, err := os.Lstat(a.full(w))
	return err != nil
}

// addSearched puts folders on p's list: those of near, as the student typed
// them, this laptop searches itself, and those of far another computer. It
// looks at all of them first, and asks what is missing: when one does not
// do, nothing changes.
func (a *App) addSearched(ctx context.Context, l *project.List, p *project.Project, near []string, far []viaWanted) error {
	var folders []search.Folder
	for _, want := range near {
		f, err := a.searchFolder(l, p, want)
		if err != nil {
			return err
		}
		folders = append(folders, f)
	}
	var vias []project.Via
	for _, w := range far {
		got, err := a.viaFor(ctx, l, p, w)
		if err != nil {
			return err
		}
		vias = append(vias, got...)
	}
	return a.keepSearched(ctx, p, folders, vias)
}

// projectNow is p as it is on the disk now, with its list: another terminal
// may have changed it while the student looked at a menu, or for a search
// key.
func (a *App) projectNow(p *project.Project) (*project.List, *project.Project, error) {
	l, err := a.loadProjects()
	if err != nil {
		return nil, nil, err
	}
	if p = l.ByID(p.ID); p == nil {
		return nil, nil, errors.New("another kingo-pod removed the project meanwhile. Nothing changed")
	}
	return l, p, nil
}

// keepSearched puts folders that passed on p's list, and says so. A folder
// of this laptop is on it once: with another computer that searches it now,
// it takes the place of the entry of before.
func (a *App) keepSearched(ctx context.Context, p *project.Project, near []search.Folder, far []project.Via) error {
	l, p, err := a.projectNow(p)
	if err != nil {
		return err
	}
	had, rows := a.searchOn(p), a.searched(p)
	var already, added, before []searchRow // before: what the added take the place of
	made := false
	for _, f := range near {
		r := searchRow{name: a.short(f.Dir), dir: f.Dir, near: &f}
		if slices.ContainsFunc(rows, func(o searchRow) bool { return sameDir(o.dir, r.dir) }) {
			already = append(already, r)
			continue
		}
		missing := !isDir(f.Dir)
		if err := a.searchReal(p, f, f.Kept == search.Default); err != nil {
			return fmt.Errorf("the agents cannot search %s: %w", r.name, err)
		}
		made = made || missing
		rows, added = append(rows, r), append(added, r)
	}
	for _, v := range far {
		r := a.viaRow(v)
		switch i := slices.IndexFunc(rows, r.same); {
		case i < 0:
			rows = append(rows, r)
		case r.dir == "" || sameDir(rows[i].dir, r.dir):
			already = append(already, rows[i])
			continue
		default:
			rows[i] = r
		}
		other := func(o searchRow) bool { return sameDir(o.dir, r.dir) && !r.same(o) }
		for _, o := range rows {
			if other(o) {
				before = append(before, o)
			}
		}
		rows, added = slices.DeleteFunc(rows, other), append(slices.DeleteFunc(added, other), r)
	}
	for _, r := range already {
		fmt.Fprintf(a.Out, "The agents of %s search %s already.\n", p.Name, r.name)
	}
	if len(added) == 0 {
		return nil
	}
	changed := a.setSearched(p, rows)
	if err := a.saveProjects(l); err != nil {
		return err
	}
	if changed {
		if err := a.syncSearch(ctx); err != nil {
			return err
		}
	}
	if made {
		fmt.Fprintf(a.Out, "✓ kingo-pod made the folder %s in %s.\n", search.Default, p.Name)
	}
	a.sayAdded(p, added, before, !had && a.searchOn(p))
	a.sayKeysStay(l, before)
	return nil
}

// setSearched makes rows p's list, as searched gives it. changed: this
// laptop searches other folders now. With none left, its search is off,
// which counts over the course's too. Each time it begins anew, the project
// gets another token (project.SearchRound).
func (a *App) setSearched(p *project.Project, rows []searchRow) (changed bool) {
	had := a.searchOn(p)
	var was, kept []string
	if had {
		was = each(searchFolders(p), func(f search.Folder) string { return f.Kept })
	}
	p.SearchVia = nil
	for _, r := range rows {
		if r.near != nil {
			kept = append(kept, r.near.Kept)
		} else {
			p.SearchVia = append(p.SearchVia, *r.far)
		}
	}
	if slices.Equal(was, kept) {
		return false
	}
	p.Search, p.SearchFolders = onOff(len(kept) > 0), kept
	if len(kept) > 0 && !had {
		p.SearchRound++
	}
	return true
}

// sayAdded says what the agents of p search from now on, what that takes the
// place of (before), and what a student should know when this laptop's own
// search begins (first).
func (a *App) sayAdded(p *project.Project, added, before []searchRow, first bool) {
	var near, far []searchRow
	for _, r := range added {
		if r.near != nil {
			near = append(near, r)
		} else {
			far = append(far, r)
		}
	}
	if len(near) > 0 {
		fmt.Fprintf(a.Out, "✓ The agents of %s search %s from their next start.\n", p.Name, rowNames(near))
	}
	if first {
		fmt.Fprintf(a.Out, "  The search runs on this laptop, in a container without the internet. kingo-pod downloads it at that start, if it is not here yet (about 1.6 GB). It takes up to 4 GB of memory while it reads, and it reads %s.\n", searchWhat)
	}
	at := func(r searchRow) string { return search.Show(r.far.At) }
	for _, rows := range alike(far, at) {
		fmt.Fprintf(a.Out, "✓ The agents of %s search %s from their next start. %s does the searching.\n", p.Name, rowNames(rows), at(rows[0]))
		var open, inside, away []searchRow
		for _, r := range rows {
			switch {
			case r.dir == "":
				away = append(away, r)
			case folder.Within(r.dir, p.Dir):
				inside = append(inside, r)
			default:
				open = append(open, r)
			}
		}
		if len(open) > 0 {
			fmt.Fprintf(a.Out, "  They may open the files in %s, but not change them.\n", rowNames(open))
		}
		if len(inside) > 0 {
			fmt.Fprintf(a.Out, "  They may open and change the files in %s, because it is in the project.\n", rowNames(inside))
		}
		if len(away) > 0 && len(away) == len(rows) {
			fmt.Fprintln(a.Out, "  The files are not on this laptop.")
		} else if len(away) > 0 {
			fmt.Fprintf(a.Out, "  The files of %s are not on this laptop.\n", rowNames(away))
		}
	}
	for _, r := range before {
		if r.near != nil {
			fmt.Fprintf(a.Out, "  Before, this laptop searched %s itself.\n", r.name)
		} else {
			fmt.Fprintf(a.Out, "  Before, %s was on the list as %s.\n", r.name, viaName(*r.far))
		}
	}
	fmt.Fprintln(a.Out, "  "+searchGoes)
}

// searchRemove is kp search remove.
func (a *App) searchRemove(ctx context.Context, words []string) error {
	if len(words) == 0 && !a.interactive() {
		return usageError{"kp search remove needs a folder of the list, for example: kp search remove ~/papers"}
	}
	l, p, err := a.searchProject()
	if err != nil {
		return err
	}
	if len(words) == 0 {
		return a.searchMenu(ctx, l, p)
	}
	rows := a.searched(p)
	if len(rows) == 0 {
		return fmt.Errorf("the agents of %s search no documents. Nothing changed", p.Name)
	}
	var gone []searchRow
	for _, w := range words {
		found := a.findSearched(l, rows, w)
		if len(found) == 0 {
			if !search.IsAddress(w) {
				w = a.short(a.full(w))
			}
			return fmt.Errorf("the agents of %s do not search %s. They search %s", p.Name, w, rowNames(rows))
		}
		for _, r := range found {
			if !slices.ContainsFunc(gone, r.same) {
				gone = append(gone, r)
			}
		}
	}
	return a.dropSearched(ctx, p, gone)
}

// findSearched are the rows that the word w names, in this order: the
// folder itself, by its full path, also one that is gone or became a link
// (papers, typed in the home folder, is ~/papers); a name as the list has
// it; another computer, for all its folders; and the folder that w leads to.
func (a *App) findSearched(l *project.List, rows []searchRow, w string) []searchRow {
	by := func(match func(searchRow) bool) []searchRow {
		return slices.DeleteFunc(slices.Clone(rows), func(r searchRow) bool { return !match(r) })
	}
	full, typed := a.full(w), strings.TrimRight(search.Show(w), "/")
	found := by(func(r searchRow) bool { return r.dir == full })
	if len(found) == 0 {
		found = by(func(r searchRow) bool {
			return r.near != nil && r.near.Kept == w || r.far != nil && viaName(*r.far) == typed
		})
	}
	if len(found) == 0 && search.IsAddress(w) {
		at, name := search.Show(w), ""
		if place, err := search.ParsePlace(w); err == nil {
			at, name = search.Show(place.At), place.Folder
		}
		found = by(func(r searchRow) bool {
			return r.far != nil && search.Show(r.far.At) == at && (name == "" || search.Names(name, r.far.Folder))
		})
	}
	if real, err := folder.CheckRead(w, a.folderEnv(l)); len(found) == 0 && err == nil {
		found = by(func(r searchRow) bool { return sameDir(r.dir, real.Dir) })
	}
	return found
}

// dropSearched takes rows off p's list. With the last project that this
// laptop searched for, the search's container goes, with what it noted of
// the documents (endIdleSearch).
func (a *App) dropSearched(ctx context.Context, p *project.Project, gone []searchRow) error {
	l, p, err := a.projectNow(p)
	if err != nil {
		return err
	}
	changed := a.setSearched(p, slices.DeleteFunc(a.searched(p), func(r searchRow) bool { return slices.ContainsFunc(gone, r.same) }))
	if err := a.saveProjects(l); err != nil {
		return err
	}
	noted := isDir(a.Places.SearchAccess())
	if changed {
		list, err := a.writeSearchList(false)
		if err != nil {
			return err
		}
		if err := a.endIdleSearch(ctx, list); err != nil {
			fmt.Fprintf(a.Err, "! %v.\n", err)
		}
	}
	left := a.searched(p)
	a.sayDropped(p, gone, left)
	if len(left) == 0 {
		fmt.Fprintln(a.Out, "  Their list is empty now.")
	}
	switch {
	case !changed || !noted:
	case isDir(a.Places.SearchAccess()):
		fmt.Fprintln(a.Out, "  The search deletes what it noted of the documents when it runs next, unless it searches the same folder for somebody else.")
	default:
		fmt.Fprintln(a.Out, "  This laptop searches for no project now, so kingo-pod deleted the search's container and what it noted of your documents.")
	}
	a.sayKeysStay(l, gone)
	return nil
}

// sayDropped says that the agents of p search the rows gone no longer, and
// which of them they still do: other folders on the list, left, hold them.
func (a *App) sayDropped(p *project.Project, gone, left []searchRow) {
	name := func(r searchRow) string { return r.name }
	var closed, open []searchRow
	var outer []string
	for _, r := range gone {
		hold := slices.DeleteFunc(slices.Clone(left), func(o searchRow) bool { return !holds(o.dir, r.dir) })
		if outer = append(outer, each(hold, name)...); len(hold) > 0 {
			open = append(open, r)
		} else {
			closed = append(closed, r)
		}
	}
	if len(closed) > 0 {
		stay := "The folder stays as it is."
		if len(closed) > 1 {
			stay = "The folders stay as they are."
		}
		fmt.Fprintf(a.Out, "✓ The agents of %s no longer search %s. %s\n", p.Name, rowNames(closed), stay)
	}
	if len(open) > 0 {
		fmt.Fprintf(a.Out, "! The agents of %s still search %s\n", p.Name, because(each(open, name), once(outer), "kp search remove"))
	}
}

// because names the folders open, which went off a list, and why they may
// still be searched: the folders outer on it hold them. remove is the command
// that takes all of these off too, as one of them alone would keep it so.
func because(open, outer []string, remove string) string {
	hold, them := "holds", "it"
	if len(outer) > 1 {
		hold = "hold"
	}
	if len(open) > 1 {
		them = "them"
	}
	return fmt.Sprintf("%s, because %s %s %s. To end that too: %s %s", andList(open), andList(outer), hold, them, remove, strings.Join(each(outer, quoteArg), " "))
}

// holds reports whether a search of the folder outer finds what is in the
// folder dir too: dir lies in it, and is no link by now, as the search
// follows none. "" is no folder.
func holds(outer, dir string) bool {
	return outer != "" && dir != "" && folder.Within(dir, outer) && !errors.Is(folder.Still(dir), folder.ErrLink)
}

// sameDir reports whether a and b are one folder: a Mac takes ~/papers for
// ~/Papers. A link is not the folder that it leads to, and "" is none.
func sameDir(a, b string) bool { return a != "" && a == b || holds(a, b) && holds(b, a) }

// searchEnd deletes the search's container and the volume with its
// indexes, and then kingo-pod's folder for its list: no project searches
// any more, and it serves nobody. With people on the list of kp search
// serve, who search again after kp search serve on, it only stops the
// container. It does this only when still nobody searches (whileNoStart).
func (a *App) searchEnd(ctx context.Context) error {
	if a.DryRun() {
		return nil
	}
	return a.whileNoStart(func(m *apps.Manager, free func()) error {
		l, err := a.loadProjects()
		if err != nil {
			return err
		}
		serving := a.serving()
		list, err := a.searchTokens(l, serving)
		if err != nil || searchUsed(list, serving) {
			return err
		}
		if len(list) > 0 {
			if m == nil {
				return nil
			}
			free()
			_, err = m.SearchStop(ctx)
			return err
		}
		if m != nil {
			if err := m.SearchRemove(ctx, true); err != nil {
				return err
			}
		}
		return os.RemoveAll(a.Places.SearchAccess())
	})
}

// whileNoStart lets end look at the lists, and end what they no longer
// need, with the lock of the apps and then that of the lists, in the order
// of a start (apps.SearchUp): another kingo-pod may have turned a search on,
// and started it, while this one waited. free gives the lists back, before a
// container stops, which takes seconds: whoever changes them from then on
// starts what they need after this end. m is nil without Podman on the
// laptop: there is no container then.
func (a *App) whileNoStart(end func(m *apps.Manager, free func()) error) error {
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
	free, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return err
	}
	defer free() // which does nothing the second time
	return end(m, free)
}

// syncSearch brings kingo-pod's list for the document search in line with
// the projects and with kp search serve, after a change that may have taken
// a search away without kp search remove: its token leaves the list, and
// with nobody left who searches, the search ends (endIdleSearch).
func (a *App) syncSearch(ctx context.Context) error {
	list, err := a.writeSearchList(false)
	if err != nil {
		return err
	}
	return a.endIdleSearch(ctx, list)
}

// endIdleSearch ends the search (searchEnd) when nobody on list searches.
func (a *App) endIdleSearch(ctx context.Context, list []search.Row) error {
	if searchUsed(list, a.serving()) || !isDir(a.Places.SearchAccess()) {
		return nil
	}
	if err := a.searchEnd(ctx); err != nil && len(list) > 0 {
		return fmt.Errorf("kingo-pod could not stop the document search: %w. To try again: kp search serve off", err)
	} else if err != nil {
		return fmt.Errorf("kingo-pod could not delete what the document search noted of your documents, which no project searches any more: %w. It tries again at the next start of an agent", err)
	}
	return nil
}

// errCloud is why the search cannot have a cloud folder on a Mac: not
// even a file that is there (apps.searchStart).
var errCloud = errors.New("it is in a cloud folder, and macOS does not let Podman, where the search runs, open those")

// inCloud reports whether dir is in a cloud folder, on a Mac: under Linux
// Podman opens those as any other.
func (a *App) inCloud(dir string) bool {
	return a.GOOS == "darwin" && folder.Cloud(dir, a.Places.Home) != ""
}

// searchReal is search.Real for the folder f of p (nil: of a person), and
// refuses a cloud folder on a Mac.
func (a *App) searchReal(p *project.Project, f search.Folder, make bool) error {
	switch {
	case a.inCloud(f.Dir):
		return errCloud
	case p == nil:
		return search.Real("", f, false)
	case f.Inside():
		if err := a.ownFolder(p.Dir); err != nil {
			return err
		}
	}
	return search.Real(p.Dir, f, make)
}

// searchLeftOut says that the search goes on without the folder f of p,
// and why.
func (a *App) searchLeftOut(p *project.Project, f search.Folder, why string) string {
	dir := a.short(f.Dir)
	return fmt.Sprintf("! The search of %s leaves out %s: %s. To take it off the list: kp search remove %s", p.Name, dir, why, quoteArg(dir))
}

// searchFolder is the folder want, as the student typed it, for the
// search of p on this laptop: it must be there and pass the rules of a
// folder an agent reads (folder.CheckRead), and may not hold the project.
// documents is the project's own, wherever the student is, and may be
// missing. What the rules warn of in a cloud folder, sessions that break,
// does not happen in a folder of documents; but on a Mac, macOS lets Podman
// open none (apps.searchStart).
func (a *App) searchFolder(l *project.List, p *project.Project, want string) (search.Folder, error) {
	if want == search.Default {
		f := search.Folders(p.Dir, []string{want})[0]
		if a.inCloud(f.Dir) {
			return search.Folder{}, a.cloudRefused(f.Dir)
		}
		return f, nil
	}
	dir, err := a.hereFolder(l, p, want)
	if err != nil {
		return search.Folder{}, err
	}
	if a.inCloud(dir) {
		return search.Folder{}, a.cloudRefused(dir)
	}
	kept, err := search.Keep(p.Dir, dir)
	if err != nil {
		return search.Folder{}, fmt.Errorf("the agents cannot search %s: %w", a.short(dir), err)
	}
	f := search.Folders(p.Dir, []string{kept})[0]
	if err := search.Real(p.Dir, f, false); err != nil {
		return search.Folder{}, fmt.Errorf("the agents cannot search %s: %w", a.short(dir), err)
	}
	return f, nil
}

// cloudRefused is the error for the cloud folder dir, which this laptop
// cannot search itself: another computer may.
func (a *App) cloudRefused(dir string) error {
	at := "search.example.org"
	if f, _, err := a.loadKeys(); err == nil {
		if i := slices.IndexFunc(f.Keys, func(k keys.Key) bool { return k.Search() != "" }); i >= 0 {
			at = search.Show(f.Keys[i].Search())
		}
	}
	dir = a.short(dir)
	return fmt.Errorf("this laptop cannot search %s itself: %w.\n"+
		"  If another computer searches the same folder: kp search add %s --via %s\n"+
		"  Else copy the documents to a folder outside the cloud, and add that one", dir, errCloud, quoteArg(dir), quoteArg(at+"/"+filepath.Base(dir)))
}

// hereFolder is the folder want on this laptop, as the student typed it,
// for p's list: its agents may open what is in it, to read, so it passes
// the rules for that, and it does not hold the project. In the project, it
// is theirs anyway.
func (a *App) hereFolder(l *project.List, p *project.Project, want string) (string, error) {
	res, err := folder.CheckRead(want, a.folderEnv(l))
	if err != nil {
		return "", err
	}
	if rel, in := folder.Inside(p.Dir, res.Dir); in && rel != "" {
		return "", fmt.Errorf("%s holds the project %s. Choose a folder in it or beside it", a.short(res.Dir), p.Name)
	}
	return res.Dir, nil
}

// readSearched are the folders of p's list that its agents may open: those
// on this laptop outside the project, to read only (Frank, 2 Jan 2027: a
// form in a team's folder, to fill in). They pass the rules at each start,
// as every folder does. Of one that does not, this says so when another
// computer searches it; of the others, the start of the search does
// (searchFor).
func (a *App) readSearched(l *project.List, p *project.Project) []string {
	var out []string
	for _, r := range a.searched(p) {
		if r.dir == "" || folder.Within(r.dir, p.Dir) {
			continue
		}
		err := folder.Still(r.dir)
		if !errors.Is(err, folder.ErrLink) {
			_, err = a.hereFolder(l, p, r.dir)
		}
		switch {
		case err == nil:
			out = append(out, r.dir)
		case r.far != nil:
			fmt.Fprintf(a.Err, "! The agent cannot open the files in %s: %v. Its search goes on. To name another folder for it: kp search add <folder> --via %s\n", r.name, err, quoteArg(viaName(*r.far)))
		}
	}
	return out
}

// searchUsed reports whether the search has to run, for a start of an agent
// or for the others: a row of list opens folders, or this computer answers
// others at its address, where the first person may come on the list any
// time (serve.List.Serves).
func searchUsed(list []search.Row, serving *serve.List) bool {
	return slices.ContainsFunc(list, func(r search.Row) bool { return r.Token != "" }) || serving.Serves()
}

// searchTokens are the projects of l whose agents search, and the people
// on serving, the list of kp search serve. A folder that cannot be mounted
// now stays with its token: the search keeps its index, and tells the agent
// that it cannot be opened.
func (a *App) searchTokens(l *project.List, serving *serve.List) (out []search.Row, err error) {
	if serving.Broken { // it does not say whose folders they are: the search keeps what it noted of all
		out = append(out, search.Row{Folders: search.Listed(a.Places.SearchAccess())})
	}
	projects := slices.DeleteFunc(slices.Clone(l.Projects), func(p project.Project) bool { return !a.searchOn(&p) || !project.ValidID(p.ID) })
	if len(projects)+len(serving.People) == 0 {
		return out, nil // no secret where nobody searches
	}
	secret, err := search.Secret(a.Places.SearchSecret())
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		out = append(out, search.Row{Project: p.ID, Token: search.Token(secret, p.ID, p.SearchRound), Folders: searchFolders(&p)})
	}
	for _, who := range serving.People {
		r := search.Row{Folders: search.Folders("", who.Folders)}
		if serving.On {
			r.Token = search.PersonToken(secret, who.ID)
		}
		out = append(out, r)
	}
	return out, nil
}

// searchLeft is a folder the search goes on without, and why.
type searchLeft struct {
	f   search.Folder
	err error
}

// searchMounts are the folders that the search's container mounts: those
// that a row of list opens (searchTokens, of the projects l), each once that
// can be mounted now (search.Real), by its ID. A folder of the project
// starting (an ID; "": none, kp search serve) is made when it is missing in
// the project, and left names its folders that cannot be mounted, with why.
func (a *App) searchMounts(l *project.List, list []search.Row, starting string) (mounts []apps.SearchFolder, left []searchLeft) {
	write := a.agentsWrite(l)
	for _, r := range list {
		starts := r.Project != "" && r.Project == starting
		for _, f := range r.Folders {
			if r.Token == "" || slices.ContainsFunc(mounts, func(m apps.SearchFolder) bool { return m.ID == f.ID }) {
				continue
			}
			if err := a.searchReal(l.ByID(r.Project), f, starts); err != nil {
				if starts {
					left = append(left, searchLeft{f, err})
				}
				continue
			}
			root, rel := writtenAbove(write, f.Dir)
			mounts = append(mounts, apps.SearchFolder{Dir: f.Dir, ID: f.ID, Root: root, Path: rel, Is: folder.Number(f.Dir)})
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
// it runs.
//
// Only a list that is there is written anew, unless open says to write
// it in any case: it is not there on a laptop where no project ever
// searched, and from the start of the search's container until
// kingo-pod has looked at the folders it got (apps.SearchUp), which
// alone opens it.
func (a *App) writeSearchList(open bool) ([]search.Row, error) {
	unlock, err := fsx.Lock(a.Places.ProjectsLock())
	if err != nil {
		return nil, err
	}
	defer unlock()
	l, err := a.loadProjects()
	if err != nil {
		return nil, err
	}
	return a.searchListNow(l, a.serving(), open)
}

// searchListNow is writeSearchList for who holds the lock of the list of
// projects already, and has read it (l) and that of kp search serve.
func (a *App) searchListNow(l *project.List, serving *serve.List, open bool) ([]search.Row, error) {
	list, err := a.searchTokens(l, serving)
	if err == nil && (open || search.IsOpen(a.Places.SearchAccess())) {
		err = search.WriteAccess(a.Places.SearchAccess(), list, serving.Outside())
	}
	if err != nil {
		return nil, fmt.Errorf("kingo-pod could not write its list for the document search: %w", err)
	}
	return list, nil
}

// searchDoor is kingo-pod's list for the document search at the start of
// an agent of the project starting, as apps.SearchUp asks for it; "": kp
// search serve starts it.
type searchDoor struct {
	a        *App
	starting string
}

// now is who searches now, of the projects l, for a start: an error once
// nobody does. Then another kingo-pod turned the last one's search off since
// this one looked, and deleted the container with what it noted, or will
// (searchEnd, which waits for the lock of the apps that this start holds).
// Without the list of kp search serve, none begins either: a start makes the
// search's list anew, and the search would delete what it noted for the
// people.
func (d searchDoor) now() (l *project.List, list []search.Row, err error) {
	serving, err := serve.Load(d.a.Places.ServeFile())
	if err != nil {
		return nil, nil, err
	}
	if l, err = d.a.loadProjects(); err != nil {
		return nil, nil, err
	}
	if list, err = d.a.searchTokens(l, serving); err == nil && !searchUsed(list, serving) {
		err = errors.New("no project searches documents any more")
	}
	return l, list, err
}

func (d searchDoor) Folders() ([]apps.SearchFolder, error) {
	l, list, err := d.now()
	if err != nil {
		return nil, err
	}
	mounts, _ := d.a.searchMounts(l, list, d.starting)
	return mounts, nil
}

// Shut takes the list away under the lock of the projects, so that no
// other kingo-pod that found it there writes it back. It looks under that
// lock whether somebody searches, and makes the folder: so whoever ends the
// search later finds the folder (endIdleSearch).
func (d searchDoor) Shut() error {
	unlock, err := fsx.Lock(d.a.Places.ProjectsLock())
	if err != nil {
		return err
	}
	defer unlock()
	if _, _, err := d.now(); err != nil {
		return err
	}
	return search.Shut(d.a.Places.SearchAccess())
}

func (d searchDoor) Open() error {
	_, err := d.a.writeSearchList(true)
	return err
}

// Left names those of the folders that the project starting searches; the
// start of another project names that one's. kp search serve names those of
// the people. Another try takes a new container, for which the search has to
// stop first: while others search here, kp down alone does not stop it.
func (d searchDoor) Left(ids []string) []string {
	if d.starting == "" {
		var out []string
		for _, f := range foldersOf(d.a.serving().Now()...) {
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
	if d.a.serving().Serves() {
		again = "kp down --all, then kp search serve on"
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

// forAgent are the folders as the agent learns of them: by the names that
// the search has for them, each with its place on this laptop.
func (d *documentSearch) forAgent() []agent.Searched {
	if d == nil {
		return nil
	}
	var out []agent.Searched
	for _, f := range d.folders {
		out = append(out, agent.Searched{Name: f.Name, Dir: f.Dir})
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
		// off without kp search remove, as when the course's new
		// version has no search any more
		if a.DryRun() || !isDir(a.Places.SearchAccess()) {
			return nil
		}
		list, err := a.writeSearchList(false)
		// A later start ends the search, when this one would have to wait
		// (searchEnd) for a download in another window, which takes minutes,
		// or while Podman's machine stands still. It holds the lock until the
		// end, so that no other window takes it in between.
		release, held := apps.TryHold(a.Places.AppsLock())
		if held == nil {
			defer release()
		}
		if err == nil && !errors.Is(held, fsx.ErrHeld) {
			err = a.endIdleSearch(ctx, list)
		}
		if err != nil && !errors.Is(err, apps.ErrMachineStopped) {
			fmt.Fprintf(a.Err, "! %v\n", err)
		}
		return nil
	}
	d := &documentSearch{folders: searchFolders(p)}
	if a.DryRun() {
		return d
	}
	list, err := a.writeSearchList(false)
	i := slices.IndexFunc(list, func(r search.Row) bool { return r.Project == p.ID })
	var left []searchLeft
	if err == nil && i >= 0 {
		var l *project.List
		if l, err = a.loadProjects(); err == nil {
			_, left = a.searchMounts(l, list, p.ID)
		}
	}
	switch {
	case err != nil:
		fmt.Fprintf(a.Err, "! The document search for the agents did not start: %v. The agent starts without it.\n", err)
		return d
	case i < 0: // another kingo-pod turned it off just now
		return nil
	}
	d.token = list[i].Token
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
	running bool
	indexes map[string]apps.SearchIndex
	err     error         // apps.ErrNoPodman, or what Podman said
	done    bool          // Podman answered in time
	machine *apps.Machine // a Mac's, where the search runs; nil: none, or not known
	serves  bool          // for kp search serve: its service starts the search, no agent
	shut    []string      // the folders (IDs) that the search cannot get now: gone, or a link
}

// lookAtSearch asks the document search what it read of the folders of p,
// for at most wait; nil when p's agents search no documents.
func (a *App) lookAtSearch(ctx context.Context, p *project.Project, wait time.Duration) *searchLook {
	if p == nil || !a.searchOn(p) {
		return nil
	}
	return a.lookAtFolders(ctx, p, searchFolders(p), wait)
}

// lookAtFolders is lookAtSearch for folders of p, or of people (nil).
func (a *App) lookAtFolders(ctx context.Context, p *project.Project, folders []search.Folder, wait time.Duration) *searchLook {
	sl := &searchLook{}
	for _, f := range folders {
		// a folder in the project that is missing is made at the next start
		if err := a.searchReal(p, f, false); err != nil && !(f.Inside() && errors.Is(err, search.ErrGone)) {
			sl.shut = append(sl.shut, f.ID)
		}
	}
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

// state is how far the search on this laptop is with the folder f of a
// list, in a few words; details adds what it cannot read, for kp status.
func (sl *searchLook) state(f search.Folder, details bool) string {
	switch {
	case errors.Is(sl.err, apps.ErrNoPodman):
		return "the search needs Podman"
	case !sl.done:
		return "Podman did not answer in time"
	case sl.err != nil && details:
		return fmt.Sprintf("kingo-pod could not ask the search: %v", sl.err)
	case sl.err != nil:
		return "the search did not answer"
	case slices.Contains(sl.shut, f.ID):
		return "cannot be opened now"
	case !sl.running:
		return "the search starts with the agent"
	}
	ix, ok := sl.indexes[f.ID]
	if !ok || ix.Later {
		if sl.serves { // at the next look of serveKeep
			return "added within a minute"
		}
		return "waits for the agent's next start"
	}
	if _, shut := ix.Closed[""]; shut {
		return "cannot be opened now"
	}
	text := docsRead(ix.Looked, ix.Read, ix.Waiting)
	if !details {
		return text
	}
	kinds := 0
	for _, n := range ix.Unsupported {
		kinds += n
	}
	if kinds > 0 {
		text += fmt.Sprintf(", %d of a kind it cannot read", kinds)
	}
	if n := len(ix.Errors); n > 0 {
		text += fmt.Sprintf(", %d with a problem", n)
	}
	return text
}

// docsRead says how many documents of a folder a search has read; looked:
// it saw all of the folder since its start.
func docsRead(looked bool, read, waiting int) string {
	switch {
	case waiting > 0:
		return fmt.Sprintf("%d of %s read", read, count(read+waiting, "document"))
	case !looked && read == 0:
		return "reads it now"
	}
	return count(read, "document")
}
