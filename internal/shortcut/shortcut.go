// Package shortcut is the one list of kingo-pod's shortcuts (Skizze,
// "Befehle"): kpc Claude Code, kpo OpenCode, kpx Codex (Frank, 8 Dec
// 2026). Each starts its agent as its last start in the project did, with
// the same of kp's switches --yolo and --continue; the agent's long name
// (kp claude) starts with only the switches its line names (part O; Frank,
// 14 Dec 2026: "i'd have all long like kp claude --... and set kpc to what
// was picked last").
//
// The shortcuts with letters for kp's switches (y --yolo, l --login, r
// --continue: kpcy, kpcyl, kpcr, …) of kp 2.0.0-rc.25 and before are gone
// (Former).
//
// The command line, the shell's block, the right-click menu, kp setup's
// list and the names a course may not take all come from All.
package shortcut

import "slices"

// Shortcut is one of them, or one of those that are gone (Former).
type Shortcut struct {
	Name     string   // "kpc"
	Agent    string   // "claude", "opencode" or "codex"
	Switches []string // what the letters of one that is gone stood for: "--yolo", "--continue"
}

// Long is the agent's long name, with which a start takes only the
// switches its line names: "kp claude --yolo".
func (s Shortcut) Long() string {
	out := "kp " + s.Agent
	for _, sw := range s.Switches {
		out += " " + sw
	}
	return out
}

// letter is one of kp's switches by the letter its shortcuts had.
type letter struct {
	letter byte
	flag   string
}

// letters are kp's switches with the letter they had, in the shortcuts'
// order (Reserved, Former).
var letters = []letter{{'y', "--yolo"}, {'l', "--login"}, {'r', "--continue"}}

// agentLetter is an agent with its letter, and whether it takes --login
// now.
type agentLetter struct {
	letter, agent string
	login         bool
}

var agents = []agentLetter{{"c", "claude", true}, {"o", "opencode", false}, {"x", "codex", false}}

// All are the shortcuts, in the order of the right-click menu: kpc, kpo,
// kpx.
var All = func() []Shortcut {
	var out []Shortcut
	for _, a := range agents {
		out = append(out, Shortcut{Name: "kp" + a.letter, Agent: a.agent})
	}
	return out
}()

// withLetters makes each agent's shortcuts with every combination of the
// letters, in their order (kpc, kpcy, kpcl, kpcyl, …).
func withLetters() []Shortcut {
	var out []Shortcut
	for _, a := range agents {
		for set := range 1 << len(letters) {
			s := Shortcut{Name: "kp" + a.letter, Agent: a.agent}
			for bit, l := range letters {
				if set&(1<<bit) != 0 {
					s.Name += string(l.letter)
					s.Switches = append(s.Switches, l.flag)
				}
			}
			out = append(out, s)
		}
	}
	return out
}

// Reserved are the names with every letter for every agent: All's, those
// of kp 2.0.0-rc.25 and before, which a student may still type, and those
// of a login of OpenCode or Codex that never came (kpol, kpolr, …; Skizze,
// "kpol: P1 scheitert schon im Quellcode"). No command of a course may
// take one.
func Reserved() []string { return names(withLetters()) }

// Names are All's names, in All's order.
func Names() []string { return names(All) }

func names(list []Shortcut) []string {
	var out []string
	for _, s := range list {
		out = append(out, s.Name)
	}
	return out
}

// Plain is the agent's shortcut ("kpc"), and "" for an agent kingo-pod
// does not know.
func Plain(agent string) string {
	i := slices.IndexFunc(All, func(s Shortcut) bool { return s.Agent == agent })
	if i < 0 {
		return ""
	}
	return All[i].Name
}

// TakesLogin says whether the agent takes --login now: Claude Code only.
func TakesLogin(agent string) bool {
	i := slices.IndexFunc(agents, func(a agentLetter) bool { return a.agent == agent })
	return i >= 0 && agents[i].login
}

// Former is name as a shortcut of kp 2.0.0-rc.25 and before that is gone,
// with what its letters stood for (kpcyl: kp claude --yolo --login), and
// false for any other name.
func Former(name string) (Shortcut, bool) {
	s, ok := former[name]
	return s, ok
}

// former are the shortcuts with letters that an agent had: l for Claude
// Code only.
var former = func() map[string]Shortcut {
	out := map[string]Shortcut{}
	for _, s := range withLetters() {
		if len(s.Switches) > 0 && (TakesLogin(s.Agent) || !slices.Contains(s.Switches, "--login")) {
			out[s.Name] = s
		}
	}
	return out
}()
