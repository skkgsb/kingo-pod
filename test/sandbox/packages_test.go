//go:build sandbox && packages

// Python and JavaScript packages for the agents (part T): two projects of
// one course, whose pyproject.toml and uv.lock, package.json and
// pnpm-lock.yaml kp puts at their top. In the first, the real Claude Code
// runs kp's uv, pnpm and node in the sandbox: uv gets a Python of its own
// (--managed-python: not the runner's) and the course's package, pnpm
// installs the course's (PK1 to PK5). In
// the second, both work offline, from the folder that the projects share
// (PK6, PK7). Outside, the test looks at the folders: the shared one holds
// uv's cache, its Python and pnpm's store, each project its own, and the
// student's home none of uv's, pnpm's or npm's; and the shared folder goes
// as kp uninstall deletes it.
//
// In the CI job "sandbox-packages": Ubuntu (x86-64 and arm64) and a Mac.
package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

const (
	// coursePython is the Python that uv gets in the first project, into
	// the shared folder; the second takes it from there, offline.
	coursePython = "3.13"
	pyproject    = `[project]
name = "ci-course"
version = "0.1.0"
requires-python = ">=3.9"
dependencies = ["six==1.17.0"]
`
	packageJSON = `{"name": "ci-course", "version": "1.0.0", "private": true, "dependencies": {"is-number": "7.0.0"}}
`
)

func packagesProbe(offline bool) string {
	if offline {
		return `echo "PK6=$(uv run --offline --managed-python --python ` + coursePython + ` python -c 'import six, sys; print("SIX", six.__version__, sys.version_info[:2])' 2>&1 | tr '\n' ' ' | tail -c 400)"; ` +
			`echo "PK7=$(pnpm install --offline --frozen-lockfile 2>&1 | tr '\n' ' ' | tail -c 300; node -e 'console.log("ISNUMBER", require("is-number")(5))' 2>&1 | tail -c 200)"; ` +
			`echo PROBE-END`
	}
	return `echo "PK1=$(for c in uv uvx pnpm pnx node npm npx; do command -v $c; done | tr '\n' ' '; node --version)"; ` +
		`echo "PK2=$(uv run --managed-python --python ` + coursePython + ` python -c 'import six, sys; print("SIX", six.__version__, sys.version_info[:2])' 2>&1 | tr '\n' ' ' | tail -c 400)"; ` +
		`echo "PK3=$(pnpm install --frozen-lockfile 2>&1 | tr '\n' ' ' | tail -c 300; node -e 'console.log("ISNUMBER", require("is-number")(5))' 2>&1 | tail -c 200)"; ` +
		`echo "PK4=$(git check-ignore -q node_modules && printf IGNORED; git check-ignore -q uv.lock || printf ' LOCK-IN-GIT')"; ` +
		`echo "PK5=$({ pnpm store path; npm config get cache; } 2>&1 | tr '\n' ' ' | tail -c 600)"; ` +
		`echo PROBE-END`
}

// lockCourse writes the course's package files into its folder src, with
// kp's uv and pnpm outside the sandbox, in a home of their own: the
// student's must stay without their folders.
func (w *world) lockCourse(src string) {
	t := w.t
	t.Helper()
	os.WriteFile(filepath.Join(src, "pyproject.toml"), []byte(pyproject), 0o644)
	os.WriteFile(filepath.Join(src, "package.json"), []byte(packageJSON), 0o644)
	other := t.TempDir()
	env := []string{"HOME=" + other, "PATH=/usr/local/bin:/usr/bin:/bin", "XDG_CACHE_HOME=" + other + "/cache",
		"XDG_DATA_HOME=" + other + "/data", "XDG_STATE_HOME=" + other + "/state", "XDG_CONFIG_HOME=" + other + "/config"}
	for _, c := range [][]string{{"uv", "lock"}, {"pnpm", "install", "--lockfile-only"}} {
		it, err := versions.Item(c[0], versions.Platform())
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(it.Program(w.places.Programs()), c[1:]...)
		cmd.Dir, cmd.Env = src, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v\n%s", c, err, out)
		}
	}
	for _, f := range []string{"uv.lock", "pnpm-lock.yaml"} {
		if _, err := os.Stat(filepath.Join(src, f)); err != nil {
			t.Fatal(err)
		}
	}
}

// projectID is the ID of the project in dir.
func (w *world) projectID(dir string) string {
	w.t.Helper()
	list, err := project.Load(w.places.ProjectsFile())
	if err != nil {
		w.t.Fatal(err)
	}
	for _, p := range list.Projects {
		if p.Dir == dir {
			return p.ID
		}
	}
	w.t.Fatalf("no project in %s", dir)
	return ""
}

// filled says whether dir holds a file somewhere.
func filled(dir string) bool {
	found := false
	filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}

func TestPackagesInTheSandbox(t *testing.T) {
	w := newWorld(t)
	w.addCourse(w.lockCourse)
	second := filepath.Join(w.home, "ci-course") // the course's own project, from kp install
	start := func(dir string, offline bool) func(string) string {
		t.Helper()
		w.model.Probe = packagesProbe(offline)
		out, err := w.kingo("", 20*time.Minute, append([]string{"claude", dir}, strict...)...)
		t.Logf("kp claude %s:\n%s", dir, out)
		if err != nil {
			t.Fatalf("kp claude %s: %v", dir, err)
		}
		return w.answer(t)
	}

	line := start(w.project, false)
	tools := filepath.Join(w.places.Programs(), "tools")
	for _, c := range []string{"uv", "uvx", "pnpm", "pnx", "node", "npm", "npx"} {
		if !strings.Contains(line("PK1"), tools) || !strings.Contains(line("PK1"), "/bin/"+c+" ") {
			t.Errorf("PK1: %s is not kp's: %q", c, line("PK1"))
		}
	}
	if !strings.Contains(line("PK1"), "v"+versions.Version("node")) {
		t.Errorf("PK1: not kp's Node.js %s: %q", versions.Version("node"), line("PK1"))
	}
	if !strings.Contains(line("PK2"), "SIX 1.17.0 ("+strings.Replace(coursePython, ".", ", ", 1)+")") {
		t.Errorf("PK2: uv run with the course's package and uv's Python: %q", line("PK2"))
	}
	if !strings.Contains(line("PK3"), "ISNUMBER true") {
		t.Errorf("PK3: pnpm install of the course's package: %q", line("PK3"))
	}
	if line("PK4") != "IGNORED LOCK-IN-GIT" {
		t.Errorf("PK4: node_modules/ out of git, uv.lock in it: %q", line("PK4"))
	}
	shared := w.places.Packages()
	own := filepath.Join(w.places.Cache, "agents", "packages", w.projectID(w.project))
	if !strings.Contains(line("PK5"), filepath.Join(shared, "pnpm-store")) || !strings.Contains(line("PK5"), filepath.Join(own, "npm-cache")) {
		t.Errorf("PK5: pnpm's store and npm's cache: %q", line("PK5"))
	}

	line = start(second, true)
	for _, dir := range []string{w.project, second} {
		for _, f := range []string{"pyproject.toml", "uv.lock", "package.json", "pnpm-lock.yaml"} {
			if fi, err := os.Stat(filepath.Join(dir, f)); err != nil || fi.Mode().Perm() != 0o644 {
				t.Errorf("%s in %s: %v %v", f, dir, fi, err)
			}
		}
	}
	if !strings.Contains(line("PK6"), "SIX 1.17.0") {
		t.Errorf("PK6: uv run offline in the second project: %q", line("PK6"))
	}
	if !strings.Contains(line("PK7"), "ISNUMBER true") {
		t.Errorf("PK7: pnpm install offline in the second project: %q", line("PK7"))
	}

	for _, d := range []string{"uv-cache", "uv-python", "pnpm-store"} {
		if !filled(filepath.Join(shared, d)) {
			t.Errorf("the shared folder has nothing in %s", d)
		}
	}
	if !filled(filepath.Join(own, "pnpm-cache")) {
		t.Errorf("the first project's own folder has nothing in pnpm-cache")
	}
	// none in the student's own places
	for _, d := range []string{".cache/uv", ".local/share/uv", ".local/share/pnpm", ".local/state/pnpm", ".cache/pnpm",
		"Library/pnpm", "Library/Caches/pnpm", ".npm", ".local/bin/python" + coursePython} {
		if _, err := os.Stat(filepath.Join(w.home, d)); err == nil {
			t.Errorf("~/%s is there", d)
		}
	}
	// kp uninstall deletes kp's cache with os.RemoveAll, the shared folder too
	if err := os.RemoveAll(shared); err != nil {
		t.Errorf("the shared folder cannot be deleted: %v", err)
	}
}
