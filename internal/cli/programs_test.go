package cli

import (
	"errors"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/fetch"
	"github.com/skkgsb/kingo-pod/v2/internal/machine"
	"github.com/skkgsb/kingo-pod/v2/internal/places"
	"github.com/skkgsb/kingo-pod/v2/internal/programs"
	"github.com/skkgsb/kingo-pod/v2/internal/shell"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// packagesOf is what the packages of the tests bring, as apt-get and
// Homebrew do.
var packagesOf = map[string][]string{"ffmpeg": {"ffmpeg", "ffprobe"}, "poppler-utils": {"pdftotext"}, "poppler": {"pdftotext"}}

// gets has the laptop's apt-get or brew install the packages of packagesOf;
// one it does not know stops the whole line, as theirs do.
func (l *laptop) gets() {
	l.runs = func(command []string) error {
		if !slices.Contains(command, "install") {
			return nil
		}
		var got []string
		for _, w := range command[slices.Index(command, "install")+1:] {
			if strings.HasPrefix(w, "-") {
				continue
			}
			names, ok := packagesOf[w]
			if !ok {
				return errors.New("no package " + w)
			}
			got = append(got, names...)
		}
		l.programs = append(l.programs, got...)
		return nil
	}
}

// withPrograms is the package of the course vid-2027, whose [programs] has
// lines.
func withPrograms(t *testing.T, l *laptop, lines string) string {
	t.Helper()
	dir := filepath.Join(l.places.Home, "courses", "vid-2027")
	if r := l.run("", "course", "new", "~/courses/vid-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	f := filepath.Join(dir, "kingo-pod-course.toml")
	if err := os.WriteFile(f, []byte(read(t, f)+"\n[programs]\n"+lines), 0o644); err != nil {
		t.Fatal(err)
	}
	return buildCourse(t, l, "vid-2027", "1.0.0", "First version.", "", nil)
}

const twoPrograms = "ffmpeg = { about = \"cut the videos of week 5\" }\npdftotext = { apt = \"poppler-utils\", brew = \"poppler\" }\n"

// A course names programs of the system: kp install offers to install what
// the laptop lacks, and so does each start until it is there; a no stops
// neither (Frank, 2 Jan 2027).
func TestCoursePrograms(t *testing.T) {
	const ask = "The course vid-2027 needs ffmpeg (cut the videos of week 5) and pdftotext, which this laptop does not have. Install them now?"
	const not = "! The course vid-2027 needs ffmpeg (cut the videos of week 5) and pdftotext, which this laptop does not have. What needs them does not work until then. Install them in your own terminal: "
	for _, c := range []struct {
		goos, line, how string
		ran             [][]string
	}{
		{"linux", "sudo apt-get install ffmpeg poppler-utils", "kingo-pod runs this line, which asks for your Linux password: sudo apt-get install -y --no-remove ffmpeg poppler-utils",
			[][]string{{"sudo", "apt-get", "install", "-y", "--no-remove", "ffmpeg", "poppler-utils"}}},
		{"darwin", "brew install ffmpeg poppler", "kingo-pod runs this line: brew install ffmpeg poppler",
			[][]string{{"/opt/homebrew/bin/brew", "install", "ffmpeg"}, {"/opt/homebrew/bin/brew", "install", "poppler"}}},
	} {
		t.Run(c.goos, func(t *testing.T) {
			l := newLaptop(t)
			l.goos, l.brew = c.goos, "/opt/homebrew/bin/brew"
			l.gets()
			file := withPrograms(t, l, twoPrograms)

			// without a terminal: the line, and the course is there
			r := l.run("", "install", file)
			if r.code != 0 || len(l.terminal) > 0 {
				t.Fatalf("install: %d %q %q, ran %v", r.code, r.out, r.err, l.terminal)
			}
			contains(t, "install", r.out, "The course needs ffmpeg (cut the videos of week 5) and pdftotext on this laptop.\n",
				not+c.line+"\n", "Open it with: kpc ~/vid-2027")
			dir := filepath.Join(l.places.Home, "vid-2027")
			contains(t, "AGENTS.md", read(t, filepath.Join(dir, "AGENTS.md")), "## Programs of the course", "- `ffmpeg`: cut the videos of week 5\n- `pdftotext`\n")
			if r := l.in(dir, "status"); !strings.Contains(r.out, "! The course vid-2027 needs ffmpeg (cut the videos of week 5) and pdftotext, which this laptop does not have. "+
				"kpc offers to install what is missing when it starts in vid-2027. To install them yourself, type: "+c.line) {
				t.Errorf("status:\n%s", r.out)
			}

			// a no: the agent starts, and the next start asks again
			installed(t, l, "nono", "claude")
			if r := l.run(goodKey+"\n", "keys", "add", "course key"); r.code != 0 {
				t.Fatal(r.err)
			}
			for range 2 {
				l.exec = nil
				r, saw := l.answering(dir, []string{"n"}, "claude")
				if r.code != 0 || l.exec == nil || len(l.terminal) > 0 || !strings.Contains(r.err, not+c.line+"\n") {
					t.Errorf("no: %d %q, started %v, ran %v", r.code, r.err, l.exec != nil, l.terminal)
				}
				contains(t, "the question", strings.Join(saw, "\n"), ask, c.how)
			}

			// a yes, and nothing is asked any more
			r, _ = l.answering(dir, []string{"y"}, "claude")
			if r.code != 0 || !strings.Contains(r.err, "✓ kingo-pod installed ffmpeg and pdftotext.\n") {
				t.Errorf("yes: %d %q", r.code, r.err)
			}
			if !slices.EqualFunc(l.terminal, c.ran, slices.Equal) {
				t.Errorf("ran %v, not %v", l.terminal, c.ran)
			}
			if r, _ := l.answering(dir, nil, "claude"); r.code != 0 || strings.Contains(r.err, "pdftotext") {
				t.Errorf("with the programs: %d %q", r.code, r.err)
			}
			if r := l.in(dir, "status"); strings.Contains(r.out, "pdftotext") {
				t.Errorf("status with the programs:\n%s", r.out)
			}
		})
	}
}

// A package that apt-get does not know keeps the others not away, and kp
// says which program is still missing.
func TestCourseProgramsUnknown(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	l.gets()
	file := withPrograms(t, l, twoPrograms+"nosuch = {}\n")
	r, _ := l.answering(l.places.Home, []string{"y", "", "", "y"}, "install", file)
	if !slices.Contains(l.programs, "ffmpeg") || !slices.Contains(l.programs, "pdftotext") ||
		!strings.Contains(r.out, "! kingo-pod could not install nosuch. What needs it does not work yet. Show the lines above to your teacher, or try it yourself: sudo apt-get install nosuch\n") {
		t.Errorf("%d %q %q, ran %v", r.code, r.out, r.err, l.terminal)
	}
}

// sudo does not let the student in: kp asks for the password once more at
// most (apt-get update), not for each package.
func TestCourseProgramsNoSudo(t *testing.T) {
	l := newLaptop(t)
	l.goos = "linux"
	l.runs = func([]string) error { return errors.New("exit status 1") }
	r, _ := l.answering(l.places.Home, []string{"y", "", "", "y"}, "install", withPrograms(t, l, twoPrograms))
	if r.code != 0 || len(l.terminal) != 2 {
		t.Errorf("%d %q, ran %v", r.code, r.err, l.terminal)
	}
	contains(t, "install", r.out, "pdftotext on this laptop. kingo-pod offers to install what is missing.\n",
		"! kingo-pod could not install ffmpeg and pdftotext. What needs them does not work yet.")
}

// kp's folder comes first on the agent's PATH. It has the course's program
// when the student's PATH finds another one first, such as a link in
// ~/.local/bin to a folder that the sandbox closes, or none, and only then.
func TestCourseShims(t *testing.T) {
	l := newLaptop(t)
	system, apart, own := t.TempDir(), t.TempDir(), t.TempDir()
	for _, f := range []string{filepath.Join(system, "ffmpeg"), filepath.Join(system, "pdftotext"), filepath.Join(own, "ffmpeg"), filepath.Join(apart, "java")} {
		if err := os.WriteFile(f, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := l.app()
	a.Program = func(_, name, _ string) string { return shell.LookPath(name, system+":"+apart) }
	a.Environ = func() []string { return []string{"PATH=" + own + ":" + system} }
	got := a.courseShims(&course.Spec{Programs: map[string]course.Program{"ffmpeg": {}, "pdftotext": {}, "java": {}, "nosuch": {}}})
	if want := map[string]string{"ffmpeg": filepath.Join(system, "ffmpeg"), "java": filepath.Join(apart, "java")}; !maps.Equal(got, want) {
		t.Errorf("%q, not %q", got, want)
	}
	if got := a.courseShims(nil); len(got) != 0 {
		t.Errorf("without a course: %q", got)
	}
}

// A Mac without Homebrew gets it from kp, with the same yes (Frank, 2 Jan
// 2027); one with an Intel chip cannot, and the others' way is in the line.
func TestCourseProgramsWithoutHomebrew(t *testing.T) {
	l := newLaptop(t)
	l.goos = "darwin"
	file := withPrograms(t, l, "ffmpeg = {}\n")
	r := l.run("", "install", file) // no terminal: the line
	if r.code != 0 || !strings.Contains(r.out, "Install it in your own terminal: brew install ffmpeg. This needs Homebrew first: https://brew.sh\n") || len(l.terminal) > 0 {
		t.Errorf("%d %q, ran %v", r.code, r.out, l.terminal)
	}
	dir := filepath.Join(l.places.Home, "vid-2027")
	installed(t, l, "nono", "claude")
	if r := l.run(goodKey+"\n", "keys", "add", "course key"); r.code != 0 {
		t.Fatal(r.err)
	}

	// the installer stops (a wrong password, an old macOS): no brew, and the agent starts
	l.runs = func([]string) error { return errors.New("exit status 1") }
	r, saw := l.answering(dir, []string{"y"}, "claude")
	if r.code != 0 || l.exec == nil || len(l.terminal) != 1 {
		t.Errorf("no Homebrew: %d %q, ran %v", r.code, r.err, l.terminal)
	}
	contains(t, "the question", strings.Join(saw, "\n"), "This needs Homebrew, which your Mac does not have yet.", "which asks for your Mac password. Then it runs this line: brew install ffmpeg")
	contains(t, "no Homebrew", r.err, "! kingo-pod could not install Homebrew: its installer stopped: exit status 1.\n", "! kingo-pod could not install ffmpeg.")

	l.terminal = nil
	l.gets()
	brews := l.runs
	l.runs = func(command []string) error {
		if command[0] != "sudo" {
			return brews(command)
		}
		if data, err := os.ReadFile(command[3]); err != nil || string(data) != "Homebrew's package" {
			t.Errorf("the package: %q %v", data, err)
		}
		l.brew = "/opt/homebrew/bin/brew"
		return nil
	}
	r, _ = l.answering(dir, []string{"y"}, "claude")
	if r.code != 0 || len(l.terminal) != 2 || !slices.Equal(l.terminal[1], []string{"/opt/homebrew/bin/brew", "install", "ffmpeg"}) {
		t.Fatalf("%d %q, ran %v", r.code, r.err, l.terminal)
	}
	if c := l.terminal[0]; !slices.Equal(c[:3], []string{"sudo", "/usr/sbin/installer", "-pkg"}) || !strings.HasSuffix(c[3], ".pkg") || !slices.Equal(c[4:], []string{"-target", "/"}) {
		t.Errorf("the installer: %q", c)
	} else if _, err := os.Stat(c[3]); err == nil {
		t.Error("the package is still there")
	}
	contains(t, "with Homebrew", r.err, "kingo-pod is downloading Homebrew 7.0.0 …\n", "✓ kingo-pod installed Homebrew.", "✓ kingo-pod installed ffmpeg.\n")
}

func TestCourseProgramsOnAnIntelMac(t *testing.T) {
	l := newLaptop(t)
	l.goos, l.intel = "darwin", true
	r, _ := l.answering(l.places.Home, []string{"y", "", ""}, "install", withPrograms(t, l, "ffmpeg = {}\n"))
	if r.code != 0 || len(l.terminal) > 0 || strings.Contains(r.out, "offers to install") ||
		!strings.Contains(r.out, "Install it in your own terminal: brew install ffmpeg. This needs Homebrew, which no longer installs on a Mac with an Intel chip. Ask your teacher for another way.\n") {
		t.Errorf("%d %q %q, ran %v", r.code, r.out, r.err, l.terminal)
	}
}

func TestHomebrewFor(t *testing.T) {
	for _, c := range []struct {
		platform string
		macOS    int
		why      string
	}{{"darwin-arm64", 27, ""}, {"darwin-arm64", 15, ""}, {"darwin-arm64", 14, "needs macOS 15 or newer"}, {"darwin-amd64", 15, "no longer installs on a Mac with an Intel chip"}} {
		if it, err := homebrewFor(c.platform, c.macOS); (err == nil) != (c.why == "") || err != nil && !strings.HasPrefix(err.Error(), c.why) || err == nil && it.URL == "" {
			t.Errorf("%s, macOS %d: %+v %v", c.platform, c.macOS, it, err)
		}
	}
}

// The real Homebrew, on a Mac of the CI whose own is moved away
// (kingo2.yml): its package installs without a question, brew installs a
// small program, and kp finds it where the agents do.
func TestRealHomebrew(t *testing.T) {
	if os.Getenv("KINGO_TEST_REAL_HOMEBREW") == "" {
		t.Skip("only in the CI: it installs Homebrew on this Mac")
	}
	if at := programs.Brew(); at != "" {
		t.Fatalf("this Mac has Homebrew: %s", at)
	}
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin") // a terminal from before Homebrew
	dir := t.TempDir()
	a := &App{GOOS: "darwin", Out: os.Stdout, Err: os.Stderr, HTTP: &http.Client{}, Places: places.Places{Cache: dir},
		Program: programs.Find, Brew: programs.Brew,
		Homebrew: func() (fetch.Item, error) { return homebrewFor(versions.Platform(), machine.MacOS()) },
		Terminal: func(name string, args ...string) error {
			cmd := exec.Command(name, args...)
			cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
			return cmd.Run()
		}}
	spec := &course.Spec{Programs: map[string]course.Program{"tree": {}, "nosuch": {Brew: "no-such-package-of-kp"}}}
	if left := a.installPrograms(t.Context(), spec, spec.ProgramNames()); !slices.Equal(left, []string{"nosuch"}) {
		t.Fatalf("missing: %q", left)
	}
	if out, err := exec.Command(a.programAt(spec, "tree"), "--version").CombinedOutput(); err != nil {
		t.Errorf("tree: %v %s", err, out)
	}
	if shell.LookPath("tree", os.Getenv("PATH")) == "" {
		t.Errorf("the agents' PATH lacks Homebrew: %s", os.Getenv("PATH"))
	}
	if left, _ := os.ReadDir(dir); len(left) > 0 {
		t.Errorf("kp left files: %v", left)
	}
}
