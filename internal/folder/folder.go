// Package folder decides whether a coding agent may work in a folder.
//
// The agent may read and write everything in the folder, and what it reads
// goes to the model's company. The rules come from kingo 1.4
// (claude_folder_rules, after the review of 18 Nov 2026), plus the cloud
// rule of Runde 34: the top of a cloud folder is refused, a folder inside
// one gets a warning.
package folder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// Env is what the rules look at besides the folder itself.
type Env struct {
	Home    string   // the home folder
	Cwd     string   // where kingo was started, for relative folders
	Path    []string // the folders of PATH
	Private []string // kingo's and nono's own folders (keys, settings, agents' logins and temp files)
	// AgentsWrite are the folders that agents write, with links resolved: a
	// link in one of them is refused (walk)
	AgentsWrite []string
}

// Result is a folder the agent may use.
type Result struct {
	Dir     string // the full path, links resolved
	Warning string // set when the folder lies in a cloud folder, or is a hidden one (CheckGiven)
}

// inFileExplorer says how a student gets the files of a Windows folder into
// a project (Frank, 31 Dec 2026: "that folder" was unclear, and kp opens it).
const inFileExplorer = "Copy the files you need into your project. To open the project in File Explorer, run kp projects, pick it and choose Show the folder"

// wide are the folders of a home folder that are too wide as a whole; a
// folder inside them is fine.
var wide = []string{"Desktop", "Documents", "Downloads", "Pictures", "Music", "Movies", "Library"}

// Check applies the rules to a folder as the student typed it, for an
// agent that writes there: a project, or a folder to write in.
func Check(want string, env Env) (Result, error) { return check(want, env, toWrite) }

// CheckRead applies the rules to a folder that is only read (the document
// search's): as Check, but a folder of commands or ~/Library/LaunchAgents is
// fine there, as nobody puts anything into it (kingo 1.4,
// claude_folder_rules: those rules are for --in and --write).
func CheckRead(want string, env Env) (Result, error) { return check(want, env, toRead) }

// CheckGiven applies the rules to a folder that the student gives an agent
// to read (kpc --read, a project's folder to read): as CheckRead, but a
// hidden folder is fine, with a warning. kp refused it until Frank's word of
// 2 Jan 2027: an agent that needs one then proposes kp's --nono, which is
// harder to read and may open more. Refused stay kingo-pod's own folders and
// those with keys that nono closes too (closed).
func CheckGiven(want string, env Env) (Result, error) { return check(want, env, toGive) }

// What a folder is for.
const (
	toWrite = iota
	toRead
	toGive
)

// closed are the hidden folders and files of the home folder in which
// programs keep keys, passwords and logins, and which nono closes above every
// grant: its groups deny_credentials, deny_keychains, deny_browser_data,
// deny_shell_history and deny_shell_configs (nono 0.83, policy.json). On a Mac
// a grant on one does nothing. Under Linux nono opens it, or does not start
// when the grant is on a folder that holds one: also a file that is a link
// into ~/dotfiles. So kp refuses both, on every system. The last line is
// kp's own: Podman's machine and its like keep the key there that opens a
// virtual machine, which has the home folder, and Podman keeps the apps' data
// there under Linux.
var closed = []string{".ssh", ".gnupg", ".aws", ".azure", ".config/gcloud", ".gcloud", ".kube", ".docker", ".config/bun",
	".vault-token", ".credentials", ".secrets", ".keys", ".pki", ".terraform.d", ".config/op", ".op", ".password-store", ".1password",
	".local/share/keyrings", ".config/google-chrome", ".config/chromium", ".mozilla/firefox", ".config/microsoft-edge",
	".config/BraveSoftware", ".config/vivaldi", ".config/opera", ".config/fish",
	".git-credentials", ".netrc", ".npmrc", ".bunfig.toml", ".env", ".envrc", ".bash_history", ".zsh_history", ".history", ".python_history",
	".zshrc", ".zprofile", ".zshenv", ".zlogin", ".zlogout", ".bashrc", ".bash_profile", ".bash_login", ".bash_logout", ".profile",
	".local/share/containers", ".config/containers", ".colima", ".lima", ".orbstack"}

// ex is the folder the rules name as an example.
const ex = "~/projects/thesis"

// Full is the folder want as the full path that the rules open: ~ and
// ~/… from the home folder, another relative path from env.Cwd. A full
// path stays as it was typed, with a ".." in it too: the system takes
// that from where a link before it leads.
func Full(want string, env Env) (string, error) {
	switch {
	case want == "":
		return "", fmt.Errorf("name a folder, for example %s", ex)
	case strings.HasPrefix(want, "-"):
		return "", fmt.Errorf("%s is not a folder. Name a folder, for example %s", want, ex)
	case want == "~":
		want = env.Home
	case strings.HasPrefix(want, "~/"):
		want = filepath.Join(env.Home, want[2:])
	}
	if !filepath.IsAbs(want) {
		if env.Cwd == "" {
			return "", fmt.Errorf("kingo-pod cannot tell which folder you are in. Name the folder in full, for example %s", ex)
		}
		want = filepath.Join(env.Cwd, want)
	}
	return want, nil
}

func check(want string, env Env, use int) (Result, error) {
	want, err := Full(want, env)
	if err != nil {
		return Result{}, err
	}
	if isWindows(want) {
		return Result{}, fmt.Errorf("%s is a Windows folder. kingo-pod takes a folder in Linux, for example %s, because the sandbox is tested there. "+inFileExplorer, want, ex)
	}
	link, dir := walk(want, env.AgentsWrite)
	if link != "" {
		return Result{}, agentsLink(link)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return Result{}, fmt.Errorf("there is no folder %s", want)
	}
	if isWindows(dir) {
		return Result{}, fmt.Errorf("%s is a Windows folder (%s). kingo-pod takes a folder in Linux, because the sandbox is tested there. "+inFileExplorer, want, dir)
	}
	home := real(env.Home)
	seen := asked{}
	rel, inside := seen.below(dir, home)
	if !inside || rel == "" {
		return Result{}, fmt.Errorf("choose a folder inside your home folder (%s), not %s and not the home folder itself. The agent may read and change everything in the folder that you give it", home, dir)
	}
	hidden := strings.HasPrefix(rel, ".")
	if hidden && use != toGive {
		return Result{}, fmt.Errorf("%s is a hidden folder of your home folder, where programs keep their settings and keys. Choose a folder for your work, or copy the files into one", dir)
	}
	for _, w := range wide {
		if same(dir, filepath.Join(home, w)) {
			return Result{}, fmt.Errorf("%s holds too much to give to the agent as a whole. The agent may read and change everything in it. Choose a folder inside it, or make one: mkdir -p %s", dir, ex)
		}
	}
	for _, p := range privatePlaces(env) {
		if p.link && use == toGive { // a hidden folder of the home folder that lies elsewhere
			_, in := seen.below(dir, p.at)
			_, holds := seen.below(p.at, dir)
			hidden = hidden || in || holds
			continue
		}
		if _, in := seen.below(dir, p.at); in {
			return Result{}, fmt.Errorf("%s is in %s, where kingo-pod or another program keeps its keys and settings. Choose a folder for your work, or copy the files into one", dir, p.name)
		}
		if _, holds := seen.below(p.at, dir); holds {
			return Result{}, fmt.Errorf("%s holds %s, where kingo-pod or another program keeps its keys and settings. Choose a folder for your work, or copy the files into one", dir, p.name)
		}
	}
	if use == toGive {
		const instead = "Choose another folder, or copy the files the agent needs into your project"
		for _, c := range closed {
			at := real(filepath.Join(home, c))
			if _, in := seen.below(dir, at); in {
				return Result{}, fmt.Errorf("~/%s holds keys, passwords or logins, and the sandbox keeps it closed. "+instead, c)
			}
			if _, holds := seen.below(at, dir); holds {
				return Result{}, fmt.Errorf("%s holds ~/%s, which the sandbox keeps closed: programs keep keys, passwords and logins there. "+instead, dir, c)
			}
		}
	}
	if use == toWrite { // commandPlaces looks at each folder of PATH: not at every start for a folder to read
		if _, in := seen.below(dir, filepath.Join(home, "Library", "LaunchAgents")); in {
			return Result{}, fmt.Errorf("%s is in ~/Library/LaunchAgents, where your Mac keeps programs it starts by itself at login. A program that the agent put there would run outside the sandbox. Choose another folder", dir)
		}
		for _, p := range commandPlaces(env) {
			if _, holds := seen.below(p, dir); holds {
				return Result{}, fmt.Errorf("%s is or holds %s, a folder where your terminal finds its commands. A program that the agent put there would run outside the sandbox. Choose a folder without commands in it. Is a Python environment on in this terminal? Type deactivate, then start again", dir, p)
			}
		}
	}
	res := Result{Dir: dir}
	if hidden {
		res.Warning = fmt.Sprintf("%s is a hidden folder, or lies in one, where programs keep their settings and sometimes keys. The agent may read everything in it, and what it reads goes to the model's provider.", dir)
	}
	for _, c := range cloudRoots(home) {
		if same(dir, c) {
			return Result{}, fmt.Errorf("%s is the top of a cloud folder, which holds too much to give to the agent as a whole. Choose a folder inside it, or make one", dir)
		}
		if _, in := seen.below(dir, c); in {
			cloud := fmt.Sprintf("%s is in a cloud folder (%s). The agent's sessions may break when the cloud syncs them. A folder outside the cloud, like ~/projects, is safer.", dir, c)
			res.Warning = strings.TrimSpace(res.Warning + " " + cloud)
		}
	}
	return res, nil
}

func isWindows(p string) bool { return p == "/mnt" || strings.HasPrefix(p, "/mnt/") }

func agentsLink(link string) error {
	return fmt.Errorf("%s is a link, and kingo-pod follows no link in a folder where agents work: an agent could have put it there to reach another folder. If you made the link yourself, give the path of the folder it leads to", link)
}

// NoAgentsLink is the rule for links alone (walk), for a folder that
// kingo-pod itself or an app opens: the full path dir may be missing.
func NoAgentsLink(dir string, write []string) error {
	if link, _ := walk(dir, write); link != "" {
		return agentsLink(link)
	}
	return nil
}

// walk opens the full path as the system does, one step at a time. link is
// the first link on the way that lies in one of write, the folders that
// agents write: an agent may have put it there, for the student to give.
// Without one, end is the folder the path leads to, with no link left in
// its path. A link elsewhere is followed (a cloud folder in the home folder
// is often one), one step of its own path at a time, since it may lead to a
// link in one of write; ".." is taken from where the way is by then. Both
// are "" when a step is missing.
func walk(path string, write []string) (link, end string) {
	at, rest := string(filepath.Separator), steps(path)
	for links := 0; len(rest) > 0; {
		name := rest[0]
		rest = rest[1:]
		if name == ".." {
			at = filepath.Dir(at)
			continue
		}
		next := filepath.Join(at, name)
		fi, err := os.Lstat(next)
		if err != nil {
			return "", ""
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			at = next
			continue
		}
		if slices.ContainsFunc(write, func(top string) bool { return Within(at, top) }) {
			return next, ""
		}
		target, err := os.Readlink(next)
		if links++; err != nil || links > 40 { // as the system: a link that leads to itself
			return "", ""
		}
		if filepath.IsAbs(target) {
			at = string(filepath.Separator)
		}
		rest = append(steps(target), rest...)
	}
	return "", at
}

// steps are the steps of a path, without the empty ones and ".".
func steps(path string) []string {
	return slices.DeleteFunc(strings.Split(filepath.ToSlash(path), "/"), func(s string) bool { return s == "" || s == "." })
}

// ErrLink is the error for a folder that kingo-pod keeps, and that is a link
// by now or lies behind one. It does not advise to give the folder behind
// the link: that is what an agent that swapped the folder wants.
var ErrLink = errors.New("it is a link, or lies behind one, and kingo-pod follows no link here: an agent could have put it there to reach another folder")

// Still returns nil when dir, which was kept with its links resolved (Check,
// CheckRead), still leads to itself, and ErrLink when it leads elsewhere.
func Still(dir string) error {
	real, err := filepath.EvalSymlinks(dir)
	if err == nil && real != dir {
		return ErrLink
	}
	return err
}

// below reports whether p is top or inside top, and the path from top to
// p. Where the paths do not say so, the folders themselves are asked: a
// Mac takes ~/library/launchagents for ~/Library/LaunchAgents, and a rule
// for the one holds for the other (kingo 1.4, claude_below: "it compares
// folders, not names"; found again on 31 Dec 2026, when a folder typed
// with other capitals passed the rules for a place with keys).
func below(p, top string) (string, bool) { return asked{}.below(p, top) }

// Number is the number of the folder that is at dir now, its disk's and its
// own ("2049:131073"); "" when there is none. Another folder that takes its
// place has another number.
func Number(dir string) string {
	fi, err := os.Stat(dir)
	if err != nil {
		return ""
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d:%d", st.Dev, st.Ino)
}

// asked keeps what the folders said (os.Stat) while the rules look at
// one folder: they ask about the same folders, and the folders above
// them, some hundred times, and under Windows a folder of PATH on a
// Windows drive answers slowly.
type asked map[string]os.FileInfo

// of is the folder at path; nil when there is none.
func (a asked) of(path string) os.FileInfo {
	fi, ok := a[path]
	if !ok {
		if st, err := os.Stat(path); err == nil {
			fi = st
		}
		a[path] = fi
	}
	return fi
}

func (a asked) below(p, top string) (string, bool) {
	if rel, err := filepath.Rel(top, p); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
		if rel == "." {
			rel = ""
		}
		return rel, true
	}
	want := a.of(top)
	if want == nil {
		return "", false
	}
	rel := ""
	for at := p; ; {
		if fi := a.of(at); fi != nil && os.SameFile(fi, want) {
			return rel, true
		}
		up := filepath.Dir(at)
		if up == at {
			return "", false
		}
		rel, at = filepath.Join(filepath.Base(at), rel), up
	}
}

// Inside reports whether the folder p is top or lies in it, and its path
// from top. Both are full paths with links resolved. Where the paths do
// not say so, the folders themselves are asked: a Mac takes
// ~/projects/Practice for ~/projects/practice, and what an agent may
// write in the one, it may write in the other (kingo 1.4, claude_below:
// "it compares folders, not names").
func Inside(p, top string) (rel string, ok bool) { return below(p, top) }

func same(a, b string) bool {
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(fa, fb)
}

// real resolves links; a path that does not exist stays as it is.
func real(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

type place struct {
	at, name string
	link     bool // a hidden entry of the home folder that is a link
}

// privatePlaces are kingo's and nono's folders, and where each hidden
// entry of the home folder that is a link really lies: a dotfiles setup
// keeps ~/.config in ~/dotfiles/config, where the rule for hidden folders
// does not see it (the review of 18 Nov 2026).
func privatePlaces(env Env) []place {
	var out []place
	for _, d := range env.Private {
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			out = append(out, place{at: real(d), name: d})
		}
	}
	entries, _ := os.ReadDir(env.Home)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") || e.Type()&os.ModeSymlink == 0 {
			continue
		}
		link := filepath.Join(env.Home, e.Name())
		target, err := filepath.EvalSymlinks(link)
		if err != nil {
			continue
		}
		// A linked file such as ~/.zshrc: the file is private, its folder is not.
		out = append(out, place{at: target, name: link, link: true})
	}
	return out
}

// commandPlaces are the folders of PATH and ~/bin, as on the disk. A
// program put there runs outside the sandbox the next time someone starts
// it (the review of 18 Nov 2026).
func commandPlaces(env Env) []string {
	var out []string
	for _, p := range append(append([]string{}, env.Path...), filepath.Join(env.Home, "bin")) {
		if !filepath.IsAbs(p) {
			continue
		}
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			out = append(out, real(p))
		}
	}
	return out
}

// cloudRoots are the tops of the cloud folders kingo knows: iCloud Drive,
// the File Provider folders (OneDrive, Dropbox, Google Drive …) in
// ~/Library/CloudStorage, and the classic ~/Dropbox and ~/OneDrive.
func cloudRoots(home string) []string {
	out := []string{
		filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs"),
		filepath.Join(home, "Dropbox"),
		filepath.Join(home, "OneDrive"),
	}
	if entries, err := os.ReadDir(filepath.Join(home, "Library", "CloudStorage")); err == nil {
		for _, e := range entries {
			out = append(out, filepath.Join(home, "Library", "CloudStorage", e.Name()))
		}
	}
	var exist []string
	for _, c := range out {
		if fi, err := os.Stat(c); err == nil && fi.IsDir() {
			exist = append(exist, real(c))
		}
	}
	return exist
}

// Cloud is the top of the cloud folder that dir lies in, or "": iCloud
// Drive, or a folder of OneDrive, Google Drive, Dropbox and the like. dir is
// a full path with links resolved. A Desktop that iCloud keeps too has a
// path of its own, and is not seen.
func Cloud(dir, home string) string {
	for _, c := range cloudRoots(real(home)) {
		if Within(dir, c) {
			return c
		}
	}
	return ""
}

// InCloud is the folder called name right below the top of one of the cloud
// folders, where a folder that others share with the student lies; "" for
// none.
func InCloud(name, home string) string {
	for _, c := range cloudRoots(real(home)) {
		dir := filepath.Join(c, name)
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}
	}
	return ""
}

// Within reports whether the folder a lies in the folder b, or is b; both
// full paths with links resolved.
func Within(a, b string) bool {
	_, in := below(a, b)
	return in
}
