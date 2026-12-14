// Package shortcut is the one list of kingo-pod's shortcuts (Skizze,
// "Befehle"): kpc Claude Code, kpo OpenCode, kpx Codex (Frank, 8 Dec
// 2026), and letters after them for kp's own switches, always in this
// order: y --yolo (no questions before commands, the open laptop), r
// --continue (the project's last session). Every combination is a
// shortcut (Frank, 12 Dec 2026), and the agent comes first: kpcyr, not
// kpycr.
//
// --login (the student's own login, Claude Code only) has no letter since
// part N (Frank, 14 Dec 2026: "nach kpc --login reicht ja dann kpc schon
// aus"): kp keeps it for the project, so the student types kpc --login
// there once, and kpc after it. The shortcuts with l of kp 2.0.0-rc.25
// and before (kpcl, kpcyl, kpclr, kpcylr) are gone (Former).
//
// The command line, the shell's block, the right-click menu, kp setup's
// list and the names a course may not take all come from All.
package shortcut

import "slices"

// Shortcut is one of them.
type Shortcut struct {
	Name     string   // "kpcyr"
	Agent    string   // "claude", "opencode" or "codex"
	Switches []string // what the letters stand for: "--yolo", "--continue"
}

// letter is one of kp's switches by its letter.
type letter struct {
	letter byte
	flag   string
}

// letters are kp's switches with a letter, in the shortcuts' order.
var letters = []letter{{'y', "--yolo"}, {'r', "--continue"}}

// withLogin are the letters with the l that --login had, in its old place
// between y and r (Reserved, Former).
var withLogin = []letter{{'y', "--yolo"}, {'l', "--login"}, {'r', "--continue"}}

// agentLetter is an agent with its letter, and whether it takes --login
// now.
type agentLetter struct {
	letter, agent string
	login         bool
}

var agents = []agentLetter{{"c", "claude", true}, {"o", "opencode", false}, {"x", "codex", false}}

// All are the shortcuts: per agent the plain one first, then y, r, yr
// (kpc, kpcy, kpcr, kpcyr, kpo, …), which is also the order of the
// right-click menu.
var All = every(letters)

// every makes each agent's shortcuts with these letters.
func every(with []letter) []Shortcut {
	var out []Shortcut
	for _, a := range agents {
		for set := range 1 << len(with) {
			s := Shortcut{Name: "kp" + a.letter, Agent: a.agent}
			for bit, l := range with {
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

// Reserved are the names with every letter for every agent, l too: All's,
// the shortcuts with l of kp 2.0.0-rc.25 and before, which a student may
// still type, and those of a login of OpenCode or Codex after v2.0.0
// (kpol, kpolr, …; Skizze, "kpol: P1 scheitert schon im Quellcode"). No
// command of a course may take one.
func Reserved() []string { return names(every(withLogin)) }

// Names are All's names, in All's order.
func Names() []string { return names(All) }

func names(list []Shortcut) []string {
	var out []string
	for _, s := range list {
		out = append(out, s.Name)
	}
	return out
}

// Plain is the agent's shortcut without letters ("kpc"), and "" for an
// agent kingo-pod does not know.
func Plain(agent string) string { return For(agent, false, false).Name }

// TakesLogin says whether the agent takes --login now: Claude Code only.
func TakesLogin(agent string) bool {
	i := slices.IndexFunc(agents, func(a agentLetter) bool { return a.agent == agent })
	return i >= 0 && agents[i].login
}

// For is the agent's shortcut with these of kp's switches, and no
// shortcut (Name "") for an agent kingo-pod does not know.
func For(agent string, yolo, cont bool) Shortcut {
	var want []string
	for i, on := range []bool{yolo, cont} { // in letters' order
		if on {
			want = append(want, letters[i].flag)
		}
	}
	i := slices.IndexFunc(All, func(s Shortcut) bool { return s.Agent == agent && slices.Equal(s.Switches, want) })
	if i < 0 {
		return Shortcut{}
	}
	return All[i]
}

// Former is the shortcut that took the place of name, a shortcut with l of
// kp 2.0.0-rc.25 and before (kpcyl: kpcy, which takes the login once the
// project took it with --login), and false for any other name.
func Former(name string) (Shortcut, bool) {
	s, ok := former[name]
	return s, ok
}

// former maps each shortcut with l that an agent had to its successor.
var former = func() map[string]Shortcut {
	out := map[string]Shortcut{}
	for _, s := range every(withLogin) {
		if TakesLogin(s.Agent) && slices.Contains(s.Switches, "--login") {
			out[s.Name] = For(s.Agent, slices.Contains(s.Switches, "--yolo"), slices.Contains(s.Switches, "--continue"))
		}
	}
	return out
}()
