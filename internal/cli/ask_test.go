package cli

import (
	"io"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
)

// Enter takes the default: Yes where the student asked for the step just
// before (the course whose line they pasted, Podman for it), No elsewhere
// (part 7l).
func TestEnterTakesTheDefault(t *testing.T) {
	for _, c := range []struct {
		name string
		ask  func(a *App) (bool, error)
		want bool
	}{
		{"asked", func(a *App) (bool, error) { return a.confirmAsked("Install ai-mba-2027?", "") }, true},
		{"safe", func(a *App) (bool, error) { return a.confirmWith("Remove your key?", "") }, false},
	} {
		a := &App{In: strings.NewReader("\r"), Out: io.Discard}
		got, err := c.ask(a)
		if err != nil || got != c.want {
			t.Errorf("%s: %v %v, want %v", c.name, got, err, c.want)
		}
	}
}

// Esc leaves every menu and question, as the menus' titles say, and / opens
// no filter, which would take Esc for itself.
func TestEscLeavesAMenu(t *testing.T) {
	var v string
	var some []string
	var yes bool
	opts := []huh.Option[string]{huh.NewOption("a", "a"), huh.NewOption("b", "b")}
	for name, field := range map[string]huh.Field{
		"menu":         huh.NewSelect[string]().Options(opts...).Value(&v),
		"list to tick": huh.NewMultiSelect[string]().Options(opts...).Value(&some),
		"text":         huh.NewInput().Value(&v),
		"key":          huh.NewInput().EchoMode(huh.EchoModePassword).Value(&v),
		"yes or no":    huh.NewConfirm().Value(&yes),
	} {
		f := newForm(false, field)
		f.Init()
		if m, ok := field.(interface{ GetFiltering() bool }); ok {
			if f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}); m.GetFiltering() {
				t.Fatalf("/ opened the filter of a %s", name)
			}
		}
		if f.Update(tea.KeyMsg{Type: tea.KeyEsc}); f.State != huh.StateAborted {
			t.Fatalf("Esc left a %s in the state %v, want aborted", name, f.State)
		}
	}

	// A menu with search (kp undo's "Which one?"): / searches, Esc leaves.
	sel := huh.NewSelect[string]().Options(opts...).Value(&v)
	f := newForm(true, sel)
	f.Init()
	if f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}}); !sel.GetFiltering() {
		t.Fatal("/ did not search a menu with search")
	}
	if f.Update(tea.KeyMsg{Type: tea.KeyEsc}); f.State != huh.StateAborted {
		t.Fatalf("Esc left a menu while it searched in the state %v, want aborted", f.State)
	}
}
