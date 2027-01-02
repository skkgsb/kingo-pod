package project

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/skkgsb/kingo-pod/v2/docs"
	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/block"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/tools"
)

// The folders of a project (Skizze, "Projekt-Ordner"). Who writes decides
// about git: the team's in git, kingo's and the AI's not (Runde 13, V5).
var folders = []string{
	"ai-briefing/from-kingo-pod", // what kingo brings for the AI to read
	"ai-briefing/team",           // what the team writes for it
	"ai-skills/from-kingo-pod",
	"ai-skills/team",
	"ai-memory",            // what the AI keeps (Claude Code's autoMemoryDirectory)
	"ai-sessions/claude",   // the conversations, Claude Code's (linked from its config)
	"ai-sessions/opencode", // and OpenCode's (OPENCODE_DB)
}

// NotesFile is where an agent leaves notes for the next session (Runde 9, V6).
const NotesFile = "ai-memory/notes-for-next-session.md"

const headerStart = "<!-- kingo-pod project "

// Header is the first line of AGENTS.md (decided with the plan of step 2).
func Header(id string) string {
	return headerStart + id + "; kingo-pod writes this file, put your own text in ai-briefing/team/ -->"
}

// ReadID is the project ID in the first line of dir/AGENTS.md, or "". An
// AGENTS.md that is a link has none.
func ReadID(dir string) string {
	f, err := os.OpenFile(filepath.Join(dir, "AGENTS.md"), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return ""
	}
	defer f.Close()
	// an agent can write it: no pipe to wait for, and no line without an end
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return ""
	}
	line, _ := bufio.NewReader(io.LimitReader(f, 1<<10)).ReadString('\n')
	rest, ok := strings.CutPrefix(line, headerStart)
	if !ok {
		return ""
	}
	id, _, _ := strings.Cut(rest, ";")
	if !ValidID(id) {
		return ""
	}
	return id
}

// Result is what Ensure did.
type Result struct {
	Sum    string   // the SHA-256 of the AGENTS.md kingo wrote
	Notes  []string // what the student should know
	Placed Placed   // what came from the course
}

// Ensure puts kingo's files into a project folder: when it becomes a
// project, and again at each start of an agent, so that new briefing files
// and skills are found; with a course c, the course's files too, and with
// apps ap (nil: none), how the agent reaches them. lastSum is the SHA-256
// of the AGENTS.md kingo wrote last.
//
// kingo runs outside the sandbox, the agent inside, with the project open
// to it. So Ensure reads and writes through os.Root: no path and no link
// leads out of the project. And kingo's own files and folders are never
// links; Ensure replaces one it finds. Before, an agent could make AGENTS.md
// a link to kingo's keys file, and kingo copied the keys into
// ai-briefing/team/, where the agent reads (plan of step 3, part 0).
func Ensure(dir, id, lastSum string, now time.Time, c *Course, ap *Apps) (res Result, err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return res, err
	}
	defer root.Close()
	note := func(n ...string) {
		for _, x := range n {
			if x != "" {
				res.Notes = append(res.Notes, x)
			}
		}
	}
	for _, f := range slices.Concat(folders, []string{skillsDir}) {
		n, err := realDir(root, f)
		note(n...)
		if err != nil {
			return res, err
		}
	}
	write := map[string]string{
		filepath.Join(notesSkillDir, "SKILL.md"):                           notesSkill,
		filepath.Join(helpSkillDir, "SKILL.md"):                            helpSkill,
		filepath.Join(helpSkillDir, helpGuide):                             docs.StudentGuide,
		filepath.Join("ai-briefing", "from-kingo-pod", "look-at-pages.md"): tools.Briefing,
		filepath.Join("ai-briefing", "from-kingo-pod", "uv-and-pnpm.md"):   tools.PackagesBriefing,
	}
	if ap != nil {
		write[filepath.Join(appsSkillDir, "SKILL.md")] = appsSkill
	}
	for _, name := range slices.Sorted(maps.Keys(write)) {
		n, err := realDir(root, filepath.Dir(name)) // a skill's folder too is never a link
		note(n...)
		if err != nil {
			return res, err
		}
		if err := writeIfChanged(root, name, write[name]); err != nil {
			return res, err
		}
	}
	if _, err := root.Lstat(NotesFile); errors.Is(err, fs.ErrNotExist) {
		// what an agent does with a missing file the docs do not say (Runde 9)
		if err := fsx.WriteFileIn(root, NotesFile, []byte("No notes yet.\n"), 0o644, 0o755); err != nil {
			return res, err
		}
	}
	if c != nil && c.Dir == "" && len(c.Lines) == 0 {
		c.Lines = writtenLines(c.Written) // for the commits: OutOfGit
	}
	if c != nil && c.Dir != "" {
		placed, n, err := placeCourse(root, c, now)
		note(n...)
		if err != nil {
			return res, err
		}
		res.Placed = placed
	}
	n, err := writeGitignore(root, c)
	note(n)
	if err != nil {
		return res, err
	}
	res.Sum, n, err = writeAgentsMD(root, id, lastSum, now, c, ap)
	note(n)
	if err != nil {
		return res, err
	}
	return res, linkSkills(root)
}

var (
	skillsDir     = filepath.Join(".claude", "skills") // where kingo links the skills for Claude Code
	notesSkillDir = filepath.Join("ai-skills", "from-kingo-pod", "write-notes-for-next-session")
	appsSkillDir  = filepath.Join("ai-skills", "from-kingo-pod", "use-the-apps")
	helpSkillDir  = filepath.Join("ai-skills", "from-kingo-pod", "kingo-pod-help")
)

// realDir is fsx.RealDir, with a note for each link it replaced.
func realDir(root *os.Root, name string) (notes []string, err error) {
	links, err := fsx.RealDir(root, name, 0o755)
	for _, l := range links {
		notes = append(notes, fsx.LinkNote(l))
	}
	return notes, err
}

// errLink: a file kingo writes is a link.
var errLink = errors.New("it is a link")

// errNotFile: a file kingo reads is a folder, a pipe or another thing that
// is no file; a pipe would keep kingo waiting.
var errNotFile = errors.New("it is not a file")

// readOwn reads one of kingo's files in the project (ReadOwn).
func readOwn(root *os.Root, name string) ([]byte, error) { return ReadOwn(root, name, -1) }

// ReadOwn reads a file of the project, never through a link (errLink): an
// agent may have put the link there, so that kingo, outside the sandbox,
// reads for it what lies elsewhere. It reads at most max bytes; all of the
// file when max is negative.
func ReadOwn(root *os.Root, name string, max int64) ([]byte, error) {
	fi, err := root.Lstat(name)
	switch {
	case err != nil:
		return nil, err
	case fi.Mode()&fs.ModeSymlink != 0:
		return nil, errLink
	case !fi.Mode().IsRegular():
		return nil, errNotFile
	case max < 0:
		return root.ReadFile(name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, max))
}

func linkNote(name string) string {
	return name + " was a link. kingo-pod wrote its own file in its place. What the link pointed to stays as it was."
}

func writeIfChanged(root *os.Root, name, content string) error {
	// one byte more than content: a file the agent made larger is not read whole
	if old, err := ReadOwn(root, name, int64(len(content))+1); err == nil && string(old) == content {
		return nil
	}
	return fsx.WriteFileIn(root, name, []byte(content), 0o644, 0o755)
}

func sha(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// writeAgentsMD writes AGENTS.md, the entry for every agent (Skizze:
// "CLAUDE.md fällt weg"). An AGENTS.md kingo did not write, or one changed
// since, moves into ai-briefing/team/, where the agent still reads it.
func writeAgentsMD(root *os.Root, id, lastSum string, now time.Time, c *Course, ap *Apps) (sum, note string, err error) {
	text := agentsMD(id, BriefingIn(root), c, ap)
	old, err := readOwn(root, "AGENTS.md")
	switch {
	case err == nil && string(old) == text:
		return sha(old), "", nil
	case errors.Is(err, errLink):
		note = linkNote("AGENTS.md")
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return "", "", err
	}
	// Someone else wrote it: kingo's last one looked different, or, with no
	// last one on the list, it lacks kingo's first line.
	foreign := err == nil && (lastSum != "" && sha(old) != lastSum || lastSum == "" && !strings.HasPrefix(string(old), headerStart))
	if foreign {
		// keep their text
		keep := filepath.Join("ai-briefing", "team", "agents-md-"+now.Format("2006-01-02-1504")+".md")
		body := string(old)
		if first, rest, ok := strings.Cut(body, "\n"); ok && strings.HasPrefix(first, headerStart) {
			body = rest
		}
		if err := fsx.WriteFileIn(root, keep, []byte(body), 0o644, 0o755); err != nil {
			return "", "", err
		}
		note = fmt.Sprintf("kingo-pod writes AGENTS.md. The text that was in it is now in %s, where the agent reads it too.", filepath.ToSlash(keep))
		text = agentsMD(id, BriefingIn(root), c, ap)
	}
	if err := fsx.WriteFileIn(root, "AGENTS.md", []byte(text), 0o644, 0o755); err != nil {
		return "", "", err
	}
	return sha([]byte(text)), note, nil
}

// Briefing lists the Markdown files in ai-briefing/, by path from the
// project: kingo's first, then the team's, then other folders.
func Briefing(dir string) []string {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	return BriefingIn(root)
}

// BriefingIn is Briefing in the project's root.
func BriefingIn(root *os.Root) []string {
	const top = "ai-briefing"
	var out []string
	// fs.WalkDir goes into no link to a folder, and root into none that
	// leads out
	fs.WalkDir(root.FS(), top, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if path != top && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if strings.Count(strings.TrimPrefix(path, top), "/") > 3 {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(strings.ToLower(name), ".md") && len(out) < 100 {
			out = append(out, path)
		}
		return nil
	})
	rank := func(p string) int {
		switch {
		case strings.HasPrefix(p, "ai-briefing/from-kingo-pod/"):
			return 0
		case strings.HasPrefix(p, "ai-briefing/team/"):
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b string) int { return rank(a) - rank(b) })
	return out
}

// programsNote is for a program in a part of the home folder that the
// sandbox closes: an agent took the "Permission denied" for missing file
// permissions, and stopped all its work for a program that only a later step
// needed (ffmpeg in ~/.local/share/<name>, 2 Jan 2027). Some folders with
// programs are open (~/.local/bin, uv's, pnpm's: nono's groups user_tools,
// node_runtime and python_runtime), so the note does not say that nothing in
// the home folder runs.
const programsNote = "**\"Permission denied\" or \"Operation not permitted\" outside this folder comes from the sandbox.** chmod does not help there. " +
	"The sandbox blocks most of the home folder, also programs in it, for example in `~/.local/share/<name>`. Programs of the system run, such as those in `/usr/bin`, and so do uv, pnpm, Node.js and, on a Mac, Homebrew's programs. " +
	"When the sandbox blocks a program that the work needs, ask the student to install it for the whole laptop, in their own terminal (`sudo apt install <package>` under Ubuntu, `brew install <package>` on a Mac), or to start you again with `--read <folder>`, which opens that one folder to you (`kpc --read ~/.local/share/<name>`). Do not propose `--nono` for a folder: it is harder to understand and can open more. " +
	"Look for a program only when the next step uses it, and go on with the steps that do without it."

// agentsMD is the text of AGENTS.md. Claude Code puts the text of each
// @file in its place ("Inside each AGENTS.md: @path imports are expanded",
// code.claude.com/docs/en/memory); OpenCode reads the @ as text (Skizze,
// Runde 9), so the text says in words which files to read, and kingo lists
// them under instructions in OpenCode's config too. With a course c, it
// names the course and its folders (plan of step 3).
func agentsMD(id string, briefing []string, c *Course, ap *Apps) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n# This project\n\n", Header(id))
	b.WriteString("You work with a student in this folder")
	if c != nil {
		b.WriteString(", for the course " + c.title())
	}
	b.WriteString(". kingo-pod started you, inside a sandbox: you can read and change the files of this folder, and little else.\n\n")
	b.WriteString(programsNote + "\n\n## The folders\n\n")
	if c != nil {
		b.WriteString("- `course-material/`: what the course brings, such as workbooks, data and slides. Read it, but do not change it: kingo-pod puts in each new version of the course. To change a file, copy it to another folder first.\n")
	}
	if c.notebooks() {
		b.WriteString("- `notebooks/`: the notebooks, the course's and the student's own. You may change them all. When a new version of the course changes a notebook that the student changed too, the student's stays and the course's comes beside it, with the version in its name, such as `lesson-3 (course v1.1.0).ipynb`.\n")
	}
	b.WriteString(`- ` + "`ai-briefing/`" + `: what you should know about this project. Read its files before you start.
- ` + "`ai-skills/`" + `: skills for this project. For questions about kingo-pod itself, use the skill /kingo-pod-help.
- ` + "`ai-memory/`" + `: what you keep from session to session.
- ` + "`ai-sessions/`" + `: the conversations. Read them only when the student asks.
`)
	outside := "`from-kingo-pod/`"
	if c != nil {
		b.WriteString("- `from-kingo-pod/` holds what kingo-pod and the course bring. kingo-pod replaces it with each update. Put your own versions in `team/`.\n")
		b.WriteString("- `" + SavedDir + "/`: files the student had changed, kept there when kingo-pod put in a new version of the course.\n")
		outside = "`course-material/`, " + outside
	} else {
		b.WriteString("- `from-kingo-pod/` holds what kingo-pod brings. kingo-pod replaces it with each update. Put your own versions in `team/`.\n")
	}
	b.WriteString(`
kingo-pod commits the student's files before and after each session. What kingo-pod or you write (this file, ` + outside + `, ` + "`ai-memory/`" + `, ` + "`ai-sessions/`" + `) stays out of git.

## Briefing
`)
	// never empty: kingo's own look-at-pages.md is always there
	b.WriteString("\nIf their text is not in front of you yet, read these files:\n\n")
	for _, f := range briefing {
		b.WriteString(atLine(f))
	}
	if c != nil && len(c.Programs) > 0 {
		b.WriteString("\n## Programs of the course\n\nThe course's work needs these programs on the laptop:\n\n")
		for _, p := range c.Programs {
			b.WriteString("- " + p + "\n")
		}
		b.WriteString("\nEach time kingo-pod starts you, it offers the student to install what is missing, or shows them the line that does. When one is missing, tell the student to end this session, start you again and follow what kingo-pod says. Until then, go on with the work that does without it, and say what waits for it.\n")
	}
	if ap != nil {
		b.WriteString(appsSection(ap))
	}
	b.WriteString(`
## Where the last session stopped

The notes of the last session. Ask the student before you continue that work. If their text is not in front of you yet, read the file.

` + atLine(NotesFile) + `
At the end of a session, or when the student asks for it, write new notes with the skill /write-notes-for-next-session.
`)
	return b.String()
}

// atLine is one file as a list item: an @import, unless the path holds a
// space, which ends an @path.
func atLine(path string) string {
	if strings.ContainsAny(path, " \t") {
		return "- `" + path + "`\n"
	}
	return "- @" + path + "\n"
}

// helpSkill is the skill kingo-pod-help, with the guide for students
// beside it, for the student's questions about kingo-pod itself (Frank,
// 9 Dec 2026, for the website's "Ask Claude Code. It knows kingo-pod.").
// A skill, not a briefing file: each briefing file goes to the model in
// each session, and the guide is long.
const helpSkill = `---
name: kingo-pod-help
description: The guide for students of kingo-pod, the program that started you. Use it when the student asks about kingo-pod itself: installing it, its commands (kp, kpc and the others), keys and models, choosing and starting the apps (kp apps), projects, new versions, or an error of kingo-pod.
---

# Help with kingo-pod

` + "`" + helpGuide + "`" + ` in this folder is the guide for students of this version of kingo-pod. It is long: find the section for the question by its heading (the lines that start with ## and ###), and read that section only. Answer from it, and name the command the student types.

kingo-pod's commands run outside the sandbox: tell the student which one to type in a terminal of their own, rather than running it yourself.
`

// helpGuide is the name of the guide in the skill's folder.
const helpGuide = "guide-for-students.md"

// notesSkill is the skill /write-notes-for-next-session (Runde 7 and 9): the
// bridge between agents, between a long session and a fresh one, and to the
// team. The notes say where the work stopped; ai-memory/ keeps what lasts.
const notesSkill = `---
name: write-notes-for-next-session
description: Write ai-memory/notes-for-next-session.md, so that the next session (yours, another agent's or a teammate's) knows where this one stopped. Use it at the end of a session, or when the student asks for notes.
---

# Write notes for the next session

Replace the whole file ` + "`ai-memory/notes-for-next-session.md`" + `; do not add to the old notes. Write plain English, at most 40 lines, under these headings:

## What we did
## Where we stopped
## Next steps
## Open questions
## Files we changed

Name each file by its path in the project. Write no keys, passwords or personal data. Then tell the student in one sentence that the notes are saved.
`

// The .gitignore block (Skizze, Runde 13 and 34; V5): kingo writes only
// between its two marks. Out of git: what kingo brings (or the team would
// get conflicts between versions), what the AI writes, the conversations
// (large, personal, all that was typed), what kingo links for the agents
// (.claude/), and files no one wants in git.
const (
	startMark = "# kingo-pod: start"
	endMark   = "# kingo-pod: end"
)

var ignored = []string{
	"AGENTS.md",
	"ai-briefing/from-kingo-pod/",
	"ai-skills/from-kingo-pod/",
	"ai-memory/",
	"ai-sessions/",
	".claude/",
	".env",
	".env.*",
	".DS_Store",
	"__pycache__/",
	".venv/",
	".ipynb_checkpoints/",
	"node_modules/", // pnpm install makes it again from the lock file (part T)
	"look/",         // the pictures of look
}

// gitignoreBody is kingo's block. With a course, the course's lines come
// first, and kingo's own after them, so that a line of the course cannot
// undo one of kingo's; course-material/ is kingo's, so not in git either.
func gitignoreBody(c *Course) string {
	var b strings.Builder
	b.WriteString("# kingo-pod writes the lines up to \"" + endMark + "\"; put your own lines outside them.\n")
	if c != nil {
		if len(c.Lines) > 0 {
			b.WriteString("# from the course " + c.Name + ":\n" + strings.Join(c.Lines, "\n") + "\n# kingo-pod's own:\n")
		}
		b.WriteString(materialLine + "\n")
	}
	b.WriteString(strings.Join(ignored, "\n") + "\n")
	return b.String()
}

// withBlock is the .gitignore with kingo's block in it: the old block
// replaced, or a new one at the end.
func withBlock(old string, c *Course) (string, error) {
	return block.Set(old, startMark, endMark, gitignoreBody(c))
}

func writeGitignore(root *os.Root, c *Course) (note string, err error) {
	if c != nil && c.Dir == "" {
		return "", nil // the course is missing: its lines stay as they are
	}
	old, err := readOwn(root, ".gitignore")
	switch {
	case errors.Is(err, errLink):
		note = linkNote(".gitignore")
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return "", err
	}
	text, err := withBlock(string(old), c)
	if err != nil {
		return "", fmt.Errorf("kingo-pod cannot update %s, because %v. Put back the line kingo-pod needs, or delete both of its lines, then start again", filepath.Join(root.Name(), ".gitignore"), err)
	}
	if text == string(old) && note == "" {
		return "", nil
	}
	return note, fsx.WriteFileIn(root, ".gitignore", []byte(text), 0o644, 0o755)
}

// linkSkills makes a link in .claude/skills/ for each skill in ai-skills/,
// where Claude Code looks for a project's skills; a skill in team/ wins over
// one of the same name in from-kingo/. The links are relative, so they hold
// when the folder moves. kingo removes only links it made (into
// ai-skills/); a skill the student put into .claude/skills/ stays and wins.
// OpenCode reads ai-skills/ itself (agent: "skills" in its config).
func linkSkills(root *os.Root) error {
	want := map[string]string{}
	for _, sub := range []string{"from-kingo-pod", "team"} {
		entries, _ := fs.ReadDir(root.FS(), "ai-skills/"+sub)
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			if _, err := root.Stat(filepath.Join("ai-skills", sub, name, "SKILL.md")); err == nil {
				want[name] = filepath.Join("..", "..", "ai-skills", sub, name)
			}
		}
	}
	mine := filepath.Join("..", "..", "ai-skills") + string(filepath.Separator)
	entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(skillsDir))
	if err != nil {
		return err
	}
	for _, e := range entries {
		path := filepath.Join(skillsDir, e.Name())
		target, err := root.Readlink(path)
		if err != nil || !strings.HasPrefix(target, mine) {
			delete(want, e.Name()) // the student's own
			continue
		}
		if want[e.Name()] == target {
			delete(want, e.Name())
			continue
		}
		if err := root.Remove(path); err != nil {
			return err
		}
	}
	for name, target := range want {
		if err := root.Symlink(target, filepath.Join(skillsDir, name)); err != nil {
			return err
		}
	}
	return nil
}

// appsSection tells the agent how it reaches the project's apps ap
// (plan of step 4, part 4c): each on its port, nothing else, with its
// Rights and, with MetabaseAI, Metabase's Agent API; the skill
// use-the-apps has the recipes.
func appsSection(ap *Apps) string {
	names, yours := ap.On, ap.Rights == apps.Full
	head, data := "\n## The apps of this course\n\nThe course brings apps", "the course's data"
	if !ap.Course {
		head, data = "\n## The apps of this project\n\nThis project has apps", "the student's data"
	}
	var b strings.Builder
	b.WriteString(head + " that run on this laptop, each with its own data: PostgreSQL")
	for _, a := range names {
		if app, ok := apps.Lookup(a); ok {
			b.WriteString(", " + app.Label)
		}
	}
	b.WriteString(". Reach them only this way; the sandbox opens nothing else.")
	if yours {
		b.WriteString(" The student gave you full permissions in the apps: you may change and delete what they may. Ask the student before you change or delete their data, workflows or charts.")
	}
	b.WriteString("\n\n")
	var see []string // where each app sees files-for-apps/ (apps.App.Folders)
	for _, a := range [][2]string{{"n8n", "/files-for-apps/ in n8n"}, {"langflow", "/files-for-apps/ in Langflow"}, {"jupyter", "../files-for-apps/ in a notebook"}} {
		if path, where, _ := strings.Cut(a[1], " "); slices.Contains(names, a[0]) {
			see = append(see, "`"+path+"` "+where)
		}
	}
	if see != nil {
		b.WriteString("- Files for the apps go into `" + apps.FilesForApps + "/` of the project, which the apps read and write: it is " + strings.Join(see, ", ") + ".\n")
	}
	if slices.Contains(names, "n8n") || slices.Contains(names, "langflow") {
		// the names in the course's network, the same in its preview (part 7a)
		pg, _ := apps.Lookup("postgres")
		b.WriteString(fmt.Sprintf("- Inside n8n and Langflow, a workflow or a flow reaches the other apps by their names: `%s:%d`", apps.NetworkHost(pg.Name), pg.Port))
		for _, a := range names {
			if app, ok := apps.Lookup(a); ok && app.Port > 0 {
				b.WriteString(", `" + apps.NetworkURL(app) + "`")
			}
		}
		b.WriteString(". You reach them by the addresses below, on this laptop.\n")
	}
	if slices.Contains(names, "n8n") {
		b.WriteString("- n8n: its API at `$N8N_BASE_URL/api/v1/`, with the header `X-N8N-API-KEY: $N8N_API_KEY`. ")
		if yours {
			b.WriteString("Your key may do all that the API offers, as the student's account. ")
		} else {
			b.WriteString("Your key makes, reads, changes and activates workflows and reads their executions; it does not delete workflows or make credentials. ")
		}
		b.WriteString("Use the credentials n8n has, by their names: `" + apps.CredClassroom + "` for the database, and one per key, named after its provider, such as `" + apps.CredOpenRouter + "`. " + keyCredentials)
		if slices.Contains(names, "langflow") {
			b.WriteString(" A workflow runs a Langflow flow with the credential `" + apps.CredLangflow + "` (Header Auth); the skill /use-the-apps has a node to copy.")
		}
		b.WriteString("\n")
	}
	if slices.Contains(names, "jupyter") {
		b.WriteString("- Jupyter: your MCP server `jupyter` (jupyter-mcp) works in the student's notebooks, which are `notebooks/` of the project. Code you run there runs outside your sandbox, as the role `agent` in PostgreSQL.\n")
		if ap.ProjectPackages {
			b.WriteString("- A notebook has the packages of the project, as you have them: those of `pyproject.toml` and `uv.lock`. For a new one, run `uv add <package>` (`uv init --bare` first if there is no `pyproject.toml`), then `restart_notebook`, and run the notebook's cells again. A package that the student installed with `%pip` is only in Jupyter, until you add it. Jupyter sees the whole project, read-only but for `notebooks/` and `files-for-apps/`: name a notebook by its path in the project, such as `notebooks/week-1.ipynb`, and in it a file by its path from there, such as `../course-material/sales.csv`.\n")
		} else {
			b.WriteString("- Jupyter's packages are its own, not those of the project's `pyproject.toml`. It sees only `notebooks/`, as `work/`, and `files-for-apps/`, so name a notebook there `work/week-1.ipynb`.\n")
		}
		b.WriteString("- Work in a notebook with `use_notebook` and then `insert_execute_code_cell` or `execute_cell`. `execute_code` saves nothing, and until a cell of the notebook has run, it runs in another kernel than the notebook's.\n")
		if slices.Contains(names, "n8n") {
			b.WriteString("- n8n runs code in Jupyter too: an MCP Client node, or the MCP Client Tool of an AI Agent, with the endpoint `$N8N_JUPYTER_MCP_URL` and the credential `" + apps.CredJupyter + "` (Bearer Auth). The skill /use-the-apps has a node to copy.\n")
		}
	}
	if slices.Contains(names, "qdrant") {
		b.WriteString("- Qdrant: its API at `$QDRANT_URL`, with the header `api-key: $QDRANT_API_KEY`.")
		if slices.Contains(names, "n8n") {
			b.WriteString(" In n8n it is the credential `" + apps.CredQdrant + "`.")
		}
		if slices.Contains(names, "langflow") {
			b.WriteString(" In Langflow it is the global variables `qdrant_url` and `qdrant`.")
		}
		b.WriteString("\n")
	}
	if slices.Contains(names, "cloudbeaver") {
		b.WriteString("- CloudBeaver is the student's page for SQL in the browser. You do not reach it; use `psql`.\n")
	}
	if slices.Contains(names, "metabase") {
		b.WriteString("- Metabase, the student's page for charts and dashboards: its API at `$METABASE_URL/api/`, with the header `X-API-Key: $METABASE_API_KEY`. ")
		if yours {
			b.WriteString("Your key may do what the student's account may, in every database and collection.\n")
		} else {
			b.WriteString("Make questions and dashboards on the database `" + apps.MetabaseAgentsDB + "`, where you are the role `agent`, and keep them in the collection `" + apps.MetabaseAgentsCollection + "`, where the student finds them. The connection `classroom` and the student's collections are not yours.\n")
		}
		if ap.MetabaseAI {
			b.WriteString("- Metabase's AI is on, so its Agent API is there too, made for agents: `$METABASE_URL/api/agent/`, with the same header and the same rights. Search the tables, metrics and questions there first, then query them; the skill /use-the-apps has it.\n")
		}
	}
	if slices.Contains(names, "mail") {
		b.WriteString("- Mail has no page or API for you. Its mails are rows in the schema `n8n_workshop_mail`, which you read with `psql`")
		if yours {
			b.WriteString(", also when it holds a mailbox of the student's own.\n")
		} else {
			b.WriteString(" while it holds the course's mailbox; your role cannot read a mailbox of the student's own.\n")
		}
	}
	if slices.Contains(names, "langflow") {
		b.WriteString("- Langflow: its API at `$LANGFLOW_BASE_URL/api/v1/`, with the header `x-api-key: $LANGFLOW_API_KEY`. The project's keys are global variables named like their kind, such as `openrouter`; the OpenRouter key is also `" + apps.OpenRouterVariable + "`, the name older flows use. A flow that uses the key of a provider named by its address needs that address in its component too, such as the base URL of the OpenAI component: take it from the course's flows, or ask the student.\n")
	}
	if yours {
		b.WriteString("- PostgreSQL: run `psql`; you are the role `" + apps.AgentYoursRole + "` in the database `classroom`, with the rights of the roles `student` and `agent`: you read and change " + data + " in the schema `public`, and make tables in the schema `project`.")
	} else {
		b.WriteString("- PostgreSQL: run `psql`; you are the role `agent` in the database `classroom`. Read " + data + " in the schema `public`; make your own tables only in the schema `project`.")
	}
	b.WriteString(" When `psql --version` names kingo-pod, it is kingo-pod's small psql: SQL, and of the backslash commands only those `psql --help` names.\n")
	// GLM 5.3 Flash told a student "You can see it at $N8N_BASE_URL" (hand test, 30 Dec 2026)
	b.WriteString("- The apps' pages are for the student, in the browser; look and clickthrough do not open them. The student opens them with `kp apps`. When you tell the student an app's address, write the address itself, not the name of the variable that holds it: the student does not have your variables. Write it with `localhost` in place of `127.0.0.1`, as `kp apps` shows it: the student's browser is logged in there, and the app asks for the login again at `127.0.0.1`.\n")
	b.WriteString("- If a variable such as `$PGPORT` is empty, the apps were not set up when you started: ask the student to run `kp up` and then to start you again. If an app does not answer, ask the student to run `kp apps`.\n")
	b.WriteString("- Recipes: the skill /use-the-apps.\n")
	return b.String()
}

// keyCredentials says, in AGENTS.md and the skill use-the-apps, which
// credential n8n has for a key at an address (apps.N8nAPI).
const keyCredentials = "A key of a provider that the course or the student names by its address is n8n's credential for OpenAI's API (`openAiApi`) with that address, or for Anthropic's (`anthropicApi`) when the provider offers only Anthropic's API."

// networkURL is where the app called name answers in the course's network.
func networkURL(name string) string {
	a, _ := apps.Lookup(name)
	return apps.NetworkURL(a)
}

var appsSkill = `---
name: use-the-apps
description: Recipes for the project's apps on this laptop: n8n's API (workflows, executions, webhooks, a node that runs code in Jupyter), Langflow's API (flows, running a flow), Metabase's API (SQL, questions, dashboards) and its Agent API, and PostgreSQL with psql. Use it when the student asks you to look into, build or change something in n8n, Langflow, Metabase or the database.
---

# Use the project's apps

kingo-pod started you with the apps' addresses and your keys in your environment. Use them from there, as ` + "`$N8N_API_KEY`" + ` and the others: never write a key itself into a file, a workflow or a flow, where it would land in git and in what the student hands in.

## n8n

Its public API (n8n Docs, "n8n public REST API"):

` + "```" + `sh
H="X-N8N-API-KEY: $N8N_API_KEY"
curl -s -H "$H" "$N8N_BASE_URL/api/v1/workflows"                    # list
curl -s -H "$H" "$N8N_BASE_URL/api/v1/workflows/<id>"               # one, with its nodes
curl -s -H "$H" -H 'Content-Type: application/json' -X POST "$N8N_BASE_URL/api/v1/workflows" -d @workflow.json   # make one: name, nodes, connections, settings
curl -s -H "$H" -H 'Content-Type: application/json' -X PUT "$N8N_BASE_URL/api/v1/workflows/<id>" -d @workflow.json  # change one
curl -s -H "$H" -X POST "$N8N_BASE_URL/api/v1/workflows/<id>/activate"
curl -s -H "$H" "$N8N_BASE_URL/api/v1/executions?workflowId=<id>&includeData=true&limit=1"   # its last run
curl -s -H "$H" "$N8N_BASE_URL/api/v1/credentials"                  # their names and kinds, never their secrets
` + "```" + `

- A workflow's node uses a credential by its ID and name: list the credentials and take the one named ` + "`" + apps.CredClassroom + "`" + ` for the database, or the key's, named after its provider, such as ` + "`" + apps.CredOpenRouter + "`" + `. ` + keyCredentials + ` kingo-pod's credentials name the app or the provider, and in brackets what they are for. With limited rights you cannot make credentials; if one is missing, ask the student. AGENTS.md says which rights you have.
- A webhook of an active workflow answers at ` + "`$N8N_BASE_URL/webhook/<path>`" + `.
- With limited rights you cannot delete a workflow. To start over, change it, or make a new one and ask the student to delete the old one.
- Keep a copy of each workflow you make in the project, as JSON, so that the student's git has it.

### Code in Jupyter, from a workflow

If Jupyter is among the apps, n8n has the credential ` + "`" + apps.CredJupyter + "`" + ` (Bearer Auth), and a workflow runs code in Jupyter's kernel through jupyter-mcp. Its address in n8n is in ` + "`$N8N_JUPYTER_MCP_URL`" + `, ` + "`" + networkURL("jupyter") + "/mcp`" + `: Jupyter's name in the course's network, which n8n reaches; ` + "`$JUPYTER_URL`" + ` is this laptop's address, which n8n does not reach. The node, with the credential's ID from the list:

` + "```" + `json
{"name": "Jupyter", "type": "@n8n/n8n-nodes-langchain.mcpClient", "typeVersion": 1.1, "position": [400, 0],
 "parameters": {"serverTransport": "httpStreamable", "endpointUrl": "<the value of $N8N_JUPYTER_MCP_URL>",
   "authentication": "bearerAuth", "tool": {"__rl": true, "mode": "id", "value": "execute_code"},
   "inputMode": "json", "jsonInput": "{\"code\": \"print(6 * 7)\"}", "options": {}},
 "credentials": {"httpBearerAuth": {"id": "<its ID>", "name": "` + apps.CredJupyter + `"}}}
` + "```" + `

- ` + "`execute_code`" + ` saves nothing in a notebook. It runs in the kernel of the notebook last chosen with ` + "`use_notebook`" + `, by a workflow or by you, once a cell of that notebook has run, else in a kernel of its own; workflows and you share that kernel and its variables. ` + "`use_notebook`" + ` and ` + "`execute_cell`" + ` work in a notebook. Your own MCP server ` + "`jupyter`" + ` has the same tools: try one there first.
- For an AI Agent, the node is the MCP Client Tool (` + "`@n8n/n8n-nodes-langchain.mcpClientTool`" + `) with the same address and credential.
- Code from n8n runs in Jupyter as the role ` + "`agent`" + ` of PostgreSQL, which has fewer rights than n8n's own.

### A Langflow flow, from a workflow

If Langflow is among the apps, n8n has the credential ` + "`" + apps.CredLangflow + "`" + ` (Header Auth, a key of Langflow's), only for Langflow's name in the apps' network. An HTTP Request node runs a flow, with the flow's id from Langflow's list and the credential's ID from n8n's:

` + "```" + `json
{"name": "Run flow", "type": "n8n-nodes-base.httpRequest", "typeVersion": 4.2, "position": [400, 0],
 "parameters": {"method": "POST", "url": "` + networkURL("langflow") + `/api/v1/run/<flow id>",
   "authentication": "genericCredentialType", "genericAuthType": "httpHeaderAuth",
   "sendBody": true, "specifyBody": "json", "jsonBody": "{\"input_value\": \"Hello\", \"input_type\": \"chat\", \"output_type\": \"chat\"}", "options": {}},
 "credentials": {"httpHeaderAuth": {"id": "<its ID>", "name": "` + apps.CredLangflow + `"}}}
` + "```" + `

## Langflow

` + "```" + `sh
H="x-api-key: $LANGFLOW_API_KEY"
curl -s -H "$H" "$LANGFLOW_BASE_URL/api/v1/flows/"                  # list, with each flow's id
curl -s -H "$H" "$LANGFLOW_BASE_URL/api/v1/variables/"              # the global variables, without their values
curl -s -H "$H" -H 'Content-Type: application/json' -X POST "$LANGFLOW_BASE_URL/api/v1/run/<flow id>" \
  -d '{"input_value": "Hello", "input_type": "chat", "output_type": "chat"}'   # run a flow (Langflow Docs, "Run flows")
` + "```" + `

- In a component, choose a key by its global variable, named like the key's kind (` + "`openrouter`" + `); never paste a key.

## Metabase

Its API (Metabase Docs, "API"), with the ids from the two lists:

` + "```" + `sh
H="X-API-Key: $METABASE_API_KEY"; J='Content-Type: application/json'
curl -s -H "$H" "$METABASE_URL/api/database"                   # the databases you may use, with their ids
curl -s -H "$H" "$METABASE_URL/api/collection"                 # the collections, with their ids
curl -s -H "$H" -H "$J" -X POST "$METABASE_URL/api/dataset" -d '{"database": <id>, "type": "native", "native": {"query": "SELECT 1"}}'   # run SQL
curl -s -H "$H" -H "$J" -X POST "$METABASE_URL/api/card" -d @question.json      # a question, see below
curl -s -H "$H" -H "$J" -X POST "$METABASE_URL/api/dashboard" -d '{"name": "Sales", "collection_id": <id>}'
curl -s -H "$H" -H "$J" -X PUT "$METABASE_URL/api/dashboard/<id>" -d '{"dashcards": [{"id": -1, "card_id": <question id>, "row": 0, "col": 0, "size_x": 12, "size_y": 6}]}'   # its questions, all of them each time
` + "```" + `

A question, with ` + "`display`" + ` such as ` + "`table`" + `, ` + "`bar`" + `, ` + "`line`" + ` or ` + "`pie`" + `:

` + "```" + `json
{"name": "Sales by month", "type": "question", "display": "bar", "collection_id": <id>, "visualization_settings": {},
 "dataset_query": {"database": <id>, "type": "native", "native": {"query": "SELECT date_trunc('month', day) AS month, sum(amount) FROM public.sales GROUP BY 1 ORDER BY 1"}}}
` + "```" + `

- With limited rights, use the database ` + "`" + apps.MetabaseAgentsDB + "`" + ` and the collection ` + "`" + apps.MetabaseAgentsCollection + "`" + `.
- The student opens a question at ` + "`$METABASE_URL/question/<id>`" + ` and a dashboard at ` + "`$METABASE_URL/dashboard/<id>`" + `. Tell the student the address written out, as AGENTS.md says: ` + "`http://localhost:<port>/question/<id>`" + `, with the port of ` + "`$METABASE_URL`" + `.

### Its Agent API, where AGENTS.md says Metabase's AI is on

Made for agents, with the same header and rights (Metabase Docs, "Agent API"):

` + "```" + `sh
curl -s -H "$H" "$METABASE_URL/api/agent/v1/ping"             # pong: the Agent API is on (H and J as above)
curl -s -H "$H" -H "$J" -X POST "$METABASE_URL/api/agent/v1/search" -d '{"term_queries": ["sales"]}'   # tables, metrics and questions, with their database_id
curl -s -H "$H" -H "$J" -X POST "$METABASE_URL/api/agent/v1/execute-sql" -d '{"database_id": <id>, "sql": "SELECT 1"}'   # run SQL
` + "```" + `

- With limited rights, take what search finds on the database ` + "`" + apps.MetabaseAgentsDB + "`" + `: on ` + "`classroom`" + ` your queries are refused. Take the ` + "`database_id`" + ` from there too, never a guess.
- If ping does not answer, Metabase has not started with its AI yet: ask the student to run ` + "`kp up`" + `.

## PostgreSQL

` + "`psql`" + ` needs no arguments: the variables ` + "`PGHOST`" + `, ` + "`PGPORT`" + `, ` + "`PGUSER`" + `, ` + "`PGDATABASE`" + ` and ` + "`PGPASSWORD`" + ` hold the way in.

` + "```" + `sh
psql -c '\dt public.*'                                   # the course's tables, or the student's own
psql -c 'SELECT * FROM public.<table> LIMIT 5'
psql -c 'CREATE TABLE project.results (id serial PRIMARY KEY, note text)'
` + "```" + `

- You read the schema ` + "`public`" + ` and build in the schema ` + "`project`" + `; n8n's workflows (the role ` + "`student`" + `) may read and write both.
- For a script, use the same variables, for example ` + "`psycopg.connect()`" + ` in Python without arguments.
`
