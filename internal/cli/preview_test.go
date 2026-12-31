package cli

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/places"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// previewOf is the preview project of kingo course preview for the course name.
func previewOf(t *testing.T, l *laptop, name string) *project.Project {
	t.Helper()
	var found *project.Project
	for _, p := range projects(t, l).Projects {
		if p.Course == name+"-preview" {
			if found != nil {
				t.Fatalf("two preview projects of %s", name)
			}
			found = &p
		}
	}
	return found
}

// inGit lists the files of the last commit in dir.
func inGit(t *testing.T, dir string) []string {
	t.Helper()
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	head, err := repo.Head()
	if err != nil {
		t.Fatal(err)
	}
	c, err := repo.CommitObject(head.Hash())
	if err != nil {
		t.Fatal(err)
	}
	tree, err := c.Tree()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	tree.Files().ForEach(func(f *object.File) error { out = append(out, f.Name); return nil })
	return out
}

func read(t *testing.T, p string) string {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// preview: the first time like an install, then like an update, with the
// message the students see; the same version again shows what changed.
func TestCoursePreview(t *testing.T) {
	l := newLaptop(t)
	src := filepath.Join(l.places.Home, "courses", "ai-mba-2027")
	if r := l.run("", "course", "new", "~/courses/ai-mba-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	os.WriteFile(filepath.Join(src, "README.md"), []byte("for colleagues"), 0o644)
	dir := filepath.Join(l.places.Home, "kingo-pod-preview", "ai-mba-2027")
	welcome := filepath.Join(dir, "course-material", "welcome.md")

	// the first time, from inside the course folder
	l.cwd = filepath.Join(src, "ai-briefing")
	r := l.run("", "course", "preview")
	if r.code != 0 {
		t.Fatalf("%d %s %s", r.code, r.out, r.err)
	}
	contains(t, "err", r.err, "✓ kingo-pod put version 1.0.0 of the course ai-mba-2027-preview into your project ai-mba-2027-preview.")
	contains(t, "out", r.out,
		"✓ ai-mba-2027-preview is a kingo-pod project now (~/kingo-pod-preview/ai-mba-2027).",
		"Your students do not get this file: README.md.\nThey get only kingo-pod-course.toml and the folders",
		"Open the preview project as your students will: kpc ~/kingo-pod-preview/ai-mba-2027\n",
		"Your students get the course only from the package that kp course build makes.")
	if fi, err := os.Stat(welcome); err != nil || fi.Mode().Perm() != 0o444 {
		t.Errorf("welcome.md: %v %v", fi, err)
	}
	for _, f := range []string{"ai-briefing/from-kingo-pod/about-the-course.md", "ai-skills/from-kingo-pod/find-in-course-material/SKILL.md"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "README.md")); err == nil {
		t.Error("README.md went into the preview project")
	}
	p := previewOf(t, l, "ai-mba-2027")
	if p == nil || p.Name != "ai-mba-2027-preview" || p.Dir != dir || p.CourseVersion != "1.0.0" || len(p.Keys) != 0 {
		t.Fatalf("preview project %+v", p)
	}
	first := p.ID
	if s := subjects(t, dir); !slices.Equal(s, []string{project.MsgNew}) {
		t.Errorf("commits %v", s)
	}
	files := inGit(t, dir)
	if slices.Contains(files, "course-material/welcome.md") || slices.Contains(files, "ai-briefing/from-kingo-pod/about-the-course.md") || !slices.Contains(files, ".gitignore") {
		t.Errorf("in git: %v", files)
	}
	contains(t, ".gitignore", read(t, filepath.Join(dir, ".gitignore")), "/course-material/")
	contains(t, "AGENTS.md", read(t, filepath.Join(dir, "AGENTS.md")), "ai-mba-2027-preview")
	if _, err := os.Stat(filepath.Join(l.places.Courses(), "ai-mba-2027")); err == nil {
		t.Error("preview touched the course's real place")
	}

	// again, nothing changed
	r = l.run("", "course", "preview", "~/courses/ai-mba-2027")
	if r.code != 0 || !strings.Contains(r.err, "✓ Nothing changed in ai-mba-2027-preview 1.0.0 since your last preview.") {
		t.Errorf("again: %d %s %s", r.code, r.out, r.err)
	}

	// a change at the same version: the preview project gets the folder as it is
	os.WriteFile(filepath.Join(src, "course-material", "welcome.md"), []byte("Welcome, v2.\n"), 0o644)
	r = l.run("", "course", "preview", "~/courses/ai-mba-2027")
	if r.code != 0 || !strings.Contains(r.err, "✓ kingo-pod put version 1.0.0 of ai-mba-2027-preview into the preview project again. These files changed since your last preview:\n  course-material/welcome.md\n") {
		t.Errorf("same version: %d %s %s", r.code, r.out, r.err)
	}
	if got := read(t, welcome); got != "Welcome, v2.\n" {
		t.Errorf("welcome.md: %q", got)
	}

	// only the course's own file, and one that students get but no project
	// does: said too (hand test of rc.36)
	os.MkdirAll(filepath.Join(src, "commands"), 0o755)
	os.WriteFile(filepath.Join(src, "commands", "hello.sh"), []byte("echo hello\n"), 0o644)
	spec := read(t, filepath.Join(src, course.SpecFile))
	os.WriteFile(filepath.Join(src, course.SpecFile), []byte(spec+"\n# a word for colleagues\n"), 0o644)
	r = l.run("", "course", "preview", "~/courses/ai-mba-2027")
	if r.code != 0 || !strings.Contains(r.err, "These files changed since your last preview:\n  commands/hello.sh\n  kingo-pod-course.toml\n") {
		t.Errorf("the course's file: %d %s %s", r.code, r.out, r.err)
	}
	os.RemoveAll(filepath.Join(src, "commands"))
	r = l.run("", "course", "preview", "~/courses/ai-mba-2027")
	if r.code != 0 || !strings.Contains(r.err, "These files changed since your last preview:\n  commands/hello.sh\n") || strings.Contains(r.err, course.SpecFile) {
		t.Errorf("a file that went: %d %s %s", r.code, r.out, r.err)
	}

	// a new version: as the students see it, with the student's change kept
	os.Chmod(welcome, 0o644)
	os.WriteFile(welcome, []byte("my notes"), 0o644)
	os.WriteFile(filepath.Join(src, "course-material", "workbook-2.md"), []byte("# Workbook 2\n"), 0o644)
	setVersion(t, src, "1.1.0", "Workbook 2 is new.")
	r = l.run("", "course", "preview", "~/courses/ai-mba-2027")
	if r.code != 0 {
		t.Fatalf("1.1.0: %d %s %s", r.code, r.out, r.err)
	}
	contains(t, "err", r.err,
		"✓ kingo-pod installed version 1.1.0 of the course ai-mba-2027-preview. You had version 1.0.0.\n  What is new: Workbook 2 is new.\n  course-material/welcome.md\n  course-material/workbook-2.md\n",
		"! These files of the course were changed in the project: course-material/welcome.md. kingo-pod kept the changed files in kingo-saved/2027-03-02-114000/")
	if got := read(t, filepath.Join(dir, "kingo-saved", "2027-03-02-114000", "course-material", "welcome.md")); got != "my notes" {
		t.Errorf("saved: %q", got)
	}
	if v := courseVersion(t, l, dir); v != "1.1.0" {
		t.Errorf("course-version %q", v)
	}
	versions, _ := os.ReadDir(filepath.Join(l.places.Courses(), "ai-mba-2027-preview"))
	if len(versions) != 1 || versions[0].Name() != "1.1.0" {
		t.Errorf("kept versions: %v", versions)
	}

	// back to a lower version: as for the students, no
	setVersion(t, src, "1.0.5", "A fix.")
	r = l.run("", "course", "preview", "~/courses/ai-mba-2027")
	if r.code != 1 || !strings.Contains(r.err, "kingo-pod-course.toml says version 1.0.5, but the preview project has the higher version 1.1.0 already. Your students' kingo-pod never goes back to a lower version. To make a new preview project, as a new student gets it, run: kp course preview --fresh") {
		t.Errorf("lower: %d %s", r.code, r.err)
	}

	// --fresh: a new preview project, as a new student gets it
	r = l.run("", "course", "preview", "--fresh", "~/courses/ai-mba-2027")
	if r.code != 0 {
		t.Fatalf("fresh: %d %s %s", r.code, r.out, r.err)
	}
	contains(t, "out", r.out, "✓ kingo-pod deleted the preview project ~/kingo-pod-preview/ai-mba-2027.")
	contains(t, "err", r.err, "✓ kingo-pod put version 1.0.5 of the course ai-mba-2027-preview into your project ai-mba-2027-preview.")
	p = previewOf(t, l, "ai-mba-2027")
	if p == nil || p.ID == first || p.CourseVersion != "1.0.5" {
		t.Fatalf("fresh project %+v", p)
	}
	if _, err := os.Stat(filepath.Join(dir, "kingo-saved")); err == nil {
		t.Error("kingo-saved/ is still there")
	}
	if _, err := os.Stat(l.places.Written(first)); err == nil {
		t.Error("the old project's list of written files is still there")
	}
	if len(projects(t, l).Projects) != 1 {
		t.Errorf("projects: %+v", projects(t, l).Projects)
	}

	// moved, with a link left at its place: the teacher's files stay
	moved := filepath.Join(l.places.Home, "work", "ai-mba-2027")
	moveBehindALink(t, dir, moved)
	l.run("", "backup", moved) // kingo-pod knows the new folder from here on
	if p := previewOf(t, l, "ai-mba-2027"); p.Dir != moved {
		t.Errorf("the preview project is in %s", p.Dir)
	}
	if r = l.run("", "course", "preview", "--fresh", "~/courses/ai-mba-2027"); r.code == 0 || !isDir(filepath.Join(moved, "course-material")) {
		t.Errorf("fresh, moved: %d %s %s", r.code, r.out, r.err)
	}
	if err := errors.Join(os.Remove(dir), os.Rename(moved, dir)); err != nil {
		t.Fatal(err)
	}

	// its folder deleted: preview makes a new one
	os.RemoveAll(dir)
	r = l.run("", "course", "preview", "~/courses/ai-mba-2027")
	if r.code != 0 || !strings.Contains(r.err, "✓ kingo-pod put version 1.0.5 of the course ai-mba-2027-preview into your project ai-mba-2027-preview.") {
		t.Errorf("gone: %d %s %s", r.code, r.out, r.err)
	}
	if len(projects(t, l).Projects) != 1 {
		t.Errorf("projects: %+v", projects(t, l).Projects)
	}
}

// While an agent runs in a project, kp deletes neither the preview's
// folder nor the project (hand test of rc.36).
func TestNothingGoesUnderAnAgent(t *testing.T) {
	l := newLaptop(t)
	if r := l.run("", "course", "new", "~/courses/ai-mba-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	fresh := []string{"course", "preview", "--fresh", "~/courses/ai-mba-2027"}
	if r := l.run("", fresh...); r.code != 0 {
		t.Fatal(r.err)
	}
	installed(t, l, "nono", "claude")
	if r := l.run(goodKey+"\n", "keys", "add", "work"); r.code != 0 {
		t.Fatal(r.err)
	}
	dir := previewOf(t, l, "ai-mba-2027").Dir
	id, ran := previewOf(t, l, "ai-mba-2027").ID, false
	l.during = func() {
		ran = true
		for _, args := range [][]string{fresh, {"projects", "remove", dir, "--yes"}} {
			if r := l.run("", args...); r.code != 1 || !strings.Contains(r.err, "an agent runs in ai-mba-2027-preview now. Nothing changed. Close it first") {
				t.Errorf("%v: %d %s %s", args, r.code, r.out, r.err)
			}
		}
		// nor its settings, when the folder is gone already
		os.Rename(dir, dir+"-away")
		if r := l.run("", "course", "preview", "~/courses/ai-mba-2027"); r.code != 1 || !strings.Contains(r.err, "an agent runs in ai-mba-2027-preview now") {
			t.Errorf("without its folder: %d %s %s", r.code, r.out, r.err)
		}
		os.Rename(dir+"-away", dir)
	}
	if r := l.run("", "kpc", dir); r.code != 0 || !ran {
		t.Fatalf("kpc: %d %v %s", r.code, ran, r.err)
	}
	l.during = nil
	if p := previewOf(t, l, "ai-mba-2027"); p == nil || p.ID != id || !isDir(dir) {
		t.Fatalf("the project went: %+v", p)
	}
	if r := l.run("", fresh...); r.code != 0 || previewOf(t, l, "ai-mba-2027").ID == id {
		t.Errorf("after the session: %d %s", r.code, r.err)
	}
	if _, err := os.Stat(l.places.SessionLock(id)); err == nil {
		t.Error("the old project's lock is still there")
	}

	// the other way round: while kp is about to delete the project, and
	// once it has, no agent starts there
	a, _ := l.app()
	p := previewOf(t, l, "ai-mba-2027")
	leave, err := a.noAgentIn(p)
	if err != nil {
		t.Fatal(err)
	}
	l.exec = nil
	if r := l.run("", "kpc", dir); r.code != 1 || !strings.Contains(r.err, "another kp, perhaps in another terminal, is about to remove ai-mba-2027-preview. The agent did not start") || l.exec != nil {
		t.Errorf("while kp holds it: %d %s", r.code, r.err)
	}
	leave()
	old := *p
	if r := l.run("", "projects", "remove", dir, "--yes"); r.code != 0 {
		t.Fatal(r.err)
	}
	if _, err := a.holdProject(&old); err == nil || !strings.Contains(err.Error(), "kingo-pod removed the project ai-mba-2027-preview just now") {
		t.Errorf("a project that went: %v", err)
	}
}

// The preview project never touches a real project of the same course.
func TestCoursePreviewKeepsTheRealCourse(t *testing.T) {
	l := newLaptop(t)
	real := practice(t, l)
	installCourse(t, l, real, "ai-mba-2027", "1.0.0", "First version.", nil)
	if r := l.run("", "projects", "new", "~/projects/other"); r.code != 0 {
		t.Fatal(r.err)
	}
	installed(t, l, "nono", "claude")
	if r := l.run("", "kpc", real); r.code != 0 {
		t.Fatalf("kpc: %s", r.err)
	}
	list := read(t, l.places.Written(projects(t, l).Projects[0].ID))
	store := filepath.Join(l.places.Courses(), "ai-mba-2027", "1.0.0", "kingo-pod-course.toml")
	spec := read(t, store)

	src := filepath.Join(l.places.Home, "courses", "ai-mba-2027")
	if r := l.run("", "course", "new", "~/courses/ai-mba-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	os.WriteFile(filepath.Join(src, "course-material", "welcome.md"), []byte("new\n"), 0o644)
	setVersion(t, src, "2.0.0", "All new.")
	for _, args := range [][]string{{"course", "preview", "~/courses/ai-mba-2027"}, {"course", "preview", "--fresh", "~/courses/ai-mba-2027"}} {
		if r := l.run("", args...); r.code != 0 {
			t.Fatalf("%v: %s %s", args, r.out, r.err)
		}
	}
	if got := read(t, l.places.Written(projects(t, l).Projects[0].ID)); got != list {
		t.Errorf("the real project's list changed:\n%s", got)
	}
	if got := read(t, store); got != spec {
		t.Error("the real course changed")
	}
	if v := courseVersion(t, l, real); v != "1.0.0" {
		t.Errorf("real course-version %q", v)
	}
	if got := read(t, filepath.Join(real, "course-material", "welcome.md")); got == "new\n" {
		t.Error("the real project got the test version")
	}
	if n := len(projects(t, l).Projects); n != 3 {
		t.Errorf("%d projects", n)
	}
	// the list: each folder in the same column, also after a long name
	out := l.run("", "projects").out
	at := map[int]bool{}
	for _, line := range strings.Split(out, "\n") {
		if i := strings.Index(line, "~/"); i >= 0 {
			at[i] = true
		}
	}
	if len(at) != 1 || !strings.Contains(out, "  ai-mba-2027-preview ~/kingo-pod-preview/ai-mba-2027") {
		t.Errorf("columns %v:\n%s", at, out)
	}
}

// preview leaves alone what it did not make, and a preview project the teacher
// moved.
func TestCoursePreviewLeavesAlone(t *testing.T) {
	l := newLaptop(t)
	src := filepath.Join(l.places.Home, "courses", "om-2027")
	if r := l.run("", "course", "new", "~/courses/om-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	place := filepath.Join(l.places.Home, "kingo-pod-preview", "om-2027")
	os.MkdirAll(place, 0o755)
	os.WriteFile(filepath.Join(place, "mine.md"), []byte("mine"), 0o644)
	r := l.run("", "course", "preview", src)
	if r.code != 1 || !strings.Contains(r.err, "~/kingo-pod-preview/om-2027 is there already, and it is not kingo-pod's preview project of this course. Move it away, then try again") {
		t.Errorf("taken: %d %s", r.code, r.err)
	}
	if r = l.run("", "course", "preview", "--fresh", src); r.code != 1 {
		t.Errorf("taken, --fresh: %d %s", r.code, r.err)
	}
	if got := read(t, filepath.Join(place, "mine.md")); got != "mine" {
		t.Errorf("mine.md: %q", got)
	}
	if len(projects(t, l).Projects) != 0 {
		t.Errorf("projects: %+v", projects(t, l).Projects)
	}

	// an empty folder is fine
	os.Remove(filepath.Join(place, "mine.md"))
	if r = l.run("", "course", "preview", src); r.code != 0 {
		t.Fatalf("empty: %d %s", r.code, r.err)
	}

	// moved by the teacher, kc found it there: --fresh leaves it there
	moved := filepath.Join(l.places.Home, "old-preview")
	if err := os.Rename(place, moved); err != nil {
		t.Fatal(err)
	}
	list := projects(t, l)
	list.Projects[0].Dir = moved
	list.Save(l.places.ProjectsFile())
	r = l.run("", "course", "preview", "--fresh", src)
	if r.code != 0 || !strings.Contains(r.out, "kingo-pod leaves the old preview project where you moved it, ~/old-preview, and makes a new one.") {
		t.Errorf("moved: %d %s %s", r.code, r.out, r.err)
	}
	if _, err := os.Stat(filepath.Join(moved, "AGENTS.md")); err != nil {
		t.Error(err)
	}
	if p := previewOf(t, l, "om-2027"); p == nil || p.Dir != place {
		t.Errorf("new preview project %+v", p)
	}
}

// A home reached through a link (/tmp on a Mac): --fresh finds the test
// project at its place all the same, and deletes it.
func TestCoursePreviewHomeThroughALink(t *testing.T) {
	l := newLaptop(t)
	link := filepath.Join(t.TempDir(), "home")
	if err := os.Symlink(l.places.Home, link); err != nil {
		t.Fatal(err)
	}
	real := l.places.Home
	p, err := places.From(link, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	l.places, l.cwd = p, link
	if r := l.run("", "course", "new", "~/courses/ai-mba-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	src := filepath.Join(link, "courses", "ai-mba-2027")
	if r := l.run("", "course", "preview", src); r.code != 0 {
		t.Fatalf("%s %s", r.out, r.err)
	}
	old := previewOf(t, l, "ai-mba-2027")
	if old == nil || old.Dir != filepath.Join(real, "kingo-pod-preview", "ai-mba-2027") {
		t.Fatalf("preview project %+v", old)
	}
	r := l.run("", "course", "preview", "--fresh", src)
	if r.code != 0 || !strings.Contains(r.out, "✓ kingo-pod deleted the preview project ~/kingo-pod-preview/ai-mba-2027.") {
		t.Fatalf("fresh: %d %s %s", r.code, r.out, r.err)
	}
	if p := previewOf(t, l, "ai-mba-2027"); p == nil || p.ID == old.ID || p.Dir != old.Dir {
		t.Errorf("new preview project %+v", p)
	}
}

// --fresh with the old project moved and something else at its place:
// kingo stops before it forgets the old project.
func TestCoursePreviewFreshKeepsTheOldWhenItCannot(t *testing.T) {
	l := newLaptop(t)
	src := filepath.Join(l.places.Home, "courses", "om-2027")
	if r := l.run("", "course", "new", "~/courses/om-2027"); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := l.run("", "course", "preview", src); r.code != 0 {
		t.Fatal(r.err)
	}
	place := filepath.Join(l.places.Home, "kingo-pod-preview", "om-2027")
	moved := filepath.Join(l.places.Home, "old-preview")
	os.Rename(place, moved)
	list := projects(t, l)
	list.Projects[0].Dir = moved
	list.Save(l.places.ProjectsFile())
	os.MkdirAll(place, 0o755)
	os.WriteFile(filepath.Join(place, "mine.md"), []byte("mine"), 0o644)
	r := l.run("", "course", "preview", "--fresh", src)
	if r.code != 1 || !strings.Contains(r.err, "is there already") {
		t.Errorf("%d %s %s", r.code, r.out, r.err)
	}
	if p := previewOf(t, l, "om-2027"); p == nil || p.Dir != moved {
		t.Errorf("kingo-pod forgot the old preview project: %+v", p)
	}
}
