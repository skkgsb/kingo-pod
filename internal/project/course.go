package project

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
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
// from-kingo/ folders, at each start; its course-material/ into the
// project's, its notebooks/ into the project's, and its package files
// (course.PackageFiles, part T) to the project's top, whole at a new
// version, else only what is missing.
type Course struct {
	Name, Title, Version string
	// Dir is the course, unpacked (course.Installed). "" if it is missing
	// on this laptop: then Ensure keeps the course's lines in .gitignore
	// and AGENTS.md, and places no file.
	Dir   string
	Lines []string // the course's lines for .gitignore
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

// notebooks reports whether the course brings notebooks.
func (c *Course) notebooks() bool {
	if c == nil || c.Dir == "" {
		return false
	}
	fi, err := os.Stat(filepath.Join(c.Dir, course.NotebooksFolder))
	return err == nil && fi.IsDir()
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
	// Beside are the copies of notebooks that this version put beside the
	// student's (beside), with their SHA-256: kp course preview, which puts
	// the same version in again, replaces one that nobody changed.
	Beside map[string]string `toml:"beside,omitempty"`
	// Notebooks are the files of notebooks/ in Files at each version the
	// project had, for kp undo (Undone).
	Notebooks map[string]map[string]string `toml:"notebooks,omitempty"`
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

// save writes the list to file.
func (w writtenList) save(file string) error {
	body, err := toml.Marshal(w)
	if err != nil {
		return err
	}
	return fsx.WriteFile(file, append([]byte(writtenHeader), body...), 0o600, 0o700)
}

// notebooksOf are the files of notebooks/ in files.
func notebooksOf(files map[string]string) map[string]string {
	out := maps.Clone(files)
	maps.DeleteFunc(out, func(p, _ string) bool { return area(p) != course.NotebooksFolder })
	return out
}

// Undone sets the list in file back to the version v of the course ("" for
// none), as far as notebooks/ goes, after kp undo brought the project's
// files back to it: git holds the course's notebooks, so they went back
// too, and the copies beside the student's went. With v as the project's
// version, the next start then puts the newest in as at any new version
// (code review of part J3). The other files need nothing: course-material/
// and the from-kingo-pod/ folders stayed as they were, and the package
// files are the student's once they came.
func Undone(file, v string) error {
	list, err := loadWritten(file)
	if err != nil {
		return err
	}
	for p := range notebooksOf(list.Files) {
		delete(list.Files, p)
	}
	maps.Copy(list.Files, list.Notebooks[v])
	list.Version = v
	return list.save(file)
}

// inPlace reports whether the course's folder top is the project's folder
// of the same name.
func inPlace(top string) bool { return top == "course-material" || top == course.NotebooksFolder }

// projectPath is where a file of the course goes in the project.
func projectPath(name string) (string, bool) {
	top, rest, ok := strings.Cut(name, "/")
	switch {
	case !ok:
		return name, slices.Contains(course.PackageFiles, name)
	case top == "ai-briefing" || top == "ai-skills":
		return top + "/from-kingo-pod/" + rest, true
	case inPlace(top):
		return name, true
	}
	return "", false
}

// area is the folder of the project that a course file p lies in: "."
// for a package file.
func area(p string) string {
	top, _, ok := strings.Cut(p, "/")
	switch {
	case !ok:
		return "."
	case inPlace(top):
		return top
	}
	return top + "/from-kingo-pod"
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
		for d, top := path.Dir(p), area(p); strings.HasPrefix(d, top+"/"); d = path.Dir(d) {
			if root.Remove(d) != nil { // not empty
				break
			}
		}
		out.Changed = append(out.Changed, p)
	}

	next := map[string]string{}
	real := map[string]bool{}
	var kept []string // the student's in notebooks/, with the course's beside it
	copies := map[string]string{}
	if list.Version == c.Version {
		maps.Copy(copies, list.Beside)
	}
	for _, p := range slices.Sorted(maps.Keys(want)) {
		a := area(p)
		material := a == "course-material"
		// a package file and a notebook: the student's, as
		// course-material/ is, and writable, for uv add and pnpm add, and
		// for Jupyter
		notebook := a == course.NotebooksFolder
		writable := a == "." || notebook
		students := material || writable
		perm := fs.FileMode(0o644)
		if material {
			perm = 0o444 // it belongs to the course: copy it to change it
		}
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
		case students && !c.New: // not a new version: the student's file stays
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
				if fi.Mode().Perm() != perm {
					root.Chmod(p, perm)
				}
				continue
			}
			sum, _, err := fsx.HashIn(src, want[p])
			if err != nil {
				return out, notes, err
			}
			if cur == sum {
				next[p] = sum
				if fi.Mode().Perm() != perm {
					root.Chmod(p, perm)
				}
				continue
			}
			if writable && sum == had[p] {
				// a file the new version did not change: the student's uv
				// add or pnpm add stays (code review of part T)
				next[p] = sum
				continue
			}
			if had[p] != cur && notebook {
				// next[p] is the course's newest that the student has, here
				// beside it: a version that leaves it as it is brings nothing
				next[p] = sum
				b := beside(p, c.Version)
				if _, err := root.Lstat(b); err == nil {
					there, _, _ := fsx.HashIn(root, b)
					was, known := copies[b]
					switch {
					case there == sum || !known:
						// it came before, and may be the student's by now
						continue
					case there != was: // kp course preview, with another text
						if err := save(b); err != nil {
							return out, notes, err
						}
					}
				}
				if copies[b], err = fsx.CopyIn(src, want[p], root, b, perm, 0o755); err != nil {
					return out, notes, err
				}
				kept = append(kept, p)
				out.Changed = append(out.Changed, b)
				continue
			}
			if had[p] != cur {
				if err := save(p); err != nil {
					return out, notes, err
				}
			}
		}
		sum, err := fsx.CopyIn(src, want[p], root, p, perm, 0o755)
		if err != nil {
			return out, notes, err
		}
		next[p] = sum
		out.Changed = append(out.Changed, p)
	}

	slices.Sort(out.Changed)

	books := notebooksOf(next)
	if !maps.Equal(had, next) || !slices.Equal(list.Lines, c.Lines) || !maps.Equal(list.Beside, copies) || !maps.Equal(list.Notebooks[c.Version], books) {
		now := writtenList{Course: c.Name, Version: c.Version, Files: next, Lines: c.Lines, Beside: copies, Notebooks: maps.Clone(list.Notebooks)}
		if len(books) > 0 {
			if now.Notebooks == nil {
				now.Notebooks = map[string]map[string]string{}
			}
			now.Notebooks[c.Version] = books
		} else {
			delete(now.Notebooks, c.Version)
		}
		if err := now.save(c.Written); err != nil {
			return out, notes, err
		}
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
