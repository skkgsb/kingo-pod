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

// Esc leaves a menu, as its title says, and / opens no filter, which would
// take Esc for itself.
func TestEscLeavesAMenu(t *testing.T) {
	var v string
	sel := huh.NewSelect[string]().Title("Your projects  (↑ ↓ Enter, Esc to leave)").
		Options(huh.NewOption("a", "a"), huh.NewOption("b", "b")).Value(&v)
	f := newForm(sel)
	f.Init()
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if sel.GetFiltering() {
		t.Fatal("/ opened the filter")
	}
	if f.Update(tea.KeyMsg{Type: tea.KeyEsc}); f.State != huh.StateAborted {
		t.Fatalf("Esc left the state %v, want aborted", f.State)
	}

	var some []string
	multi := huh.NewMultiSelect[string]().Options(huh.NewOption("a", "a")).Value(&some)
	f = newForm(multi)
	f.Init()
	f.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if multi.GetFiltering() {
		t.Fatal("/ opened the filter of a multi-select")
	}
	if f.Update(tea.KeyMsg{Type: tea.KeyEsc}); f.State != huh.StateAborted {
		t.Fatalf("Esc left a multi-select in the state %v, want aborted", f.State)
	}

	// and every question: a text, a key, a yes or no
	var text string
	var yes bool
	for name, field := range map[string]huh.Field{
		"text":   huh.NewInput().Value(&text),
		"secret": huh.NewInput().EchoMode(huh.EchoModePassword).Value(&text),
		"yes/no": huh.NewConfirm().Value(&yes),
	} {
		f = newForm(field)
		f.Init()
		if f.Update(tea.KeyMsg{Type: tea.KeyEsc}); f.State != huh.StateAborted {
			t.Fatalf("Esc left a %s question in the state %v, want aborted", name, f.State)
		}
	}
}
