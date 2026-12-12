package shortcut

import (
	"slices"
	"testing"
)

// The names, their order (the menu's and the shell block's) and what the
// letters stand for, written out once.
func TestAll(t *testing.T) {
	want := []string{"kpc", "kpcy", "kpcl", "kpcyl", "kpcr", "kpcyr", "kpclr", "kpcylr",
		"kpo", "kpoy", "kpor", "kpoyr", "kpx", "kpxy", "kpxr", "kpxyr"}
	if got := Names(); !slices.Equal(got, want) {
		t.Errorf("Names: %v, want %v", got, want)
	}
	for name, switches := range map[string][]string{
		"kpc":    nil,
		"kpcylr": {"--yolo", "--login", "--continue"},
		"kpclr":  {"--login", "--continue"},
		"kpoyr":  {"--yolo", "--continue"},
		"kpxr":   {"--continue"},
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

func TestPlainAndTakes(t *testing.T) {
	if Plain("codex") != "kpx" || Plain("gemini") != "" {
		t.Errorf("Plain: %q %q", Plain("codex"), Plain("gemini"))
	}
	if !Takes("claude", "--login") || Takes("opencode", "--login") || !Takes("codex", "--continue") || Takes("gemini", "--yolo") {
		t.Error("Takes: l is Claude Code's only, r every agent's, and no unknown agent's")
	}
}

func TestFor(t *testing.T) {
	for _, c := range []struct {
		agent             string
		yolo, login, cont bool
		want              string
	}{
		{"claude", false, false, false, "kpc"},
		{"claude", true, true, true, "kpcylr"},
		{"claude", true, false, true, "kpcyr"},
		{"opencode", true, false, true, "kpoyr"},
		{"codex", true, false, false, "kpxy"},
		{"opencode", false, true, false, ""},
		{"gemini", false, false, false, ""},
	} {
		s, ok := For(c.agent, c.yolo, c.login, c.cont)
		if s.Name != c.want || ok != (c.want != "") {
			t.Errorf("For(%s, %v, %v, %v) = %q %v, want %q", c.agent, c.yolo, c.login, c.cont, s.Name, ok, c.want)
		}
	}
}
