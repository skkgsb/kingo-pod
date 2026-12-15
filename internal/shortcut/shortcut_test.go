package shortcut

import (
	"slices"
	"strings"
	"testing"
)

// The names, their order (the menu's and the shell block's), and the names
// a course may not take, written out once.
func TestAll(t *testing.T) {
	if got, want := Names(), []string{"kpc", "kpo", "kpx", "kpp"}; !slices.Equal(got, want) {
		t.Errorf("Names: %v, want %v", got, want)
	}
	reserved := Reserved()
	slices.Sort(reserved)
	all := []string{"kpc", "kpcl", "kpclr", "kpcr", "kpcy", "kpcyl", "kpcylr", "kpcyr",
		"kpo", "kpol", "kpolr", "kpor", "kpoy", "kpoyl", "kpoylr", "kpoyr",
		"kpp", "kppl", "kpplr", "kppr", "kppy", "kppyl", "kppylr", "kppyr",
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

// The sixteen shortcuts of kp 2.0.0-rc.25 less the three that stay: each
// names its long form, with the switches of its letters, and its agent's
// shortcut; no other name does.
func TestFormer(t *testing.T) {
	flags := map[rune]string{'y': "--yolo", 'l': "--login", 'r': "--continue"}
	for name := range former {
		long, now, ok := Former(name)
		want := "kp " + now.Agent
		for _, l := range name[3:] {
			want += " " + flags[l]
		}
		if !ok || long != want || Plain(now.Agent) != now.Name || !strings.HasPrefix(name, now.Name) || !slices.Contains(Reserved(), name) || Now(name) != now.Name {
			t.Errorf("Former(%s) = %q %+v %v, want %q", name, long, now, ok, want)
		}
	}
	if len(former) != 13 || former["kpcyl"] != "kp claude --yolo --login" {
		t.Errorf("former: %v", former)
	}
	for _, name := range []string{"kpc", "kpo", "kpx", "kpol", "kpxyl", "kpz", "", "kp"} {
		if long, _, ok := Former(name); ok || Now(name) != name {
			t.Errorf("Former(%s) = %q, want none", name, long)
		}
	}
}
