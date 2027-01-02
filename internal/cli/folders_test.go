package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"

	"github.com/skkgsb/kingo-pod/v2/internal/agent"
	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/backup"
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
		"--read ~/.ssh":                "~/.ssh holds keys, passwords or logins, and the sandbox keeps it closed",
		"--write ~/.tools":             "hidden folder",
		"--read ~/.config/kingo":       "kingo", // kingo 1.x's keys
		"--write ~/gone":               "there is no folder",
	} {
		os.MkdirAll(filepath.Join(dir, "x"), 0o755)
		os.MkdirAll(filepath.Join(l.places.Home, ".ssh"), 0o700)
		os.MkdirAll(filepath.Join(l.places.Home, ".tools"), 0o700)
		os.MkdirAll(filepath.Join(l.places.Home, ".config", "kingo"), 0o700)
		r := l.run("", append([]string{"kpc", dir}, strings.Fields(args)...)...)
		if r.code == 0 || !strings.Contains(r.err, want) {
			t.Errorf("%s: %d %s", args, r.code, r.err)
		}
	}
	// a hidden folder: to read, fine, and kp says what that means (Frank,
	// 2 Jan 2027); to write, no (above)
	tools := filepath.Join(l.places.Home, ".tools")
	if r = l.run("", "kpc", dir, "--read", "~/.tools"); r.code != 0 || !strings.Contains(r.out, "--add-dir="+tools) ||
		!strings.Contains(r.err, tools+" is a hidden folder, or lies in one, where programs keep their settings and sometimes keys. The agent may read everything in it, and what it reads goes to the model's provider.") {
		t.Errorf("--read ~/.tools: %d %s\n%s", r.code, r.err, r.out)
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
	// swapped while the agent works there: no commit after its session
	l.during = func() {
		if err := errors.Join(os.Rename(inner, inner+"-away"), os.Symlink(private, inner)); err != nil {
			t.Error(err)
		}
	}
	l.podman = nil
	if r := l.run("", "kpc", inner); r.code != 0 || !strings.Contains(r.err, "kingo-pod could not commit your files: "+inner+isALink) {
		t.Errorf("swapped during the session: %d %q", r.code, r.err)
	}
	l.during, l.podman, l.exec = nil, &fakePodman{}, nil
	a, _ := l.app()
	m, err := a.manager("inner")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Up(t.Context(), apps.Course{Dir: inner}); err == nil || !strings.Contains(err.Error(), inner+isALink) {
		t.Errorf("the start of the apps: %v", err)
	}
	for _, line := range [][]string{{"kpc"}, {"kpc", inner}, {"up", inner}, {"undo", inner}, {"backup", inner}, {"projects", "pack", inner},
		{"search", "add", "documents"}} {
		if r := l.run("", line...); r.code == 0 || !strings.Contains(r.err, inner+isALink) || len(l.exec) != 0 {
			t.Errorf("swapped, %q: %d %q, started %q", line, r.code, r.err, l.exec)
		}
	}
	if left, err := os.ReadDir(private); err != nil || len(left) != 0 {
		t.Errorf("kingo-pod wrote to the folder behind the link: %v %v", left, err)
	}
	// the logs are not in the folder
	l.cwd = inner
	if r := l.run("", "logs", "n8n"); r.code != 0 {
		t.Errorf("kp logs: %d %q", r.code, r.err)
	}
}

// swap puts a link to the folder private in the place of dir, as an agent
// of a project around dir can, and gives the way back.
func swap(t *testing.T, dir, private string) (back func()) {
	t.Helper()
	if err := errors.Join(os.Rename(dir, dir+"-away"), os.Symlink(private, dir)); err != nil {
		t.Error(err)
	}
	return func() {
		if err := errors.Join(os.Remove(dir), os.Rename(dir+"-away", dir)); err != nil {
			t.Error(err)
		}
	}
}

// An agent of another project swaps a project's folder while kingo-pod
// works on it, at each moment when kingo-pod looks at the clock: whatever it
// still does, it neither changes the folder behind the link nor keeps files
// from there in a backup.
func TestProjectSwappedAtAnyMoment(t *testing.T) {
	for _, c := range []struct {
		name string
		line func(dir, saved, file string) []string
	}{
		{"undo of the files", func(dir, saved, _ string) []string { return []string{"undo", dir, "--to", saved, "--what", "files"} }},
		{"undo of a file", func(dir, saved, _ string) []string {
			return []string{"undo", dir, "--to", saved, "--what", "files/notes.md"}
		}},
		{"load", func(dir, _, file string) []string { return []string{"projects", "load", file, dir} }},
		{"load without a backup", func(dir, _, file string) []string { return []string{"projects", "load", file, dir} }},
		{"backup", func(dir, _, _ string) []string { return []string{"backup", dir} }},
		{"pack", func(dir, _, _ string) []string { return []string{"projects", "pack", dir} }},
		{"kpc", func(dir, _, _ string) []string { return []string{"kpc", dir} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			l := newLaptop(t)
			practice(t, l)
			installed(t, l, "nono", "claude")
			inner := newProject(t, l, "other/inner")
			newProject(t, l, "other")
			private, notes := filepath.Join(l.places.Home, "private"), filepath.Join(inner, "notes.md")
			mkdirs(t, private, filepath.Join(l.places.Home, "Downloads"))
			os.WriteFile(notes, []byte("first"), 0o644)
			for _, line := range [][]string{{"undo", inner, "--to", "now"}, {"projects", "pack", inner}} {
				if r := l.run("", line...); r.code != 0 {
					t.Fatal(r.err)
				}
			}
			line := c.line(inner, filepath.Base(momentsOf(t, l, inner)[0].Dir), filepath.Join(l.places.Home, "Downloads", "inner-2027-03-02-1140.zip"))
			os.WriteFile(filepath.Join(private, "notes.md"), []byte("private"), 0o644)
			repo, err := git.PlainInit(private, false)
			if err != nil {
				t.Fatal(err)
			}
			if c.name == "load without a backup" { // git is the way back then
				if os.Getuid() == 0 {
					t.Skip("root writes into a read-only folder")
				}
				backups := filepath.Dir(momentsOf(t, l, inner)[0].Dir)
				os.Chmod(backups, 0o500)
				t.Cleanup(func() { os.Chmod(backups, 0o700) })
			}
			refused := 0
			for at := int32(1); ; at++ {
				os.WriteFile(notes, []byte("second"), 0o644)
				a, out := l.app()
				var looks atomic.Int32
				var back func()
				clock := a.Now
				a.Now = func() time.Time {
					if looks.Add(1) == at {
						back = swap(t, inner, private)
					}
					return clock()
				}
				l.during = func() {
					if back != nil {
						t.Errorf("swapped at look %d: the agent started", at)
					}
				}
				code := a.Run(line)
				if back == nil { // it looked at the clock less often: all went well
					if code != 0 || at == 1 {
						t.Errorf("not swapped: %d %s", code, out)
					}
					break
				}
				if strings.Contains(out.String(), inner+isALink) || strings.Contains(out.String(), "is another folder now") {
					refused++
				}
				_, noCommit := repo.Head()
				if left, err := os.ReadDir(private); err != nil || len(left) != 2 || noCommit == nil || read(t, filepath.Join(private, "notes.md")) != "private" {
					t.Errorf("swapped at look %d: %v %v, a commit: %v\n%s", at, left, err, noCommit == nil, out)
				}
				back()
			}
			if refused == 0 {
				t.Error("no swap was refused")
			}
			zips, _ := filepath.Glob(filepath.Join(l.places.Home, "Downloads", "*.zip"))
			for _, at := range zips {
				z, err := zip.OpenReader(at)
				if err != nil {
					t.Fatal(err)
				}
				if data, err := fs.ReadFile(z, "notes.md"); err != nil || string(data) == "private" {
					t.Errorf("%s holds a file from behind the link (%v)", at, err)
				}
				z.Close()
			}
			for _, b := range momentsOf(t, l, inner) {
				if r, err := b.Open(backup.Files); err == nil {
					data, err := io.ReadAll(r)
					r.Close()
					if err != nil || bytes.Contains(data, []byte("private")) {
						t.Errorf("a backup holds a file from behind the link (%v)", err)
					}
				}
			}
		})
	}
}

// A project whose folder an agent swapped for a link to the home folder:
// the home folder is not one where agents work for that, or kingo-pod would
// refuse the student's own links in it.
func TestProjectSwappedForTheHomeFolder(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	inner := newProject(t, l, "other/inner")
	newProject(t, l, "other")
	moveBehindALink(t, filepath.Join(l.places.Home, "projects"), filepath.Join(l.places.Home, "work"))
	if err := os.Rename(inner, inner+"-away"); err != nil {
		t.Fatal(err)
	}
	link(t, l.places.Home, inner)
	if r := l.run("", "kpc", dir); r.code != 0 {
		t.Errorf("%d %q", r.code, r.err)
	}
	// where the student moved the projects to, agents work
	at := filepath.Join(l.places.Home, "work", "other", "papers")
	link(t, filepath.Join(l.places.Home, "work"), at)
	if r := l.run("", "kpc", dir, "--read", at); r.code == 0 || !strings.Contains(r.err, at+isALink) {
		t.Errorf("a link in a project that moved: %d %q", r.code, r.err)
	}
}

// moveBehindALink moves a folder as a student does who wants the old path
// to go on working.
func moveBehindALink(t *testing.T, was, now string) {
	t.Helper()
	mkdirs(t, filepath.Dir(now))
	if err := os.Rename(was, now); err != nil {
		t.Fatal(err)
	}
	link(t, now, was)
}

// The student moved a project out of a folder where another project's agents
// work, and left a link: kingo-pod does not follow it, and finds the project
// at the path that its message asks for.
func TestProjectMovedBehindALink(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	installed(t, l, "nono", "claude")
	inner := newProject(t, l, "other/inner")
	newProject(t, l, "other")
	// a list changed by hand may hold the folder twice
	list := projects(t, l)
	last := &list.Projects[len(list.Projects)-1]
	last.Folders = append(last.Folders, project.Folder{Dir: inner, Write: true})
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	now := filepath.Join(l.places.Home, "work", "inner")
	moveBehindALink(t, inner, now)
	if r := l.run("", "kpc", inner); r.code == 0 || !strings.Contains(r.err, inner+isALink) || !strings.Contains(r.err, "give the path of the folder it leads to") {
		t.Errorf("by the old path: %d %q", r.code, r.err)
	}
	// until kingo-pod has seen the project there, a link in it is no less
	// one that an agent could have made
	papers := filepath.Join(now, "papers")
	link(t, l.places.Home, papers)
	if r := l.run("", "kpc", dir, "--read", papers); r.code == 0 || !strings.Contains(r.err, papers+isALink) {
		t.Errorf("a link in the project that moved: %d %q", r.code, r.err)
	}
	const found = "kingo-pod found the project inner in its new folder, ~/work/inner."
	for i, line := range [][]string{{"backup", now}, {"kpc", now}} { // the first one keeps it
		if r := l.run("", line...); r.code != 0 || strings.Contains(r.err, found) != (i == 0) {
			t.Errorf("%q: %d %q", line, r.code, r.err)
		}
	}
	all := projects(t, l).Projects
	if len(all) != 3 || !slices.ContainsFunc(all, func(p project.Project) bool { return p.Name == "inner" && p.Dir == now }) {
		t.Errorf("the projects: %+v", all)
	}
}

// A copy of a project whose original is away for now, such as on a drive:
// a command there does not make the copy the project for good.
func TestCopyIsNotTheProject(t *testing.T) {
	l := newLaptop(t)
	dir := newProject(t, l, "thesis")
	list := projects(t, l)
	drive := filepath.Join(t.TempDir(), "drive", "thesis")
	list.Projects[0].Dir = drive
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	if r := l.run("", "backup", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	if got := projects(t, l).Projects[0].Dir; got != drive {
		t.Errorf("the original is away, and the project is in %s", got)
	}
	// nor when the way to the drive is a link in the home folder
	list.Projects[0].Dir = filepath.Join(l.places.Home, "papers", "thesis")
	if err := errors.Join(list.Save(l.places.ProjectsFile()), os.Symlink(filepath.Dir(drive), filepath.Join(l.places.Home, "papers"))); err != nil {
		t.Fatal(err)
	}
	if r := l.run("", "backup", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	if got := projects(t, l).Projects[0].Dir; got != list.Projects[0].Dir {
		t.Errorf("the original is away behind a link, and the project is in %s", got)
	}
	list.Projects[0].Dir = drive
	if err := list.Save(l.places.ProjectsFile()); err != nil {
		t.Fatal(err)
	}
	// nor when the original lost its first line of AGENTS.md
	mkdirs(t, drive)
	if r := l.run("", "backup", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	if got := projects(t, l).Projects[0].Dir; got != drive {
		t.Errorf("the original lost its ID, and the project is in %s", got)
	}
}

// The student moved a project's folder, or the folder around it: a command
// there keeps the new place.
func TestProjectMoved(t *testing.T) {
	l := newLaptop(t)
	newProject(t, l, "thesis")
	was, now := filepath.Join(l.places.Home, "projects"), filepath.Join(l.places.Home, "work")
	if err := os.Rename(was, now); err != nil {
		t.Fatal(err)
	}
	now = filepath.Join(now, "thesis")
	if r := l.run("", "backup", now); r.code != 0 || !strings.Contains(r.err, "kingo-pod found the project thesis in its new folder, ~/work/thesis.") {
		t.Fatalf("%d %q", r.code, r.err)
	}
	if got := projects(t, l).Projects[0].Dir; got != now {
		t.Errorf("the project is in %s", got)
	}
	// also where the way to the home folder leads through a link
	home := filepath.Join(t.TempDir(), "home")
	link(t, l.places.Home, home)
	l.places.Home = home
	if err := os.Rename(now, was); err != nil {
		t.Fatal(err)
	}
	l.run("", "backup", was)
	if got := projects(t, l).Projects[0].Dir; got != was {
		t.Errorf("the project is in %s", got)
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
	moveBehindALink(t, filepath.Join(l.places.Home, "projects"), filepath.Join(l.places.Home, "work"))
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
			l.must(inner, "search", "add", "documents")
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
			if left, err := os.ReadDir(private); err != nil || len(left) != 0 {
				t.Errorf("kingo-pod wrote to the folder behind the link: %v %v", left, err)
			}
		})
	}
}

// The last look is right before the agent, also when kingo-pod starts
// OpenCode once more because its port was taken.
func TestProjectSwappedBeforeTheSecondStart(t *testing.T) {
	l := newLaptop(t)
	practice(t, l)
	installed(t, l, "nono", "opencode")
	inner := newProject(t, l, "other/inner")
	newProject(t, l, "other")
	private := filepath.Join(l.places.Home, "private")
	mkdirs(t, private)
	starts := 0
	l.exitCode = agent.PortTaken
	l.during = func() {
		if starts++; starts == 1 {
			if err := errors.Join(os.Rename(inner, inner+"-away"), os.Symlink(private, inner)); err != nil {
				t.Error(err)
			}
		}
	}
	if r := l.run("", "kpo", inner); r.code == 0 || starts != 1 || !strings.Contains(r.err, "the sandbox did not start: "+inner+isALink) {
		t.Errorf("%d %q, %d starts", r.code, r.err, starts)
	}
	if left, err := os.ReadDir(private); err != nil || len(left) != 0 {
		t.Errorf("kingo-pod wrote to the folder behind the link: %v %v", left, err)
	}
}
