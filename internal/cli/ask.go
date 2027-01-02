package cli

import (
	"bufio"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"github.com/skkgsb/kingo-pod/v2/internal/ui"
)

// errAborted means the student pressed Esc or Ctrl-C in a menu or a question.
var errAborted = errors.New("you stopped. Nothing changed")

func (a *App) interactive() bool { return a.Form != nil || ui.Interactive(a.In, a.Out) }

// newForm is a form whose every menu and question Esc leaves, as the
// menus say (menuHint), like Ctrl-C. huh leaves only on Ctrl-C and
// gives Esc to its filter, which / opens. Only a menu with search keeps the
// filter, where Esc leaves too (the form sees it before the menu); the
// others have none, so that Esc means one thing (Frank, 18 Dec 2026): a
// binding without keys never matches and is never shown.
func newForm(search bool, fields ...huh.Field) *huh.Form {
	km := huh.NewDefaultKeyMap()
	km.Quit = key.NewBinding(key.WithKeys("ctrl+c", "esc"))
	if !search {
		km.Select.Filter = key.NewBinding()
		km.MultiSelect.Filter = key.NewBinding()
	}
	return huh.NewForm(huh.NewGroup(fields...)).WithKeyMap(km)
}

func (a *App) runForm(fields ...huh.Field) error { return a.run(newForm(false, fields...)) }

func (a *App) run(f *huh.Form) error {
	show := (*huh.Form).Run
	if a.Form != nil {
		show = a.Form
	}
	err := show(f.WithInput(a.In).WithOutput(a.Out))
	if errors.Is(err, huh.ErrUserAborted) {
		return errAborted
	}
	return err
}

// lines reads the input line by line, one reader for all questions: a new
// reader for each would take more than its line from a pipe, and the next
// question would find nothing.
func (a *App) lines() *bufio.Reader {
	if a.inLines == nil {
		a.inLines = bufio.NewReader(a.In)
	}
	return a.inLines
}

// readLine is the next line of the input, without its end; ok: there
// was one.
func (a *App) readLine() (line string, ok bool) {
	line, err := a.lines().ReadString('\n')
	return strings.TrimSpace(line), err == nil || line != ""
}

// askSecret asks for a key or a password. In a terminal it stays hidden;
// from a pipe (a workbook script) kingo reads one line.
func (a *App) askSecret(title string) (string, error) {
	if !a.interactive() {
		line, ok := a.readLine()
		if !ok {
			what := "key"
			if strings.Contains(strings.ToLower(title), "password") {
				what = "password"
			}
			return "", fmt.Errorf("kingo-pod found no %s on the input. Nothing changed", what)
		}
		return line, nil
	}
	var v string
	err := a.runForm(huh.NewInput().Title(title).EchoMode(huh.EchoModePassword).Value(&v))
	return strings.TrimSpace(v), err
}

// askText asks for a short text, with a check.
func (a *App) askText(title, placeholder string, check func(string) error) (string, error) {
	var v string
	in := huh.NewInput().Title(title).Placeholder(placeholder).Value(&v)
	if check != nil {
		in = in.Validate(check)
	}
	err := a.runForm(in)
	return strings.TrimSpace(v), err
}

// confirm asks a yes/no question; the safe answer is the default.
func (a *App) confirm(title string) (bool, error) { return a.confirmWith(title, "") }

// confirmWith asks a yes/no question with a line that says what "yes" does;
// No is the default.
func (a *App) confirmWith(title, what string) (bool, error) { return a.askYesNo(title, what, false) }

// confirmAsked asks for a yes to what the student asked for just before,
// such as installing the course whose line they pasted, the key it names,
// or Podman for it:
// Yes is the default there, for an Enter out of habit must not undo the
// student's own step (part 7l). What deletes, replaces or logs out keeps
// No.
func (a *App) confirmAsked(title, what string) (bool, error) { return a.askYesNo(title, what, true) }

func (a *App) askYesNo(title, what string, yes bool) (bool, error) {
	c := huh.NewConfirm().Title(title).Affirmative("Yes").Negative("No").Value(&yes)
	if what != "" {
		c = c.Description(what)
	}
	err := a.runForm(c)
	return yes, err
}

// The keys of a menu, after its title: each menu names them, Esc too
// (Frank, 18 Dec 2026), and only here.
const (
	menuHint   = "  (↑ ↓ Enter, Esc to leave)"
	searchHint = "  (↑ ↓ Enter, / to search, Esc to leave)"
	tickHint   = "  (Space ticks, Enter saves, Esc to leave)"
)

// chooseSome shows a list to tick, with the values in ticked ticked
// already; nothing ticked is an answer too.
func (a *App) chooseSome(title string, choices []choice, ticked []string) ([]string, error) {
	var v []string
	list := huh.NewMultiSelect[string]().Title(title + tickHint).Options(options(choices)...).Value(&v)
	f := newForm(false, list)
	for _, c := range choices {
		if slices.Contains(ticked, c.value) {
			press(list, tea.KeySpace)
		}
		press(list, tea.KeyDown)
	}
	press(list, tea.KeyHome)
	err := a.run(f)
	return v, err
}

// press presses a key in a menu before the student sees it. That is how a
// menu gets its ticks and the line it starts at: one that huh gets a value
// for scrolls all lines above that one out of sight (found 2 Jan 2027).
func press(f huh.Field, k tea.KeyType) { f.Update(tea.KeyMsg{Type: k}) }

// choice is one entry of a menu.
type choice struct{ label, value string }

// choose shows a menu; the list is the menu (Skizze, Runde 29).
func (a *App) choose(title string, choices []choice) (string, error) {
	return a.chooseAt(title, choices, "")
}

// chooseAt is choose with the cursor at the choice whose value is at.
func (a *App) chooseAt(title string, choices []choice, at string) (string, error) {
	var v string
	m := menu(title+menuHint, choices, &v)
	f := newForm(false, m)
	for range slices.IndexFunc(choices, func(c choice) bool { return c.value == at }) {
		press(m, tea.KeyDown)
	}
	err := a.run(f)
	return v, err
}

// chooseSearch is choose for a long menu, which / searches.
func (a *App) chooseSearch(title string, choices []choice) (string, error) {
	var v string
	err := a.run(newForm(true, menu(title+searchHint, choices, &v)))
	return v, err
}

// menu is the menu of choices, which puts the one picked into v.
func menu(title string, choices []choice, v *string) *huh.Select[string] {
	return huh.NewSelect[string]().Title(title).Options(options(choices)...).Value(v)
}

func options(choices []choice) []huh.Option[string] {
	opts := make([]huh.Option[string], len(choices))
	for i, c := range choices {
		opts[i] = huh.NewOption(c.label, c.value)
	}
	return opts
}

// when says a time the way students say it: "today 11:40",
// "yesterday 16:40", "2 Mar".
func when(t, now time.Time) string {
	t = t.In(now.Location())
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	switch {
	case y1 == y2 && m1 == m2 && d1 == d2:
		return "today " + t.Format("15:04")
	case t.Add(24*time.Hour).Format("2006-01-02") == now.Format("2006-01-02"):
		return "yesterday " + t.Format("15:04")
	case y1 == y2:
		return t.Format("2 Jan")
	}
	return t.Format("2 Jan 2006")
}
