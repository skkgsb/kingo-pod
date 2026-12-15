package docs

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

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

// Each command of the quickstart for students, such as the line that
// turns on Ubuntu, is a command of the guide for students too: when a
// command of the guide changes, the quickstart's must change with it.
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

var command = regexp.MustCompile("(?m)^```(?:sh|powershell)\\n(.*)\\n```$")
