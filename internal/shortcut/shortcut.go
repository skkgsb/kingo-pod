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

// letters are kp's switches by their letter, in the shortcuts' order.
var letters = []struct {
	letter byte
	flag   string
}{{'y', "--yolo"}, {'l', "--login"}, {'r', "--continue"}}

// agents are the agents with their letter, the letters of the switches
// each takes, and those it takes later: l for OpenCode and Codex after
// v2.0.0 (kpol, kpxl: Skizze, "kpol: P1 scheitert schon im Quellcode").
var agents = []struct {
	letter, agent, takes, later string
}{{"c", "claude", "ylr", ""}, {"o", "opencode", "yr", "l"}, {"x", "codex", "yr", "l"}}

// All are the shortcuts: per agent the plain one first, then y, l, yl, r,
// yr, lr, ylr as far as the agent takes them (kpc, kpcy, kpcl, kpcyl, kpcr,
// …), which is also the order of the right-click menu.
var All = every(false)

// every makes the shortcuts, with the later letters too if later.
func every(later bool) []Shortcut {
	var out []Shortcut
	for _, a := range agents {
		takes := a.takes
		if later {
			takes += a.later
		}
		var own []int // the agent's letters, as places in letters
		for i, l := range letters {
			if strings.IndexByte(takes, l.letter) >= 0 {
				own = append(own, i)
			}
		}
		for set := range 1 << len(own) {
			s := Shortcut{Name: "kp" + a.letter, Agent: a.agent}
			for bit, i := range own {
				if set&(1<<bit) != 0 {
					s.Name += string(letters[i].letter)
					s.Switches = append(s.Switches, letters[i].flag)
				}
			}
			out = append(out, s)
		}
	}
	return out
}

// Reserved are All's names and those the later letters bring (kpol, kpolr,
// …): no command of a course may take one.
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

// For is the agent's shortcut with these of kp's switches, and false for
// none (an unknown agent, or l for OpenCode).
func For(agent string, yolo, login, cont bool) (Shortcut, bool) {
	on := map[byte]bool{'y': yolo, 'l': login, 'r': cont}
	var want []string
	for _, l := range letters {
		if on[l.letter] {
			want = append(want, l.flag)
		}
	}
	i := slices.IndexFunc(All, func(s Shortcut) bool { return s.Agent == agent && slices.Equal(s.Switches, want) })
	if i < 0 {
		return Shortcut{}, false
	}
	return All[i], true
}
