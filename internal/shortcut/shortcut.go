// Package shortcut is the one list of kingo-pod's shortcuts (Skizze,
// "Befehle"): kpc Claude Code, kpo OpenCode, kpx Codex (Frank, 8 Dec
// 2026), kpp pi (part W; Frank, 16 Dec 2026: "kpp"). Each starts its agent as its last start in the project did, with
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

import "strings"

// Shortcut is one of them.
type Shortcut struct {
	Name  string // "kpc"
	Agent string // "claude", "opencode", "codex" or "pi"
}

var agents = []struct {
	letter, agent string
	login         bool // the agent takes --login now
}{{"c", "claude", true}, {"o", "opencode", false}, {"x", "codex", false}, {"p", "pi", false}}

// All are the shortcuts, in the order of the right-click menu: kpc, kpo,
// kpx, kpp.
var All = func() []Shortcut {
	var out []Shortcut
	for _, a := range agents {
		out = append(out, Shortcut{Name: "kp" + a.letter, Agent: a.agent})
	}
	return out
}()

// Names are All's names, in All's order.
func Names() []string {
	var out []string
	for _, s := range All {
		out = append(out, s.Name)
	}
	return out
}

// letters are the letters of kp's switches in the shortcuts of kp
// 2.0.0-rc.25 and before, in their order: y --yolo, l --login, r
// --continue.
const letters = "ylr"

// Reserved are the names with every combination of the letters for every
// agent: All's, those of kp 2.0.0-rc.25 and before, which a student may
// still type, and those of a login of OpenCode or Codex that never came
// (kpol, kpolr, …; Skizze, "kpol: P1 scheitert schon im Quellcode"). No
// command of a course may take one.
func Reserved() []string {
	var out []string
	for _, a := range agents {
		for set := range 1 << len(letters) {
			name := "kp" + a.letter
			for bit := range len(letters) {
				if set&(1<<bit) != 0 {
					name += letters[bit : bit+1]
				}
			}
			out = append(out, name)
		}
	}
	return out
}

// Plain is the agent's shortcut ("kpc"), and "" for an agent kingo-pod
// does not know.
func Plain(agent string) string {
	for _, s := range All {
		if s.Agent == agent {
			return s.Name
		}
	}
	return ""
}

// TakesLogin says whether the agent takes --login now: Claude Code only.
func TakesLogin(agent string) bool {
	for _, a := range agents {
		if a.agent == agent {
			return a.login
		}
	}
	return false
}

// former are the shortcuts with letters of kp 2.0.0-rc.25 and before, with
// what to type in their place: history, which no later agent or login
// changes.
var former = map[string]string{
	"kpcy": "kp claude --yolo", "kpcl": "kp claude --login", "kpcr": "kp claude --continue",
	"kpcyl": "kp claude --yolo --login", "kpcyr": "kp claude --yolo --continue",
	"kpclr": "kp claude --login --continue", "kpcylr": "kp claude --yolo --login --continue",
	"kpoy": "kp opencode --yolo", "kpor": "kp opencode --continue", "kpoyr": "kp opencode --yolo --continue",
	"kpxy": "kp codex --yolo", "kpxr": "kp codex --continue", "kpxyr": "kp codex --yolo --continue",
}

// Former says what to type in place of name, a shortcut of kp 2.0.0-rc.25
// and before that is gone (kpcyl: "kp claude --yolo --login"), and the
// shortcut that starts its agent now (kpc); false for any other name.
func Former(name string) (long string, now Shortcut, ok bool) {
	if long, ok = former[name]; ok {
		now = Shortcut{Name: name[:3], Agent: strings.Fields(long)[1]} // kpc, claude
	}
	return long, now, ok
}

// Now is the shortcut that took the place of name, a shortcut of kp
// 2.0.0-rc.25 and before (kpcyl: kpc), and name itself for any other.
func Now(name string) string {
	if _, now, ok := Former(name); ok {
		return now.Name
	}
	return name
}
