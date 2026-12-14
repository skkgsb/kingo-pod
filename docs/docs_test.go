package docs

import (
	"os"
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

// The figure of the commands shows every shortcut, and none with l (part
// N): figures.py writes its table by hand, as Python cannot read the Go
// list.
func TestCommandsFigureHasEveryShortcut(t *testing.T) {
	for _, f := range []string{"img/student-commands.svg", "img/student-commands-narrow.svg"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		svg := string(b)
		for _, name := range shortcut.Names() {
			if !strings.Contains(svg, ">"+name+"<") {
				t.Errorf("%s lacks %s (site/scripts/figures.py, ROWS)", f, name)
			}
		}
		for _, name := range shortcut.Reserved() {
			if _, gone := shortcut.Former(name); gone && strings.Contains(svg, ">"+name+"<") {
				t.Errorf("%s still shows %s, which went in part N", f, name)
			}
		}
	}
}
