package docs

import (
	"strings"
	"testing"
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
