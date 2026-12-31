package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

// The model of a key (part 7q; Frank, 6 Dec 2026: "Am Key"; code review
// of 7q). A course key, the key kp names after its course ("OpenRouter
// ai-mba-2027 key", or "OpenRouter ai-mba-2027 key 2", courseKeyName) and
// tells students to use, takes the course's model: the model of the course
// whose project takes it, else of the course it is named after, else of
// the one course on the laptop; the course pays, so the student cannot
// change it. Every other
// OpenRouter key is the student's own: the model chosen for it
// (models.toml) counts everywhere; without one it takes the course's
// model in a course's project and kingo-pod's own (keys.KingoModel)
// elsewhere. A course names its model in the line of its OpenRouter key.
//
// A key of another kind than kp knows goes to the provider a course on
// this laptop names for that kind by its addresses, with the model the
// course names for it (plan "Anbieter mit Adresse", part C): the course
// whose project takes the key in the project at hand, else the course it
// is named after ("KT ai-mba-2027 key"), else a course whose project
// takes it, else the one course here that names such a provider. Two
// courses may each name the kind kt for another server; the key of each
// goes to its own. A key of one's own at a provider the student named by
// its addresses (kp keys add --address, part D) goes there, with the model
// named with it, before any course's.

// courseKeyName is the name kp gives the OpenRouter key of the course c,
// and the one the workbooks and kp's own hints use: "OpenRouter
// ai-mba-2027 key" (course.KeyName; Frank, 12 Dec 2026: "Mit dem
// Kursnamen"; "OpenRouter course key" read like a placeholder). The names
// before, "course key" (up to 2.0.0-rc.21) and "OpenRouter course key" (11
// Dec 2026), name a course key too, for every course (courseKeyID).
func courseKeyName(c string) string { return course.KeyName(provider.OpenRouter.Name, c) }

// ownKeyName is the name kp proposes for an OpenRouter key of one's own
// (Frank, 11 Dec 2026): a key named like the course key takes the
// course's model, or kingo-pod's without a course, and no other.
const ownKeyName = "my own OpenRouter key"

// keyNameFor is the name kp proposes for a new OpenRouter key: the course
// key's of the first course on this laptop (courseNames) that has no
// OpenRouter key under its name yet, else ownKeyName, as it is once a key
// has a name from before, which counts for every course; numbered when it
// is taken (freeName).
// The project at hand does not count: a course key works in every project,
// and kp status names the same key as kpc in any folder.
func (a *App) keyNameFor(f *keys.File) string {
	named := map[string]bool{}
	for _, k := range f.Keys {
		c, ok := namedAfter(k.Name)
		switch {
		case !ok || k.Kind != "openrouter":
		case c == "": // a name from before counts for every course
			return freeName(f, ownKeyName)
		default:
			named[c] = true
		}
	}
	for _, c := range a.courseNames() {
		if !named[c] {
			return freeName(f, courseKeyName(c))
		}
	}
	return freeName(f, ownKeyName)
}

// courseNames are the courses kp installed, in the order it installed
// them (courses.toml), as far as they count for a course key (hasCourse),
// so that a name kp proposes is one; when kp cannot read that list, the
// folders of courses, by name. A teacher's preview and a folder kp is
// filling (its name starts with a dot) are no course names.
func (a *App) courseNames() []string {
	var names []string
	if list, err := course.LoadInstalls(a.Places.CoursesFile()); err == nil {
		for _, in := range list.Courses {
			names = append(names, in.Name)
		}
	} else {
		entries, _ := os.ReadDir(a.Places.Courses())
		for _, e := range entries {
			names = append(names, e.Name())
		}
	}
	return slices.DeleteFunc(names, func(c string) bool { return course.CheckName(c) != nil || !a.hasCourse(c) })
}

// noKeyYet is the text about a missing key that kpc and kp status share.
func (a *App) noKeyYet(f *keys.File) string { return "have no key for the model yet. " + a.addOne(f) }

// noKeysYet says that the student has no key at all.
func (a *App) noKeysYet(f *keys.File) string { return "You have no keys yet. " + a.addOne(f) }

// addOne is the advice after a missing key: the line that adds one.
func (a *App) addOne(f *keys.File) string { return "Add one: " + addKey(a.keyNameFor(f)) }

// addKey is the command that adds a key named name.
func addKey(name string) string { return fmt.Sprintf("kp keys add %q", name) }

// courseKeyID: a course key's ID, numbered as freeName numbers them:
// "openrouter-<course>-key", or a name from before (no course).
var courseKeyID = regexp.MustCompile(`^(?:course-key|openrouter-course-key|openrouter-([a-z0-9-]+)-key)(?:-[0-9]+)?$`)

// namedAfter reads name as a course key's: ok for such a name, and c the
// course it is named after ("" for a name from before).
func namedAfter(name string) (c string, ok bool) {
	m := courseKeyID.FindStringSubmatch(keys.ID(name))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// keyCourse says whether name is a course key's, and the folder of the
// course it is named after: the course's, else its preview's, as has
// finds them (hasCourse; "" for a name from before). "OpenRouter <course>
// key" counts only for a course on this laptop: a key of one's own such as
// "OpenRouter work key" stays one's own.
func keyCourse(name string, has func(folder string) bool) (string, bool) {
	c, ok := namedAfter(name)
	if !ok || c == "" {
		return "", ok
	}
	for _, at := range []string{c, c + course.PreviewSuffix} {
		if has(at) {
			return at, true
		}
	}
	return "", false
}

// hasCourse: kp keeps a course in the folder at (a course's, or a
// teacher's preview's): the folder holds a version (course.Newest), also
// one that cannot be read, or it is a folder kp cannot look into; either
// way its key stays the course's. A folder without a version is no
// course: kp install removes the one a first install leaves after a
// wrong password or a no, but not when the install is killed, nor what a
// kp before 12 Dec 2026 left.
func (a *App) hasCourse(at string) bool {
	v, err := course.Newest(a.Places.Courses(), at)
	return v != "" || err != nil && isDir(a.Places.Course(at))
}

// isCourseKey reports whether name is a course key's name.
func (a *App) isCourseKey(name string) bool {
	_, ok := keyCourse(name, a.hasCourse)
	return ok
}

// modelFrom is where the model of a key comes from.
type modelFrom int

const (
	noModel     modelFrom = iota // not an OpenRouter key
	fromKingo                    // kingo-pod's own: a key of one's own without a choice, outside a course's project
	fromChoice                   // the student's choice for the key
	fromCourse                   // the model or provider comes from a course (Course; "" while no course takes it); whose the key is: coursesKey
	fromProject                  // a key of one's own without a choice, in the project of the course Course
	fromBroken                   // unknown: models.toml cannot be read
	fromAddress                  // a key of one's own at the provider the student named, with the model named with it (models.toml)
	fromLost                     // a model on this laptop whose model server models.toml no longer names (lostLocal)
)

// keyModel is the model the agents take with an OpenRouter key, and
// where it comes from.
type keyModel struct {
	keys.Model // the zero Model: kingo-pod's own, keys.KingoModel (keys.Model)
	From       modelFrom
	Course     string
	// CourseErr: the course Course is on this laptop, but kp cannot read
	// its newest version, so the model it names is unknown; kpc stops a
	// start with the course's key then (Frank, 12 Dec 2026)
	CourseErr error
	// Provider is the provider of a key of a kind that kp does not know
	// (named): the one the course Course names (fromCourse), or the one
	// the student named (fromAddress); the zero Provider for OpenRouter's
	// and Anthropic's keys, and for a key no one here names a provider for.
	Provider provider.Provider
}

// String is the model as the student reads it.
func (m keyModel) String() string {
	switch {
	case m.From == fromBroken:
		return "the model that models.toml names, which kingo-pod cannot read"
	case m.From == fromLost:
		return "a model on this laptop that models.toml no longer names"
	case m.CourseErr != nil:
		return "unknown while kingo-pod cannot read the course"
	case m.ID == "":
		return keys.KingoModelName
	case m.Name != "":
		return m.Name
	}
	return m.ID
}

// words say which model the agents take with a key, for the list of
// keys: "model GLM 5.3 Flash, the course ai-mba-2027's"; "" for a key
// of another kind.
func (m keyModel) words() string {
	if m.From == noModel {
		return ""
	}
	return "model " + m.which()
}

// which says the model and where it comes from: "GLM 5.3 Flash, the
// course ai-mba-2027's".
func (m keyModel) which() string {
	switch m.From {
	case fromBroken:
		return "unknown: kingo-pod cannot read models.toml"
	case fromCourse:
		if m.CourseErr != nil {
			return fmt.Sprintf("unknown: kingo-pod cannot read the course %s", m.Course)
		}
		if m.Course != "" {
			return fmt.Sprintf("%s, the course %s's", m, m.Course)
		}
		return fmt.Sprintf("%s, the course's", m)
	case fromKingo:
		return fmt.Sprintf("%s, or the course's in its project", m)
	case fromAddress:
		if m.Provider.Local {
			return fmt.Sprintf("%s on this laptop, at %s", m, portList(m.Provider.Ports()))
		}
		return fmt.Sprintf("%s at %s", m, andList(m.Provider.Hosts()))
	}
	return m.String() + m.took()
}

// took is what kp knows of the model behind a preset the student chose:
// ", z-ai/glm-5.3-flash when kingo-pod tried it" (keys.Model.Answered); ""
// for a model, and for a preset whose answers named none.
func (m keyModel) took() string {
	if m.Answered == "" {
		return ""
	}
	return ", " + m.Answered + " when kingo-pod tried it"
}

// portList names the ports of a model server on this laptop: "port
// 11434", "ports 1234 and 8080".
func portList(ports []int) string {
	s := make([]string, len(ports))
	for i, n := range ports {
		s[i] = strconv.Itoa(n)
	}
	if len(s) == 1 {
		return "port " + s[0]
	}
	return "ports " + andList(s)
}

// fixed reports whether the student cannot choose the model of the key:
// the course's, or one on this laptop that kp lost. kp keys shows it and
// offers no other.
func (m keyModel) fixed() bool { return m.From == fromCourse || m.From == fromLost }

// models tells the model of each key, from what it reads once per command
// and only when it needs it (code review of 7q): the student's choices,
// the projects, and the courses on this laptop.
type models struct {
	chosen    keys.Choices
	own       keys.OwnProviders // the providers the student named for keys of their own
	err       error             // models.toml cannot be read
	projects  func() *project.List
	courses   func() map[string]*course.Spec
	installed func() []course.Install // the courses kp installed (courses.toml)
	hasCourse func(folder string) bool
	readErr   func(folder string) error // why kp cannot read the course in folder; nil when it can, or it is not there
}

// loadModels reads the student's choices; l are the projects (nil: read
// them when needed), courses the courses on this laptop (nil: read them
// when needed). err says that models.toml cannot be read; then of says so
// for every key of one's own.
func (a *App) loadModels(l *project.List, courses func() map[string]*course.Spec) (*models, error) {
	m := &models{projects: func() *project.List { return l }, courses: courses, hasCourse: a.hasCourse}
	m.readErr = func(at string) error {
		_, err := course.Installed(a.Places.Courses(), at)
		return err
	}
	if l == nil {
		m.projects = sync.OnceValue(a.projectsOrNil)
	}
	if courses == nil {
		m.courses = sync.OnceValue(a.coursesHere)
	}
	m.installed = sync.OnceValue(func() []course.Install {
		list, err := course.LoadInstalls(a.Places.CoursesFile())
		if err != nil {
			return nil
		}
		return list.Courses
	})
	f, err := keys.LoadModels(a.Places.ModelsFile())
	if m.chosen, m.own, m.err = f.Keys, f.Providers, err; m.err != nil {
		m.err = fmt.Errorf("kingo-pod cannot read the models of your keys (%s): %w. Correct the file, or delete it and choose the models again: kp keys model <name> <ID>", a.short(a.Places.ModelsFile()), m.err)
	}
	return m, m.err
}

// coursesHere are the courses on this laptop, each as kingo keeps its
// newest version: also a teacher's preview, which courses.toml does not
// list (appPorts must count its apps too) and whose folder's name is no
// course name.
func (a *App) coursesHere() map[string]*course.Spec {
	out := map[string]*course.Spec{}
	entries, _ := os.ReadDir(a.Places.Courses())
	for _, e := range entries { // a preview's name ends in -preview
		if in, err := course.Installed(a.Places.Courses(), e.Name()); err == nil && in != nil {
			out[e.Name()] = &in.Spec
		}
	}
	return out
}

// courseKey is the model of the course key name in here (the project of
// this start, or nil): the model of the course of here if it takes the
// key, else of the course it is named after, else of the first project's
// that takes it, else of the one course kp installed on this laptop;
// kingo-pod's own when there is none of these.
func (m *models) courseKey(name string, here *project.Project) keyModel {
	return m.ofCourse(m.courseOf(name, here), fromCourse)
}

// courseOf is the course whose model the course key name takes
// (courseKey). Its course by its name also when its newest version cannot
// be read: the key pays for that course, never for another (third code
// review).
func (m *models) courseOf(name string, here *project.Project) string {
	after := func() string { at, _ := keyCourse(name, m.hasCourse); return at }
	return m.courseFor(provider.OpenRouter.Kind, keys.ID(name), here, after, func(string) bool { return true })
}

// courseFor is the course, by its folder, that the key of kind with the ID
// id is for in here (the project of this start, or nil), in the order the
// comment at the top gives: the course of here if it takes the key, else
// the course after names (the one the key is named after), else the
// course of the first project that takes it, else the one course kp
// installed. counts says which courses count at all.
func (m *models) courseFor(kind, id string, here *project.Project, after func() string, counts func(at string) bool) string {
	takes := func(p *project.Project) bool {
		return p != nil && p.Course != "" && p.Keys[kind] == id && counts(p.Course)
	}
	if takes(here) {
		return here.Course
	}
	if at := after(); at != "" {
		return at
	}
	if l := m.projects(); l != nil {
		for i := range l.Projects {
			if p := &l.Projects[i]; takes(p) {
				return p.Course
			}
		}
	}
	// installed only: a teacher's preview is no course a student's key
	// pays for, or goes to (final code review of 7q)
	var only []string
	for _, in := range m.installed() {
		if counts(in.Name) {
			only = append(only, in.Name)
		}
	}
	if len(only) == 1 {
		return only[0]
	}
	return ""
}

// ofCourse is the model of the course name, from: the one the line of its
// OpenRouter key names, else kingo-pod's own.
func (m *models) ofCourse(name string, from modelFrom) keyModel {
	km := keyModel{From: from, Course: name}
	if s := m.courses()[name]; s != nil {
		km.Model = s.Model()
	} else if name != "" && from == fromCourse {
		// a key of one's own takes kingo-pod's model then, as it says
		km.CourseErr = m.readErr(name)
	}
	return km
}

// of is the model the agents take with the key k in here (the project of
// this start; nil: in no project); noModel for an Anthropic key, and for a
// key of another kind that no course here names a model for the agents.
func (m *models) of(k keys.Key, here *project.Project) keyModel {
	if k.Kind != "openrouter" {
		return m.named(k, here)
	}
	if _, ok := keyCourse(k.Name, m.hasCourse); ok {
		return m.courseKey(k.Name, here)
	}
	c, chosen := m.chosen[k.ID()]
	switch {
	case m.err != nil:
		return keyModel{From: fromBroken}
	case chosen:
		return keyModel{Model: c, From: fromChoice}
	}
	return m.inProject(here)
}

// named is the provider and the model of a key of a kind kp does not
// know: fromAddress with the provider the student named for it and its
// model; else from the course namedCourse finds, fromCourse with the
// provider and the model the course names for its agents, or with
// CourseErr when kp cannot read that course, so the key goes nowhere; the
// zero keyModel without such a course, for a key the course does not give
// the agents, and for the key of a document search, which opens no model. While kp cannot read models.toml, which may name the
// key's own provider, only a key named after a course goes to that
// course's (fromBroken for the others): a key never goes where kp cannot
// say.
func (m *models) named(k keys.Key, here *project.Project) keyModel {
	if _, known := provider.Builtin(k.Kind); known || k.Search() != "" {
		return keyModel{}
	}
	if km, ok := m.byAddress(k); ok {
		return km
	}
	at := m.namedCourse(k, here)
	s := m.courses()[at]
	switch {
	case at == "":
		return keyModel{}
	case s == nil:
		if err := m.readErr(at); err != nil {
			return keyModel{From: fromCourse, Course: at, CourseErr: err}
		}
		return keyModel{}
	case !slices.Contains(s.Keys[k.Kind].For, "agents"):
		return keyModel{}
	}
	p, _ := s.Provider(k.Kind)
	return keyModel{Model: s.ModelOf(k.Kind), From: fromCourse, Course: at, Provider: p}
}

// byAddress is where models.toml sends the key k of a kind kp does not
// know: fromAddress with the provider the student named for it; fromBroken
// while kp cannot read the file, which may name one, unless k is named
// after a course of m's, whose provider it may then take. ok is false for
// neither: then a course says where k goes (named, appProvider). A model on
// this laptop (keys.Key.Keyless) goes only to its model server there: with
// none, nowhere (fromLost).
func (m *models) byAddress(k keys.Key) (km keyModel, ok bool) {
	o, named := m.own[k.ID()]
	switch {
	case named && (!k.Keyless() || o.Local()):
		p, _ := o.Provider(k.Kind) // LoadModels checked it
		return keyModel{Model: o.ModelOf(), From: fromAddress, Provider: p}, true
	case m.err != nil && (k.Keyless() || namedAfterCourse(k, m.courses()) == ""):
		return keyModel{From: fromBroken}, true
	case k.Keyless():
		return keyModel{From: fromLost}, true
	}
	return keyModel{}, false
}

// appProvider is where the apps of the course c send the key k (plan
// "Anbieter mit Adresse", part E): to the provider kp knows of its kind;
// else where models.toml sends it, as for the agents (byAddress); else to
// the one c names for its kind. Never to another course's provider: the
// apps are c's. The zero Provider for none, which n8n gets no credential
// for.
func (m *models) appProvider(k keys.Key, c string) provider.Provider {
	if p, ok := provider.Builtin(k.Kind); ok {
		return p
	}
	if km, ok := m.byAddress(k); ok {
		return km.Provider
	}
	if s := m.courses()[c]; s != nil {
		p, _ := s.Provider(k.Kind)
		return p
	}
	return provider.Provider{}
}

// namedCourse is the course, by its folder, whose provider a key of k's
// kind goes to in here (courseFor): one that names a provider of that kind,
// or one kp keeps but cannot read, which may name one; "" for none. Such
// a course stops the search, so that its key never goes to the server of
// another course that names the same kind.
func (m *models) namedCourse(k keys.Key, here *project.Project) string {
	courses := m.courses()
	counts := func(at string) bool {
		s := courses[at]
		return s != nil && s.Keys[k.Kind].Named() || s == nil && m.hasCourse(at)
	}
	return m.courseFor(k.Kind, k.ID(), here, func() string { return namedAfterCourse(k, courses) }, counts)
}

// providerOf is the provider the key k goes to in here: the one kp knows
// of its kind, else the one a course names for its agents (named); the
// zero Provider for none, which no agent gets.
func (m *models) providerOf(k keys.Key, here *project.Project) provider.Provider {
	if p, ok := provider.Builtin(k.Kind); ok {
		return p
	}
	return m.named(k, here).Provider
}

// namedAfterCourse is the course of courses, by its folder, that the key k
// of a provider it names is named after, as kp install named it: "KT
// ai-mba-2027 key", or with a number (namedLike); a course before its
// preview; "" for none.
func namedAfterCourse(k keys.Key, courses map[string]*course.Spec) string {
	for _, at := range slices.Sorted(maps.Keys(courses)) {
		s := courses[at]
		if s == nil || !s.Keys[k.Kind].Named() {
			continue
		}
		if name, _ := s.CourseKeyName(k.Kind, strings.TrimSuffix(at, course.PreviewSuffix)); namedLike(k.Name, name) {
			return at
		}
	}
	return ""
}

// canUse says whether the agent can use a key in here: its provider
// (providerOf) speaks one of the agent's APIs.
func (m *models) canUse(agent string, here *project.Project) func(keys.Key) bool {
	return func(k keys.Key) bool { return m.providerOf(k, here).APIFor(agent) != "" }
}

// agentKinds are the kinds of p's keys (in f) that one agent or another
// can use, in the order agentKey tries them: those of the providers p's
// course names for its agents, then those kp knows, OpenRouter's first,
// then any other. The first is the one the agents take when the student
// chose none.
func (m *models) agentKinds(f *keys.File, p *project.Project) []string {
	var out []string
	for _, kind := range slices.Concat(m.courseKinds(p), keys.ForAgents, slices.Sorted(maps.Keys(p.Keys))) {
		k, ok := f.Find(p.Keys[kind])
		if ok && k.Kind == kind && !slices.Contains(out, kind) && m.providerOf(k, p).ForAgents() {
			out = append(out, kind)
		}
	}
	return out
}

// giveKey makes k the project's key of its kind. The agents keep the kind
// they took before: a key of a second kind, which ko or kp keys add gives
// a project, changes nothing for kc until the student says so (kingo
// projects, then Keys); but a provider the project's course names for its
// agents comes first, as the course chose it. f holds k. It returns the
// kinds the agents can take now (agentKinds) when k brought them one more
// to choose from, else nil.
func (m *models) giveKey(f *keys.File, p *project.Project, k keys.Key) []string {
	before := m.agentKinds(f, p)
	if p.Keys == nil {
		p.Keys = map[string]string{}
	}
	p.Keys[k.Kind] = k.ID()
	after := m.agentKinds(f, p)
	if p.Agents == "" && len(before) == 1 && len(after) > 1 && after[0] != before[0] && !slices.Contains(m.courseKinds(p), after[0]) {
		p.Agents = before[0]
	}
	if len(after) > 1 && slices.Contains(after, k.Kind) && !slices.Contains(before, k.Kind) {
		return after
	}
	return nil
}

// courseKinds are the kinds of the providers that the course of here
// names for its agents, A to Z: its agents take their keys before
// OpenRouter's (agentKey), as the course chose them.
func (m *models) courseKinds(here *project.Project) []string {
	if here == nil || here.Course == "" {
		return nil
	}
	s := m.courses()[here.Course]
	if s == nil {
		return nil
	}
	var out []string
	for _, kind := range slices.Sorted(maps.Keys(s.Keys)) {
		if u := s.Keys[kind]; u.Named() && slices.Contains(u.For, "agents") {
			out = append(out, kind)
		}
	}
	return out
}

// agentKey is the key the agent takes in here without asking (agentKey),
// with what m knows of the courses.
func (m *models) agentKey(f *keys.File, here *project.Project, agent string) (*keys.Key, bool) {
	return agentKey(f, here, m.courseKinds(here), m.canUse(agent, here))
}

// kindName is how kp names the provider of k in a sentence: the name of
// the provider it goes to (providerOf: "OpenRouter", "KT", the kind of a
// key at an address the student gave), else the name its course gives a
// provider for n8n or Langflow only, else the kind.
func (m *models) kindName(k keys.Key, here *project.Project) string {
	if p := m.providerOf(k, here); p.Name != "" {
		return p.Name
	}
	if s := m.courses()[m.namedCourse(k, here)]; s != nil {
		return s.KindName(k.Kind)
	}
	return keys.KindName(k.Kind)
}

// inProject is the model of a key of one's own without a choice in here:
// the course's in a course's project, else kingo-pod's own. kp status
// says it where kpc will ask for one of several keys. A course's preset is
// only for keys of the course's account (keys.IsPreset): one's own takes
// kingo-pod's model there too.
func (m *models) inProject(here *project.Project) keyModel {
	if here != nil && here.Course != "" {
		if km := m.ofCourse(here.Course, fromProject); !keys.IsPreset(km.ID) {
			return km
		}
	}
	return keyModel{From: fromKingo}
}

// projectsOrNil are the projects, nil when they cannot be read (then no
// course's project takes a key here; kp says why where it needs them).
func (a *App) projectsOrNil() *project.List {
	l, err := a.loadProjects()
	if err != nil {
		return nil
	}
	return l
}

// lookUpModel asks OpenRouter about the model id; offline is what kp says
// when OpenRouter does not answer.
func (a *App) lookUpModel(ctx context.Context, id, offline string) (keys.Model, error) {
	m, err := keys.LookUpModel(ctx, a.HTTP, a.ModelsURL, id)
	if errors.Is(err, keys.ErrOffline) {
		return m, errors.New(offline)
	}
	return m, err
}

// lookUpForKey is lookUpModel for a key, in the words kp keys says, with
// the agents compacting at tokens (--context; 0: at what the model holds).
func (a *App) lookUpForKey(ctx context.Context, id string, tokens int) (keys.Model, error) {
	m, err := a.lookUpModel(ctx, id, fmt.Sprintf("kingo-pod could not reach OpenRouter to look up the model %s. Try again when this laptop is online", id))
	if err == nil && tokens > m.Context {
		err = fmt.Errorf("%s holds %d tokens, so --context must be from %d to %d, not %d", id, m.Context, keys.MinContext, m.Context, tokens)
	}
	if err != nil {
		return m, fmt.Errorf("%w. Nothing changed", err)
	}
	m.Context = cmp.Or(tokens, m.Context)
	return m, nil
}

// lookUpPreset is lookUpForKey for a preset (keys.IsPreset), with the value
// of the key that is to take it: kp asks OpenRouter with this key, and has the preset
// use a tool in each API, as the agents do, which shows that it is there. How
// many tokens it holds says the student (tokens), else the list that
// OpenRouter gives this key (openrouter.ai/docs/api-reference/models/get-models:
// "plus presets when the caller is authenticated"), else it counts as
// keys.MinContext, which every model for the agents holds. refused is what
// kp says when OpenRouter does not accept the key.
func (a *App) lookUpPreset(ctx context.Context, value, id string, tokens int, refused error) (keys.Model, error) {
	p := provider.OpenRouter
	list := a.findModels(ctx, value, []string{p.ModelsURL()})
	switch {
	case len(list.refused) > 0:
		return keys.Model{}, refused
	case list.offline != nil:
		return keys.Model{}, fmt.Errorf("kingo-pod could not reach OpenRouter to look up the preset %s. Try again when this laptop is online. Nothing changed", id)
	}
	took, err := a.tryPreset(ctx, value, id)
	if err != nil {
		return keys.Model{}, fmt.Errorf("%w. Nothing changed", err)
	}
	answered := a.sayTook(took)
	if listed, _ := keys.InList(id, list.models); listed.Context == 0 && tokens == 0 {
		tokens = keys.MinContext
		fmt.Fprintf(a.Out, "  OpenRouter does not say how many tokens the preset holds, so the agents compact a session at %d. If its models hold more, you can give a larger number: --context <tokens>\n", tokens)
	}
	m, err := a.modelThere(p, list.models, id, tokens)
	m.Answered = answered
	return m, err
}

// tryPreset has the preset id use a tool in each API with the key value; an
// error when it does in none, which says what to check. It is a
// keys.NotNow when the answers say nothing about the preset and the key, and
// keys.ErrNoTool when the key sees the preset, but its model takes no tools.
// When it works, took names the models that answered, in order, the only
// word kp gets on what is behind the preset; none when no answer names one.
func (a *App) tryPreset(ctx context.Context, value, id string) (took []string, err error) {
	names, errs := a.askTools(ctx, value, provider.OpenRouter, id)
	if slices.Contains(errs, nil) {
		a.sayTools(errs)
		for _, name := range names {
			// a stranger's text: only what can be a model's ID
			if !keys.IsPreset(name) && keys.CheckModel(name) == nil {
				took = append(took, name)
			}
		}
		slices.Sort(took)
		return slices.Compact(took), nil
	}
	i := slices.IndexFunc(errs, func(err error) bool { return errors.Is(err, keys.ErrNoTool) })
	if i >= 0 {
		return nil, fmt.Errorf("the agents cannot work with %s: %w. The model of the preset must use tools", id, errs[i])
	}
	i = slices.IndexFunc(errs, func(err error) bool { return !keys.NotNow(err) })
	if i < 0 {
		return nil, fmt.Errorf("the preset %s could not be tried now: %w", id, errs[0])
	}
	return nil, fmt.Errorf("the agents cannot work with %s and this key: %w. Check the preset's name at openrouter.ai/settings/presets, and that the key comes from the account or the organization that keeps the preset", id, errs[i])
}

// sayTook says which models answered the try of a preset that the student
// chose for a key (took, of tryPreset), and returns them as kp keeps them
// for kp keys, in keys.Model's Answered (Frank's hand test, 30 Dec 2026:
// "ich kann aber nicht herausfinden, welches model verwendet wird"). Not for
// a course's preset: kp keeps nothing of it, and kp keys could not show the
// name (code review, 30 Dec 2026).
func (a *App) sayTook(took []string) string {
	if len(took) == 0 {
		return ""
	}
	word := "model"
	if len(took) > 1 { // a preset may name several, and each API asks anew
		word = "models"
	}
	answered := andList(took)
	fmt.Fprintf(a.Out, "  The preset took the %s %s this time.\n", word, answered)
	return answered
}

// keepTook writes down which models answered when the key k tried the
// preset that the student chose for it (answered, of sayTook); "" for a key
// that replaces one, as the name kp kept came from the key that is gone. It
// changes that alone, and only while models.toml names this preset for the
// key: another terminal may have chosen a model meanwhile (review of 30 Dec
// 2026).
func (a *App) keepTook(k keys.Key, preset, answered string) {
	err := keys.ChangeChoices(a.Places.ModelsFile(), a.Places.ModelsLock(), func(c keys.Choices) {
		if m, ok := c[k.ID()]; ok && m.ID == preset {
			m.Answered = answered
			c[k.ID()] = m
		}
	})
	if err != nil {
		fmt.Fprintf(a.Out, "! kingo-pod could not write down which model the preset %s took: %v. kp keys may name another.\n", preset, err)
	}
}

// tryKeysPreset tries the preset that the key k, one of f's, takes without a
// word of the student: the course's, or the one chosen for the key it
// replaces (km). kp tells at once, not at the agent's start, that the key
// comes from another account; it keeps the key either way. Only for a key of
// OpenRouter's: the model of a key at another address may have such a name
// too, and no key goes to a server that is not its own (code review, 30 Dec
// 2026). For the student's own preset, kp keys names from now on what this
// key's try took (code review, 30 Dec 2026).
func (a *App) tryKeysPreset(ctx context.Context, f *keys.File, k keys.Key, km keyModel) {
	if k.Kind != provider.OpenRouter.Kind || !keys.IsPreset(km.ID) {
		return
	}
	value, err := a.keyValue(ctx, f, k) // a key pasted just now is open
	if err != nil {
		fmt.Fprintf(a.Out, "! kingo-pod did not try the preset %s: %v.\n", km.ID, err)
		return
	}
	took, err := a.tryPreset(ctx, value, km.ID)
	if km.From == fromChoice {
		if answered := a.sayTook(took); answered != "" {
			a.keepTook(k, km.ID, answered)
		}
	}
	if err == nil {
		return
	}
	how := fmt.Sprintf("Or choose another model: kp keys model %q <ID>", k.Name)
	switch {
	case keys.NotNow(err):
		how = "Your key may still be right. Try kpc later"
	case km.From == fromCourse && errors.Is(err, keys.ErrNoTool):
		how = "The preset is your course's: tell your teacher"
	case km.From == fromCourse:
		add := fmt.Sprintf("kp keys add %q --replace", k.Name)
		if ofAnotherCourse(k, km.Course, a.hasCourse) { // which keeps its key
			add = addKey(courseKeyName(strings.TrimSuffix(km.Course, course.PreviewSuffix)))
		}
		how = "The preset is your course's: ask your teacher for a key from the course's account, then run: " + add
	}
	fmt.Fprintf(a.Out, "! %s. %s\n", upper(err.Error()), how)
}

// ofAnotherCourse reports whether k is named after another course than c
// (keyCourse).
func ofAnotherCourse(k keys.Key, c string, has func(folder string) bool) bool {
	at, _ := keyCourse(k.Name, has)
	return at != "" && strings.TrimSuffix(at, course.PreviewSuffix) != strings.TrimSuffix(c, course.PreviewSuffix)
}

// presetNote says what a project p whose course takes a preset does with the
// key k: the agents take kingo-pod's model with a key of the student's own,
// as only the course's key can use the preset (inProject); a key of another
// course may come from another account. "" else.
func (m *models) presetNote(p *project.Project, k keys.Key) string {
	if k.Kind != provider.OpenRouter.Kind || !keys.IsPreset(m.ofCourse(p.Course, fromProject).ID) {
		return ""
	}
	switch {
	case ofAnotherCourse(k, p.Course, m.hasCourse):
		return fmt.Sprintf("  Your key %q is named after another course. If the agents get no answer with it here, ask your teacher for a key of this course.\n", k.Name)
	case m.of(k, p).From == fromKingo: // one's own
		return fmt.Sprintf("  The model of the course works only with the course's key. With your key %q, the agents take %s. To choose another model: kp keys model %q <ID>\n", k.Name, keys.KingoModelName, k.Name)
	}
	return ""
}

// --context: where the agents compact a session with a key's model, below
// what the model holds, so that a long session costs less (part 8c;
// Frank, 8 Dec 2026: "idealerweise kann man das einstellen"). It is kept
// as the model's context (keys.Model), which each agent takes as the
// point to compact at (agent.Request.compactAt).
var contextUsage = fmt.Sprintf("compact a session at this many `tokens` (%d or more)", keys.MinContext)

// checkTokens refuses, before anything else, a --context that no model
// takes (keys.Model.Check) or that comes without a model's ID (id: the
// ID given; "" or default: none); line is the command with both.
func checkTokens(tokens int, id, line string) error {
	switch {
	case tokens == 0:
		return nil
	case id == "" || id == "default":
		return usageError{"--context goes with a model's ID: " + line}
	}
	if err := (keys.Model{ID: id, Context: tokens}).Check(); err != nil {
		return usageError{err.Error()}
	}
	return nil
}

// contextArg is --context as the student gave it, for a command line that
// kp names; "" without one.
func contextArg(tokens int) string {
	if tokens == 0 {
		return ""
	}
	return fmt.Sprintf(" --context %d", tokens)
}

// compactNote says where the agents compact a session, when the model
// names it (code review of 8c: kp keys model <name> shows it).
func (a *App) compactNote(tokens int) {
	if tokens > 0 {
		fmt.Fprintf(a.Out, "  They compact a session at %d tokens.\n", tokens)
	}
}

// unreadCourse is why kpc does not start with the course key name: kp
// cannot read the course of m (m.CourseErr), so it does not know the
// course's model, and kingo-pod's own on the course's key would be a
// choice nobody made (Frank, 12 Dec 2026).
func unreadCourse(k keys.Key, m keyModel) error {
	what, unknown := "OpenRouter key", "the course's model"
	if k.Kind != provider.OpenRouter.Kind {
		what, unknown = "key", "where the key goes" // a provider the course names
	}
	return fmt.Errorf("your key %q is the course %s's %s, and kingo-pod cannot read that course on this laptop (%v), so it does not know %s. "+
		"The agents do not start with this key until kingo-pod can read the course. Send these lines and the output of kp status --all to your teacher", k.Name, m.Course, what, m.CourseErr, unknown)
}

// courseKeyError says that the course key name takes the course's model
// m, and how to use another one.
func courseKeyError(name string, m keyModel) error {
	return fmt.Errorf("your key %q is your course's OpenRouter key, so its agents take the course's model, %s. Nothing changed. To use another model, add a key of your own with it, then pick that key for your project in kp projects (Choose its keys): kp keys add <name> --model <ID>", name, m)
}

// changeModel saves the choice of the key id: m, or none for Model{}.
func (a *App) changeModel(id string, m keys.Model) error {
	return keys.ChangeChoices(a.Places.ModelsFile(), a.Places.ModelsLock(), func(c keys.Choices) {
		if m.ID == "" {
			delete(c, id)
		} else {
			c[id] = m
		}
	})
}

// forgetModel forgets what models.toml says of the key k, which is removed
// or new under an old name: the model chosen for it, the provider named
// for it. It names nothing for an Anthropic key.
func (a *App) forgetModel(k keys.Key) {
	if k.Kind == provider.Anthropic.Kind {
		return
	}
	err := keys.ChangeModels(a.Places.ModelsFile(), a.Places.ModelsLock(), func(f *keys.ModelsFile) {
		delete(f.Keys, k.ID())
		delete(f.Providers, k.ID())
	})
	if err != nil {
		fmt.Fprintf(a.Err, "! kingo-pod could not forget the model or the provider of the key %q: %v\n", k.Name, err)
	}
}

// modelAnswer checks an answer to keysModel's question: a model's ID,
// default, or nothing.
func modelAnswer(s string) error {
	switch strings.TrimSpace(s) {
	case "", "default":
		return nil
	}
	return keys.CheckModel(strings.TrimSpace(s))
}

// keysModel shows or chooses the model of the key name, an OpenRouter key
// or one at an address (ownKeyModel): id is the model's ID, "default" for no choice, or "" to ask (in a
// terminal) or show it. What needs no network is refused before the
// lookup; the choice is saved right after it (code review of 7q).
func (a *App) keysModel(ctx context.Context, name, id string, tokens int) error {
	f, _, err := a.loadKeys()
	if err != nil {
		return err
	}
	k, ok := f.Find(name)
	if !ok {
		return a.noKey(f, name)
	}
	ms, _ := a.loadModels(nil, nil)
	switch km := ms.of(k, nil); km.From {
	case fromLost:
		return errors.New(lostLocal(k))
	case fromAddress:
		return a.ownKeyModel(ctx, ms, f, k, km, id, tokens)
	}
	if id != "" && id != "default" {
		if err := keys.CheckModel(id); err != nil {
			return usageError{err.Error()}
		}
	}
	if err := checkTokens(tokens, id, "kp keys model <name> <ID> --context <tokens>"); err != nil {
		return err
	}
	if k.Kind != "openrouter" {
		return fmt.Errorf("your key %q is for %s. Only an OpenRouter key takes a model that you choose", k.Name, keys.KindName(k.Kind))
	}
	now := ms.of(k, nil)
	switch {
	case now.CourseErr != nil: // a course key's only (ofCourse)
		return unreadCourse(k, now)
	case now.From == fromCourse && id == "" && !a.interactive():
		fmt.Fprintf(a.Out, "Your key %q is your course's OpenRouter key. Its agents take the course's model, %s.\n", k.Name, now)
		a.compactNote(now.Context)
		return nil
	case now.From == fromCourse:
		return courseKeyError(k.Name, now)
	case now.From == fromBroken:
		return ms.err
	case id == "" && !a.interactive():
		fmt.Fprintf(a.Out, "With your key %q, the agents take the %s.\n", k.Name, now.words())
		a.compactNote(now.Context)
		fmt.Fprintf(a.Out, "To choose a model, run: kp keys model %q <ID>\n", k.Name)
		return nil
	case id == "":
		if id, err = a.askText(fmt.Sprintf("Paste the ID of a model from openrouter.ai/models, such as anthropic/claude-sonnet-5.5, or a preset of your account, such as @preset/my-class. Type default to take the course's model, or %s. Press Enter to keep %s.", keys.KingoModelName, now), "", modelAnswer); err != nil {
			return err
		}
		if id == "" {
			fmt.Fprintln(a.Out, "Nothing changed.")
			return nil
		}
	}
	var m keys.Model
	switch {
	case id == "default":
	case keys.IsPreset(id):
		value, err := a.keyValue(ctx, f, k)
		if err != nil {
			return err
		}
		if m, err = a.lookUpPreset(ctx, value, id, tokens, errors.New(rejected(k, provider.OpenRouter.Name))); err != nil {
			return err
		}
	default:
		if m, err = a.lookUpForKey(ctx, id, tokens); err != nil {
			return err
		}
	}
	if err := a.changeModel(k.ID(), m); err != nil {
		return err
	}
	if m.ID == "" {
		fmt.Fprintf(a.Out, "✓ With your key %q, the agents take the course's model in its project, and %s elsewhere.\n", k.Name, keys.KingoModelName)
	} else {
		fmt.Fprintf(a.Out, "✓ With your key %q, the agents take the model %s now, in every project.\n", k.Name, keyModel{Model: m, From: fromChoice})
		a.compactNote(tokens)
		a.retentionNote(ctx, m)
	}
	return nil
}

// retentionNote says, for a model a student chose for a key of their own,
// when no provider of it at OpenRouter promises to keep nothing (zero
// data retention): kingo-pod's model was chosen as one that has such
// providers (Entscheidungen, 2 Nov 2026). Only a note: kp course build no
// longer checks it either (Frank, 12 Dec 2026: "Auch bei OpenRouter weg").
func (a *App) retentionNote(ctx context.Context, chosen keys.Model) {
	if keys.IsPreset(chosen.ID) {
		note := "  kingo-pod cannot see which models and providers the preset takes, so it does not know whether they keep what your agent sends."
		if chosen.Answered != "" { // kp said which model answered its try
			note = "  kingo-pod cannot read the preset itself: it may take another model the next time, and kingo-pod does not know whether its providers keep what your agent sends."
		}
		fmt.Fprintln(a.Out, note)
		return
	}
	m := keyModel{Model: chosen, From: fromChoice}
	switch none, err := keys.KeepsNothing(ctx, a.HTTP, a.ZDRURL, m.ID); {
	case err != nil:
		fmt.Fprintf(a.Out, "  kingo-pod could not ask OpenRouter whether the providers of %s keep what your agent sends: %v. They may.\n", m, err)
	case !none:
		fmt.Fprintf(a.Out, "  The providers of %s at OpenRouter may keep what your agent sends: none of them promises to keep nothing.\n", m)
	}
}
