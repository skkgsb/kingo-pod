package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

func TestSplitStart(t *testing.T) {
	for _, c := range []struct {
		args []string
		want startLine
	}{
		{nil, startLine{}},
		{[]string{"~/p"}, startLine{want: "~/p"}},
		{[]string{"~/p", "--read", "~/a", "--write=~/b", "-p", "hi"}, startLine{want: "~/p", read: []string{"~/a"}, write: []string{"~/b"}, rest: []string{"-p", "hi"}}},
		{[]string{"--read=~/a", "--read", "~/c", "~/p", "--continue"}, startLine{want: "~/p", read: []string{"~/a", "~/c"}, cont: true}},
		{[]string{"-p", "--read", "x"}, startLine{rest: []string{"-p", "--read", "x"}}},
		// after the folder, a word is the agent's (OpenCode's run)
		{[]string{"~/p", "run", "hello"}, startLine{want: "~/p", rest: []string{"run", "hello"}}},
		// kp's own switches, before the folder or after it
		{[]string{"--yolo", "~/p", "--login", "--continue", "-p", "hi"}, startLine{want: "~/p", yolo: true, login: true, cont: true, rest: []string{"-p", "hi"}}},
		// after the agent's first option, all is the agent's
		{[]string{"~/p", "--model", "x", "--yolo"}, startLine{want: "~/p", rest: []string{"--model", "x", "--yolo"}}},
		// --nono, whose value begins with -- (part Q)
		{[]string{"--nono", "--read=/opt/data --open-port=8080", "~/p", "-p", "hi"}, startLine{want: "~/p", nono: "--read=/opt/data --open-port=8080", nonoFlags: []string{"--read=/opt/data", "--open-port=8080"}, rest: []string{"-p", "hi"}}},
		{[]string{"~/p", "--nono=--allow-gpu", "--yolo"}, startLine{want: "~/p", nono: "--allow-gpu", nonoFlags: []string{"--allow-gpu"}, yolo: true}},
		// kp's own --read after --nono's word, though nono has one too
		{[]string{"--nono", "--allow-gpu", "--read", "~/data", "~/p"}, startLine{want: "~/p", nono: "--allow-gpu", nonoFlags: []string{"--allow-gpu"}, read: []string{"~/data"}}},
		// a flag of the agent's after --nono's word
		{[]string{"~/p", "--nono", "--read=/a", "--model", "x"}, startLine{want: "~/p", nono: "--read=/a", nonoFlags: []string{"--read=/a"}, rest: []string{"--model", "x"}}},
		// after a bare --, the words are the agent's whatever they are
		{[]string{"~/p", "--nono", "--allow-gpu", "--", "--read=/x"}, startLine{want: "~/p", nono: "--allow-gpu", nonoFlags: []string{"--allow-gpu"}, rest: []string{"--", "--read=/x"}}},
	} {
		if s, err := splitStart(c.args); err != nil || !reflect.DeepEqual(s, c.want) {
			t.Errorf("%q: %+v %v", c.args, s, err)
		}
	}
	for _, args := range [][]string{{"--read"}, {"--write", "-p"}, {"--read="}, {"~/p", "--write", ""}} {
		if _, err := splitStart(args); err == nil || !strings.Contains(err.Error(), "needs a folder") {
			t.Errorf("%q: %v", args, err)
		}
	}
	for want, args := range map[string][]string{
		"needs flags of nono's":    {"~/p", "--nono"},
		"is not a flag":            {"--nono", "--allow-gpu /opt/data"},
		"kingo-pod sets --profile": {"--nono=--profile=x"},
		"--nono goes only once":    {"--nono", "--allow-gpu", "--nono", "--read=/a"},
		"a value goes after =":     {"--nono", "/opt/data"},
		"no bare --":               {"--nono=--"},
		// the quotes left out: kp would keep --nono for the project of
		// the folder it did not see
		"--open-port=8080 is a flag of nono's: give all of nono's flags to --nono in one word, in quotes: --nono '--read=/a --open-port=8080'": {"--nono", "--read=/a", "--open-port=8080", "~/p"},
		// and after a flag that an agent has too
		"--open-port=8080 is a flag of nono's: give all of nono's flags to --nono in one word, in quotes: --nono '--read=/a --open-port=8080 --allow-gpu'": {"--nono", "--read=/a", "--verbose", "--open-port=8080", "~/p", "--allow-gpu"},
		// a value with a space, which the shell gave as one word
		`--nono '--read=/a "--allow=/Users/me/My Data"'`: {"--nono", "--read=/a", "--allow=/Users/me/My Data"},
		// --nono --read ~/data: ~/data would be the project
		"--read in --nono needs a value after =": {"--nono", "--read", "~/data"},
		"--open-port=1 is a flag of nono's":      {"--nono", "--read=/a", "--yolo", "--open-port=1"},
		"--allow-gpu is a flag of nono's":        {"~/p", "--nono", "--read=/a", "--allow-gpu", "-p", "hi"},
		"quote or a \\ that does not":            {"--nono", "--read='/opt"},
	} {
		if _, err := splitStart(args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", args, err, want)
		}
	}
}

// kc --read and --write: nono opens the folders, Claude Code gets them
// with --add-dir and a note, and may not edit the one to read.
func TestKcMoreFolders(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	notes := filepath.Join(l.places.Home, "notes")
	out := filepath.Join(l.places.Home, "out")
	os.MkdirAll(notes, 0o755)
	os.MkdirAll(out, 0o755)
	l.env["KINGO_DRY_RUN"] = "1"
	r := l.run("", "kpc", "~/projects/practice", "--read", "~/notes", "--write=~/out", "-p", "hello")
	if r.code != 0 {
		t.Fatalf("%d %s", r.code, r.err)
	}
	contains(t, "kpc", r.out, "--add-dir="+notes+" --add-dir="+out+" --append-system-prompt ", "-p hello")
	p := readJSON(t, profileFile(t, l, "kingo-claude-course-key"))
	fs := p["filesystem"].(map[string]any)
	if !slices.Contains(fs["read"].([]any), any(notes)) || !slices.Contains(fs["allow"].([]any), any(out)) || slices.Contains(fs["allow"].([]any), any(notes)) {
		t.Errorf("profile filesystem %v", fs)
	}
	s := readJSON(t, filepath.Join(agentDir(t, l, "claude"), "kingo-settings.json"))
	deny := s["permissions"].(map[string]any)["deny"].([]any)
	if !slices.Contains(deny, any("Edit(/"+notes+"/**)")) || slices.Contains(deny, any("Edit(/"+out+"/**)")) {
		t.Errorf("deny %v", deny)
	}

	// ko: OpenCode reads the note from a file, and may not edit ~/notes
	r = l.run("", "kpo", dir, "--read", "~/notes", "--write", "~/out")
	if r.code != 0 {
		t.Fatalf("kpo: %d %s", r.code, r.err)
	}
	cfg := agentDir(t, l, "opencode")
	conf := readJSON(t, filepath.Join(cfg, "opencode.json"))
	if ins := conf["instructions"].([]any); !slices.Contains(ins, any(filepath.Join(cfg, "kingo-start.md"))) {
		t.Errorf("instructions %v", ins)
	}
	note, _ := os.ReadFile(filepath.Join(cfg, "kingo-start.md"))
	contains(t, "note", string(note), "To read only: "+notes+".", "To read and change: "+out+". kingo-pod keeps no copy")
	perms, _ := json.Marshal(conf["permissions"])
	if !strings.Contains(string(perms), `{"action":"edit","effect":"deny","resource":"`+notes+`/*"}`) {
		t.Errorf("permissions %s", perms)
	}

	// each folder once: twice to read, and to read and to write
	r = l.run("", "kpc", dir, "--read", "~/notes", "--write", "~/out", "--read", "~/out", "--read", "~/notes")
	if r.code != 0 || strings.Count(r.out, "--add-dir=") != 2 {
		t.Errorf("twice: %d %s\n%s", r.code, r.err, r.out)
	}
	fs = readJSON(t, profileFile(t, l, "kingo-claude-course-key"))["filesystem"].(map[string]any)
	if n := strings.Count(fmt.Sprint(fs["read"]), notes); n != 1 || slices.Contains(fs["read"].([]any), any(out)) {
		t.Errorf("read %v", fs["read"])
	}

	// the rules
	for args, want := range map[string]string{
		"--read ~/projects/practice/x": "is in the project practice already",
		"--write ~/projects":           "holds the project practice",
		"--read ~/.ssh":                "hidden folder",
		"--write ~/gone":               "there is no folder",
	} {
		os.MkdirAll(filepath.Join(dir, "x"), 0o755)
		os.MkdirAll(filepath.Join(l.places.Home, ".ssh"), 0o700)
		r := l.run("", append([]string{"kpc", dir}, strings.Fields(args)...)...)
		if r.code == 0 || !strings.Contains(r.err, want) {
			t.Errorf("%s: %d %s", args, r.code, r.err)
		}
	}
	// a folder of commands: to read, fine; to write, no
	bin := filepath.Join(l.places.Home, "tools", "bin")
	os.MkdirAll(bin, 0o755)
	l.env["PATH"] = bin + ":/usr/bin"
	if r = l.run("", "kpc", dir, "--read", "~/tools"); r.code != 0 {
		t.Errorf("--read ~/tools: %d %s", r.code, r.err)
	}
	if r = l.run("", "kpc", dir, "--write", "~/tools"); r.code == 0 || !strings.Contains(r.err, "a folder where your terminal finds its commands") {
		t.Errorf("--write ~/tools: %d %s", r.code, r.err)
	}
	// another project: to read, fine; to write, no
	other := newProject(t, l, "other")
	if r = l.run("", "kpc", dir, "--read", other); r.code != 0 {
		t.Errorf("--read other: %d %s", r.code, r.err)
	}
	if r = l.run("", "kpc", dir, "--write", other); r.code == 0 || !strings.Contains(r.err, "is or holds the kingo-pod project other") {
		t.Errorf("--write other: %d %s", r.code, r.err)
	}
}

// A project's own folders: kept, at each start; one that is gone is left
// out with a word.
func TestProjectFolders(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	data := filepath.Join(l.places.Home, "data")
	os.MkdirAll(data, 0o755)
	a, said := l.app()
	list := projects(t, l)
	p := list.ByID(list.Projects[0].ID)
	if err := a.addFolder(list, p, "~/data", true); err != nil {
		t.Fatal(err)
	}
	contains(t, "add", said.String(), "✓ The agents of practice may read and change ~/data at each start. kingo-pod keeps no copy of this folder, because its commits and undo reach only the project.")
	if got := projects(t, l).Projects[0].Folders; len(got) != 1 || got[0].Dir != data || !got[0].Write {
		t.Fatalf("folders %+v", got)
	}
	l.env["KINGO_DRY_RUN"] = "1"
	r := l.run("", "kpc", dir)
	if r.code != 0 || !strings.Contains(r.out, "--add-dir="+data) {
		t.Errorf("kpc: %d %s\n%s", r.code, r.err, r.out)
	}
	delete(l.env, "KINGO_DRY_RUN")
	l.cwd = dir
	if got := l.run("", "status").out; !strings.Contains(got, "  Folders    ~/data (read and write)\n") {
		t.Errorf("status:\n%s", got)
	}
	l.env["KINGO_DRY_RUN"] = "1"
	os.RemoveAll(data)
	r = l.run("", "kpc", dir)
	if r.code != 0 || !strings.Contains(r.err, "! kingo-pod leaves out ~/data. There is no folder") || strings.Contains(r.out, "--add-dir") {
		t.Errorf("gone: %d %s\n%s", r.code, r.err, r.out)
	}
}

// link makes a link at at that leads to to.
func link(t *testing.T, to, at string) {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
}

const isALink = " is a link, and kingo-pod follows no link in a folder where agents work"

// What agents write may hold a link to another folder of the student's: one
// made before the student names the folder, or one that took the place of a
// folder they gave a project. No start follows it.
func TestFolderBehindAnAgentsLink(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	other := newProject(t, l, "other")
	private, moved, plain := filepath.Join(l.places.Home, "private"), filepath.Join(l.places.Home, "moved"), filepath.Join(l.places.Home, "plain")
	hermes := l.places.Hermes("ai-mba") // a link of the student's, to where Hermes then writes
	mkdirs(t, private, plain, filepath.Join(moved, "reports"), filepath.Join(other, "data"), filepath.Dir(hermes))
	link(t, moved, hermes)
	for _, at := range []string{filepath.Join(dir, "own"), filepath.Join(other, "papers"), filepath.Join(moved, "papers")} {
		link(t, private, at)
		for _, how := range []string{"--read", "--write"} {
			if r := l.run("", "kpc", dir, how, at); r.code == 0 || !strings.Contains(r.err, at+isALink) {
				t.Errorf("kpc %s %s: %d %q", how, at, r.code, r.err)
			}
		}
	}
	// folders that a project has, swapped for links; no agent that kp knows
	// of writes at ~/plain
	list := projects(t, l)
	list.Projects[0].Folders = []project.Folder{{Dir: filepath.Join(other, "data")}, {Dir: filepath.Join(moved, "reports"), Write: true}, {Dir: plain}}
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || strings.Contains(r.err, "leaves out") {
		t.Fatalf("before: %d %q", r.code, r.err)
	}
	for _, f := range list.Projects[0].Folders {
		if err := os.Remove(f.Dir); err != nil {
			t.Fatal(err)
		}
		link(t, private, f.Dir)
	}
	r := l.run("", "kpc", dir)
	given := strings.Join(l.exec, " ") + read(t, profileFile(t, l, "kingo-claude-course-key"))
	if r.code != 0 || strings.Count(r.err, "It is a link, or lies behind one, and kingo-pod follows no link here") != 3 || strings.Contains(given, private) {
		t.Errorf("swapped: %d %q, given %q", r.code, r.err, given)
	}
}

// A project's own folder, and the folder for a new project: also there, an
// agent of another project may have made the link.
func TestProjectBehindAnAgentsLink(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	practice(t, l)
	installed(t, l, "nono", "claude")
	l.podman = &fakePodman{}
	inner := newProject(t, l, "other/inner")
	other := newProject(t, l, "other") // around it: its agents write there too
	private := filepath.Join(l.places.Home, "private")
	mkdirs(t, private)
	papers := filepath.Join(other, "papers")
	link(t, private, papers)
	for _, line := range [][]string{{"projects", "new", papers}, {"projects", "new", filepath.Join(papers, "new")}, {"kpc", papers}} {
		if r := l.run("", line...); r.code == 0 || !strings.Contains(r.err, papers+isALink) {
			t.Errorf("%q: %d %q", line, r.code, r.err)
		}
	}
	if r := l.run("", "kpc", inner); r.code != 0 {
		t.Fatal(r.err)
	}
	ownApps(t, l, inner, "n8n")
	if err := os.Rename(inner, inner+"-away"); err != nil {
		t.Fatal(err)
	}
	link(t, private, inner)
	l.exec = nil
	for _, line := range [][]string{{"kpc"}, {"kpc", inner}, {"up", inner}} {
		if r := l.run("", line...); r.code == 0 || !strings.Contains(r.err, inner+isALink) || len(l.exec) != 0 {
			t.Errorf("swapped, %q: %d %q, started %q", line, r.code, r.err, l.exec)
		}
	}
	if left, err := os.ReadDir(private); err != nil || len(left) != 0 {
		t.Errorf("kingo-pod wrote to the folder behind the link: %v %v", left, err)
	}
}

// The student moved ~/projects and left a link: that one is theirs, and kpc
// goes on.
func TestProjectsMovedBehindALink(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	if r := l.run("", "kpc", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	was, now := filepath.Join(l.places.Home, "projects"), filepath.Join(l.places.Home, "work")
	if err := os.Rename(was, now); err != nil {
		t.Fatal(err)
	}
	link(t, now, was)
	l.exec = nil
	if r := l.run("", "kpc"); r.code != 0 || len(l.exec) == 0 {
		t.Errorf("%d %q", r.code, r.err)
	}
}

// An agent of another project swaps a folder of this start, or the project's
// own, while kingo-pod waits for the search's container: the start stops.
func TestFolderSwappedDuringTheStart(t *testing.T) {
	for _, own := range []bool{false, true} {
		t.Run(fmt.Sprintf("own=%v", own), func(t *testing.T) { // its search's port is free again after it
			l := newLaptop(t)
			l.goos = "linux"
			practice(t, l)
			installed(t, l, "nono", "claude")
			inner := newProject(t, l, "other/inner")
			newProject(t, l, "other") // around it: its agents write there too
			data, private := filepath.Join(l.places.Home, "data"), filepath.Join(l.places.Home, "private")
			mkdirs(t, data, private)
			at, says := data, "the way to ~/data changed while kingo-pod started the agent. Start it again"
			if own {
				at, says = inner, inner+isALink
			}
			f := serveSearch(t)
			l.podman = f
			if r := l.run("", "projects", "search", "on", inner); r.code != 0 {
				t.Fatal(r.err)
			}
			serve, swapped := f.onRun, false
			f.onRun = func(args []string) {
				if !swapped {
					swapped = true
					if err := errors.Join(os.Rename(at, at+"-away"), os.Symlink(private, at)); err != nil {
						t.Error(err)
					}
				}
				serve(args)
			}
			if r := l.run("", "kpc", inner, "--read", data); r.code == 0 || !swapped || len(l.exec) != 0 || !strings.Contains(r.err, says) {
				t.Errorf("%s: %d %q, swapped %v, started %q", at, r.code, r.err, swapped, l.exec)
			}
		})
	}
}
