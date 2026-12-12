// Package shortcut is the one list of kingo-pod's shortcuts (Skizze,
// "Befehle"): kpc Claude Code, kpo OpenCode, kpx Codex (Frank, 8 Dec
// 2026), and letters after them for kp's own switches, always in this
// order: y --yolo (no questions before commands, the open laptop), l
// --login (the student's own login, Claude Code only), r --continue (the
// project's last session). Every combination is a shortcut (Frank, 12 Dec
// 2026), and the agent comes first: kpcylr, not kpycl.
//
// The command line, the shell's block, the right-click menu, kp setup's
// list and the names a course may not take all come from All.
package shortcut

import (
	"slices"
	"strings"
)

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

// letters are kp's switches, in the shortcuts' order.
var letters = []letter{{'y', "--yolo"}, {'l', "--login"}, {'r', "--continue"}}

// agents are the agents with their letter and the letters of the switches
// each takes now.
var agents = []struct {
	letter, agent, takes string
}{{"c", "claude", "ylr"}, {"o", "opencode", "yr"}, {"x", "codex", "yr"}}

// All are the shortcuts: per agent the plain one first, then y, l, yl, r,
// yr, lr, ylr as far as the agent takes them (kpc, kpcy, kpcl, kpcyl, kpcr,
// …), which is also the order of the right-click menu.
var All = every(false)

// every makes the shortcuts, with every letter for every agent if all.
func every(all bool) []Shortcut {
	var out []Shortcut
	for _, a := range agents {
		var own []letter
		for _, l := range letters {
			if all || strings.IndexByte(a.takes, l.letter) >= 0 {
				own = append(own, l)
			}
		}
		for set := range 1 << len(own) {
			s := Shortcut{Name: "kp" + a.letter, Agent: a.agent}
			for bit, l := range own {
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

// Reserved are the names with every letter for every agent: All's, and
// those that l brings for OpenCode and Codex after v2.0.0 (kpol, kpolr, …;
// Skizze, "kpol: P1 scheitert schon im Quellcode"). No command of a
// course may take one.
func Reserved() []string { return names(every(true)) }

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
func Plain(agent string) string {
	s, _ := For(agent, false, false, false)
	return s.Name
}

// Takes says whether the agent takes the switch now ("--login": Claude
// Code only).
func Takes(agent, flag string) bool {
	for _, a := range agents {
		for _, l := range letters {
			if a.agent == agent && l.flag == flag && strings.IndexByte(a.takes, l.letter) >= 0 {
				return true
			}
		}
	}
	return false
}

// For is the agent's shortcut with these of kp's switches, and false for
// none (an unknown agent, or l for OpenCode).
func For(agent string, yolo, login, cont bool) (Shortcut, bool) {
	var want []string
	for i, on := range []bool{yolo, login, cont} { // in letters' order
		if on {
			want = append(want, letters[i].flag)
		}
	}
	i := slices.IndexFunc(All, func(s Shortcut) bool { return s.Agent == agent && slices.Equal(s.Switches, want) })
	if i < 0 {
		return Shortcut{}, false
	}
	return All[i], true
}
