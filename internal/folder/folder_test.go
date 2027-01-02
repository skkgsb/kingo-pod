package folder

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	home string
	env  Env
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir()) // macOS: /var is a link to /private/var
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	for _, d := range []string{
		"projects/thesis", "Desktop/notes", "Documents", "Library/LaunchAgents",
		"Library/CloudStorage/OneDrive-SKKU/course", ".config/kingo-pod", ".local/bin", "dotfiles/config", "bin",
	} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	os.Symlink(filepath.Join(home, "dotfiles", "config"), filepath.Join(home, ".dots"))
	os.Symlink(filepath.Join(home, "projects", "thesis"), filepath.Join(home, "thesis-link"))
	return fixture{home, Env{
		Home:    home,
		Cwd:     filepath.Join(home, "projects"),
		Path:    []string{filepath.Join(home, ".local/bin"), "/usr/bin", "relative/bin"},
		Private: []string{filepath.Join(home, ".config/kingo-pod")},
	}}
}

func TestAllowed(t *testing.T) {
	f := newFixture(t)
	for _, want := range []string{"~/projects/thesis", "thesis", f.home + "/thesis-link", "~/Desktop/notes"} {
		r, err := Check(want, f.env)
		if err != nil {
			t.Errorf("%s: %v", want, err)
			continue
		}
		if r.Dir != filepath.Join(f.home, "projects", "thesis") && r.Dir != filepath.Join(f.home, "Desktop", "notes") {
			t.Errorf("%s: dir %s", want, r.Dir)
		}
		if r.Warning != "" {
			t.Errorf("%s: warning %q", want, r.Warning)
		}
	}
}

func TestRefused(t *testing.T) {
	f := newFixture(t)
	cases := map[string]string{
		"":                                     "name a folder",
		"--yes":                                "is not a folder",
		"/mnt/c/Users/min":                     "choose Show the folder",
		"~/nope":                               "there is no folder",
		"~":                                    "inside your home folder",
		"/usr":                                 "inside your home folder",
		"~/.config":                            "hidden folder",
		"~/Desktop":                            "holds too much to give to the agent as a whole",
		"~/Documents":                          "holds too much to give to the agent as a whole",
		"~/Library":                            "holds too much to give to the agent as a whole",
		"~/dotfiles":                           "keeps its keys and settings", // holds what ~/.dots points to
		"~/dotfiles/config":                    "keeps its keys and settings",
		"~/Library/LaunchAgents":               "LaunchAgents",
		"~/bin":                                "commands",
		"~/Library/CloudStorage/OneDrive-SKKU": "top of a cloud folder",
	}
	for want, why := range cases {
		_, err := Check(want, f.env)
		if err == nil {
			t.Errorf("%q: allowed", want)
			continue
		}
		if !strings.Contains(err.Error(), why) {
			t.Errorf("%q: %v (want %q)", want, err, why)
		}
	}
}

func TestHomeHoldingPrivate(t *testing.T) {
	f := newFixture(t)
	// ~/.local holds ~/.local/bin (PATH): hidden anyway; a normal folder holding PATH:
	os.MkdirAll(filepath.Join(f.home, "tools", "bin"), 0o755)
	f.env.Path = append(f.env.Path, filepath.Join(f.home, "tools", "bin"))
	if _, err := Check("~/tools", f.env); err == nil || !strings.Contains(err.Error(), "commands") {
		t.Errorf("~/tools: %v", err)
	}
}

func TestCloudWarning(t *testing.T) {
	f := newFixture(t)
	r, err := Check("~/Library/CloudStorage/OneDrive-SKKU/course", f.env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(r.Warning, "cloud folder") {
		t.Errorf("warning %q", r.Warning)
	}
	if c := Cloud(r.Dir, f.env.Home); filepath.Base(c) != "OneDrive-SKKU" {
		t.Errorf("the cloud folder %q", c)
	}
	if c := Cloud(filepath.Join(f.env.Home, "projects"), f.env.Home); c != "" {
		t.Errorf("not in the cloud: %q", c)
	}
}

// A folder that others share with the student lies right below the top of a
// cloud folder, and its name alone finds it.
func TestInCloud(t *testing.T) {
	f := newFixture(t)
	cloud := filepath.Join(f.home, "Library", "CloudStorage", "OneDrive-SKKU")
	if got := InCloud("course", f.home); got != filepath.Join(cloud, "course") {
		t.Errorf("course: %q", got)
	}
	if err := os.WriteFile(filepath.Join(cloud, "notes"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	// a file, a folder deeper down, and a folder outside of the clouds
	if err := os.MkdirAll(filepath.Join(cloud, "course", "week 1"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"notes", "week 1", "Documents", "reports"} {
		if got := InCloud(name, f.home); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestRelativeWithoutCwd(t *testing.T) {
	f := newFixture(t)
	f.env.Cwd = ""
	if _, err := Check("thesis", f.env); err == nil {
		t.Error("relative folder without cwd allowed")
	}
}

// Inside asks the folders themselves where their paths do not say so: a
// Mac takes Thesis for thesis.
func TestInside(t *testing.T) {
	f := newFixture(t)
	thesis := filepath.Join(f.home, "projects", "thesis")
	os.MkdirAll(filepath.Join(thesis, "notes", "2026"), 0o755)
	for _, tc := range []struct {
		p, top, rel string
		in          bool
	}{
		{thesis, thesis, "", true},
		{filepath.Join(thesis, "notes", "2026"), thesis, "notes/2026", true},
		{filepath.Join(thesis, "not-there"), thesis, "not-there", true}, // by its path
		{filepath.Join(f.home, "projects"), thesis, "", false},
		{filepath.Join(f.home, "projects", "thesis-old"), thesis, "", false},
		{filepath.Join(f.home, "Desktop", "notes"), thesis, "", false},
		{thesis, filepath.Join(f.home, "gone"), "", false},
	} {
		if rel, in := Inside(tc.p, tc.top); rel != tc.rel || in != tc.in {
			t.Errorf("Inside(%s, %s) = %q %v, want %q %v", tc.p, tc.top, rel, in, tc.rel, tc.in)
		}
	}
	other := filepath.Join(f.home, "Projects", "Thesis")
	if _, err := os.Stat(other); err != nil {
		t.Log("this disk tells Thesis from thesis: nothing more to try")
		return
	}
	if rel, in := Inside(filepath.Join(other, "notes", "2026"), thesis); rel != "notes/2026" || !in {
		t.Errorf("by other capitals: %q %v", rel, in)
	}
	if rel, in := Inside(other, thesis); rel != "" || !in {
		t.Errorf("the folder itself by other capitals: %q %v", rel, in)
	}
	if _, in := Inside(filepath.Join(f.home, "Projects"), thesis); in {
		t.Error("the folder above, by other capitals, counts as inside")
	}
}

// Full is the path the rules open: a relative one and ~ are cleaned, a
// full path stays as typed.
func TestFull(t *testing.T) {
	f := newFixture(t)
	for want, full := range map[string]string{
		"~":                   f.home,
		"~/projects/../bin":   filepath.Join(f.home, "bin"),
		"thesis/./x":          filepath.Join(f.home, "projects", "thesis", "x"),
		"/a/b/../c":           "/a/b/../c",
		f.home + "/projects/": f.home + "/projects/",
	} {
		if got, err := Full(want, f.env); got != full || err != nil {
			t.Errorf("Full(%s) = %q %v, want %q", want, got, err, full)
		}
	}
	for _, want := range []string{"", "-x"} {
		if _, err := Full(want, f.env); err == nil {
			t.Errorf("Full(%q) passed", want)
		}
	}
}

// A hidden folder that the student gives an agent to read is fine, with a
// warning (Frank, 2 Jan 2027), but not kingo-pod's own, and not one with keys
// that the sandbox closes in any case, nor a folder that holds one.
func TestGiven(t *testing.T) {
	f := newFixture(t)
	for _, d := range []string{".local/share/video-tools", ".ssh/old", ".aws", ".mozilla/firefox", ".config/gh", "dotfiles/config/gh", "secrets"} {
		if err := os.MkdirAll(filepath.Join(f.home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// a dotfiles setup: a file that nono closes is a link too
	for _, d := range []string{"shell/rc", "Dropbox/conf", ".local/share/containers/podman/machine"} {
		if err := os.MkdirAll(filepath.Join(f.home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.home, "shell", "rc", "bashrc"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	os.Symlink(filepath.Join(f.home, "shell", "rc", "bashrc"), filepath.Join(f.home, ".bashrc"))
	os.Symlink(filepath.Join(f.home, "Dropbox", "conf"), filepath.Join(f.home, ".conf"))
	if res, err := CheckGiven("~/.conf", f.env); err != nil || !strings.Contains(res.Warning, "is a hidden folder") || !strings.Contains(res.Warning, "is in a cloud folder") {
		t.Errorf("hidden, and in the cloud: %+v %v", res, err)
	}
	// ~/.gnupg lies elsewhere
	if err := os.Symlink(filepath.Join(f.home, "secrets"), filepath.Join(f.home, ".gnupg")); err != nil {
		t.Fatal(err)
	}
	for want, warns := range map[string]bool{"~/.local/share/video-tools": true, "~/.config/gh": true, "~/dotfiles/config/gh": true, "~/dotfiles": true, "~/projects/thesis": false} {
		res, err := CheckGiven(want, f.env)
		if err != nil || strings.Contains(res.Warning, "is a hidden folder, or lies in one") != warns {
			t.Errorf("%s: %+v %v", want, res, err)
		}
		if _, err := CheckRead(want, f.env); (err != nil) != warns {
			t.Errorf("CheckRead(%s): %v", want, err)
		}
	}
	for want, why := range map[string]string{
		"~/.ssh":     "~/.ssh holds keys, passwords or logins",
		"~/.ssh/old": "~/.ssh holds keys, passwords or logins",
		"~/.aws":     "~/.aws holds keys",
		"~/.mozilla": "holds ~/.mozilla/firefox, which the sandbox keeps closed",
		"~/shell":    "holds ~/.bashrc, which the sandbox keeps closed",
		"~/.local/share/containers/podman/machine": "~/.local/share/containers holds keys",
		"~/secrets":           "~/.gnupg holds keys",
		"~/.config":           "kingo-pod or another program keeps its keys",
		"~/.config/kingo-pod": "kingo-pod or another program keeps its keys",
	} {
		if _, err := CheckGiven(want, f.env); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("CheckGiven(%s) = %v, want a refusal with %q", want, err, why)
		}
	}
}

// A Mac takes ~/library/launchagents for ~/Library/LaunchAgents: the
// rules ask the folders themselves, so a folder typed with other capitals
// gets the same answer (31 Dec 2026: such a path passed the rules for a
// place with keys, for LaunchAgents and for a folder of commands).
func TestOtherCapitals(t *testing.T) {
	f := newFixture(t)
	if _, err := os.Stat(filepath.Join(f.home, "PROJECTS")); err != nil {
		t.Skip("this disk tells PROJECTS from projects")
	}
	os.MkdirAll(filepath.Join(f.home, "dotfiles", "config", "gh"), 0o755)
	os.MkdirAll(filepath.Join(f.home, "Library", "LaunchAgents", "mine"), 0o755)
	os.MkdirAll(filepath.Join(f.home, "bin", "tools"), 0o755)
	f.env.Path = append(f.env.Path, filepath.Join(f.home, "bin"))
	for want, said := range map[string]string{
		"~/Dotfiles/Config/gh":        "keeps its keys and settings",
		"~/DOTFILES":                  "keeps its keys and settings", // it holds such a place
		"~/library/launchagents/mine": "LaunchAgents",
		"~/BIN":                       "", // a folder of commands itself
		"~/.CONFIG/kingo-pod":         "hidden folder",
		"~/desktop":                   "holds too much",
	} {
		if _, err := Check(want, f.env); err == nil || !strings.Contains(err.Error(), said) {
			t.Errorf("Check(%s) = %v, want a refusal with %q", want, err, said)
		}
	}
	// what is fine by its own name is fine by another
	for _, want := range []string{"~/PROJECTS/Thesis", "~/Desktop/Notes", "~/Bin/tools", filepath.Join(filepath.Dir(f.home), "HOME", "projects", "thesis")} {
		if _, err := Check(want, f.env); err != nil {
			t.Errorf("Check(%s): %v", want, err)
		}
	}
	if !Within(filepath.Join(f.home, "Projects", "THESIS"), filepath.Join(f.home, "projects", "thesis")) ||
		Within(filepath.Join(f.home, "Projects"), filepath.Join(f.home, "projects", "thesis")) {
		t.Error("Within, by other capitals")
	}
}

// The rules of one folder ask each folder once (asked): a second
// question about it is answered from what the first one got.
func TestAskedOnce(t *testing.T) {
	f := newFixture(t)
	a := asked{}
	project, other := filepath.Join(f.home, "projects", "thesis"), filepath.Join(f.home, "Desktop")
	if _, in := a.below(project, other); in {
		t.Fatal("the project is no folder of Desktop")
	}
	first := len(a)
	if first == 0 {
		t.Fatal("nothing was asked")
	}
	os.RemoveAll(other) // what the folder said stays what it said
	if _, in := a.below(project, other); in || len(a) != first || a.of(other) == nil {
		t.Errorf("asked again: %d folders, then %d", first, len(a))
	}
	if a.of(filepath.Join(f.home, "no such folder")) != nil {
		t.Error("a folder that is not there said something")
	}
}

// A link in a project on the way to a folder: an agent may have put it
// there for the student to give. One outside the projects is the
// student's own, as a cloud folder in the home folder is; it is followed
// one step at a time, since it may lead to a link in a project. Without
// a link in a project, the walk ends at the folder with no link left.
func TestWalk(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(home, "projects", "practice")
	second := filepath.Join(home, "projects", "thesis")
	taxes := filepath.Join(home, "Documents", "Taxes")
	for _, dir := range []string{filepath.Join(project, "documents", "sub"), second, taxes, filepath.Join(home, "cloud-real", "papers")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, at string) string {
		t.Helper()
		if err := os.Symlink(target, at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	papers := link(taxes, filepath.Join(project, "papers"))
	all := link(filepath.Join(home, "Documents"), filepath.Join(project, "documents", "all"))
	up := link("../../../Documents", filepath.Join(project, "documents", "up")) // by a path from where it is
	inSecond := link(taxes, filepath.Join(second, "taxes"))
	link(filepath.Join(home, "cloud-real"), filepath.Join(home, "Cloud"))
	link("Cloud", filepath.Join(home, "Cloud2")) // a link to a link, by a path from where it is
	link(project, filepath.Join(home, "p"))      // the project by another way
	link(papers, filepath.Join(home, "shortcut"))
	link("loop", filepath.Join(home, "loop"))
	projects := []string{project, second}
	type ends struct{ link, end string }
	cases := map[string]ends{
		filepath.Join(project, "documents"):        {"", filepath.Join(project, "documents")},
		filepath.Join(project, "documents") + "/":  {"", filepath.Join(project, "documents")},
		filepath.Join(project, "documents", "sub"): {"", filepath.Join(project, "documents", "sub")},
		papers: {papers, ""},
		filepath.Join(project, "documents", "all/Taxes"): {all, ""},
		filepath.Join(up, "Taxes"):                       {up, ""},
		inSecond:                                         {inSecond, ""},
		filepath.Join(home, "Cloud", "papers"):           {"", filepath.Join(home, "cloud-real", "papers")},
		filepath.Join(home, "Cloud2", "papers"):          {"", filepath.Join(home, "cloud-real", "papers")},
		filepath.Join(home, "p", "papers"):               {papers, ""},
		filepath.Join(home, "p") + "/./documents//sub":   {"", filepath.Join(project, "documents", "sub")},
		// a link outside the projects that leads to the link in the project
		filepath.Join(home, "shortcut"): {papers, ""},
		// the system goes to the link first, then up: Documents/Taxes/..
		project + "/papers/../Taxes": {papers, ""},
		// up from a folder that is no link: nothing of the project's
		project + "/documents/sub/../../../../Documents/Taxes": {"", taxes},
		// up from a link outside the projects: from where it leads
		home + "/Cloud/../Documents/Taxes": {"", taxes},
		// a step that is missing: the system opens nothing there, whatever
		// comes after it; kingo-pod's rules take such a path only cleaned
		// (folder.Full), and then it is the link
		project + "/nope/../papers":                    {"", ""},
		filepath.Join(project, "nope", "..", "papers"): {papers, ""},
		filepath.Join(project, "missing"):              {"", ""},
		filepath.Join(home, "loop", "x"):               {"", ""},
		taxes:                                          {"", taxes},
	}
	// a Mac takes Practice for practice: the link is in the project all
	// the same
	if other := filepath.Join(home, "projects", "Practice"); isThere(other) {
		cases[filepath.Join(other, "papers")] = ends{filepath.Join(other, "papers"), ""}
		cases[filepath.Join(other, "documents")] = ends{"", filepath.Join(other, "documents")}
	}
	for dir, want := range cases {
		if link, end := walk(dir, projects); link != want.link || end != want.end {
			t.Errorf("walk(%s) = %q, %q, want %q, %q", dir, link, end, want.link, want.end)
		}
		// where the walk ends is where the system ends, link by link
		if real, err := filepath.EvalSymlinks(dir); want.end != "" && (err != nil || real != want.end) {
			t.Errorf("%s: the system ends at %q (%v), the walk at %q", dir, real, err, want.end)
		}
	}
}

func isThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
