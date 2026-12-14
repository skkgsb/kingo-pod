package shortcut

import (
	"slices"
	"testing"
)

// The names, their order (the menu's and the shell block's), and the names
// a course may not take, written out once.
func TestAll(t *testing.T) {
	if got, want := Names(), []string{"kpc", "kpo", "kpx"}; !slices.Equal(got, want) {
		t.Errorf("Names: %v, want %v", got, want)
	}
	for _, s := range All {
		if len(s.Switches) > 0 {
			t.Errorf("%s has switches: %v", s.Name, s.Switches)
		}
	}
	reserved := Reserved()
	slices.Sort(reserved)
	all := []string{"kpc", "kpcl", "kpclr", "kpcr", "kpcy", "kpcyl", "kpcylr", "kpcyr",
		"kpo", "kpol", "kpolr", "kpor", "kpoy", "kpoyl", "kpoylr", "kpoyr",
		"kpx", "kpxl", "kpxlr", "kpxr", "kpxy", "kpxyl", "kpxylr", "kpxyr"}
	if !slices.Equal(reserved, all) {
		t.Errorf("Reserved: %v, want %v", reserved, all)
	}
}

func TestPlainAndTakesLogin(t *testing.T) {
	if Plain("claude") != "kpc" || Plain("codex") != "kpx" || Plain("gemini") != "" {
		t.Errorf("Plain: %q %q %q", Plain("claude"), Plain("codex"), Plain("gemini"))
	}
	if !TakesLogin("claude") || TakesLogin("opencode") || TakesLogin("codex") || TakesLogin("gemini") {
		t.Error("TakesLogin: Claude Code's only")
	}
}

// The shortcuts with letters of kp 2.0.0-rc.25 and before, the sixteen
// shortcuts less the three that stay, name their long form; nothing else
// does.
func TestFormer(t *testing.T) {
	for old, long := range map[string]string{
		"kpcy": "kp claude --yolo", "kpcl": "kp claude --login", "kpcr": "kp claude --continue",
		"kpcyl": "kp claude --yolo --login", "kpcyr": "kp claude --yolo --continue",
		"kpclr": "kp claude --login --continue", "kpcylr": "kp claude --yolo --login --continue",
		"kpoy": "kp opencode --yolo", "kpor": "kp opencode --continue", "kpoyr": "kp opencode --yolo --continue",
		"kpxy": "kp codex --yolo", "kpxr": "kp codex --continue", "kpxyr": "kp codex --yolo --continue",
	} {
		if s, ok := Former(old); !ok || s.Long() != long {
			t.Errorf("Former(%s) = %q %v, want %s", old, s.Long(), ok, long)
		}
	}
	if len(former) != 13 {
		t.Errorf("former has %d names, want 13", len(former))
	}
	for _, name := range []string{"kpc", "kpo", "kpx", "kpol", "kpxyl", "kpz", ""} {
		if s, ok := Former(name); ok {
			t.Errorf("Former(%s) = %q, want none", name, s.Name)
		}
	}
}
