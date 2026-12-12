package cli

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// A project has at most one key of each kind (Skizze, "Keys pro Projekt":
// Langflow and n8n find a key by its kind). The agents take one of the
// kinds they can use; with two, the student says which (Frank, 30 Nov:
// "Agents use: …"; plan of step 3, part 3k).

// agentKinds are the kinds of key the agent can use: Claude Code takes
// OpenRouter's (the course's model, or the key's: models.of) and
// Anthropic's (Claude's models); OpenCode and Codex only OpenRouter's.
func agentKinds(agent string) []string {
	if agent == "claude" {
		return keys.ForAgents
	}
	return []string{"openrouter"}
}

// agentKey is the key the agent takes in p without asking: the project's
// key of the kind it chose for its agents, else its OpenRouter key, the
// course's, else its key of another kind the agent can use; a project
// without such a key takes the student's only one. choose: the student
// has several, and kc asks. p may be nil.
func agentKey(f *keys.File, p *project.Project, agent string) (k *keys.Key, choose bool) {
	kinds := agentKinds(agent)
	if p != nil {
		order := kinds
		if slices.Contains(kinds, p.Agents) {
			order = append([]string{p.Agents}, kinds...)
		}
		for _, kind := range order {
			for i := range f.Keys {
				if id := p.Keys[kind]; id != "" && f.Keys[i].ID() == id && f.Keys[i].Kind == kind {
					return &f.Keys[i], false
				}
			}
		}
	}
	var mine []*keys.Key
	for i := range f.Keys {
		if slices.Contains(kinds, f.Keys[i].Kind) {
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
// Once p has the key, kp asks no more.
func (a *App) askFirst(l *project.List, p *project.Project, k *keys.Key) bool {
	if k == nil || p != nil && (p.Course != "" || p.Keys[k.Kind] == k.ID() || !a.isPlayground(l, p)) {
		return false
	}
	return a.coursesKey(l, *k)
}

// coursesKey reports whether k is a course's: an OpenRouter key under a
// course key's name (an older key of another kind under such a name is
// one's own), or one that a course's project uses.
func (a *App) coursesKey(l *project.List, k keys.Key) bool {
	id := k.ID()
	return k.Kind == "openrouter" && a.isCourseKey(k.Name) || slices.ContainsFunc(l.Projects, func(q project.Project) bool { return q.Course != "" && q.Keys[k.Kind] == id })
}

// isPlayground reports whether p is the playground, as kc finds it
// (pickOwn).
func (a *App) isPlayground(l *project.List, p *project.Project) bool {
	pg, _ := a.here(l, a.full(playground))
	return pg != nil && pg.ID == p.ID
}

// confirmCourseKey asks whether the playground p in l may use k, the key
// of a course; without a terminal, it may not. A yes is kept at once, also
// when the start stops later.
func (a *App) confirmCourseKey(l *project.List, k keys.Key, p *project.Project, agent string) (*keys.Key, error) {
	own := "Add a key of your own: " + addKey(ownKeyName)
	if agent == "claude" {
		own += ". Or start with kpcl, for your Claude subscription"
	}
	if !a.interactive() {
		return nil, fmt.Errorf("the key %q is your course's. kingo-pod gives it to %s only after it asked you in a terminal. %s", k.Name, p.Name, own)
	}
	yes, err := a.confirmWith(fmt.Sprintf("The key %q is your course's. Should %s use it too?", k.Name, p.Name),
		"Your course's budget then pays for your work in "+p.Name+". kingo-pod asks this once.")
	switch {
	case err != nil:
		return nil, err
	case !yes:
		return nil, errors.New("nothing changed. " + own)
	}
	giveKey(p, k)
	if err := a.saveProjects(l); err != nil {
		fmt.Fprintf(a.Err, "! kingo-pod could not keep your answer: %v. It asks again next time.\n", err)
	}
	return &k, nil
}

// pickKey is the key the agent takes in p (nil: a new project) of l: the one
// the student named, of any kind; else agentKey's, which the playground
// takes from a course after a question (askFirst); else the student
// chooses among the keys the agent can use; without a terminal, hint says
// how, with one of them as the example. nil and no error: no key yet; kc
// says what to do.
func (a *App) pickKey(f *keys.File, l *project.List, name string, p *project.Project, agent, projectName string, hint func(example string) string) (*keys.Key, error) {
	if name != "" {
		k, ok := f.Find(name)
		if !ok {
			return nil, a.noKey(f, name)
		}
		return &k, nil
	}
	k, choose := agentKey(f, p, agent)
	switch {
	case !choose && p != nil && a.askFirst(l, p, k):
		return a.confirmCourseKey(l, *k, p, agent)
	case !choose:
		return k, nil
	}
	mine := f.OfKind(agentKinds(agent)...)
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
	if len(f.Keys) == 0 {
		fmt.Fprintln(a.Out, a.noKeysYet(f))
		return nil
	}
	var list []choice
	var ticked []string
	w := keyNameWidth(f.Keys)
	for _, k := range f.Keys {
		list = append(list, choice{keyLabel(k, w), k.ID()})
		if p.Keys[k.Kind] == k.ID() {
			ticked = append(ticked, k.ID())
		}
	}
	var chosen map[string]string
	for {
		picked, err := a.chooseSome(fmt.Sprintf("Which keys should %s use? Tick only one of each kind.  (Space ticks, Enter saves)", p.Name), list, ticked)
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
	p.Agents = ""
	if both := agentChoices(p); len(both) > 1 {
		ms, _ := a.loadModels(l, nil) // a broken models.toml: the labels say so
		var list []choice
		for _, kind := range both {
			k, _ := f.Find(p.Keys[kind])
			list = append(list, choice{agentLabel(kind, k.Name, ms.of(k, p)), kind})
		}
		kind, err := a.choose(fmt.Sprintf("%s has keys for two kinds of model. Which should the agents use?", p.Name), list)
		if err != nil {
			return err
		}
		if kind != keys.ForAgents[0] {
			p.Agents = kind
		}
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
		if kind := agentsKind(*p); kind != "" {
			fmt.Fprintf(a.Out, "  Its agents use the %s key.\n", keys.KindName(kind))
		}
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

// agentChoices are the kinds of the project's keys that the agents can
// use, in kingo's order (OpenRouter's first).
func agentChoices(p *project.Project) []string {
	var out []string
	for _, kind := range keys.ForAgents {
		if p.Keys[kind] != "" {
			out = append(out, kind)
		}
	}
	return out
}

// agentLabel says what the agents get with a key of kind, the key name;
// with an OpenRouter key, the model m.
func agentLabel(kind, name string, m keyModel) string {
	switch {
	case kind == "openrouter" && m.Course != "":
		return fmt.Sprintf("OpenRouter's: the course's model, %s (key %q)", m, name)
	case kind == "openrouter":
		return fmt.Sprintf("OpenRouter's: %s (key %q)", m, name)
	case kind == "anthropic":
		return fmt.Sprintf("Anthropic's: Claude's models, for Claude Code; OpenCode and Codex take OpenRouter's (key %q)", name)
	}
	return fmt.Sprintf("%s (key %q)", keys.KindName(kind), name)
}

// projectKeysLine says which keys a project uses, and, with two kinds the
// agents can use, which they take: "keys: OpenRouter ai-mba-2027 key, claude · agents:
// Anthropic's".
func projectKeysLine(p project.Project, f *keys.File) string {
	names := projectKeyNames(p, f)
	switch len(names) {
	case 0:
		return "no key yet"
	case 1:
		return "key: " + names[0]
	}
	s := "keys: " + strings.Join(names, ", ")
	if kind := agentsKind(p); kind != "" {
		s += " · agents: " + keys.KindName(kind) + "'s"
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
// kinds they can use; else "".
func agentsKind(p project.Project) string {
	if len(agentChoices(&p)) < 2 {
		return ""
	}
	if p.Agents != "" {
		return p.Agents
	}
	return keys.ForAgents[0]
}

// giveKey makes k the project's key of its kind. The agents keep the kind
// they took before: a key of a second kind, which ko or kingo keys add
// gives a project, changes nothing for kc until the student says so
// (kingo projects, then Keys).
func giveKey(p *project.Project, k keys.Key) {
	if p.Keys == nil {
		p.Keys = map[string]string{}
	}
	if _, had := p.Keys[k.Kind]; !had && p.Agents == "" && slices.Contains(keys.ForAgents, k.Kind) {
		if before := agentChoices(p); len(before) == 1 && before[0] != keys.ForAgents[0] {
			p.Agents = before[0]
		}
	}
	p.Keys[k.Kind] = k.ID()
}

// errOnlyAnthropic: kpo or kpx found only Anthropic keys, which OpenCode
// and Codex cannot take; add is the command that adds an OpenRouter key.
func errOnlyAnthropic(agentName, add string) error {
	return errors.New(versions.Label(agentName) + " takes only an OpenRouter key, and you have none yet. Claude Code takes your Anthropic key, so you can start it with kpc. Or add an OpenRouter key: " + add)
}
