package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

// More folders for a project (plan of step 3, part 3g): kept with the
// project (kingo projects, then Folders) or for one start (kc --read
// <folder>, --write <folder>, as in kingo 1.4). The rules are those of a
// project's folder (folder.Check; only to read: folder.CheckRead), and
// more: not in the project, the project not in it, no other kingo project
// to write in, and no link that an agent could have made (typedFolder).

// noCopy is what kingo says of a folder the agent may change.
const noCopy = "kingo-pod keeps no copy of this folder, because its commits and undo reach only the project"

// startLine is what kpc takes from the start of its arguments: the
// project's folder, --read and --write with theirs, --key with the name of
// a key, --nono with flags of nono's, and --yolo, --login and --continue.
// The rest goes to the agent.
type startLine struct {
	want              string   // the project's folder
	read, write       []string // --read, --write
	key               string   // --key: the agent takes this key here from now on
	nono              string   // --nono: flags of nono's, as typed (part Q)
	nonoFlags         []string // and checked (sandbox.OwnFlags)
	yolo, login, cont bool     // --yolo, --login, --continue
	rest              []string // the agent's
}

func splitStart(args []string) (startLine, error) {
	var s startLine
	took := false
	for len(args) > 0 {
		a := args[0]
		switch a {
		case "--yolo":
			s.yolo, args = true, args[1:]
			continue
		case "--login":
			s.login, args = true, args[1:]
			continue
		case "--continue":
			s.cont, args = true, args[1:]
			continue
		}
		name, value, eq := strings.Cut(a, "=")
		if name == "--nono" {
			// its value begins with --, so it is always the next word
			if args = args[1:]; !eq && len(args) > 0 {
				value, args = args[0], args[1:]
			}
			if s.nono != "" {
				return startLine{}, usageError{"--nono goes only once in a start: put all of nono's flags in one word, as in --nono '--read=/opt/data --open-port=8080'"}
			}
			flags, err := sandbox.OwnFlags(value)
			if err != nil {
				return startLine{}, usageError{err.Error()}
			}
			s.nono, s.nonoFlags = value, flags
			continue
		}
		if name != "--read" && name != "--write" && name != "--key" {
			if !took && !strings.HasPrefix(a, "-") {
				s.want, took, args = a, true, args[1:]
				continue
			}
			if s.nono != "" {
				if err := leftOut(s.nono, args); err != nil {
					return startLine{}, err
				}
			}
			s.rest = args
			return s, nil
		}
		args = args[1:]
		if !eq && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			value, args = args[0], args[1:]
		}
		switch {
		case name == "--key" && strings.TrimSpace(value) == "":
			return startLine{}, usageError{"--key needs the name of one of your keys, for example: kp claude --key ollama. To see them: kp keys"}
		case name == "--key" && s.key != "":
			return startLine{}, usageError{"--key goes only once in a start"}
		case name == "--key":
			s.key = value
		case value == "":
			return startLine{}, usageError{fmt.Sprintf("%s needs a folder, for example: kp claude %s ~/projects/notes", name, name)}
		case name == "--read":
			s.read = append(s.read, value)
		default:
			s.write = append(s.write, value)
		}
	}
	return s, nil
}

// leftOut refuses the agent's words if one is a flag of nono's that no
// agent has (sandbox.OnlyNonos): kp claude --nono --read=/a
// --open-port=8080 ~/p, where the shell split nono's flags, would give the
// second and the folder after it to the agent, and kp would keep --nono
// for another project. It looks at all of them up to a bare --, as one of
// the agent's may come first (--verbose). Its line has nono's flags in one
// word, without kp's command: kpx's are Codex's.
func leftOut(nono string, words []string) error {
	if i := slices.Index(words, "--"); i >= 0 {
		words = words[:i]
	}
	line, first := nono, ""
	for _, w := range words {
		if sandbox.OnlyNonos(w) {
			if first == "" {
				first = w
			}
			line += " " + nonoWord(w)
		}
	}
	if first == "" {
		return nil
	}
	return usageError{fmt.Sprintf("%s is a flag of nono's: give all of nono's flags to --nono in one word, in quotes: --nono %s", first, quoteArg(line))}
}

// nonoWord is w as one word in a line for --nono, which sandbox.OwnFlags
// splits as a shell does: in "…" if it has a space or a quote.
func nonoWord(w string) string {
	if !strings.ContainsAny(w, " \t\n'\"\\$`") {
		return w
	}
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`")
	return `"` + r.Replace(w) + `"`
}

// byItsOwnPath is the advice for a link in a path that the student typed.
const byItsOwnPath = "Give the path of the folder itself, without the link"

// errSwapped: a folder that a project has is a link now, or lies behind
// one. kp kept it with the links resolved, so the link is new.
var errSwapped = errors.New("it is a link now, or lies behind one. When you gave it to the project it was none, so an agent may have put the link there to reach another folder")

// typedFolder opens the folder want, as the student typed it, by the rules
// check. It refuses a link on the way that lies in a folder that agents
// write (search.LinkIn): an agent may have put it there, for the student to
// give. And check must have opened the folder that walk ended at, or the
// way changed in between.
func (a *App) typedFolder(l *project.List, want string, check func(string, folder.Env) (folder.Result, error)) (folder.Result, error) {
	env := a.folderEnv(a.cwd())
	full, err := folder.Full(want, env)
	if err != nil {
		return folder.Result{}, err
	}
	link, end := search.LinkIn(full, a.agentsWrite(l))
	if link != "" {
		return folder.Result{}, fmt.Errorf("the agents cannot use %s: %w. %s", a.short(link), search.ErrLink, byItsOwnPath)
	}
	res, err := check(want, env)
	if err != nil {
		return folder.Result{}, err
	}
	if res.Dir != end {
		return folder.Result{}, fmt.Errorf("the way to %s changed while kingo-pod looked at it. Nothing changed. Try again", a.short(res.Dir))
	}
	return res, nil
}

// moreFolder checks a folder for p: write says the agent may change it.
// It returns the folder, full and with links resolved.
func (a *App) moreFolder(l *project.List, p *project.Project, want string, write bool) (string, error) {
	check := folder.CheckRead
	if write {
		check = folder.Check
	}
	res, err := a.typedFolder(l, want, check)
	if err != nil {
		return "", err
	}
	dir := res.Dir
	switch {
	case folder.Within(dir, p.Dir):
		return "", fmt.Errorf("%s is in the project %s already", a.short(dir), p.Name)
	case folder.Within(p.Dir, dir):
		return "", fmt.Errorf("%s holds the project %s. Choose a folder beside it", a.short(dir), p.Name)
	}
	if write {
		for _, q := range l.Projects {
			if q.ID != p.ID && (folder.Within(dir, q.Dir) || folder.Within(q.Dir, dir)) {
				return "", fmt.Errorf("%s is or holds the kingo-pod project %s. An agent of %s would change it without the commits that kingo-pod makes for %s. Give it to the agent to read only (--read), or open %s itself", a.short(dir), q.Name, p.Name, q.Name, q.Name)
			}
		}
	}
	if res.Warning != "" {
		fmt.Fprintln(a.Err, "! "+res.Warning)
	}
	return dir, nil
}

// startFolders are the more folders of this start: the project's, and
// those of kc --read and --write. A folder of the project that is gone,
// is a link now, or no longer passes the rules, kc leaves out and says so.
func (a *App) startFolders(l *project.List, p *project.Project, read, write []string) (r, w []string, err error) {
	for _, f := range p.Folders {
		dir, err := a.moreFolder(l, p, f.Dir, f.Write)
		if errors.Is(err, search.ErrLink) || err == nil && dir != f.Dir {
			err = errSwapped
		}
		if err != nil {
			fmt.Fprintf(a.Err, "! kingo-pod leaves out %s. %s. To take it off the list, run kp projects and choose %s, then Give its agents more folders.\n", a.short(f.Dir), upper(err.Error()), p.Name)
			continue
		}
		if f.Write {
			w = append(w, dir)
		} else {
			r = append(r, dir)
		}
	}
	for _, want := range read {
		dir, err := a.moreFolder(l, p, want, false)
		if err != nil {
			return nil, nil, fmt.Errorf("kingo-pod cannot give the agent %s to read: %w", want, err)
		}
		r = append(r, dir)
	}
	for _, want := range write {
		dir, err := a.moreFolder(l, p, want, true)
		if err != nil {
			return nil, nil, fmt.Errorf("kingo-pod cannot give the agent %s to change: %w", want, err)
		}
		w = append(w, dir)
	}
	// each once; a folder to change is one to read too
	w = once(w)
	r = slices.DeleteFunc(once(r), func(d string) bool { return slices.Contains(w, d) })
	return r, w, nil
}

// once keeps the first of each folder, in order.
func once(dirs []string) []string {
	var out []string
	for _, d := range dirs {
		if !slices.Contains(out, d) {
			out = append(out, d)
		}
	}
	return out
}

// addFolder gives p one more folder, kept until the student takes it away.
func (a *App) addFolder(l *project.List, p *project.Project, want string, write bool) error {
	dir, err := a.moreFolder(l, p, want, write)
	if err != nil {
		return err
	}
	p.Folders = slices.DeleteFunc(p.Folders, func(f project.Folder) bool { return f.Dir == dir })
	p.Folders = append(p.Folders, project.Folder{Dir: dir, Write: write})
	if err := a.saveProjects(l); err != nil {
		return err
	}
	if write {
		fmt.Fprintf(a.Out, "✓ The agents of %s may read and change %s at each start. %s.\n", p.Name, a.short(dir), noCopy)
	} else {
		fmt.Fprintf(a.Out, "✓ The agents of %s may read %s at each start.\n", p.Name, a.short(dir))
	}
	return nil
}

// foldersLine says a project's more folders: "~/data (read) · ~/out (read
// and write)".
func (a *App) foldersLine(p project.Project) string {
	var out []string
	for _, f := range p.Folders {
		out = append(out, fmt.Sprintf("%s (%s)", a.short(f.Dir), f.How()))
	}
	return strings.Join(out, " · ")
}

// projectFolders is the menu kingo projects, then a project, then Folders.
func (a *App) projectFolders(l *project.List, p *project.Project) error {
	list := []choice{{"+ Add a folder", "+"}}
	for _, f := range p.Folders {
		list = append(list, choice{fmt.Sprintf("%s  (%s) · take it away", a.short(f.Dir), f.How()), f.Dir})
	}
	picked, err := a.choose(fmt.Sprintf("More folders for %s. Its agents may use them at each start.", p.Name), list)
	if err != nil {
		return err
	}
	if picked != "+" {
		p.Folders = slices.DeleteFunc(p.Folders, func(f project.Folder) bool { return f.Dir == picked })
		if err := a.saveProjects(l); err != nil {
			return err
		}
		fmt.Fprintf(a.Out, "✓ The agents of %s no longer get %s.\n", p.Name, a.short(picked))
		return nil
	}
	want, err := a.askText("The folder", "~/projects/notes", nil)
	if err != nil {
		return err
	}
	if want == "" {
		return errors.New("you gave no folder. Nothing changed")
	}
	how, err := a.choose("May the agents change it?", []choice{
		{"Read only", "read"},
		{"Read and write (" + noCopy + ")", "write"},
	})
	if err != nil {
		return err
	}
	return a.addFolder(l, p, want, how == "write")
}
