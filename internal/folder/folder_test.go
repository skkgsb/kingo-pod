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
