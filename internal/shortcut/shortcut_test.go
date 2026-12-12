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
	for _, n := range append(want, "kpol", "kpoyl", "kpolr", "kpoylr", "kpxl", "kpxyl", "kpxlr", "kpxylr") {
		if !slices.Contains(reserved, n) {
			t.Errorf("Reserved lacks %s: %v", n, reserved)
		}
	}
	if len(reserved) != 24 {
		t.Errorf("Reserved: %d names, want 24: %v", len(reserved), reserved)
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
