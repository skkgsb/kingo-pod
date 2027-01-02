// Package project knows kingo's projects: the list in projects.toml, the
// files kingo puts into a project folder, and git.
//
// A project is a folder to work in with a coding agent (Skizze, "Drei
// Wörter"). Each has an ID, written into the first line of its AGENTS.md:
// there kingo finds a project whose folder moved (Skizze, Runde 34, V8).
// The agents' own folders for a project are named after the ID, so a moved
// folder keeps them (docs/sandbox.md).
package project

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
)

// Project is one project kingo knows.
type Project struct {
	Name  string    `toml:"name"`
	Dir   string    `toml:"dir"`
	ID    string    `toml:"id"`
	Added time.Time `toml:"added"`
	// Keys names the key of each kind the project uses ("openrouter" →
	// "openrouter-course-key"); one per kind (Skizze, "Keys pro Projekt").
	Keys map[string]string `toml:"keys,omitempty"`
	// Agents is the kind of key the agents take when the project has keys
	// of two kinds they can use (Frank, 30 Nov: "Agents use: …"); "" for
	// OpenRouter's, the course's.
	Agents string `toml:"agents,omitempty"`
	// AgentKeys are what single agents take in this project, by the agent,
	// as the student chose it at a start (Frank, 13 Dec 2026: "kpc wäre
	// dann immer die zuletzt gewählte variante", "Pro Agent"): the id of a
	// key named with --key ("claude" → "ollama"), or Login after --login
	// ("wenn ich zuletzt mit kp claude --login eingeloggt war, dann sollte
	// kpc auch mit login arbeiten"). Such a choice goes before Keys and
	// Agents for its agent only: the apps keep Keys.
	AgentKeys map[string]string `toml:"agent-keys,omitempty"`
	// AgentSwitches are kp's switches of each agent's last start in this
	// project ("claude" → ["--yolo", "--continue"]), which its shortcut
	// takes again (part O; Frank, 14 Dec 2026: "set kpc to what was picked
	// last"). An agent whose last start had none has no entry.
	AgentSwitches map[string][]string `toml:"agent-switches,omitempty"`
	// AgentNono is the --nono of each agent's last start in this project,
	// its flags of nono's as the student typed them ("claude" →
	// "--read=/opt/data"), which its shortcut takes again too (part Q;
	// Frank, 15 Dec 2026: "kpc übernimmt sie"). Here, not in the project,
	// where the agent could write flags for its own next start.
	AgentNono map[string]string `toml:"agent-nono,omitempty"`
	// AgentsMD is the SHA-256 of the AGENTS.md kingo wrote last: a file
	// that differs was changed by someone else (Ensure).
	AgentsMD string `toml:"agents-md,omitempty"`
	// Course is the project's course, if it has one; CourseVersion the
	// version kingo put in last, noted only when all of it went in (plan
	// of step 3).
	Course        string `toml:"course,omitempty"`
	CourseVersion string `toml:"course-version,omitempty"`
	// Folders are more folders the agents may use in this project, until
	// the student takes them away (Frank, 30 Nov: "weitere ordner zu einem
	// project freigeben (read/write)").
	Folders []Folder `toml:"folder,omitempty"`
	// Browser: the agents get a browser they drive themselves, Playwright's
	// MCP server with the locks of clickthrough (part 7c; Frank, 6 Dec 2026:
	// "pro Projekt einschaltbar"). Off by default: its tools cost room in
	// every request to the model.
	Browser bool `toml:"browser,omitempty"`
	// LibreOffice: the agents turn documents and slides into PDF and
	// pictures and recalculate workbooks, with LibreOffice in a container
	// of its own (apps.OfficeUp; parts P and S, Frank, 15 Dec 2026:
	// "Projekt-Schalter + Kurszeile"). A course
	// may give it to its project as well (course.Agents).
	LibreOffice bool `toml:"libreoffice,omitempty"`
	// Search: the agents search documents, with the document search in a
	// container of its own (apps.SearchUp; plan 3, part B; Frank, 30 Dec
	// 2026): "on" or "off". "" takes the course's ([agents] search), else
	// off.
	Search string `toml:"search,omitempty"`
	// SearchFolders are the folders whose documents they search: a folder
	// in the project by its path from there ("documents"), one outside by
	// its full path, links resolved. None: documents in the project. Here,
	// not in the project, where an agent could open a folder for itself.
	SearchFolders []string `toml:"search-folders,omitempty"`
	// SearchRound counts how often the student turned the search on: the
	// project's token for the search is made of it (search.Token), so that
	// off and on again gives a new token.
	SearchRound int `toml:"search-round,omitempty"`
	// SearchVia are folders that the agents search too, and another computer
	// does the searching (Frank, 2 Jan 2027: "kp search ~/OneDrive/aimba
	// --via jikji.example.org/aimba"), whether Search is on or off: that one
	// is the search on this laptop. The key for each computer lies with the
	// student's keys, by its address (keys.File.ForSearch).
	SearchVia []Via `toml:"search-via,omitempty"`
	// PermissionsInApps is what the agents may do in the course's apps:
	// "limited" or "full" (apps.Rights; Frank, 19 Dec 2026). "" takes
	// the course's, else limited.
	PermissionsInApps string `toml:"permissions-in-apps,omitempty"`
	// MetabaseAI turns Metabase's AI, Metabot, on or off in the course's
	// apps when this project starts them: "on" or "off" (Frank, 20 Dec
	// 2026: "kp projects metabase-ai on|off", as the agents' permissions).
	// "" takes the course's ([apps] metabase-ai).
	MetabaseAI string `toml:"metabase-ai,omitempty"`
	// Apps are the apps the student chose for a project without a course
	// (Frank, 21 Dec 2026: "Apps auch für eigene Projekte erlauben klingt
	// sinnvoll"); nil: none so far. Here, not in the project, where the
	// agent could choose apps for itself. A course's stand in its
	// kingo-pod-course.toml.
	Apps *OwnApps `toml:"apps,omitempty"`
	// RightsInApps is the same choice as rc.32 wrote it, "limited" or
	// "yours"; Load moves it into PermissionsInApps.
	RightsInApps string `toml:"rights-in-apps,omitempty"`
}

// OwnApps are the apps of a project without a course, as [apps] of a
// course has them.
type OwnApps struct {
	// On are the apps that run, without PostgreSQL. Empty: the student took
	// all away again; their data is still in Podman, so the rest stays.
	On     []string `toml:"on"`
	From   string   `toml:"from"`        // the set of app versions
	Offset int      `toml:"port-offset"` // moves the apps' ports, as a course's
	// Variants are the variants of the apps, as a course's (apps.App.Own
	// when the student names none). An app without one that was chosen by
	// an earlier kingo-pod stays as it is.
	Variants map[string]string `toml:"variants,omitempty"`
	// Hermes is the name of Hermes' folder in ~/hermes, which no course and
	// no other project had when the student chose Hermes; "" without it.
	Hermes string `toml:"hermes,omitempty"`
	// Keys are the apps that work with a model by themselves, such as
	// Hermes, and that the student let use the project's keys.
	Keys []string `toml:"keys,omitempty"`
}

// ownApps starts the name of a project's own apps (AppsName). No course
// has -- in its name (course.CheckName).
const ownApps = "own--"

// IsOwnApps reports whether name (AppsName) is that of a project's own
// apps, not a course's; also when the project is gone.
func IsOwnApps(name string) bool { return strings.HasPrefix(name, ownApps) }

// AppsName is the name kingo-pod keeps p's apps by, in Podman and for
// their passwords: the course's, else the project's own, by its ID, which
// stays when the project's folder moves. "" for an ID kingo-pod does not
// make: such a project has no apps of its own.
func (p *Project) AppsName() string {
	switch {
	case p.Course != "":
		return p.Course
	case ValidID(p.ID):
		return ownApps + p.ID
	}
	return ""
}

// Login is what AgentKeys holds for an agent that takes the student's own
// login. It is no key's id: a key's name has only letters, digits, spaces
// and hyphens (keys.CheckName).
const Login = "(login)"

// Take keeps what the agent takes in p from now on: a key's id, or Login;
// "" gives it the project's key again.
func (p *Project) Take(agent, choice string) {
	if choice == "" {
		delete(p.AgentKeys, agent)
		return
	}
	if p.AgentKeys == nil {
		p.AgentKeys = map[string]string{}
	}
	p.AgentKeys[agent] = choice
}

// KeepSwitches keeps the switches of the agent's start in p, for its
// shortcut's next start.
func (p *Project) KeepSwitches(agent string, switches []string) {
	if len(switches) == 0 {
		delete(p.AgentSwitches, agent)
		return
	}
	if p.AgentSwitches == nil {
		p.AgentSwitches = map[string][]string{}
	}
	p.AgentSwitches[agent] = switches
}

// KeepNono keeps the --nono of the agent's start in p ("" for none), for
// its shortcut's next start.
func (p *Project) KeepNono(agent, line string) {
	if line == "" {
		delete(p.AgentNono, agent)
		return
	}
	if p.AgentNono == nil {
		p.AgentNono = map[string]string{}
	}
	p.AgentNono[agent] = line
}

// Forget takes choice, a key's id or Login, from every agent in p that
// took it, and reports whether one did. They take the project's key again.
func (p *Project) Forget(choice string) bool {
	n := len(p.AgentKeys)
	maps.DeleteFunc(p.AgentKeys, func(_, c string) bool { return c == choice })
	return len(p.AgentKeys) < n
}

// Uses reports whether p, or one of its agents, takes the key id of kind.
func (p Project) Uses(kind, id string) bool {
	if p.Keys[kind] == id {
		return true
	}
	for _, c := range p.AgentKeys {
		if c == id {
			return true
		}
	}
	return false
}

// Folder is one more folder of a project: to read, or to read and write.
type Folder struct {
	Dir   string `toml:"dir"` // full path, links resolved
	Write bool   `toml:"write,omitempty"`
}

// Via is a folder that another computer searches for the project's agents.
type Via struct {
	At     string `toml:"at"`     // that computer's address: https://search.example.org
	Folder string `toml:"folder"` // the folder's name there
	// Here is the same folder on this laptop, such as one that a cloud
	// keeps the same on both: the agents may open its files. Its full path,
	// links resolved; "" when it is not here.
	Here string `toml:"here,omitempty"`
}

// How says what the agents may do in f: "read", or "read and write".
func (f Folder) How() string {
	if f.Write {
		return "read and write"
	}
	return "read"
}

// List is the content of projects.toml.
type List struct {
	Projects []Project `toml:"project"`

	read []byte // the file as it was when l had what it says, for Save
}

const listHeader = "# The projects kingo-pod knows. kingo-pod writes this file; change it with: kp projects\n\n"

// Load reads the list; a missing file is an empty list.
func Load(path string) (*List, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &List{read: []byte{}}, nil
	}
	if err != nil {
		return nil, err
	}
	l, err := parseList(data)
	if err != nil {
		return nil, fmt.Errorf("kingo-pod cannot read %s: %w", path, err)
	}
	return l, nil
}

func parseList(data []byte) (*List, error) {
	l := &List{read: data}
	if err := toml.Unmarshal(data, l); err != nil {
		return nil, err
	}
	for i := range l.Projects {
		p := &l.Projects[i]
		p.PermissionsInApps, p.RightsInApps = apps.FromRC32(p.PermissionsInApps, p.RightsInApps), ""
		if p.Apps != nil {
			for app, v := range p.Apps.Variants {
				p.Apps.Variants[app] = apps.VariantNow(app, v)
			}
		}
	}
	return l, nil
}

// ErrClash: another kp changed the list since Load, and the two changes do
// not fit together (check). Nothing is written.
var ErrClash = errors.New("another kingo-pod changed your projects at the same time, and the two changes do not fit together, so this one is not saved. Run the command again")

// Save writes the list in one step. What another kp wrote since Load, while
// this one asked a question or got the apps, stays: its new projects, and
// each field that l left as it was. l itself does not change. The caller
// holds the lock of the list (places.ProjectsLock).
func (l *List) Save(path string) error {
	ours, err := l.marshal()
	if err != nil {
		return err
	}
	write := ours
	there, err := os.ReadFile(path)
	if err == nil && l.read != nil && !bytes.Equal(there, l.read) {
		both, err := merged(l.read, ours, there)
		if errors.Is(err, ErrClash) {
			return err
		}
		if err != nil {
			return fmt.Errorf("kingo-pod cannot read %s: %w", path, err)
		}
		if err := both.check(); err != nil {
			return err
		}
		if write, err = both.marshal(); err != nil {
			return err
		}
	}
	if err := fsx.WriteFile(path, write, 0o600, 0o700); err != nil {
		return err
	}
	l.read = ours
	return nil
}

func (l *List) marshal() ([]byte, error) {
	body, err := toml.Marshal(l)
	return append([]byte(listHeader), body...), err
}

// merged is the list ours, made from was, with what there, made from was
// too, changed beside it. Both changed the same field: ours counts. A
// project that ours lacks and there got other apps is ErrClash: their data
// would have no project.
func merged(was, ours, there []byte) (*List, error) {
	var lists [3]*List
	for i, data := range [][]byte{was, ours, there} {
		var err error
		if lists[i], err = parseList(data); err != nil {
			return nil, err
		}
	}
	w, o, t := lists[0], lists[1], lists[2]
	var out List
	for _, p := range o.Projects {
		before, now := w.ByID(p.ID), t.ByID(p.ID)
		switch {
		case before == nil: // new
		case now == nil && reflect.DeepEqual(p, *before):
			continue // the other kp removed it
		case now != nil:
			ov, bv, nv := reflect.ValueOf(&p).Elem(), reflect.ValueOf(before).Elem(), reflect.ValueOf(now).Elem()
			for i := range ov.NumField() {
				if reflect.DeepEqual(ov.Field(i).Interface(), bv.Field(i).Interface()) {
					ov.Field(i).Set(nv.Field(i))
				}
			}
		}
		out.Projects = append(out.Projects, p)
	}
	for _, p := range t.Projects {
		if o.ByID(p.ID) != nil {
			continue
		}
		switch before := w.ByID(p.ID); {
		case before == nil: // new
			out.Projects = append(out.Projects, p)
		case p.Apps != nil && !reflect.DeepEqual(p.Apps, before.Apps):
			return nil, ErrClash
		}
	}
	return &out, nil
}

// check is ErrClash for a list that no kp makes alone: a project with a
// course and apps of its own, whose data then had no owner, or two
// projects whose apps share their ports or Hermes' folder.
func (l *List) check() error {
	ports, folders := map[int]bool{}, map[string]bool{}
	for _, p := range l.Projects {
		if p.Apps == nil {
			continue
		}
		if p.Course != "" || ports[p.Apps.Offset] || folders[p.Apps.Hermes] {
			return ErrClash
		}
		ports[p.Apps.Offset] = true
		if p.Apps.Hermes != "" {
			folders[p.Apps.Hermes] = true
		}
	}
	return nil
}

// NewID is a fresh project ID: ten letters and digits, short enough for
// the paths under it (macOS allows 104 bytes for the path of a Unix socket,
// and TMPDIR lies in the project's cache folder).
func NewID() string { return strings.ToLower(rand.Text()[:10]) }

// ValidID reports whether id looks like one NewID makes.
func ValidID(id string) bool {
	if len(id) != 10 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= '2' && r <= '7') {
			return false
		}
	}
	return true
}

// ByCourse is the project of the course name, or nil. A course has one
// project only: kp install takes the one there is (courseProject), a
// preview is a course of its own name, and nothing else makes a course's
// project (Frank, 20 Dec 2026: "ich sehe keinen vorteil davon mehrere
// projekte pro kurs zu haben. ist doch nur verwirrend"). "" is no course:
// the playground and the student's own projects all have it, so it gives
// nil (code review, 20 Dec 2026).
func (l *List) ByCourse(name string) *Project {
	if name == "" {
		return nil
	}
	for i := range l.Projects {
		if l.Projects[i].Course == name {
			return &l.Projects[i]
		}
	}
	return nil
}

// ByApps is the project whose apps have this name (AppsName), or nil.
func (l *List) ByApps(name string) *Project {
	if id, own := strings.CutPrefix(name, ownApps); own {
		if p := l.ByID(id); p != nil && p.AppsName() == name {
			return p
		}
		return nil // it has a course now, or is gone
	}
	return l.ByCourse(name)
}

// ByID is the project with this ID, or nil.
func (l *List) ByID(id string) *Project {
	for i := range l.Projects {
		if l.Projects[i].ID == id {
			return &l.Projects[i]
		}
	}
	return nil
}

// Add puts a project on the list.
func (l *List) Add(p Project) { l.Projects = append(l.Projects, p) }

// Remove takes a project off the list; its folder stays.
func (l *List) Remove(id string) {
	l.Projects = slices.DeleteFunc(l.Projects, func(p Project) bool { return p.ID == id })
}

// SameFolder reports whether the paths a and b lead to the same folder.
func SameFolder(a, b string) bool {
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(fa, fb)
}

// Find is the project that holds dir: the nearest folder at or above dir,
// below home, that is a project on the list. A folder whose AGENTS.md names
// a project on the list that no longer is at its old place is that project,
// moved; the list follows it (moved is true), also when the student left a
// link at the old place. A copy, whose original still carries the same ID,
// is no project.
func (l *List) Find(dir, home string) (p *Project, moved bool) {
	for d := dir; d != home && d != filepath.Dir(d); d = filepath.Dir(d) {
		for i := range l.Projects {
			if l.Projects[i].Dir == d {
				return &l.Projects[i], false
			}
		}
		id := ReadID(d)
		if id == "" {
			continue
		}
		q := l.ByID(id)
		switch {
		case q == nil:
		case ReadID(q.Dir) != id:
			q.Dir = d
			return q, true
		case SameFolder(q.Dir, d):
			if real, err := filepath.EvalSymlinks(q.Dir); err == nil && real == q.Dir {
				return q, false // d is written with other capitals, on a Mac
			}
			q.Dir = d
			return q, true
		}
	}
	return nil, false
}
