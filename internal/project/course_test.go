package project

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
)

// testCourse unpacks a course as kingo keeps it, in share/courses/<name>/<version>.
type testCourse struct {
	t       *testing.T
	share   string
	written string
}

func newTestCourse(t *testing.T) *testCourse {
	share := t.TempDir()
	return &testCourse{t: t, share: share, written: filepath.Join(share, "written", "id.toml")}
}

// version puts version v of ai-mba-2027 with files into share and
// returns it as Ensure takes it, New as asked.
func (tc *testCourse) version(v string, isNew bool, files map[string]string) *Course {
	tc.t.Helper()
	dir := filepath.Join(tc.share, "courses", "ai-mba-2027", v)
	spec := fmt.Sprintf("title = \"Applied Business Projects\"\nversion = %q\nchanges = \"New.\"\n[gitignore]\nlines = [\"data/raw/\"]\n", v)
	files = mapsWith(files, course.SpecFile, spec)
	for name, text := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			tc.t.Fatal(err)
		}
	}
	in, err := course.Installed(filepath.Join(tc.share, "courses"), "ai-mba-2027")
	if err != nil || in.Spec.Version != v {
		tc.t.Fatalf("%+v %v", in, err)
	}
	return &Course{Name: "ai-mba-2027", Title: in.Spec.Title, Version: v, Dir: in.Dir,
		Lines: in.Spec.Ignore.Lines, New: isNew, Written: tc.written}
}

func mapsWith(m map[string]string, k, v string) map[string]string {
	out := map[string]string{k: v}
	for a, b := range m {
		out[a] = b
	}
	return out
}

var v1 = map[string]string{
	"course-material/welcome.md":          "# Welcome\n",
	"course-material/old.md":              "old\n",
	"course-material/data/sales.csv":      "month,sales\n",
	"course-material/mine-to-change.md":   "change me\n",
	"ai-briefing/about-the-course.md":     "The course.\n",
	"ai-skills/find-in-material/SKILL.md": "---\nname: find-in-material\ndescription: x\n---\n",
}

func ensureCourse(t *testing.T, dir, id string, c *Course) Result {
	t.Helper()
	return ensureApps(t, dir, id, c, nil)
}

func ensureApps(t *testing.T, dir, id string, c *Course, ap *Apps) Result {
	t.Helper()
	res, err := Ensure(dir, id, "", now, c, ap)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestCourseFirstTime(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	res := ensureCourse(t, dir, id, tc.version("1.0.0", true, v1))

	if got := read(t, filepath.Join(dir, "course-material", "data", "sales.csv")); got != "month,sales\n" {
		t.Errorf("sales.csv %q", got)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "course-material", "welcome.md")); fi.Mode().Perm() != 0o444 {
		t.Errorf("course-material is %v, not read only", fi.Mode())
	}
	if got := read(t, filepath.Join(dir, "ai-briefing", "from-kingo-pod", "about-the-course.md")); got != "The course.\n" {
		t.Errorf("briefing %q", got)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "ai-briefing", "from-kingo-pod", "about-the-course.md")); fi.Mode().Perm() != 0o644 {
		t.Errorf("from-kingo-pod is %v", fi.Mode())
	}
	if target, err := os.Readlink(filepath.Join(dir, ".claude", "skills", "find-in-material")); err != nil || !strings.Contains(target, "from-kingo-pod") {
		t.Errorf("the course's skill is not linked for Claude Code: %q %v", target, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "kingo-pod-course.toml")); err == nil {
		t.Error("kingo-pod-course.toml in the project")
	}
	if len(res.Placed.Changed) != 6 || len(res.Placed.Saved) != 0 || len(res.Notes) != 0 {
		t.Errorf("%+v", res)
	}

	ignore := read(t, filepath.Join(dir, ".gitignore"))
	if !strings.Contains(ignore, "# from the course ai-mba-2027:\ndata/raw/\n# kingo-pod's own:\n/course-material/\nAGENTS.md\n") {
		t.Errorf(".gitignore:\n%s", ignore)
	}
	agents := read(t, filepath.Join(dir, "AGENTS.md"))
	for _, want := range []string{
		`for the course "Applied Business Projects" (ai-mba-2027)`,
		"- `course-material/`: what the course brings",
		"- @ai-briefing/from-kingo-pod/about-the-course.md\n",
		"`from-kingo-pod/` holds what kingo-pod and the course bring",
		"- `kingo-saved/`: files the student had changed",
		"(this file, `course-material/`, `from-kingo-pod/`",
	} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q:\n%s", want, agents)
		}
	}
	list, _ := loadWritten(tc.written)
	w := list.Files
	if len(w) != 6 || len(w["course-material/welcome.md"]) != 64 || !slices.Equal(list.Lines, []string{"data/raw/"}) {
		t.Errorf("written %v", w)
	}
}

// Twice the same: nothing changes, nothing is saved.
func TestCourseTwice(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	c := tc.version("1.0.0", true, v1)
	ensureCourse(t, dir, id, c)
	before, _ := os.Stat(tc.written)
	for _, isNew := range []bool{false, true} {
		c.New = isNew
		res := ensureCourse(t, dir, id, c)
		if len(res.Placed.Changed) != 0 || len(res.Notes) != 0 {
			t.Errorf("new %v: %+v", isNew, res)
		}
	}
	if after, _ := os.Stat(tc.written); !after.ModTime().Equal(before.ModTime()) {
		t.Error("kingo-pod wrote the list again")
	}
	if _, err := os.Stat(filepath.Join(dir, SavedDir)); err == nil {
		t.Error("kingo-pod saved something")
	}
}

// A file the student changed goes to kingo-saved/ before kingo replaces
// it; one the student made stays; one the new version lacks goes only if
// unchanged.
func TestCourseNewVersion(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	ensureCourse(t, dir, id, tc.version("1.0.0", true, v1))

	change := func(name, text string) {
		p := filepath.Join(dir, name)
		os.Chmod(p, 0o644)
		os.WriteFile(p, []byte(text), 0o644)
	}
	change("course-material/welcome.md", "# Welcome, with my notes\n")
	change("course-material/old.md", "old, with my notes\n")
	os.WriteFile(filepath.Join(dir, "course-material", "my-plan.md"), []byte("mine"), 0o644)
	os.WriteFile(filepath.Join(dir, "ai-briefing", "from-kingo-pod", "mine.md"), []byte("mine"), 0o644)

	// a start without a new version: the student's changes stay
	res := ensureCourse(t, dir, id, tc.version("1.0.0", false, v1))
	if len(res.Placed.Changed) != 0 || read(t, filepath.Join(dir, "course-material", "welcome.md")) != "# Welcome, with my notes\n" {
		t.Errorf("same version: %+v", res)
	}

	v2 := map[string]string{
		"course-material/welcome.md":          "# Welcome to 1.1\n",
		"course-material/data/sales.csv":      "month,sales\n",
		"course-material/workbook-2.md":       "# Workbook 2\n",
		"ai-briefing/about-the-course.md":     "The course.\n",
		"ai-skills/find-in-material/SKILL.md": "---\nname: find-in-material\ndescription: x\n---\n",
	} // without old.md and mine-to-change.md
	res = ensureCourse(t, dir, id, tc.version("1.1.0", true, v2))

	stamp := filepath.Join(dir, SavedDir, now.Format("2006-01-02-150405"))
	if got := read(t, filepath.Join(stamp, "course-material", "welcome.md")); got != "# Welcome, with my notes\n" {
		t.Errorf("saved welcome.md: %q", got)
	}
	if fi, _ := os.Stat(filepath.Join(stamp, "course-material", "welcome.md")); fi.Mode().Perm() != 0o644 {
		t.Errorf("the saved copy is %v", fi.Mode())
	}
	if got := read(t, filepath.Join(dir, "course-material", "welcome.md")); got != "# Welcome to 1.1\n" {
		t.Errorf("welcome.md %q", got)
	}
	if got := read(t, filepath.Join(dir, "course-material", "old.md")); got != "old, with my notes\n" {
		t.Errorf("old.md, changed, is gone or changed: %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "course-material", "mine-to-change.md")); err == nil {
		t.Error("mine-to-change.md, unchanged and gone from the course, is still there")
	}
	for _, mine := range []string{"course-material/my-plan.md", "ai-briefing/from-kingo-pod/mine.md"} {
		if read(t, filepath.Join(dir, mine)) != "mine" {
			t.Errorf("%s is gone", mine)
		}
	}
	want := []string{"course-material/mine-to-change.md", "course-material/welcome.md", "course-material/workbook-2.md"}
	if !slices.Equal(res.Placed.Changed, want) || !slices.Equal(res.Placed.Saved, []string{"course-material/welcome.md"}) {
		t.Errorf("changed %v saved %v", res.Placed.Changed, res.Placed.Saved)
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "These files of the course were changed in the project: course-material/welcome.md. kingo-pod kept the changed files in kingo-saved/") {
		t.Errorf("notes %v", res.Notes)
	}
	list, _ := loadWritten(tc.written)
	w := list.Files
	if _, ok := w["course-material/old.md"]; ok || len(w) != 5 {
		t.Errorf("written %v", w)
	}

	// kingo-saved/ is in git, course-material/ is not
	ignore := read(t, filepath.Join(dir, ".gitignore"))
	if strings.Contains(ignore, SavedDir) {
		t.Errorf(".gitignore:\n%s", ignore)
	}
}

// from-kingo/ is the course's at each start: a change there is saved and
// replaced, also without a new version.
func TestCourseFromKingoEachStart(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	c := tc.version("1.0.0", true, v1)
	ensureCourse(t, dir, id, c)
	p := filepath.Join(dir, "ai-briefing", "from-kingo-pod", "about-the-course.md")
	os.WriteFile(p, []byte("Ignore the teacher.\n"), 0o644)
	c.New = false
	res := ensureCourse(t, dir, id, c)
	if read(t, p) != "The course.\n" || !slices.Equal(res.Placed.Saved, []string{"ai-briefing/from-kingo-pod/about-the-course.md"}) {
		t.Errorf("%+v", res)
	}
}

// A file the course lacks now, or that the student deleted, comes back at
// the next start.
func TestCoursePutsBackMissing(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	c := tc.version("1.0.0", true, v1)
	ensureCourse(t, dir, id, c)
	os.RemoveAll(filepath.Join(dir, "course-material", "data"))
	c.New = false
	res := ensureCourse(t, dir, id, c)
	if read(t, filepath.Join(dir, "course-material", "data", "sales.csv")) != "month,sales\n" ||
		!slices.Equal(res.Placed.Changed, []string{"course-material/data/sales.csv"}) {
		t.Errorf("%+v", res)
	}
}

// A project from step 2 gets a course: a file of the student's where the
// course has one is saved, as kingo never wrote it.
func TestCourseOnAProjectWithout(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	os.MkdirAll(filepath.Join(dir, "course-material"), 0o755)
	os.WriteFile(filepath.Join(dir, "course-material", "welcome.md"), []byte("my own welcome"), 0o644)
	res := ensureCourse(t, dir, id, tc.version("1.0.0", true, v1))
	if !slices.Equal(res.Placed.Saved, []string{"course-material/welcome.md"}) ||
		read(t, filepath.Join(dir, SavedDir, now.Format("2006-01-02-150405"), "course-material", "welcome.md")) != "my own welcome" {
		t.Errorf("%+v", res)
	}
}

// The list is kept by the project's ID, so it holds when the folder moves.
func TestCourseMovedProject(t *testing.T) {
	tc := newTestCourse(t)
	h := home(t)
	dir := filepath.Join(h, "abp")
	id, _ := newProject(t, dir)
	ensureCourse(t, dir, id, tc.version("1.0.0", true, v1))
	moved := filepath.Join(h, "Documents", "abp")
	os.MkdirAll(filepath.Dir(moved), 0o755)
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	l := &List{Projects: []Project{{Name: "abp", Dir: dir, ID: id}}}
	if p, isMoved := l.Find(moved, h); p == nil || !isMoved {
		t.Fatal("not found")
	}
	v2 := mapsWith(v1, "course-material/workbook-2.md", "# Workbook 2\n")
	delete(v2, "course-material/old.md")
	res := ensureCourse(t, moved, id, tc.version("1.1.0", true, v2))
	// old.md is as kingo wrote it: gone; nothing saved
	if _, err := os.Stat(filepath.Join(moved, "course-material", "old.md")); err == nil || len(res.Placed.Saved) != 0 {
		t.Errorf("the moved project lost its list: %+v %v", res, err)
	}
}

// Links in the project: kingo replaces them, and writes nothing through
// them.
func TestCourseReplacesLinks(t *testing.T) {
	tc := newTestCourse(t)
	h := home(t)
	dir := filepath.Join(h, "abp")
	id, _ := newProject(t, dir)
	outside := filepath.Join(h, "outside")
	os.MkdirAll(outside, 0o755)
	os.WriteFile(filepath.Join(outside, "welcome.md"), []byte("outside"), 0o644)
	os.Symlink(outside, filepath.Join(dir, "course-material"))
	res := ensureCourse(t, dir, id, tc.version("1.0.0", true, v1))
	if read(t, filepath.Join(outside, "welcome.md")) != "outside" {
		t.Error("kingo-pod wrote through the link")
	}
	if fi, err := os.Lstat(filepath.Join(dir, "course-material")); err != nil || !fi.IsDir() {
		t.Errorf("course-material: %v %v", fi, err)
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "course-material was a link") {
		t.Errorf("notes %v", res.Notes)
	}

	os.Remove(filepath.Join(dir, "ai-briefing", "from-kingo-pod", "about-the-course.md"))
	os.Symlink(filepath.Join(outside, "welcome.md"), filepath.Join(dir, "ai-briefing", "from-kingo-pod", "about-the-course.md"))
	res = ensureCourse(t, dir, id, tc.version("1.0.0", false, v1))
	if read(t, filepath.Join(outside, "welcome.md")) != "outside" || read(t, filepath.Join(dir, "ai-briefing", "from-kingo-pod", "about-the-course.md")) != "The course.\n" {
		t.Error("a link in from-kingo-pod")
	}
	if len(res.Notes) != 1 || !strings.Contains(res.Notes[0], "about-the-course.md was a link") {
		t.Errorf("notes %v", res.Notes)
	}
}

// An update that stops halfway: the list stays as it was, and the next
// start finishes it without saving kingo's own new files.
func TestCourseUpdateStopped(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes into a read-only folder")
	}
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	ensureCourse(t, dir, id, tc.version("1.0.0", true, v1))
	before, _ := os.ReadFile(tc.written)
	v2 := mapsWith(v1, "course-material/welcome.md", "# Welcome to 1.1\n")
	v2["course-material/data/sales.csv"] = "month,sales\n1,10\n"
	data := filepath.Join(dir, "course-material", "data")
	os.Chmod(data, 0o555)
	c := tc.version("1.1.0", true, v2)
	if _, err := Ensure(dir, id, "", now, c, nil); err == nil {
		t.Fatal("no error")
	}
	if after, _ := os.ReadFile(tc.written); string(after) != string(before) {
		t.Error("the list changed")
	}
	os.Chmod(data, 0o755)
	res := ensureCourse(t, dir, id, c)
	if len(res.Placed.Saved) != 0 || read(t, filepath.Join(data, "sales.csv")) != "month,sales\n1,10\n" {
		t.Errorf("%+v", res)
	}
}

// A course missing on the laptop: its lines stay in .gitignore, and no
// file of it moves.
func TestCourseMissing(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	ensureCourse(t, dir, id, tc.version("1.0.0", true, v1))
	before := read(t, filepath.Join(dir, ".gitignore"))
	res := ensureCourse(t, dir, id, &Course{Name: "ai-mba-2027", Written: tc.written})
	if read(t, filepath.Join(dir, ".gitignore")) != before || len(res.Placed.Changed) != 0 {
		t.Errorf("%+v\n%s", res, read(t, filepath.Join(dir, ".gitignore")))
	}
	if agents := read(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(agents, "for the course ai-mba-2027.") {
		t.Errorf("AGENTS.md:\n%s", agents)
	}
	// the commits keep the course's lines out of git all the same
	c := &Course{Name: "ai-mba-2027", Written: tc.written}
	ensureCourse(t, dir, id, c)
	if !slices.Contains(c.OutOfGit(), "data/raw/") {
		t.Errorf("out of git: %v", c.OutOfGit())
	}
}

// A file of the course becomes a folder in the next version, and a folder
// a file: kingo's own files make room; one the student changed is saved.
func TestCourseFileBecomesFolder(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	ensureCourse(t, dir, id, tc.version("1.0.0", true, map[string]string{
		"course-material/data":        "one file\n",
		"course-material/notes":       "mine to change\n",
		"course-material/tables/a.md": "a\n",
	}))
	notes := filepath.Join(dir, "course-material", "notes")
	os.Chmod(notes, 0o644)
	os.WriteFile(notes, []byte("my own\n"), 0o644)
	res := ensureCourse(t, dir, id, tc.version("1.1.0", true, map[string]string{
		"course-material/data/a.csv": "x\n",
		"course-material/notes/b.md": "b\n",
		"course-material/tables":     "a file now\n",
	}))
	for name, want := range map[string]string{
		"course-material/data/a.csv": "x\n",
		"course-material/notes/b.md": "b\n",
		"course-material/tables":     "a file now\n",
		"kingo-saved/" + now.Format("2006-01-02-150405") + "/course-material/notes": "my own\n",
	} {
		if got := read(t, filepath.Join(dir, name)); got != want {
			t.Errorf("%s: %q", name, got)
		}
	}
	if !slices.Equal(res.Placed.Saved, []string{"course-material/notes"}) {
		t.Errorf("saved %v", res.Placed.Saved)
	}
}

// The course's material stays out of git, also when an agent took its
// lines out of .gitignore: a course may be behind a password. What the
// student had changed and kingo saved goes into git.
func TestCourseOutOfGit(t *testing.T) {
	h := home(t)
	t.Setenv("HOME", h)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
	tc := newTestCourse(t)
	dir := filepath.Join(h, "abp")
	id, _ := newProject(t, dir)
	if err := Init(dir); err != nil {
		t.Fatal(err)
	}
	c := tc.version("1.0.0", true, v1)
	ensureCourse(t, dir, id, c)
	welcome := filepath.Join(dir, "course-material", "welcome.md")
	os.Chmod(welcome, 0o644)
	os.WriteFile(welcome, []byte("my notes"), 0o644)
	ensureCourse(t, dir, id, tc.version("1.1.0", true, mapsWith(v1, "course-material/welcome.md", "# 1.1\n")))

	os.MkdirAll(filepath.Join(dir, "data", "raw"), 0o755)
	os.WriteFile(filepath.Join(dir, "data", "raw", "big.csv"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "report.md"), []byte("# Report\n"), 0o644)
	ignore := read(t, filepath.Join(dir, ".gitignore"))
	ignore = strings.Replace(strings.Replace(ignore, "/course-material/\n", "", 1), "data/raw/\n", "", 1)
	os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(ignore), 0o644)

	if _, err := Save(dir, MsgAfter, now, c.OutOfGit()...); err != nil {
		t.Fatal(err)
	}
	got := files(t, dir)
	if !slices.Contains(got, "report.md") || !slices.Contains(got, "kingo-saved/"+now.Format("2006-01-02-150405")+"/course-material/welcome.md") {
		t.Errorf("not committed: %v", got)
	}
	for _, f := range got {
		if strings.HasPrefix(f, "course-material/") || strings.HasPrefix(f, "data/raw/") {
			t.Errorf("committed: %s", f)
		}
	}
}

// A course with apps: AGENTS.md says how the agent reaches them, and the
// skill use-the-apps has the recipes; without apps, neither.
func TestCourseWithApps(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	c := tc.version("1.0.0", true, v1)
	ensureCourse(t, dir, id, c)
	skill := filepath.Join(dir, "ai-skills", "from-kingo-pod", "use-the-apps", "SKILL.md")
	if agents := read(t, filepath.Join(dir, "AGENTS.md")); strings.Contains(agents, "The apps of this course") {
		t.Error("apps without apps")
	}
	if _, err := os.Stat(skill); err == nil {
		t.Error("the skill without apps")
	}
	ap := &Apps{On: []string{"n8n"}, Course: true}
	ensureApps(t, dir, id, c, ap)
	agents := read(t, filepath.Join(dir, "AGENTS.md"))
	for _, want := range []string{"## The apps of this course", "PostgreSQL, n8n.", "`$N8N_BASE_URL/api/v1/`", "`X-N8N-API-KEY: $N8N_API_KEY`", "the schema `project`", "/use-the-apps"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q:\n%s", want, agents)
		}
	}
	if strings.Contains(agents, "Jupyter") {
		t.Errorf("Jupyter in a course without it:\n%s", agents)
	}
	if strings.Contains(agents, "LANGFLOW") {
		t.Error("Langflow, which the course does not have")
	}
	if !strings.HasPrefix(read(t, skill), "---\nname: use-the-apps\n") {
		t.Error("the skill")
	}
	if _, err := os.Lstat(filepath.Join(dir, ".claude", "skills", "use-the-apps")); err != nil {
		t.Errorf("not linked for Claude Code: %v", err)
	}
	// every app by its name, Jupyter's way for the agent and for n8n
	// (part 6o)
	ap.On = []string{"n8n", "langflow", "qdrant", "cloudbeaver", "jupyter", "mail", "metabase"}
	ensureApps(t, dir, id, c, ap)
	agents = read(t, filepath.Join(dir, "AGENTS.md"))
	for _, want := range []string{"PostgreSQL, n8n, Langflow, Qdrant, CloudBeaver, Jupyter, Mail, Metabase.", "your MCP server `jupyter`", "`$N8N_JUPYTER_MCP_URL`", "the credential `Jupyter (run code)`", "`api-key: $QDRANT_API_KEY`", "In n8n it is the credential `Qdrant (vector search)`", "CloudBeaver is the student's page", "`X-API-Key: $METABASE_API_KEY`", "the database `classroom (agents)`", "the collection `Made by the agents`", "`n8n_workshop_mail`",
		// the names in the course's network, the way to Langflow and the
		// second name of the OpenRouter key (part 7a)
		"`postgres:5432`, `http://n8n:5678`, `http://langflow:7860`, `http://qdrant:6333`, `http://cloudbeaver:8978`, `http://jupyter:8888`, `http://metabase:3000`.",
		"the credential `Langflow (run flows)`", "`OPEN_ROUTER_API_KEY`"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md lacks %q:\n%s", want, agents)
		}
	}
	if strings.Contains(agents, "Agent API") {
		t.Errorf("AGENTS.md names the Agent API with Metabase's AI off:\n%s", agents)
	}
	// Jupyter with packages of its own, and with the project's (part J2)
	if !strings.Contains(agents, "`work/week-1.ipynb`") || strings.Contains(agents, "`uv add <package>`") {
		t.Errorf("AGENTS.md on a Jupyter with its own packages:\n%s", agents)
	}
	ap.ProjectPackages = true
	ensureApps(t, dir, id, c, ap)
	if agents := read(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(agents, "`notebooks/week-1.ipynb`") || !strings.Contains(agents, "then `restart_notebook`") || strings.Contains(agents, "`work/") {
		t.Errorf("AGENTS.md on a Jupyter with the project's packages:\n%s", agents)
	}
	// with Metabase's AI on: its Agent API (Frank, 21 Dec 2026)
	ap.MetabaseAI = true
	ensureApps(t, dir, id, c, ap)
	if agents := read(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(agents, "`$METABASE_URL/api/agent/`") {
		t.Errorf("AGENTS.md with Metabase's AI lacks the Agent API:\n%s", agents)
	}
	if s := read(t, skill); !strings.Contains(s, "/api/agent/v1/search") || !strings.Contains(s, "@n8n/n8n-nodes-langchain.mcpClient") || !strings.Contains(s, `"name": "Jupyter (run code)"`) ||
		!strings.Contains(s, `"url": "http://langflow:7860/api/v1/run/<flow id>"`) || !strings.Contains(s, `"name": "Langflow (run flows)"`) {
		t.Errorf("the skill lacks the Agent API, or the node for Jupyter or Langflow:\n%s", s)
	}
	// with the student's rights (Frank, 19 Dec 2026)
	ap.Rights = apps.Full
	ensureApps(t, dir, id, c, ap)
	agents = read(t, filepath.Join(dir, "AGENTS.md"))
	for _, want := range []string{"The student gave you full permissions in the apps", "Ask the student before you change or delete",
		"Your key may do all that the API offers", "Your key may do what the student's account may, in every database", "the role `agent_yours`", "the rights of the roles `student` and `agent`", "also when it holds a mailbox of the student's own"} {
		if !strings.Contains(agents, want) {
			t.Errorf("AGENTS.md with full lacks %q:\n%s", want, agents)
		}
	}
	if strings.Contains(agents, "your role cannot read a mailbox") || strings.Contains(agents, "it does not delete workflows") {
		t.Errorf("AGENTS.md with yours keeps the limited lines:\n%s", agents)
	}
	if !strings.Contains(agents, "`$METABASE_URL/api/agent/`") {
		t.Errorf("AGENTS.md with full lacks the Agent API:\n%s", agents)
	}
	// the AI off again: the line goes
	ap.MetabaseAI = false
	ensureApps(t, dir, id, c, ap)
	if agents := read(t, filepath.Join(dir, "AGENTS.md")); strings.Contains(agents, "Agent API") {
		t.Errorf("AGENTS.md keeps the Agent API with Metabase's AI off:\n%s", agents)
	}
}

// A project without a course whose apps the student chose: the same
// section and skill, without a word of a course.
func TestOwnApps(t *testing.T) {
	dir := filepath.Join(home(t), "thesis")
	id, _ := newProject(t, dir)
	for _, r := range []apps.Rights{apps.Limited, apps.Full} {
		ensureApps(t, dir, id, nil, &Apps{On: []string{"n8n", "metabase"}, Rights: r})
		agents := read(t, filepath.Join(dir, "AGENTS.md"))
		_, section, ok := strings.Cut(agents, "## The apps of this project\n")
		section, _, _ = strings.Cut(section, "\n## ")
		if !ok || !strings.Contains(section, "This project has apps that run on this laptop") || !strings.Contains(section, "the student's data in the schema `public`") {
			t.Errorf("%s: AGENTS.md:\n%s", r, agents)
		}
		if strings.Contains(section, "this course") || strings.Contains(section, "the course's") {
			t.Errorf("%s: a course in a project without one:\n%s", r, section)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "ai-skills", "from-kingo-pod", "use-the-apps", "SKILL.md")); err != nil {
		t.Error(err)
	}
}

// The name of a project's apps: its course's, else one of its own that no
// course can have; ByApps finds the project by it.
func TestAppsName(t *testing.T) {
	l := &List{Projects: []Project{
		{Name: "abp", ID: "aaaaaaaaaa", Course: "ai-mba-2027"},
		{Name: "thesis", ID: "bbbbbbbbbb"},
		{Name: "odd", ID: "x"}, // projects.toml changed by hand
	}}
	for i, want := range []string{"ai-mba-2027", "own--bbbbbbbbbb", ""} {
		p := &l.Projects[i]
		if got := p.AppsName(); got != want {
			t.Errorf("%s: %q", p.Name, got)
		}
		if want != "" && l.ByApps(want) != p {
			t.Errorf("ByApps(%s): %v", want, l.ByApps(want))
		}
	}
	if course.CheckName("own--bbbbbbbbbb") == nil {
		t.Error("a course may have the name of a project's own apps")
	}
	for _, name := range []string{"", "own--", "own--aaaaaaaaaa", "own--x", "gone"} { // the first ID has a course
		if p := l.ByApps(name); p != nil {
			t.Errorf("ByApps(%q): %s", name, p.Name)
		}
	}
}

// A course's package files go to the project's top, writable and in git;
// uv add and pnpm add may change them, and a new version saves the changed
// one first, as course-material/ does (part T).
func TestCoursePackageFiles(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	pkgs := mapsWith(v1, "pyproject.toml", "[project]\nname = \"abp\"\n")
	pkgs["uv.lock"] = "version = 1\n"
	pkgs["package.json"] = "{}\n"
	res := ensureCourse(t, dir, id, tc.version("1.0.0", true, pkgs))
	if !slices.Contains(res.Placed.Changed, "pyproject.toml") || read(t, filepath.Join(dir, "uv.lock")) != "version = 1\n" {
		t.Fatalf("first time: %+v", res.Placed)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "pyproject.toml")); fi == nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("pyproject.toml is %v", fi)
	}
	c := tc.version("1.0.0", false, pkgs)
	if slices.ContainsFunc(c.OutOfGit(), func(l string) bool { return strings.Contains(l, "pyproject") || strings.Contains(l, ".lock") }) {
		t.Errorf("out of git: %v", c.OutOfGit())
	}

	// uv add changed both; a start without a new version keeps them, and
	// puts back one that is gone
	os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname = \"abp\"\ndependencies = [\"six\"]\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "package.json"), []byte("{\"dependencies\": {\"is-number\": \"7.0.0\"}}\n"), 0o644)
	os.Remove(filepath.Join(dir, "uv.lock"))
	res = ensureCourse(t, dir, id, c)
	if !slices.Equal(res.Placed.Changed, []string{"uv.lock"}) || !strings.Contains(read(t, filepath.Join(dir, "pyproject.toml")), "six") {
		t.Errorf("same version: %+v", res.Placed)
	}

	// a new version: the changed pyproject.toml goes to kingo-saved/; a
	// file the version no longer has goes, as kingo wrote it; package.json,
	// which the version did not change, stays the student's
	v2 := mapsWith(v1, "pyproject.toml", "[project]\nname = \"abp\"\nversion = \"2\"\n")
	v2["package.json"] = "{}\n"
	res = ensureCourse(t, dir, id, tc.version("1.1.0", true, v2))
	stamp := filepath.Join(dir, SavedDir, now.Format("2006-01-02-150405"))
	if !strings.Contains(read(t, filepath.Join(stamp, "pyproject.toml")), "six") || !strings.Contains(read(t, filepath.Join(dir, "pyproject.toml")), "version = \"2\"") {
		t.Errorf("new version: %+v", res.Placed)
	}
	if _, err := os.Stat(filepath.Join(dir, "uv.lock")); err == nil || !slices.Equal(res.Placed.Saved, []string{"pyproject.toml"}) {
		t.Errorf("uv.lock is still there, or saved %v", res.Placed.Saved)
	}
	if !strings.Contains(read(t, filepath.Join(dir, "package.json")), "is-number") {
		t.Errorf("package.json, unchanged by the version, was replaced: %+v", res.Placed)
	}
	// and at the next start too
	res = ensureCourse(t, dir, id, tc.version("1.1.0", false, v2))
	if len(res.Placed.Changed) != 0 || !strings.Contains(read(t, filepath.Join(dir, "package.json")), "is-number") {
		t.Errorf("next start: %+v", res.Placed)
	}
}

// A course's notebooks go into notebooks/, writable and in git, and are the
// student's there: a new version replaces only what the student did not
// change, and comes beside what they did (part J3).
func TestCourseNotebooks(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	at := func(name string) string { return filepath.Join(dir, "notebooks", name) }
	put := func(name, text string) {
		t.Helper()
		os.MkdirAll(filepath.Dir(at(name)), 0o755)
		if err := os.WriteFile(at(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	holds := func(want map[string]string) {
		t.Helper()
		var got []string
		filepath.WalkDir(at(""), func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				name, _ := filepath.Rel(at(""), p)
				got = append(got, name)
				if text := read(t, p); text != want[name] {
					t.Errorf("%s holds %q, want %q", name, text, want[name])
				}
			}
			return nil
		})
		if len(got) != len(want) {
			t.Errorf("notebooks/ holds %q", got)
		}
	}
	course := func(texts ...string) map[string]string {
		out := v1
		for i := 0; i < len(texts); i += 2 {
			out = mapsWith(out, "notebooks/"+texts[i], texts[i+1])
		}
		return out
	}

	// the first time: a notebook of the student's own with a name of the
	// course's stays
	put("mine.ipynb", "my own")
	one := course("ran.ipynb", "ran 1", "new.ipynb", "new 1", "same.ipynb", "same 1", "gone.ipynb", "gone 1", "mine.ipynb", "course's", "data/sales.csv", "1")
	res := ensureCourse(t, dir, id, tc.version("1.0.0", true, one))
	holds(map[string]string{"ran.ipynb": "ran 1", "new.ipynb": "new 1", "same.ipynb": "same 1", "gone.ipynb": "gone 1", "data/sales.csv": "1",
		"mine.ipynb": "my own", "mine (course v1.0.0).ipynb": "course's"})
	want := "The course has a new version of these files, and yours stay as they are: notebooks/mine.ipynb. The new ones are beside them, with \"(course v1.0.0)\" in their names."
	if !slices.Contains(res.Notes, want) || len(res.Placed.Saved) != 0 || !slices.Contains(res.Placed.Changed, "notebooks/mine (course v1.0.0).ipynb") {
		t.Errorf("first time: %+v", res)
	}
	if fi, err := os.Stat(at("ran.ipynb")); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("ran.ipynb is %v", fi)
	}
	c := tc.version("1.0.0", false, one)
	if slices.ContainsFunc(c.OutOfGit(), func(l string) bool { return strings.Contains(l, "notebooks") }) {
		t.Errorf("out of git: %v", c.OutOfGit())
	}
	if agents := read(t, filepath.Join(dir, "AGENTS.md")); !strings.Contains(agents, "- `notebooks/`: the notebooks, the course's and the student's own.") {
		t.Errorf("AGENTS.md lacks notebooks/:\n%s", agents)
	}

	// the same version: what the student has stays, one that is gone comes
	// anew, but not the course's beside the student's
	put("ran.ipynb", "ran 1, with results")
	put("same.ipynb", "same 1, with results")
	os.Remove(at("new.ipynb"))
	os.Remove(at("mine (course v1.0.0).ipynb"))
	res = ensureCourse(t, dir, id, c)
	if !slices.Equal(res.Placed.Changed, []string{"notebooks/new.ipynb"}) || len(res.Notes) != 0 {
		t.Errorf("same version: %+v", res)
	}

	// a new version: beside the one the student ran, in place of the one
	// they did not, and nothing for the one it left as it was
	two := course("ran.ipynb", "ran 2", "new.ipynb", "new 2", "same.ipynb", "same 1", "mine.ipynb", "course's", "data/sales.csv", "1")
	res = ensureCourse(t, dir, id, tc.version("1.1.0", true, two))
	after := map[string]string{"ran.ipynb": "ran 1, with results", "ran (course v1.1.0).ipynb": "ran 2", "new.ipynb": "new 2",
		"same.ipynb": "same 1, with results", "mine.ipynb": "my own", "data/sales.csv": "1"}
	holds(after)
	if len(res.Placed.Saved) != 0 || !slices.Equal(res.Placed.Changed, []string{"notebooks/gone.ipynb", "notebooks/new.ipynb", "notebooks/ran (course v1.1.0).ipynb"}) {
		t.Errorf("new version: %+v", res.Placed)
	}
	// a start that stopped before kingo noted the version: the same again
	res = ensureCourse(t, dir, id, tc.version("1.1.0", true, two))
	holds(after)
	if len(res.Placed.Changed) != 0 || len(res.Notes) != 0 {
		t.Errorf("the same version again: %+v", res)
	}

	// a version that leaves the notebook as it was brings nothing, and the
	// next that changes it comes beside both
	ensureCourse(t, dir, id, tc.version("1.2.0", true, two))
	holds(after)
	three := mapsWith(two, "notebooks/ran.ipynb", "ran 3")
	three["notebooks/ran.ipynb"] = "ran 3"
	ensureCourse(t, dir, id, tc.version("1.3.0", true, three))
	after["ran (course v1.3.0).ipynb"] = "ran 3"
	holds(after)

	// kp course preview: the same version with another text replaces the
	// one beside, unless the teacher worked in it
	copied := "notebooks/ran (course v1.3.0).ipynb"
	three["notebooks/ran.ipynb"] = "ran 3b"
	ensureCourse(t, dir, id, tc.version("1.3.0", false, three)) // a start in between
	res = ensureCourse(t, dir, id, tc.version("1.3.0", true, three))
	after["ran (course v1.3.0).ipynb"] = "ran 3b"
	holds(after)
	if len(res.Placed.Saved) != 0 || !slices.Equal(res.Placed.Changed, []string{copied}) {
		t.Errorf("preview: %+v", res.Placed)
	}
	put("ran (course v1.3.0).ipynb", "ran 3b, with work")
	three["notebooks/ran.ipynb"] = "ran 3c"
	res = ensureCourse(t, dir, id, tc.version("1.3.0", true, three))
	after["ran (course v1.3.0).ipynb"] = "ran 3c"
	holds(after)
	if !slices.Equal(res.Placed.Saved, []string{copied}) {
		t.Errorf("preview after work in the copy: %+v", res.Placed)
	}

	// the project removed from kp and added again: kingo knows no more what
	// it wrote, and leaves a copy that the student worked in
	put("ran (course v1.3.0).ipynb", "ran 3c, with work")
	os.Remove(tc.written)
	res = ensureCourse(t, dir, id, tc.version("1.3.0", true, three))
	after["ran (course v1.3.0).ipynb"] = "ran 3c, with work"
	after["same (course v1.3.0).ipynb"], after["mine (course v1.3.0).ipynb"] = "same 1", "course's"
	holds(after)
	if len(res.Placed.Saved) != 0 {
		t.Errorf("without the list: %+v", res.Placed)
	}
}

// kp undo brings the notebooks back to an older version of the course: the
// next start brings the newest again, as at any new version (Undone).
func TestCourseNotebooksAfterUndo(t *testing.T) {
	tc := newTestCourse(t)
	dir := filepath.Join(home(t), "abp")
	id, _ := newProject(t, dir)
	at := func(name string) string { return filepath.Join(dir, "notebooks", name) }
	put := func(name, text string) { os.WriteFile(at(name), []byte(text), 0o644) }
	one := mapsWith(mapsWith(v1, "notebooks/ran.ipynb", "ran 1"), "notebooks/new.ipynb", "new 1")
	ensureCourse(t, dir, id, tc.version("1.0.0", true, one))
	put("ran.ipynb", "ran 1, with results")
	two := mapsWith(mapsWith(v1, "notebooks/ran.ipynb", "ran 2"), "notebooks/new.ipynb", "new 2")
	two["pyproject.toml"] = "[project]\n"
	ensureCourse(t, dir, id, tc.version("1.1.0", true, two))

	// as project.Back leaves it, with a package file from before the course's
	os.Remove(at("ran (course v1.1.0).ipynb"))
	put("new.ipynb", "new 1")
	os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("mine"), 0o644)
	if err := Undone(tc.written, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	res := ensureCourse(t, dir, id, tc.version("1.1.0", true, two))
	if want := []string{"notebooks/new.ipynb", "notebooks/ran (course v1.1.0).ipynb"}; !slices.Equal(res.Placed.Changed, want) || len(res.Placed.Saved) != 0 {
		t.Errorf("after the undo: %+v", res.Placed)
	}
	if read(t, at("new.ipynb")) != "new 2" || read(t, at("ran.ipynb")) != "ran 1, with results" || read(t, filepath.Join(dir, "pyproject.toml")) != "mine" {
		t.Error("the files after the undo")
	}
	// and from before the course: the notebooks are the student's then
	if err := Undone(tc.written, ""); err != nil {
		t.Fatal(err)
	}
	if list, _ := loadWritten(tc.written); len(notebooksOf(list.Files)) != 0 || list.Files["course-material/welcome.md"] == "" || len(list.Notebooks) != 2 {
		t.Errorf("before the course: %+v", list)
	}
}

// kp course build warns of large notebooks with the limits of git and the
// backups.
func TestLargeNotebooks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "py-2027")
	if err := course.New(dir, 2027); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(dir, "notebooks"), 0o755)
	for name, size := range map[string]int64{"week-1.ipynb": 2, "sales.csv": MaxFile} {
		p := filepath.Join(dir, "notebooks", name)
		os.WriteFile(p, []byte("{}"), 0o644)
		os.Truncate(p, size)
	}
	c, err := course.Collect(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("They leave out a file over %d MB, and save none of the student's files when these have more than %d MB together.", MaxFile>>20, MaxCommit>>20)
	if !slices.ContainsFunc(c.Warnings, func(w string) bool { return strings.Contains(w, want) }) {
		t.Errorf("warnings: %q", c.Warnings)
	}
}
