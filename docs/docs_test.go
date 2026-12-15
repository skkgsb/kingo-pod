package docs

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
)

// The agents' copy of the guide shows no figure, and taking them out
// leaves no gap.
func TestStudentGuideWithoutFigures(t *testing.T) {
	if !strings.Contains(studentGuide, "](img/") {
		t.Fatal("STUDENT-GUIDE.md has no figure: this test checks nothing")
	}
	if strings.Contains(StudentGuide, "](img/") || strings.Contains(StudentGuide, "![") {
		t.Error("the agents' copy of the guide still shows a figure")
	}
	if strings.Contains(StudentGuide, "\n\n\n") {
		t.Error("taking a figure out left two blank lines")
	}
}

// The figure of the commands shows every shortcut, and none with letters
// of kp 2.0.0-rc.25 and before (parts N and O): figures.py writes them by
// hand, as Python cannot read the Go list.
func TestCommandsFigureHasEveryShortcut(t *testing.T) {
	for _, f := range []string{"img/student-commands.svg", "img/student-commands-narrow.svg"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		svg := string(b)
		for _, name := range shortcut.Names() {
			if !strings.Contains(svg, ">"+name+"<") {
				t.Errorf("%s lacks %s (site/scripts/figures.py, AGAIN and SAME)", f, name)
			}
		}
		for _, name := range shortcut.Reserved() {
			if !slices.Contains(shortcut.Names(), name) && strings.Contains(svg, ">"+name+"<") {
				t.Errorf("%s still shows %s, which kp 2.0.0-rc.25 had", f, name)
			}
		}
	}
}

// A link from one file of docs/ to a part of another, as in
// STUDENT-GUIDE.md#before-you-start, goes to a heading of that file. The
// website's build checks only the links within a guide, and the
// quickstarts lead into the guides by such links: a heading that changes
// its words would leave them pointing at nothing.
func TestLinksToPartsOfOtherFiles(t *testing.T) {
	files, err := filepath.Glob("*.md")
	if err != nil {
		t.Fatal(err)
	}
	text := map[string]string{}
	parts := map[string][]string{}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text[f] = string(b)
		code := false
		for _, line := range strings.Split(text[f], "\n") {
			if strings.HasPrefix(line, "```") {
				code = !code
			}
			if h := heading.FindStringSubmatch(line); h != nil && !code {
				parts[f] = append(parts[f], slug(h[1]))
			}
		}
	}
	checked := 0
	for _, f := range files {
		for _, l := range partLink.FindAllStringSubmatch(text[f], -1) {
			to, part := l[1], l[2]
			if _, ok := parts[to]; !ok {
				continue // a file outside docs/
			}
			checked++
			if !slices.Contains(parts[to], part) {
				t.Errorf("%s links to %s#%s, which is no heading of %s", f, to, part, to)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no link to a part of another file: this test checks nothing")
	}
}

// Each command of the quickstart for students, such as the line that
// turns on Ubuntu, is a command of the guide for students too: when the
// guide's changes, the quickstart's must change with it.
func TestQuickstartCommandsAreTheGuides(t *testing.T) {
	quick, err := os.ReadFile("STUDENT-QUICKSTART.md")
	if err != nil {
		t.Fatal(err)
	}
	commands := command.FindAllStringSubmatch(string(quick), -1)
	if len(commands) == 0 {
		t.Fatal("STUDENT-QUICKSTART.md has no command: this test checks nothing")
	}
	lines := strings.Split(studentGuide, "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i]) // a command in a list is indented
	}
	for _, c := range commands {
		if !slices.Contains(lines, c[1]) {
			t.Errorf("STUDENT-QUICKSTART.md has %q, which STUDENT-GUIDE.md does not have", c[1])
		}
	}
}

var (
	command  = regexp.MustCompile("(?m)^```(?:sh|powershell)\\n(.*)\\n```$")
	heading  = regexp.MustCompile(`^#{1,6} (.+)$`)
	partLink = regexp.MustCompile(`\]\(([\w.-]+\.md)#([\w-]+)\)`)
)

// slug is the name of a heading in a link, as GitHub and the website make
// it: small letters, a space as -, and no punctuation.
func slug(h string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(h) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
}
