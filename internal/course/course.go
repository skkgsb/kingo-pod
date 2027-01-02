// Package course is a kingo course: a folder that a teacher fills with
// material, a briefing and skills for the AI and the keys the course needs,
// and then builds into one signed file for the students (Skizze, "Kurs
// machen"; plan of step 3).
package course

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// SpecFile describes the course; it sits at the top of the course folder.
const SpecFile = "kingo-pod-course.toml"

// Folders are what a course brings into each student's project.
var Folders = []string{"course-material", "ai-briefing", "ai-skills", NotebooksFolder}

// NotebooksFolder holds the course's notebooks, for Jupyter, which opens
// the project's folder of that name (apps.App.Folder). There they are the
// student's to run and change (project.areas).
const NotebooksFolder = "notebooks"

// DataFolder holds the course's data for the database classroom, which
// stays out of the project: .sql files kingo runs and .csv files it loads
// into the table of their name, when the apps start the first time and
// when the student starts the course data anew (kingo undo, then the
// beginning; Skizze, "Kurs machen").
const DataFolder = "course-data"

// TemplatesFolder holds the course's templates for the apps, which stay
// out of the project too: app-templates/n8n/*.json and
// app-templates/langflow/*.json, workflows and flows as the apps' APIs
// give them. kingo puts them in at the apps' next start; a new version
// replaces a copy the student did not change, else it comes beside it as
// "… (course v3)" (Skizze, "Kurs machen", Runde 34).
const TemplatesFolder = "app-templates"

// PackageFiles are the files at a course's top that name its Python and
// JavaScript packages, for uv and pnpm (part T; Frank, 15 Dec 2026: "Ja").
// kingo puts them at the top of each project, where uv and pnpm look for
// them, writable and in git: uv add and pnpm add change them.
var PackageFiles = []string{"pyproject.toml", "uv.lock", "package.json", "pnpm-lock.yaml", "pnpm-workspace.yaml"}

// topFile says whether name is a file a course holds at its top: its
// kingo-pod-course.toml and its PackageFiles.
func topFile(name string) bool { return name == SpecFile || slices.Contains(PackageFiles, name) }

// Parts are the folders a course holds.
// And the folders its apps read (apps.App.CourseFolder): mail-case/, the
// case of the mail service (plan of step 6, part 6g).
var Parts = append(slices.Clone(Folders), slices.Concat([]string{DataFolder, TemplatesFolder, CommandsFolder}, apps.CourseFolders())...)

// Targets are who may use a key of the course: the agents, and the apps
// that take keys for models (apps.App.Keys: Langflow and n8n).
var Targets = append([]string{"agents"}, slices.Sorted(slices.Values(apps.KeyApps("")))...)

// later are the parts of kingo-course.toml that a later kingo brings: this
// kingo cannot do them yet (Skizze, "Kurs machen").
var later = map[string]string{
	"apps.more": "[apps] more", // with "+ Choose apps" in kingo apps, put off in part 4b (Frank, 1 Dec)
}

// Spec is what kingo-course.toml says.
type Spec struct {
	Title   string         `toml:"title"`
	Version string         `toml:"version"`
	Changes string         `toml:"changes"` // one sentence, shown when the version arrives
	Keys    map[string]Use `toml:"keys"`    // by kind: "openrouter"
	Ignore  Ignore         `toml:"gitignore"`
	// PortOffset moves the apps' ports: standard + offset (Skizze, "Ports").
	PortOffset int  `toml:"port-offset"`
	Apps       Apps `toml:"apps"`
	// Reset says what kingo undo offers to start anew, at "the beginning".
	Reset Reset `toml:"reset"`
	// Commands are the course's commands for the students' terminal, by
	// name: kingo mail runs commands/mail.sh (part 4i).
	Commands map[string]Command `toml:"commands"`
	// Programs are programs of the system that the course's work needs on
	// the laptop, by their command: ffmpeg (programs.go).
	Programs map[string]Program `toml:"programs"`
	// Agents says what the agents of the course's project get.
	Agents Agents `toml:"agents"`
}

// Agents are what a course gives the agents of its project. LibreOffice:
// as kp projects libreoffice on does, for every student of the course
// (part P; Frank, 15 Dec 2026: "Projekt-Schalter + Kurszeile").
// PermissionsInApps: what they may do in the course's apps, "limited" or
// "full", until a student chooses with kp projects
// agent-permissions-in-apps (Frank, 19 Dec 2026); "" is limited.
type Agents struct {
	LibreOffice bool `toml:"libreoffice"`
	// Search: they search the documents in the project's folder documents,
	// with the document search in a container of its own, until a student
	// chooses with kp search (plan 3, part B).
	Search            bool   `toml:"search"`
	PermissionsInApps string `toml:"permissions-in-apps"`
	// RightsInApps is PermissionsInApps as rc.32 named it, "limited" or
	// "yours"; Parse takes it as that.
	RightsInApps string `toml:"rights-in-apps"`
}

// Reset names the parts the student may start anew (Skizze, Runde 9: "Die
// Teile nennt das Paket, kingo liefert den Ablauf"). "everything" is always
// there. Without [reset], every part the course has.
type Reset struct {
	Parts []string `toml:"parts"`
}

// ResetParts are the parts that can start anew: "n8n", "langflow" and
// "course-data", as many as the course has, unless [reset] names fewer.
// hasData: the course has course data.
func (s Spec) ResetParts(hasData bool) []string {
	if s.Reset.Parts != nil {
		return s.Reset.Parts
	}
	return s.AnewParts(hasData)
}

// AnewParts are all the parts of the course that can start anew: its apps,
// and its course data if it has some (hasData). "the beginning" starts
// them all with "everything".
func (s Spec) AnewParts(hasData bool) []string {
	out := slices.DeleteFunc(slices.Clone(s.Apps.On), func(name string) bool { a, _ := apps.Lookup(name); return a.Anew == "" })
	if hasData {
		out = append(out, DataFolder)
	}
	return out
}

// Apps are the course's apps (plan of step 4). PostgreSQL always comes
// along.
type Apps struct {
	On   []string `toml:"on"`   // start with the course
	From string   `toml:"from"` // the app versions kingo <From> runs
	// Variants chooses an app's variant, by app:
	// jupyter = "project-packages" (part 6m; apps.App.Variants).
	Variants map[string]string `toml:"variants"`
	gone     string            // the variant that the file names, where Variants has the one in its place (apps.VariantNow)
	// MetabaseAI turns Metabase's AI on, Metabot (Frank, 19 Dec 2026:
	// "Kurszeile"); a key of the course's for "metabase" goes into it.
	MetabaseAI bool `toml:"metabase-ai"`
}

// HasApps reports whether the course has apps.
func (s Spec) HasApps() bool { return len(s.Apps.On) > 0 }

// HasApp reports whether the course runs the app name.
func (s Spec) HasApp(name string) bool { return slices.Contains(s.Apps.On, name) }

// Use says who uses a key of the course. With the OpenRouter key, the
// course may name the model its agents take (part 7q): Model, such as
// "openai/gpt-oss-20b"; without one, kingo-pod's (keys.KingoModel). Context
// is how many tokens that model holds: a student's kp needs it at each start,
// without asking OpenRouter. kp course build checks both there. A smaller
// Context makes the agents compact a session there; alone, without Model,
// it is for kingo-pod's model (part 8c; Frank, 8 Dec 2026: "idealerweise
// kann man das einstellen"). A preset (keys.IsPreset) needs no Context:
// keys.MinContext, the least that the agents take, holds for each model it
// may take (Frank, 30 Dec 2026: "ja, einfachere Fassung der Presets
// einbauen").
//
// A key of another provider names it (plan "Anbieter mit Adresse", part
// B): Name, how kp names it ("KT"), and Address, where each API it offers
// is, by the API's name, as the provider's docs give it (Frank, 13 Dec
// 2026: "Je API eine"): "anthropic" for Claude Code, "openai-chat" for
// OpenCode, "openai-responses" for Codex. Its agents need Model and
// Context then, which kp cannot look up there.
type Use struct {
	For     []string          `toml:"for"`
	Model   string            `toml:"model"`
	Context int               `toml:"context"`
	Name    string            `toml:"name"`
	Address map[string]string `toml:"address"`
}

// Named reports whether u names its provider by its address.
func (u Use) Named() bool { return len(u.Address) > 0 }

// Provider is the provider of the key kind: the one the course's line
// names by its addresses (Parse checked them), else the one kp knows of
// that kind.
func (s Spec) Provider(kind string) (provider.Provider, bool) {
	u := s.Keys[kind]
	if !u.Named() {
		return provider.Builtin(kind)
	}
	p, _ := provider.Named(kind, u.Name, u.Address)
	return p, true
}

// KindName is how kp names the provider of the key kind in a sentence:
// "KT" for a provider the course names, "OpenRouter" for one kp knows,
// else the kind itself.
func (s Spec) KindName(kind string) string {
	if u := s.Keys[kind]; u.Named() {
		return u.Name
	}
	return keys.KindName(kind)
}

// KeyName is the name kp gives the key of the provider named for the
// course c, which the workbooks and kp's own hints use: "OpenRouter
// ai-mba-2027 key", "KT ai-mba-2027 key" (Frank, 12 Dec 2026: "Mit dem
// Kursnamen").
func KeyName(named, c string) string { return named + " " + c + " key" }

// CourseKeyName is the name kp gives the key of the kind for the course c
// (KeyName), when the key is the course's own: OpenRouter's, which the
// course pays, and a provider's the course names by its address, which
// only the course says where it goes.
func (s Spec) CourseKeyName(kind, c string) (string, bool) {
	if kind != provider.OpenRouter.Kind && !s.Keys[kind].Named() {
		return "", false
	}
	return KeyName(s.KindName(kind), c), true
}

// Ignore holds the course's lines for each project's .gitignore.
type Ignore struct {
	Lines []string `toml:"lines"`
}

// checkModel says whether the model or the context in the line of the key
// kind can be one: only the OpenRouter key's or a named provider's, for the
// agents, a model with its context; at OpenRouter as keys.Model.Check
// takes it. The agents of a named provider need both: kp cannot look them
// up there.
func checkModel(kind string, use Use) error {
	agents := slices.Contains(use.For, "agents")
	noContext := "the key %s names the model %s, but not how many tokens it holds. Write it beside the model, such as context = 131072. "
	if use.Named() && agents {
		switch {
		case use.Model == "":
			return fmt.Errorf("the key %s is for the agents, but its line does not name the model they take at %s. Write its ID from %s's list of models, such as model = \"deepseek-chat\". kp cannot look it up there", kind, use.Name, use.Name)
		case use.Context == 0:
			return fmt.Errorf(noContext+"kp cannot look it up at %s", kind, use.Model, use.Name)
		}
		return use.model().CheckAt(use.Name)
	}
	switch {
	case use.Model == "" && use.Context == 0:
		return nil
	case kind != provider.OpenRouter.Kind && !use.Named():
		return fmt.Errorf("only the key openrouter, or a key whose line names the address of its provider, can name a model or a context for the agents, not the key %s", kind)
	case !agents:
		return fmt.Errorf(`the key %s names a model or a context for the agents, but it is not for the agents. Add them: for = ["agents", …]`, kind)
	case use.Context == 0 && !use.barePreset():
		return fmt.Errorf(noContext+"kp course build checks it at OpenRouter", kind, use.Model)
	}
	return use.model().Check()
}

// forN8n reports whether n8n can take the key of the kind: a provider its
// line names must speak an API n8n has a credential for (apps.N8nAPI). A
// line without one stays as it was.
func forN8n(s Spec, kind string) bool {
	p, _ := s.Provider(kind)
	api, _ := apps.N8nAPI(p)
	return !s.Keys[kind].Named() || api != ""
}

// forHermes reports whether Hermes can take the key of the kind
// (apps.HermesTakes), with the model its line names: one only a line for
// the agents can name (checkModel).
func forHermes(s Spec, kind string) bool {
	p, _ := s.Provider(kind)
	return apps.HermesTakes(p, s.Keys[kind].Model)
}

// forMetabase reports whether Metabase's AI can take the key of the kind
// (apps.MetabaseTakes).
func forMetabase(s Spec, kind string) bool {
	p, _ := s.Provider(kind)
	return apps.MetabaseTakes(p)
}

// forAgents reports whether the agents can use a key of the kind: its
// provider, one kp knows or the one the line names, speaks an agent's API.
func forAgents(s Spec, kind string) bool {
	p, ok := s.Provider(kind)
	return ok && p.ForAgents()
}

// checkNamed checks the provider that the line of the key kind names (Use):
// the name, the APIs and their addresses. names are the names of the
// providers before it in the course, which none may take twice: two keys
// of one name would be one key for kp.
func checkNamed(kind string, use Use, names map[string]bool, lines lineMap) error {
	fail := lines.fail
	known, builtin := provider.Builtin(kind)
	switch {
	case !use.Named() && use.Name != "":
		return fail(fmt.Sprintf(`the key %s has a name, but no address. A name is for the provider whose address the line names, such as address.openai-chat = "https://api.example.com/v1"`, kind), "keys", kind, "name")
	case !use.Named():
		return nil
	case builtin:
		return fail(fmt.Sprintf("the key %s names an address, but kingo-pod knows the address of %s itself. Take address and name out of its line, or give the key another kind", kind, known.Name), "keys", kind, "address")
	case use.Name == "":
		return fail(fmt.Sprintf(`the key %s names the address of its provider, but not its name. Write it, such as name = "KT". kingo-pod names the course key after it: "KT <course> key"`, kind), "keys", kind)
	case use.Name != strings.Join(strings.Fields(use.Name), " "):
		// kp shows the name as it is, and finds a key by its ID
		return fail(fmt.Sprintf("the name %q of the key %s has a space at its start or end, or two in a row. Write it with single spaces", use.Name, kind), "keys", kind, "name")
	}
	if err := keys.CheckName(use.Name); err != nil {
		return fail(fmt.Sprintf("the name of the key %s: %v", kind, err), "keys", kind, "name")
	}
	id := keys.ID(use.Name)
	switch {
	case slices.ContainsFunc(provider.Builtins(), func(p provider.Provider) bool { return keys.ID(p.Name) == id }):
		return fail(fmt.Sprintf("the key %s takes the name %s, which is kingo-pod's name for a provider it knows. Give the provider of the key %s its own name", kind, use.Name, kind), "keys", kind, "name")
	case names[id]:
		return fail(fmt.Sprintf("the key %s takes the name %s, which another key of the course has. Give each provider its own name", kind, use.Name), "keys", kind, "name")
	}
	names[id] = true
	var bad *provider.AddressError
	if _, err := provider.Named(kind, use.Name, use.Address); errors.As(err, &bad) {
		return fail(fmt.Sprintf("the key %s: %v", kind, err), "keys", kind, "address", bad.API)
	}
	return nil
}

// model is the model u names, with its context: kingo-pod's own, by its
// ID, for a context alone; the zero Model for neither; a preset of
// OpenRouter's with keys.MinContext when the line names no context.
func (u Use) model() keys.Model {
	if u.barePreset() {
		return keys.Model{ID: u.Model, Context: keys.MinContext}
	}
	if u.Model == "" && u.Context != 0 {
		return keys.Model{ID: keys.KingoModel, Name: keys.KingoModelName, Context: u.Context}
	}
	return keys.Model{ID: u.Model, Context: u.Context}
}

// Model is the model the course names for its agents, with its context;
// the zero Model for kingo-pod's own (part 7q), and kingo-pod's by its ID
// for a context alone (part 8c).
func (s Spec) Model() keys.Model { return s.ModelOf(provider.OpenRouter.Kind) }

// ModelOf is the model the line of the key kind names, with its context,
// as Model says it: for a provider the course names, its model at that
// provider (Parse made sure the line names one for the agents).
func (s Spec) ModelOf(kind string) keys.Model { return s.Keys[kind].model() }

// Course is a course folder and what its kingo-course.toml says.
type Course struct {
	Name string // the folder's name (Skizze, Runde 18: "name ist ordner")
	Dir  string
	Spec
}

// Load reads the course in dir.
func Load(dir string) (*Course, error) {
	name := filepath.Base(dir)
	if err := CheckName(name); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(dir, SpecFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s has no %s, so it is no course. Make one with: kp course new <folder>", dir, SpecFile)
	}
	if err != nil {
		return nil, err
	}
	s, err := Parse(data)
	if err != nil {
		return nil, err
	}
	// only here, not in Parse: a course that a student has goes on, and its
	// teacher learns what to write at the next build or preview
	if s.Apps.gone != "" {
		return nil, positions(data).fail(fmt.Sprintf(`variants in [apps] chooses the variant %q of "jupyter", which kingo-pod no longer has. Write variants = { jupyter = %q }, and name every package that your notebooks import in pyproject.toml, such as tensorflow and "numpy<2.6". The guide says how: https://skkgsb.github.io/kingo-pod/teacher-guide/a-course-with-python-notebooks/`, s.Apps.gone, apps.ProjectPackages), "apps", "variants")
	}
	// the name of a named provider goes into the name of the course key,
	// which kp numbers when it is taken ("… key 2"): it must fit there
	for _, kind := range slices.Sorted(maps.Keys(s.Keys)) {
		u := s.Keys[kind]
		if !u.Named() {
			continue
		}
		if err := keys.CheckName(KeyName(u.Name, name) + " 99"); err != nil {
			most := keys.MaxName - len(KeyName("", name)) - len(" 99")
			return nil, positions(data).fail(fmt.Sprintf("the name %s of the key %s is too long for this course. kingo-pod names the key %q, with a number when that name is taken, so the name of a provider has at most %d characters here", u.Name, kind, KeyName(u.Name, name), most), "keys", kind, "name")
		}
	}
	return &Course{Name: name, Dir: dir, Spec: s}, nil
}

// barePreset reports whether u names a preset of OpenRouter's without a
// context.
func (u Use) barePreset() bool { return !u.Named() && u.Context == 0 && keys.IsPreset(u.Model) }

// LaterError says that kingo-course.toml holds a part that comes with a
// later kingo (Field: "[apps]"), or one that kingo does not know at all.
// A student's kingo says "needs a newer kingo" for it (plan of step 3).
type LaterError struct {
	Line  int
	Field string
	Known bool   // a part of a later kingo, not a typing slip
	What  string // all of the message after the line, if not the usual one
}

func (e *LaterError) Error() string {
	if e.What != "" {
		return at(e.Line, e.What)
	}
	if e.Known {
		return at(e.Line, fmt.Sprintf("%s comes with a later kingo-pod. This kingo-pod cannot do it yet. Put # in front of its lines for now", e.Field))
	}
	return at(e.Line, fmt.Sprintf("kingo-pod does not know %q. Check how it is spelled. A newer kingo-pod may know it. To get the newest kingo-pod, run: kp update", e.Field))
}

// at puts the file and the line in front of msg: "on line 7 of
// kingo-pod-course.toml, …".
func at(line int, msg string) string {
	if line <= 0 {
		return "in " + SpecFile + ", " + msg
	}
	return fmt.Sprintf("on line %d of %s, %s", line, SpecFile, msg)
}

// Parse reads and checks kingo-course.toml. Each error names its line.
func Parse(data []byte) (Spec, error) {
	var s Spec
	if err := decodeStrict(data, &s); err != nil {
		var strict *toml.StrictMissingError
		if errors.As(err, &strict) && len(strict.Errors) > 0 {
			e := strict.Errors[0]
			row, _ := e.Position()
			field := positions(data).named(row, e.Key())
			name, ok := later[strings.Join(e.Key(), ".")]
			if !ok {
				name, ok = later[e.Key()[0]]
			}
			if ok {
				return s, &LaterError{Line: row, Field: name, Known: true}
			}
			return s, &LaterError{Line: row, Field: field}
		}
		var bad *toml.DecodeError
		if errors.As(err, &bad) {
			row, _ := bad.Position()
			msg := strings.TrimPrefix(bad.Error(), "toml: ")
			switch {
			case strings.HasPrefix(msg, "cannot decode TOML") && len(bad.Key()) >= 2 && bad.Key()[0] == "keys" && strings.HasSuffix(msg, "Use.Address of type map[string]string"):
				// go-toml names the key in a line of [keys] without "address"
				msg = fmt.Sprintf(`write the address of the key %s for each API the provider offers, such as address.openai-chat = "https://api.example.com/v1"`, bad.Key()[1])
			case strings.HasPrefix(msg, "cannot decode TOML") && len(bad.Key()) == 2 && bad.Key()[0] == "commands":
				name := bad.Key()[1]
				msg = fmt.Sprintf(`write [commands] %s like this: %s = { run = "%s/%s.sh", about = "what it does" }`, name, name, CommandsFolder, name)
			case strings.HasPrefix(msg, "cannot decode TOML") && len(bad.Key()) > 0 && bad.Key()[0] == "programs":
				msg = `write [programs] on a line of its own, and below it a line for each program, such as ffmpeg = {} or ffmpeg = { about = "cut the videos" }`
			case strings.HasPrefix(msg, "cannot decode TOML") && len(bad.Key()) > 0:
				msg = "the value of " + strings.Join(bad.Key(), ".") + ` has the wrong kind. Text goes in quotes, such as "1.0.0", and a list goes in [ ]`
			default:
				msg = "kingo-pod cannot read this line. The TOML reader says: " + msg
			}
			return s, errors.New(at(row, msg))
		}
		return s, errors.New(at(0, err.Error()))
	}
	lines := positions(data)
	fail := lines.fail

	if err := CheckText(s.Title, 80); err != nil {
		return s, fail("the title "+err.Error(), "title")
	}
	switch {
	case s.Version == "":
		return s, fail(`the version is missing. Write one, for example version = "1.0.0"`, "version")
	case !validVersion(s.Version):
		return s, fail(fmt.Sprintf("the version %q is not a version like 1.0.0 or 1.2.3", s.Version), "version")
	}
	if err := CheckText(s.Changes, 300); err != nil {
		return s, fail("the sentence in changes "+err.Error()+". Write one sentence there on what is new in this version", "changes")
	}

	if len(s.Keys) > 20 {
		return s, fail("[keys] names more than 20 keys. A course may have at most 20", "keys")
	}
	names := map[string]bool{}
	for _, kind := range slices.Sorted(maps.Keys(s.Keys)) {
		use := s.Keys[kind]
		if err := keys.CheckKind(kind); err != nil {
			return s, fail(err.Error(), "keys", kind)
		}
		if err := checkNamed(kind, use, names, lines); err != nil {
			return s, err
		}
		if len(use.For) == 0 {
			return s, fail(fmt.Sprintf(`say who uses the key %s, for example %s = { for = ["agents"] }`, kind, kind), "keys", kind)
		}
		for i, t := range use.For {
			switch {
			case !slices.Contains(Targets, t):
				return s, fail(fmt.Sprintf("the key %s is for %q, which kingo-pod does not know. A key can be for one of these: %s", kind, t, strings.Join(quoted(Targets), ", ")), "keys", kind, "for")
			case slices.Contains(use.For[:i], t):
				return s, fail(fmt.Sprintf("the key %s names %q twice", kind, t), "keys", kind, "for")
			case t == "agents" && !forAgents(s, kind):
				return s, fail(fmt.Sprintf(`kingo-pod knows no provider of the kind %s for the agents. It knows %s. For another provider, name it and the address of each API it offers in the line of the key, such as name = "KT" and address.openai-chat = "https://api.example.com/v1"`, kind, strings.Join(keys.ForAgents, " and ")), "keys", kind, "for")
			case t == "n8n" && !forN8n(s, kind):
				return s, fail(fmt.Sprintf("n8n takes the key %s only at the address of %s (address.%s) or of %s (address.%s), and its line names neither",
					kind, provider.Chat.Title(), provider.Chat, provider.Messages.Title(), provider.Messages), "keys", kind, "for")
			case t == "metabase" && !forMetabase(s, kind):
				return s, fail(fmt.Sprintf("Metabase takes a key of OpenRouter or Anthropic for its AI, and the key %s is neither", kind), "keys", kind, "for")
			case t == "metabase" && !s.Apps.MetabaseAI:
				return s, fail(fmt.Sprintf(`the key %s is for Metabase, whose AI is off. Turn it on with metabase-ai = true in [apps], or take "metabase" out`, kind), "keys", kind, "for")
			case t == "hermes" && !forHermes(s, kind):
				return s, fail(fmt.Sprintf(`Hermes takes a key of OpenRouter or Anthropic, or one at the address of %s (address.%s) whose line is for the agents too, as Hermes takes the model named there: for = ["agents", "hermes"]. The key %s is neither`,
					provider.Chat.Title(), provider.Chat, kind), "keys", kind, "for")
			}
		}
		if err := checkModel(kind, use); err != nil {
			return s, fail(err.Error(), "keys", kind)
		}
	}

	for a, v := range s.Apps.Variants {
		if now := apps.VariantNow(a, v); now != v {
			s.Apps.Variants[a], s.Apps.gone = now, v
		}
	}
	if err := checkApps(s, lines); err != nil {
		return s, err
	}
	name := "permissions-in-apps" // the line, for errors
	if s.Agents.PermissionsInApps == "" && s.Agents.RightsInApps != "" {
		name = "rights-in-apps"
	}
	s.Agents.PermissionsInApps, s.Agents.RightsInApps = apps.FromRC32(s.Agents.PermissionsInApps, s.Agents.RightsInApps), ""
	if r := s.Agents.PermissionsInApps; r != "" {
		if _, err := apps.ParseRights(r); err != nil {
			return s, fail(fmt.Sprintf(`%s is "limited" or "full", not %q`, name, r), "agents", name)
		}
		if !s.HasApps() {
			return s, fail(name+" says what the agents may do in the course's apps, and the course has none. Take the line out, or name the apps in [apps] on", "agents", name)
		}
	}
	if err := checkReset(s, lines); err != nil {
		return s, err
	}
	if err := checkCommands(s, lines); err != nil {
		return s, err
	}
	if err := checkPrograms(s, lines); err != nil {
		return s, err
	}

	if len(s.Ignore.Lines) > 200 {
		return s, fail("[gitignore] has more than 200 lines. It may have at most 200", "gitignore", "lines")
	}
	for _, l := range s.Ignore.Lines {
		switch {
		case strings.TrimSpace(l) == "":
			return s, fail("[gitignore] has an empty line. Take it out", "gitignore", "lines")
		case strings.HasPrefix(strings.TrimSpace(l), "!"):
			return s, fail(fmt.Sprintf("the line %q in [gitignore] starts with !. Such a line would bring files back into git, maybe .env, so kingo-pod does not take it", l), "gitignore", "lines")
		case strings.HasPrefix(strings.TrimSpace(l), "# kingo-pod"):
			return s, fail(fmt.Sprintf("the line %q in [gitignore] starts like the lines that kingo-pod marks as its own. Write it another way", l), "gitignore", "lines")
		case len(l) > 200:
			return s, fail("a line in [gitignore] has more than 200 characters", "gitignore", "lines")
		case strings.ContainsFunc(l, hidden):
			return s, fail(fmt.Sprintf("the line %q in [gitignore] holds a character that does not show, such as a line break", l), "gitignore", "lines")
		}
	}
	return s, nil
}

// checkApps checks [apps] and port-offset. A set of app versions this
// kingo does not know is a LaterError: a student's kingo says "needs a
// newer kingo".
func checkApps(s Spec, lines lineMap) error {
	fail := lines.fail
	if !s.HasApps() {
		if s.Apps.From != "" {
			return fail(`[apps] has from, but it names no apps. Name them, for example on = ["n8n", "langflow"]`, "apps", "from")
		}
		return nil
	}
	// the set first: it says which apps there are
	switch {
	case s.Apps.From == "":
		return fail(fmt.Sprintf(`from is missing in [apps]. It names the app versions that the course runs, for example from = %q`, apps.Latest()), "apps")
	case !validVersion(s.Apps.From):
		return fail(fmt.Sprintf("from in [apps] says %q, which is not a version of kingo-pod like 2.0.0", s.Apps.From), "apps", "from")
	case !apps.HasSet(s.Apps.From):
		return &LaterError{Line: lines.of("apps", "from"), Known: true,
			What: fmt.Sprintf("from in [apps] names the app versions of kingo-pod %s, but this kingo-pod does not know them. It knows those of kingo-pod %s. If you meant a newer kingo-pod, get it with: kp update",
				s.Apps.From, strings.Join(apps.Sets(), ", "))}
	}
	choosable := apps.Choosable(s.Apps.From)
	for i, a := range s.Apps.On {
		switch {
		case a == "postgres":
			return fail(`on in [apps] names "postgres", but PostgreSQL always comes along. Take "postgres" out`, "apps", "on")
		case !slices.Contains(choosable, a):
			return fail(fmt.Sprintf("on in [apps] names the app %q, but the app versions of kingo-pod %s have no such app. They have %s", a, s.Apps.From, strings.Join(quoted(choosable), ", ")), "apps", "on")
		case slices.Contains(s.Apps.On[:i], a):
			return fail(fmt.Sprintf("on in [apps] names %q twice", a), "apps", "on")
		}
	}
	// a variant of an app the course has, which the set has (part 6m)
	for _, a := range slices.Sorted(maps.Keys(s.Apps.Variants)) {
		v, have := s.Apps.Variants[a], apps.VariantsOf(s.Apps.From, a)
		switch {
		case !slices.Contains(s.Apps.On, a):
			return fail(fmt.Sprintf("variants in [apps] chooses a variant of %q, but on does not name that app", a), "apps", "variants")
		case len(have) == 0:
			return fail(fmt.Sprintf("variants in [apps] chooses the variant %q of %q, but the app versions of kingo-pod %s have no variants of that app", v, a, s.Apps.From), "apps", "variants")
		case !slices.Contains(have, v):
			return fail(fmt.Sprintf("variants in [apps] chooses the variant %q of %q, but the app versions of kingo-pod %s have only %s", v, a, s.Apps.From, strings.Join(quoted(have), ", ")), "apps", "variants")
		}
	}
	if s.Apps.MetabaseAI && !s.HasApp("metabase") {
		return fail(`metabase-ai in [apps] turns on Metabase's AI, but on does not name "metabase"`, "apps", "metabase-ai")
	}
	if s.PortOffset <= 0 || s.PortOffset > apps.MaxOffset {
		where := []string{"port-offset"}
		if s.PortOffset == 0 { // missing: the line of [apps]
			where = []string{"apps"}
		}
		return fail(fmt.Sprintf("a course with apps needs a port-offset from 1 to %d, so that its ports do not meet the ports of other courses. kp course new writes one", apps.MaxOffset), where...)
	}
	return nil
}

// checkReset checks [reset] parts: what the course's apps hold.
func checkReset(s Spec, lines lineMap) error {
	fail := lines.fail
	if s.Reset.Parts == nil {
		return nil
	}
	if !s.HasApps() {
		return fail(`the course has [reset], but a course without apps has nothing to start anew. Take [reset] out, or name the apps in [apps]`, "reset")
	}
	for i, p := range s.Reset.Parts {
		switch {
		case p == "everything":
			return fail(`parts in [reset] names "everything", but "everything" is always there. Take it out`, "reset", "parts")
		case !slices.Contains(s.AnewParts(true), p):
			return fail(fmt.Sprintf("parts in [reset] names %q, which is not a part of this course. It may name %s", p, strings.Join(quoted(s.AnewParts(true)), ", ")), "reset", "parts")
		case slices.Contains(s.Reset.Parts[:i], p):
			return fail(fmt.Sprintf("parts in [reset] names %q twice", p), "reset", "parts")
		}
	}
	return nil
}

// PreviewSuffix names the copy of a course that kingo course preview puts
// into its preview project, and that project: "<course>-preview", so that
// it never touches a real project of the course (Skizze, Runde 34, K;
// Frank, 30 Nov: "preview" rather than "try").
const PreviewSuffix = "-preview"

// IsPreview says whether name is such a copy.
func IsPreview(name string) bool { return strings.HasSuffix(name, PreviewSuffix) }

// CheckName says whether name can be a course's name: a to z, 0 to 9 and
// hyphens, from a letter to a letter or digit, at most 28 characters (plan
// of step 3, gap 1), not ending in -preview, and none of kingo's commands. The first letter gives the
// course's ports (Skizze, "Ports").
func CheckName(name string) error {
	ok := len(name) >= 2 && len(name) <= 28 && name[0] >= 'a' && name[0] <= 'z' &&
		name[len(name)-1] != '-' && !IsPreview(name) && !strings.Contains(name, "--")
	if slices.Contains(KingoCommands, name) {
		// kingo ai-mba-2027 mail names the course: none is called like a
		// command of kingo (Skizze, "Befehle": "kein Kurs heißt wie ein Befehl")
		return fmt.Errorf("%q cannot be the name of a course, because kingo-pod has a command of that name. Name the folder another way, for example ai-mba-2027", name)
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			ok = false
		}
	}
	if ok {
		return nil
	}
	return fmt.Errorf("%q cannot be the name of a course. The name of a course is the name of its folder. "+
		"It has 2 to 28 characters: a to z, 0 to 9 and -. It starts with a letter and does not end in -preview. An example is ai-mba-2027", name)
}

// CheckText says whether s can be a line that kingo shows: not empty, at
// most max characters, and nothing that does not show or that turns text
// around, so that a course cannot hide or fake a part of what kingo says.
// Its error goes after the name of the line: "the title is missing".
func CheckText(s string, max int) error {
	switch {
	case strings.TrimSpace(s) == "":
		return errors.New("is missing")
	case !utf8.ValidString(s):
		return errors.New("is not valid UTF-8 text")
	case utf8.RuneCountInString(s) > max:
		return fmt.Errorf("is longer than %d characters", max)
	case strings.ContainsFunc(s, hidden):
		return errors.New("holds a character that does not show, such as a line break")
	}
	return nil
}

// hidden is a character that does not show as itself in a terminal: a
// control character (line break, escape) or a format character (U+202E
// turns the text after it around).
func hidden(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }

func quoted(list []string) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = fmt.Sprintf("%q", s)
	}
	return out
}

// lineMap knows the line of each key in kingo-course.toml: "title",
// "keys.openrouter", "keys.openrouter.for".
type lineMap map[string]int

// of is the line of the key, or of the nearest table around it.
func (m lineMap) of(key ...string) int {
	for n := len(key); n > 0; n-- {
		if l, ok := m[strings.Join(key[:n], ".")]; ok {
			return l
		}
	}
	return 0
}

// fail is the error msg at the line of the key.
func (m lineMap) fail(msg string, key ...string) error { return errors.New(at(m.of(key...), msg)) }

// named is the full name of the key on line row whose name ends like key.
// go-toml leaves out the key in a table of tables ("keys.name" for
// "keys.openrouter.name").
func (m lineMap) named(row int, key []string) string {
	best := strings.Join(key, ".")
	last := "." + key[len(key)-1]
	for name, l := range m {
		if l == row && strings.HasSuffix(name, last) && len(name) > len(best) {
			best = name
		}
	}
	return best
}

// positions reads where each key stands, with go-toml's parser (the
// decoder knows only where it failed).
func positions(data []byte) lineMap {
	m := lineMap{}
	var p unstable.Parser
	p.Reset(data)
	var table []string
	var add func(prefix []string, n *unstable.Node)
	add = func(prefix []string, n *unstable.Node) {
		key, line := names(&p, n.Key())
		full := slices.Concat(prefix, key)
		for i := range full {
			if _, ok := m[strings.Join(full[:i+1], ".")]; !ok {
				m[strings.Join(full[:i+1], ".")] = line
			}
		}
		if v := n.Value(); v != nil && v.Kind == unstable.InlineTable {
			for c := v.Children(); c.Next(); {
				if c.Node().Kind == unstable.KeyValue {
					add(full, c.Node())
				}
			}
		}
	}
	for p.NextExpression() {
		e := p.Expression()
		switch e.Kind {
		case unstable.Table, unstable.ArrayTable:
			var line int
			table, line = names(&p, e.Key())
			if _, ok := m[strings.Join(table, ".")]; !ok && len(table) > 0 {
				m[strings.Join(table, ".")] = line
			}
		case unstable.KeyValue:
			add(table, e)
		}
	}
	return m
}

// names are the parts of a key and the line it starts on.
func names(p *unstable.Parser, it unstable.Iterator) ([]string, int) {
	var parts []string
	line := 0
	for it.Next() {
		n := it.Node()
		if line == 0 {
			line = p.Shape(n.Raw).Start.Line
		}
		parts = append(parts, string(n.Data))
	}
	return parts, line
}
