package cli

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
	"github.com/skkgsb/kingo-pod/v2/internal/sandbox"
	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// A project has at most one key of each kind (Skizze, "Keys pro Projekt":
// Langflow and n8n find a key by its kind). The agents take one of the
// kinds they can use; with two, the student says which (Frank, 30 Nov:
// "Agents use: …"; plan of step 3, part 3k).

// agentKey is the key the agent takes in p without asking, among those
// it can use (usable): the project's key of the kind it chose for its
// agents, else of a provider that p's course names for them (first, as
// models.courseKinds gives them), else its OpenRouter key, the course's,
// else its key of another kind; a project without such a key takes the
// student's only one. choose: the student has several, and kc asks. p may
// be nil.
func agentKey(f *keys.File, p *project.Project, first []string, usable func(keys.Key) bool) (k *keys.Key, choose bool) {
	if p != nil {
		for _, kind := range slices.Concat([]string{p.Agents}, first, keys.ForAgents, slices.Sorted(maps.Keys(p.Keys))) {
			for i := range f.Keys {
				if id := p.Keys[kind]; id != "" && f.Keys[i].ID() == id && f.Keys[i].Kind == kind && usable(f.Keys[i]) {
					return &f.Keys[i], false
				}
			}
		}
	}
	var mine []*keys.Key
	for i := range f.Keys {
		if usable(f.Keys[i]) {
			mine = append(mine, &f.Keys[i])
		}
	}
	if len(mine) == 1 {
		return mine[0], false
	}
	return nil, len(mine) > 1
}

// askFirst reports whether the playground p takes k, the only key its
// agent can use, only after a question: when k is a course's (Frank, 12
// Dec 2026: "Einmal nachfragen"). nil p: the playground kpc makes first.
// Once p or one of its agents has the key, kp asks no more.
func (a *App) askFirst(ms *models, l *project.List, p *project.Project, k *keys.Key) bool {
	if k == nil || p != nil && (p.Course != "" || p.Uses(k.Kind, k.ID()) || !a.isPlayground(l, p)) {
		return false
	}
	return a.coursesKey(ms, *k)
}

// coursesKey reports whether k is a course's, by its name alone: an
// OpenRouter key under a course key's name (an older key of another kind
// under such a name is one's own), or the key of a provider a course names
// under the name kp install gave it ("KT ai-mba-2027 key"). A key of one's
// own stays one's own when a course uses it too (Frank, 17 Dec 2026: "Name
// entscheidet").
func (a *App) coursesKey(ms *models, k keys.Key) bool {
	_, known := provider.Builtin(k.Kind)
	return k.Kind == "openrouter" && a.isCourseKey(k.Name) || !known && namedAfterCourse(k, ms.courses()) != ""
}

// isPlayground reports whether p is the playground, as kc finds it
// (pickOwn).
func (a *App) isPlayground(l *project.List, p *project.Project) bool {
	pg, _ := a.here(l, a.full(playground))
	return pg != nil && pg.ID == p.ID
}

// confirmCourseKey asks whether the playground p in l may use k, the key
// of a course, one of f's (askCourseKey). A yes is kept at once, also when
// the start stops later.
func (a *App) confirmCourseKey(ms *models, f *keys.File, l *project.List, k keys.Key, p *project.Project, agent string) (*keys.Key, error) {
	if err := a.askCourseKey(f, k, p, agent); err != nil {
		return nil, err
	}
	ms.giveKey(f, p, k)
	a.keepAnswer(l)
	return &k, nil
}

// keepAnswer saves l at once after a yes to askCourseKey, so that a start
// that stops later does not ask again.
func (a *App) keepAnswer(l *project.List) {
	if err := a.saveProjects(l); err != nil {
		fmt.Fprintf(a.Err, "! kingo-pod could not keep your answer: %v. It asks again next time.\n", err)
	}
}

// orLogin is the other way for an agent that takes a login, after the
// advice to add a key: kp claude --login, for the subscription (parts N
// and O). "" for another agent.
func orLogin(agent string) string {
	if !shortcut.TakesLogin(agent) {
		return ""
	}
	return ". Or start with kp " + agent + " --login, for your Claude subscription"
}

// askCourseKey asks whether p may use k, the key of a course, one of f's;
// without a terminal, it may not. A no proposes a key of one's own under a
// name f does not hold yet: the course's key may bear ownKeyName. nil: yes.
func (a *App) askCourseKey(f *keys.File, k keys.Key, p *project.Project, agent string) error {
	if !a.interactive() {
		return fmt.Errorf("the key %q is your course's. kingo-pod gives it to %s only after it asked you in a terminal, so start there once%s", k.Name, p.Name, orLogin(agent))
	}
	yes, err := a.confirmWith(fmt.Sprintf("The key %q is your course's. Should %s use it too?", k.Name, p.Name),
		"Your course's budget then pays for your work in "+p.Name+". kingo-pod asks this once.")
	switch {
	case err != nil:
		return err
	case !yes:
		return errors.New("nothing changed. Add a key of your own: " + addKey(freeName(f, ownKeyName)) + orLogin(agent))
	}
	return nil
}

// takesLogin reports whether the agent takes the student's login in p,
// as kept by --login, for an agent that takes a login at all.
func takesLogin(p *project.Project, agent string) bool {
	return p != nil && p.AgentKeys[agent] == project.Login && shortcut.TakesLogin(agent)
}

// keptKey is the key kept for the agent in p by --key, while f still has
// it; nil for none, and for the login, which is no key's id. It checks
// nothing more: keptKeyErr does.
func keptKey(f *keys.File, p *project.Project, agent string) *keys.Key {
	if p == nil || p.AgentKeys[agent] == "" {
		return nil
	}
	if k, ok := f.Find(p.AgentKeys[agent]); ok {
		return &k
	}
	return nil
}

// keyLine is the start that gives the agent def, the key the project gives
// it (agentKey): "kp claude --key 'course key'"; "" for none.
func keyLine(agent string, def *keys.Key) string {
	if def == nil {
		return ""
	}
	return "kp " + agent + " --key " + quoteArg(def.Name)
}

// chooseKeysIn is the way to the menu that gives p its keys, for all its
// agents at once.
func chooseKeysIn(p *project.Project) string {
	return "kp projects, then " + p.Name + ", then Choose its keys"
}

// takeErr says why the agent cannot take k in p (whyNot), else with which
// agents k works; nil when it can.
func (m *models) takeErr(p *project.Project, agent string, k keys.Key) error {
	if m.canUse(agent, p)(k) {
		return nil
	}
	if err := opensNoModel(k); err != nil {
		return err
	}
	if err := m.whyNot(p, agent, k); err != nil {
		return err
	}
	label := versions.Label(agent)
	if with := agentsOf(m.providerOf(k, p), true); len(with) > 0 {
		return fmt.Errorf("%s cannot take your key %q. That key works with %s", label, k.Name, andList(with))
	}
	return fmt.Errorf("%s cannot take your key %q. kingo-pod does not know where it goes", label, k.Name)
}

// opensNoModel refuses the key of a document search where a project or an
// agent takes a key for its model; nil for every other key.
func opensNoModel(k keys.Key) error {
	if k.Search() == "" {
		return nil
	}
	return fmt.Errorf("your key %q opens %s, and no model", k.Name, keys.KindName(k.Kind))
}

// keptKeyErr is takeErr for k, the key kept for the agent in p by --key,
// with the way back to the project's key.
func (m *models) keptKeyErr(f *keys.File, p *project.Project, agent string, k keys.Key) error {
	err := m.takeErr(p, agent, k)
	if err == nil {
		return nil
	}
	def, _ := m.agentKey(f, p, agent)
	return fmt.Errorf("%w. You chose that key with --key for this project. For the project's key: %s", err, cmp.Or(keyLine(agent, def), chooseKeysIn(p)))
}

// namedKey is the key the agent takes in p of l because the student named
// it: with --key now (named), else at an earlier start (keptKey); nil and
// no error: the project's key counts (pickKey). Such a key goes to the
// agent only: the project keeps its keys, for the other agents and the
// apps. A key the agent cannot take stops the start (takeErr); kp asks
// once before a project takes a course's key (coursesKey: by its name)
// that neither it nor one of its agents uses yet (the code review: also in
// a project of another course); and --key with the project's key ends the
// choice (Frank, 13 Dec 2026: the plan for --key, "Bauen, Login pro
// Projekt"). chose gets what kp says of a new choice, once the list keeps
// it.
func (a *App) namedKey(ms *models, f *keys.File, l *project.List, p *project.Project, agent, named string, chose *string) (*keys.Key, error) {
	label := versions.Label(agent)
	if named == "" {
		k := keptKey(f, p, agent)
		if k == nil {
			return nil, nil
		}
		if err := ms.keptKeyErr(f, p, agent, *k); err != nil {
			return nil, err
		}
		note := fmt.Sprintf("%s takes your key %q, as you chose with --key.", label, k.Name)
		if def, _ := ms.agentKey(f, p, agent); def != nil && def.ID() != k.ID() {
			note += " For the project's key: " + keyLine(agent, def)
		}
		fmt.Fprintln(a.Err, note)
		return k, nil
	}
	k, ok := f.Find(named)
	if !ok {
		return nil, a.noKey(f, named)
	}
	if err := ms.takeErr(p, agent, k); err != nil {
		return nil, err
	}
	def, _ := ms.agentKey(f, p, agent)
	switch {
	case def != nil && def.ID() == k.ID():
		if p.AgentKeys[agent] != "" {
			p.Take(agent, "")
			*chose = fmt.Sprintf("✓ %s takes the key of %s again, %q.", label, p.Name, k.Name)
		}
		return nil, nil
	case p.AgentKeys[agent] == k.ID():
		return &k, nil
	}
	ask := !p.Uses(k.Kind, k.ID()) && a.coursesKey(ms, k)
	if ask {
		if err := a.askCourseKey(f, k, p, agent); err != nil {
			return nil, err
		}
	}
	p.Take(agent, k.ID())
	if ask {
		a.keepAnswer(l)
	}
	*chose = fmt.Sprintf("✓ %s takes your key %q in %s now, and next time too. The other agents and the apps keep theirs.", label, k.Name, p.Name)
	if back := keyLine(agent, def); back != "" {
		*chose += "\n  To go back to the project's key: " + back
	}
	*chose += strings.TrimSuffix("\n"+ms.presetNote(p, k), "\n")
	return &k, nil
}

// pickKey is the key the agent takes in p (nil: a new project) of l: the one
// the student named, of any kind; else agentKey's, which the playground
// takes from a course after a question (askFirst); else the student
// chooses among the keys the agent can use; without a terminal, hint says
// how, with one of them as the example. nil and no error: no key yet; kc
// says what to do.
func (a *App) pickKey(ms *models, f *keys.File, l *project.List, name string, p *project.Project, agent, projectName string, hint func(example string) string) (*keys.Key, error) {
	if name != "" {
		k, ok := f.Find(name)
		if !ok {
			return nil, a.noKey(f, name)
		}
		if err := opensNoModel(k); err != nil {
			return nil, err
		}
		return &k, nil
	}
	k, choose := ms.agentKey(f, p, agent)
	switch {
	case !choose && p != nil && a.askFirst(ms, l, p, k):
		return a.confirmCourseKey(ms, f, l, *k, p, agent)
	case !choose:
		return k, nil
	}
	usable := ms.canUse(agent, p)
	mine := slices.DeleteFunc(slices.Clone(f.Keys), func(k keys.Key) bool { return !usable(k) })
	if !a.interactive() {
		names := make([]string, len(mine))
		example := mine[0] // for the hint: an OpenRouter key if there is one
		for i, k := range mine {
			names[i] = fmt.Sprintf("%q", k.Name)
			if k.Kind == "openrouter" && example.Kind != "openrouter" {
				example = k
			}
		}
		return nil, fmt.Errorf("you have %d keys for the model, %s. Say which one %s should use: %s",
			len(mine), andList(names), projectName, hint(example.Name))
	}
	picked, err := a.chooseKey(fmt.Sprintf("Which key should %s use?", projectName), mine)
	if err != nil {
		return nil, err
	}
	return &picked, nil
}

// chooseKey lets the student choose one of list.
func (a *App) chooseKey(title string, list []keys.Key) (keys.Key, error) {
	var choices []choice
	w := keyNameWidth(list)
	for _, k := range list {
		choices = append(choices, choice{keyLabel(k, w), k.ID()})
	}
	id, err := a.choose(title, choices)
	if err != nil {
		return keys.Key{}, err
	}
	i := slices.IndexFunc(list, func(k keys.Key) bool { return k.ID() == id })
	if i < 0 {
		return keys.Key{}, errors.New("you chose no key")
	}
	return list[i], nil
}

// keyLabel is a key in a menu: its name, in a column width letters wide,
// its kind and beginning.
func keyLabel(k keys.Key, width int) string {
	return fmt.Sprintf("%-*s %s · %s", width, k.Name, k.Kind, k.Masked())
}

// keyNameWidth is the width of the column of key names: 14, or the
// longest name, such as "OpenRouter ai-mba-2027 key" (as nameWidth does for
// projects).
func keyNameWidth(list []keys.Key) int {
	width := 14
	for _, k := range list {
		width = max(width, utf8.RuneCountInString(k.Name))
	}
	return width
}

// projectKeys lets the student tick the keys a project uses, one of each
// kind, and, with keys of two kinds the agents can use, say which one they
// take.
func (a *App) projectKeys(l *project.List, p *project.Project, f *keys.File) error {
	mine := f.ForModels()
	if len(mine) == 0 {
		fmt.Fprintln(a.Out, "You "+a.noKeyYet(f))
		return nil
	}
	var list []choice
	var ticked []string
	w := keyNameWidth(mine)
	for _, k := range mine {
		list = append(list, choice{keyLabel(k, w), k.ID()})
		if p.Keys[k.Kind] == k.ID() {
			ticked = append(ticked, k.ID())
		}
	}
	var chosen map[string]string
	for {
		picked, err := a.chooseSome(fmt.Sprintf("Which keys should %s use? Tick only one of each kind.", p.Name), list, ticked)
		if err != nil {
			return err
		}
		if chosen, err = keysByKind(f, picked); err == nil {
			break
		}
		fmt.Fprintln(a.Out, "! "+err.Error()+".")
		ticked = picked
	}
	p.Keys = chosen
	// the keys for all the agents at once: what one of them took with
	// --key or --login goes (Frank, 13 Dec 2026)
	p.AgentKeys = nil
	ms, _ := a.loadModels(l, nil) // a broken models.toml: the labels say so
	both := ms.agentKinds(f, p)
	if len(both) > 1 {
		if err := a.chooseAgents(ms, f, p, both); err != nil {
			return err
		}
	} else {
		p.Agents = ""
	}
	if err := a.saveProjects(l); err != nil {
		return err
	}
	names := projectKeyNames(*p, f)
	switch len(names) {
	case 0:
		fmt.Fprintf(a.Out, "✓ %s uses no key now.\n", p.Name)
	case 1:
		fmt.Fprintf(a.Out, "✓ %s uses the key %q now.\n", p.Name, names[0])
	default:
		fmt.Fprintf(a.Out, "✓ %s uses the keys %s now.\n", p.Name, quotedList(names))
		if kind := agentsKind(*p, both); kind != "" {
			k, _ := f.Find(p.Keys[kind])
			fmt.Fprintf(a.Out, "  Its agents use the %s key.\n", ms.kindName(k, p))
		}
	}
	if k, ok := f.Find(p.Keys[provider.OpenRouter.Kind]); ok {
		fmt.Fprint(a.Out, ms.presetNote(p, k))
	}
	return nil
}

// chooseAgents asks which of both, the kinds of p's keys that its agents
// can use (models.agentKinds), they take; the menu starts at the one they
// take now, so that Enter changes nothing. The first is the default.
func (a *App) chooseAgents(ms *models, f *keys.File, p *project.Project, both []string) error {
	var list []choice
	for _, kind := range both {
		k, _ := f.Find(p.Keys[kind])
		list = append(list, choice{agentLabel(kind, k.Name, ms.of(k, p)), kind})
	}
	how := "two"
	if len(both) > 2 {
		how = "several"
	}
	now := both[0]
	if slices.Contains(both, p.Agents) {
		now = p.Agents
	}
	kind, err := a.chooseAt(fmt.Sprintf("%s has keys for %s kinds of model. Which should the agents use?", p.Name, how), list, now)
	if err != nil {
		return err
	}
	p.Agents = ""
	if kind != both[0] { // the default
		p.Agents = kind
	}
	return nil
}

// quotedList joins names in quotes, the last with "and": "a", "b" and "c".
func quotedList(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = fmt.Sprintf("%q", n)
	}
	if len(q) < 2 {
		return strings.Join(q, "")
	}
	return strings.Join(q[:len(q)-1], ", ") + " and " + q[len(q)-1]
}

// keysByKind are the ticked keys by their kind; two of one kind are no
// good: Langflow and n8n find a project's key by its kind.
func keysByKind(f *keys.File, picked []string) (map[string]string, error) {
	out := map[string]string{}
	for _, id := range picked {
		k, ok := f.Find(id)
		if !ok {
			continue
		}
		if other, ok := out[k.Kind]; ok {
			o, _ := f.Find(other)
			return nil, fmt.Errorf("%q and %q are both for %s. A project takes only one key of each kind", o.Name, k.Name, keys.KindName(k.Kind))
		}
		out[k.Kind] = k.ID()
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// agentLabel says what the agents get with a key of kind, the key name;
// with an OpenRouter key, or one of a provider a course names, the model m.
func agentLabel(kind, name string, m keyModel) string {
	switch {
	case m.From == fromAddress:
		return fmt.Sprintf("%s's: %s (key %q)", m.Provider.Name, m.which(), name)
	case m.Provider.Named():
		return fmt.Sprintf("%s's: the course's model, %s (key %q)", m.Provider.Name, m, name)
	case kind == "openrouter" && m.Course != "":
		return fmt.Sprintf("OpenRouter's: the course's model, %s (key %q)", m, name)
	case kind == "openrouter":
		return fmt.Sprintf("OpenRouter's: %s (key %q)", m, name)
	case kind == "anthropic":
		_, with := agentsSpeaking(provider.Messages, true)
		_, without := agentsSpeaking(provider.Messages, false)
		return fmt.Sprintf("Anthropic's: Claude's models, for %s; %s take OpenRouter's (key %q)", andList(with), andList(without), name)
	}
	return fmt.Sprintf("%s (key %q)", keys.KindName(kind), name)
}

// projectKeysLine says which keys a project uses, and, with two kinds the
// agents can use, which they take: "keys: OpenRouter ai-mba-2027 key, claude · agents:
// Anthropic's"; then what single agents took with --key or --login
// (choicesLine).
func projectKeysLine(p project.Project, f *keys.File, ms *models) string {
	names := projectKeyNames(p, f)
	var s string
	switch len(names) {
	case 0:
		s = "no key yet"
	case 1:
		s = "key: " + names[0]
	default:
		s = "keys: " + strings.Join(names, ", ")
		if kind := agentsKind(p, ms.agentKinds(f, &p)); kind != "" {
			k, _ := f.Find(p.Keys[kind])
			s += " · agents: " + ms.kindName(k, &p) + "'s"
		}
	}
	return s + choicesLine(p, f)
}

// choicesLine says what single agents take in p because the student chose
// it with --key or --login, and the switches their shortcuts take again
// (parts O and Q): " · kpc: ollama --yolo · kpo: claude · kpx: --continue
// --nono (--read --open-port)", or "". Of --nono it names the flags, not
// their values, which may hold a password: kp status --all, which shows
// this line, goes to the teacher.
func choicesLine(p project.Project, f *keys.File) string {
	var s string
	for _, sc := range shortcut.All {
		var took []string
		if takesLogin(&p, sc.Agent) {
			took = append(took, "login")
		} else if k := keptKey(f, &p, sc.Agent); k != nil {
			took = append(took, k.Name)
		}
		took = append(took, p.AgentSwitches[sc.Agent]...)
		if line := p.AgentNono[sc.Agent]; line != "" {
			took = append(took, "--nono ("+strings.Join(sandbox.LineNames(line), " ")+")")
		}
		if len(took) > 0 {
			s += " · " + sc.Name + ": " + strings.Join(took, " ")
		}
	}
	return s
}

// projectKeyNames are the names of the keys p uses, by their kind A to Z.
func projectKeyNames(p project.Project, f *keys.File) []string {
	var names []string
	for _, kind := range slices.Sorted(maps.Keys(p.Keys)) {
		if k, ok := f.Find(p.Keys[kind]); ok && k.Kind == kind {
			names = append(names, k.Name)
		}
	}
	return names
}

// agentsKind is the kind of key p's agents take when p has keys of two
// kinds they can use (kinds, as models.agentKinds gives them); else "".
func agentsKind(p project.Project, kinds []string) string {
	if len(kinds) < 2 {
		return ""
	}
	return cmp.Or(p.Agents, kinds[0])
}

// errOnlyAnthropic: kpo or kpx found only Anthropic keys, which OpenCode
// and Codex cannot take; add is the command that adds an OpenRouter key.
func errOnlyAnthropic(agentName, add string) error {
	shortcuts, labels := agentsSpeaking(provider.Messages, true)
	return fmt.Errorf("%s takes only an OpenRouter key, and you have none yet. %s take your Anthropic key, so you can start them with %s. Or add an OpenRouter key: %s",
		versions.Label(agentName), andList(labels), orList(shortcuts), add)
}
