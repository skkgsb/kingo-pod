package cli

import (
	"io"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
)

// student answers kp's menus and questions in a test, each with one answer,
// and keeps what each of them showed. In a menu the answer is a part of the
// line to choose; in a list to tick, parts of the lines to tick or to untick,
// with commas between them; to a question it is the text to type. "esc"
// leaves.
type student struct {
	t       *testing.T
	answers []string
	saw     []string
}

// What a terminal sends for the keys ↓ and Home.
const down, home = "\x1b[B", "\x1b[H"

func (s *student) form(f *huh.Form) error {
	s.t.Helper()
	f = f.WithWidth(400) // no line breaks
	f.Init()
	view := f.View()
	s.saw = append(s.saw, view)
	if len(s.answers) == 0 {
		s.t.Errorf("nobody answers this:\n%s", view)
		return errAborted
	}
	answer := s.answers[0]
	s.answers = s.answers[1:]
	title, list, menu := strings.Cut(view, "to leave)")
	lines := strings.Split(list, "\n")[1:]
	at := func(text string) int {
		i := slices.IndexFunc(lines, func(line string) bool { return strings.Contains(line, text) })
		if i < 0 {
			s.t.Errorf("no line %q in:\n%s", text, view)
		}
		return max(i, 0)
	}
	keys := answer + "\r"
	switch {
	case answer == "esc":
		keys = "\x1b"
	case menu && strings.Contains(title, "Space ticks"):
		keys = home
		for i, line := range lines {
			if slices.ContainsFunc(strings.Split(answer, ","), func(text string) bool { return text != "" && at(text) == i }) {
				keys += " "
			}
			if line != "" {
				keys += down
			}
		}
		keys += "\r"
	case menu:
		keys = home + strings.Repeat(down, at(answer)) + "\r"
	}
	return f.WithInput(strings.NewReader(keys)).WithOutput(io.Discard).Run()
}

// answering runs kp in the folder dir, in a terminal where the student gives
// these answers, and returns what each menu and question showed.
func (l *laptop) answering(dir string, answers []string, args ...string) (result, []string) {
	l.t.Helper()
	return l.answeringWhile(func(int) {}, dir, answers, args...)
}

// answeringWhile is answering while another terminal does something:
// meanwhile runs while each question is open, and gets how many the student
// answered before it.
func (l *laptop) answeringWhile(meanwhile func(answered int), dir string, answers []string, args ...string) (result, []string) {
	l.t.Helper()
	s := &student{t: l.t, answers: answers}
	l.form = func(f *huh.Form) error {
		meanwhile(len(s.saw))
		return s.form(f)
	}
	defer func() { l.form = nil }()
	r := l.in(dir, args...)
	if len(s.answers) > 0 {
		l.t.Errorf("kp %v did not ask for %q:\n%s\n%s%s", args, s.answers, strings.Join(s.saw, "\n"), r.out, r.err)
	}
	return r, s.saw
}

// The student of the tests chooses, ticks and types what the test says.
func TestStudent(t *testing.T) {
	s := &student{t: t, answers: []string{"two", "a,c", "", "some words", "esc"}}
	a := &App{Form: s.form}
	list := []choice{{"a one", "1"}, {"b two", "2"}, {"c three", "3"}}
	if got, err := a.choose("Which?", list); err != nil || got != "2" {
		t.Errorf("choose: %q %v", got, err)
	}
	if got, err := a.chooseSome("Which?", list, []string{"3"}); err != nil || !slices.Equal(got, []string{"1"}) {
		t.Errorf("tick a, untick c: %q %v", got, err)
	}
	if got, err := a.chooseSome("Which?", list, []string{"3"}); err != nil || !slices.Equal(got, []string{"3"}) {
		t.Errorf("Enter alone: %q %v", got, err)
	}
	if got, err := a.askText("What?", "", nil); err != nil || got != "some words" {
		t.Errorf("askText: %q %v", got, err)
	}
	if _, err := a.choose("Which?", list); err != errAborted {
		t.Errorf("Esc: %v", err)
	}
	if len(s.saw) != 5 || !strings.Contains(s.saw[0], "Which?  (↑ ↓ Enter, Esc to leave)") || !strings.Contains(s.saw[0], "b two") {
		t.Errorf("saw: %q", s.saw)
	}
}

// A menu that starts at a line, and a list with ticks, show the lines above
// too, and Enter alone keeps what is there.
func TestMenusShowAllLines(t *testing.T) {
	list := []choice{{"a one", "1"}, {"b two", "2"}, {"c three", "3"}}
	var shown string
	a := &App{Form: func(f *huh.Form) error {
		f.Init()
		shown = f.View()
		return f.WithInput(strings.NewReader("\r")).WithOutput(io.Discard).Run()
	}}
	all := func(at string) {
		t.Helper()
		for _, c := range list {
			if !strings.Contains(shown, c.label) {
				t.Errorf("no line %q in:\n%s", c.label, shown)
			}
		}
		if !strings.Contains(shown, at) {
			t.Errorf("no %q in:\n%s", at, shown)
		}
	}
	got, err := a.chooseAt("Which?", list, "3")
	if all("> c three"); err != nil || got != "3" {
		t.Errorf("chooseAt: %q %v", got, err)
	}
	got, err = a.chooseAt("Which?", list, "none of them")
	if all("> a one"); err != nil || got != "1" {
		t.Errorf("chooseAt without a line: %q %v", got, err)
	}
	some, err := a.chooseSome("Which?", list, []string{"2", "3"})
	if all("> • a one"); err != nil || !slices.Equal(some, []string{"2", "3"}) || strings.Count(shown, "✓") != 2 {
		t.Errorf("chooseSome: %q %v, shown:\n%s", some, err, shown)
	}
}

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
