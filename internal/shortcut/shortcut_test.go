package shortcut

import (
	"slices"
	"testing"
)

// The names, their order (the menu's and the shell block's) and what the
// letters stand for, written out once.
func TestAll(t *testing.T) {
	want := []string{"kpc", "kpcy", "kpcr", "kpcyr", "kpo", "kpoy", "kpor", "kpoyr", "kpx", "kpxy", "kpxr", "kpxyr"}
	if got := Names(); !slices.Equal(got, want) {
		t.Errorf("Names: %v, want %v", got, want)
	}
	for name, switches := range map[string][]string{
		"kpc":   nil,
		"kpcyr": {"--yolo", "--continue"},
		"kpoyr": {"--yolo", "--continue"},
		"kpxr":  {"--continue"},
	} {
		i := slices.IndexFunc(All, func(s Shortcut) bool { return s.Name == name })
		if i < 0 || !slices.Equal(All[i].Switches, switches) {
			t.Errorf("%s: %+v, want %v", name, All, switches)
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
	if Plain("codex") != "kpx" || Plain("gemini") != "" {
		t.Errorf("Plain: %q %q", Plain("codex"), Plain("gemini"))
	}
	if !TakesLogin("claude") || TakesLogin("opencode") || TakesLogin("codex") || TakesLogin("gemini") {
		t.Error("TakesLogin: Claude Code's only")
	}
}

func TestFor(t *testing.T) {
	for _, c := range []struct {
		agent      string
		yolo, cont bool
		want       string
	}{
		{"claude", false, false, "kpc"},
		{"claude", true, true, "kpcyr"},
		{"opencode", true, true, "kpoyr"},
		{"codex", true, false, "kpxy"},
		{"gemini", false, false, ""},
	} {
		if s := For(c.agent, c.yolo, c.cont); s.Name != c.want {
			t.Errorf("For(%s, %v, %v) = %q, want %q", c.agent, c.yolo, c.cont, s.Name, c.want)
		}
	}
}

// The shortcuts with l of kp 2.0.0-rc.25 and before name the one without
// l; nothing else does.
func TestFormer(t *testing.T) {
	for old, now := range map[string]string{"kpcl": "kpc", "kpcyl": "kpcy", "kpclr": "kpcr", "kpcylr": "kpcyr"} {
		if s, ok := Former(old); !ok || s.Name != now {
			t.Errorf("Former(%s) = %q %v, want %s", old, s.Name, ok, now)
		}
	}
	for _, name := range []string{"kpc", "kpcy", "kpol", "kpxyl", "kpz", ""} {
		if s, ok := Former(name); ok {
			t.Errorf("Former(%s) = %q, want none", name, s.Name)
		}
	}
}
