package project

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
)

// Course is what Ensure brings from a course into the project (plan of
// step 3, "Projekt mit Kurs"): its ai-briefing/ and ai-skills/ into the
// from-kingo/ folders, at each start; its course-material/ and notebooks/
// into the project's, and its package files (course.PackageFiles, part T)
// to the project's top, whole at a new version, else only what is missing.
type Course struct {
	Name, Title, Version string
	// Dir is the course, unpacked (course.Installed). "" if it is missing
	// on this laptop: then Ensure keeps the course's lines in .gitignore
	// and AGENTS.md, and places no file.
	Dir   string
	Lines []string // the course's lines for .gitignore
	// Programs are what the course needs on the laptop ([programs]), a
	// line of AGENTS.md each: "`ffmpeg`: cut the videos of week 5".
	Programs []string
	// New is a version this project has not had yet.
	New bool
	// Written is the list of what kingo wrote into the project from the
	// course, with each file's SHA-256 (places.Written): outside the
	// project, so that no agent can make kingo delete a student's file.
	Written string
}

// Apps are the project's apps, as Ensure tells the agent of them in
// AGENTS.md.
type Apps struct {
	On     []string    // besides PostgreSQL: "n8n", "langflow"
	Course bool        // the course brings them; else the student chose them
	Rights apps.Rights // what the agents may do there ("" is limited)
	// MetabaseAI: Metabase's AI is on (the course's [apps] metabase-ai, or
	// the student's kp projects metabase-ai), and with it Metabase's Agent
	// API, which AGENTS.md then names (Frank, 21 Dec 2026).
	MetabaseAI bool
	// ProjectPackages: Jupyter's notebooks have the packages of the
	// project (apps.ProjectPackages), which AGENTS.md then explains.
	ProjectPackages bool
}

// OutOfGit are the lines a commit keeps out of git for the course c,
// as kingo's block in .gitignore does: also when an agent took them out
// of .gitignore. None without a course.
func (c *Course) OutOfGit() []string {
	if c == nil {
		return nil
	}
	return append(slices.Clone(c.Lines), materialLine)
}

// materialLine keeps course-material/ out of git: only the folder at the
// top of the project, with the / in front. "course-material/" would keep
// out kingo-saved/<date-time>/course-material/ too, the student's saved
// changes, which must go into git.
const materialLine = "/course-material/"

// notebooks reports whether the course brought notebooks, as the list says.
func (c *Course) notebooks() bool {
	if c == nil {
		return false
	}
	books, _ := Notebooks(c.Written)
	return len(books) > 0
}

// title is how AGENTS.md names the course.
func (c *Course) title() string {
	if c.Title == "" {
		return c.Name
	}
	return fmt.Sprintf("%q (%s)", c.Title, c.Name)
}

// Placed is what came from the course in one Ensure.
type Placed struct {
	Changed []string // files new, changed or gone, by their path in the project
	Saved   []string // files the student had changed, now in kingo-saved/<date-time>
}

// SavedDir holds the files kingo replaced with a course's version after
// the student changed them. It is in git, so nothing is lost.
const SavedDir = "kingo-saved"

type writtenList struct {
	Course  string            `toml:"course"`
	Version string            `toml:"version"`
	Files   map[string]string `toml:"files"`
	// Lines are the course's lines for .gitignore: kingo's commits keep
	// them out of git also while the course is missing on this laptop
	// (code review of step 3).
	Lines []string `toml:"lines,omitempty"`
}

const writtenHeader = `# The files kingo-pod wrote into the project from its course, with their
# SHA-256. kingo-pod writes this list; a file that differs, the student changed.

`

// loadWritten reads the list; a missing or damaged one is empty, and then
// kingo saves each file it would replace, as if the student had changed it.
func loadWritten(file string) (writtenList, error) {
	empty := writtenList{Files: map[string]string{}}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return writtenList{}, err
	}
	var w writtenList
	if toml.Unmarshal(data, &w) != nil || w.Files == nil {
		return empty, nil
	}
	return w, nil
}

// save writes the list to file, if it differs from the one there.
func (w writtenList) save(file string) error {
	body, err := toml.Marshal(w)
	if err != nil {
		return err
	}
	data := append([]byte(writtenHeader), body...)
	return fsx.WriteChanged(file, data, 0o600, 0o700)
}

// Notebooks are the files of notebooks/ in the list in file, with their
// SHA-256: a backup keeps them, for Undone.
func Notebooks(file string) (map[string]string, error) {
	list, err := loadWritten(file)
	maps.DeleteFunc(list.Files, func(p, _ string) bool { return !areaOf(p).beside })
	return list.Files, err
}

// Undone sets the list in file back to the version v of the course ("" for
// none) with its notebooks, after kp undo brought the project's files back
// to it: git holds the course's notebooks, so they went back too, and the
// copies beside the student's went. With v as the project's version, the
// next start puts the newest in as at any new version (code review of part
// J3). The other files need nothing: course-material/ and the
// from-kingo-pod/ folders stayed as they were, and the package files are
// the student's once they came.
func Undone(file, v string, notebooks map[string]string) error {
	list, err := loadWritten(file)
	if err != nil {
		return err
	}
	maps.DeleteFunc(list.Files, func(p, _ string) bool { return areaOf(p).beside })
	maps.Copy(list.Files, notebooks)
	list.Version = v
	return list.save(file)
}

// area is how kingo keeps the files of one folder of the course in the
// project.
type area struct {
	at   string // the folder there, "." for the project's top
	perm fs.FileMode
	// students: a file there stays until a new version. Else kingo puts
	// its own back at each start.
	students bool
	// changes: what the student changed there stays while a new version
	// leaves the file as it was.
	changes bool
	// beside: a new version comes beside what the student changed, not in
	// its place.
	beside bool
}

// areas are the areas by the first folder of a path, which is the same in
// the course and in the project; "." is for course.PackageFiles.
var areas = map[string]area{
	".":                    {at: ".", perm: 0o644, students: true, changes: true}, // uv add and pnpm add write there
	"ai-briefing":          {at: "ai-briefing/from-kingo-pod", perm: 0o644},
	"ai-skills":            {at: "ai-skills/from-kingo-pod", perm: 0o644},
	"course-material":      {at: "course-material", perm: 0o444, students: true}, // it belongs to the course: copy it to change it
	course.NotebooksFolder: {at: course.NotebooksFolder, perm: 0o644, students: true, changes: true, beside: true},
}

// areaOf is the area of the file p; its at is "" for a folder that is
// none.
func areaOf(p string) area {
	top, _, ok := strings.Cut(p, "/")
	if !ok {
		top = "."
	}
	return areas[top]
}

// projectPath is where a file of the course goes in the project.
func projectPath(name string) (string, bool) {
	_, rest, ok := strings.Cut(name, "/")
	if !ok {
		return name, slices.Contains(course.PackageFiles, name)
	}
	at := areaOf(name).at
	return path.Join(at, rest), at != ""
}

// beside is the path of the course's version v of the file p, beside the
// student's own: "notebooks/lesson-3 (course v1.1.0).ipynb".
func beside(p, v string) string {
	ext := path.Ext(p)
	return strings.TrimSuffix(p, ext) + " (course v" + v + ")" + ext
}

// savedDir is the folder in kingo-saved/ for what kingo moves aside at now.
func savedDir(now time.Time) string { return path.Join(SavedDir, now.Format("2006-01-02-150405")) }

// moveToSaved moves the project's file p into the folder saved (savedDir),
// which is in git, as a copy to change.
func moveToSaved(root *os.Root, saved, p string) (notes []string, err error) {
	notes, err = realDir(root, path.Join(saved, path.Dir(p)))
	if err != nil {
		return notes, err
	}
	if err := root.Rename(p, path.Join(saved, p)); err != nil {
		return notes, err
	}
	if fi, err := root.Lstat(path.Join(saved, p)); err == nil && fi.Mode().IsRegular() {
		root.Chmod(path.Join(saved, p), 0o644)
	}
	return notes, nil
}

// placeCourse writes the course's files into the project. A file that the
// student changed since kingo wrote it, or that kingo never wrote, goes to
// kingo-saved/ first; one in notebooks/ stays, and the course's comes
// beside it. A file the new version no longer has goes only if it is as
// kingo wrote it. The list follows only when all went well, so that the
// next start finishes what this one did not.
func placeCourse(root *os.Root, c *Course, now time.Time) (out Placed, notes []string, err error) {
	list, err := loadWritten(c.Written)
	if err != nil {
		return out, nil, err
	}
	had := list.Files
	src, err := os.OpenRoot(c.Dir)
	if err != nil {
		return out, nil, err
	}
	defer src.Close()
	want := map[string]string{} // project path → course path
	err = fs.WalkDir(src.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if pp, ok := projectPath(p); ok && d.Type().IsRegular() {
			want[pp] = p
		}
		return nil
	})
	if err != nil {
		return out, nil, err
	}

	saved := savedDir(now)
	save := func(p string) error {
		ns, err := moveToSaved(root, saved, p)
		notes = append(notes, ns...)
		if err == nil {
			out.Saved = append(out.Saved, p)
		}
		return err
	}
	// what the course no longer has: gone, if the student did not change
	// it; first, so that a file kingo wrote makes room for a folder
	for _, p := range slices.Sorted(maps.Keys(had)) {
		if _, ok := want[p]; ok {
			continue
		}
		fi, err := root.Lstat(p)
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		if cur, _, err := fsx.HashIn(root, p); err != nil || cur != had[p] {
			continue // changed: the student's now
		}
		if err := root.Remove(p); err != nil {
			return out, notes, err
		}
		for d, top := path.Dir(p), areaOf(p).at; strings.HasPrefix(d, top+"/"); d = path.Dir(d) {
			if root.Remove(d) != nil { // not empty
				break
			}
		}
		out.Changed = append(out.Changed, p)
	}

	next := map[string]string{}
	real := map[string]bool{}
	var kept []string // the student's, with the course's beside them
	for _, p := range slices.Sorted(maps.Keys(want)) {
		a := areaOf(p)
		to := p // where the course's goes
		if d := path.Dir(p); !real[d] {
			// a file where the course now has a folder: not kingo's
			// (kingo's went above), so the student's, saved
			for q := d; q != "."; q = path.Dir(q) {
				if fi, err := root.Lstat(q); err == nil && fi.Mode().IsRegular() {
					if err := save(q); err != nil {
						return out, notes, err
					}
				}
			}
			ns, err := realDir(root, d)
			notes = append(notes, ns...)
			if err != nil {
				return out, notes, err
			}
			real[d] = true
		}
		fi, err := root.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return out, notes, err
		case fi.Mode()&fs.ModeSymlink != 0:
			if err := root.Remove(p); err != nil {
				return out, notes, err
			}
			notes = append(notes, linkNote(p))
		case !fi.Mode().IsRegular(): // a folder where the course has a file
			if err := save(p); err != nil {
				return out, notes, err
			}
		case a.students && !c.New: // not a new version: the student's file stays
			if sum, ok := had[p]; ok {
				next[p] = sum
			}
			continue
		default:
			cur, _, err := fsx.HashIn(root, p)
			if err != nil {
				return out, notes, err
			}
			if !c.New && cur == had[p] { // as kingo wrote it, from this version
				next[p] = cur
				if fi.Mode().Perm() != a.perm {
					root.Chmod(p, a.perm)
				}
				continue
			}
			sum, _, err := fsx.HashIn(src, want[p])
			if err != nil {
				return out, notes, err
			}
			if cur == sum {
				next[p] = sum
				if fi.Mode().Perm() != a.perm {
					root.Chmod(p, a.perm)
				}
				continue
			}
			if a.changes && sum == had[p] { // code review of part T
				next[p] = sum
				continue
			}
			switch {
			case cur == had[p]: // as kingo wrote it
			case a.beside:
				// next[p] is the course's newest that the student has, here
				// beside it: a version that leaves it as it is brings nothing
				to = beside(p, c.Version)
				there, _, err := fsx.HashIn(root, to)
				switch {
				case errors.Is(err, fs.ErrNotExist):
				case there == sum || list.Version != c.Version:
					// it came before, and may be the student's by now
					next[p] = sum
					continue
				case there != had[p]: // kp course preview, after work in the last one
					if err := save(to); err != nil {
						return out, notes, err
					}
				}
				kept = append(kept, p)
			default:
				if err := save(p); err != nil {
					return out, notes, err
				}
			}
		}
		if next[p], err = fsx.CopyIn(src, want[p], root, to, a.perm, 0o755); err != nil {
			return out, notes, err
		}
		out.Changed = append(out.Changed, to)
	}

	slices.Sort(out.Changed)

	if err := (writtenList{Course: c.Name, Version: c.Version, Files: next, Lines: c.Lines}).save(c.Written); err != nil {
		return out, notes, err
	}
	if len(out.Saved) > 0 {
		notes = append(notes, fmt.Sprintf("These files of the course were changed in the project: %s. kingo-pod kept the changed files in %s/ and put the course's versions in their place.",
			atMost5(out.Saved), saved))
	}
	if len(kept) > 0 {
		notes = append(notes, fmt.Sprintf("The course has a new version of these files, and yours stay as they are: %s. The new ones are beside them, with \"(course v%s)\" in their names.",
			atMost5(kept), c.Version))
	}
	return out, notes, nil
}

// atMost5 lists files for a note.
func atMost5(files []string) string {
	list := files
	if len(list) > 5 {
		list = append(slices.Clone(list[:5]), fmt.Sprintf("and %d more", len(files)-5))
	}
	return strings.Join(list, ", ")
}

// writtenLines are the course's lines for .gitignore that kingo wrote
// last, from the list in file.
func writtenLines(file string) []string {
	w, _ := loadWritten(file)
	return w.Lines
}
