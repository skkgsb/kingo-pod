package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
)

// putSpec writes a version of a course as kingo-pod keeps it.
func putSpec(t *testing.T, root, name, ver, body string) {
	t.Helper()
	dir := filepath.Join(root, name, ver)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	spec := "title = \"" + name + "\"\nversion = \"" + ver + "\"\nchanges = \"New.\"\nport-offset = 100\n" + body
	if err := os.WriteFile(filepath.Join(dir, course.SpecFile), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The courses whose apps' images stay: every version kingo-pod keeps,
// previews too; none without apps, and no folder being filled, also none
// a preview cut short left. A version it cannot read is an error (part U).
func TestNeededCourses(t *testing.T) {
	l := newLaptop(t)
	a, _ := l.app()
	root := a.Places.Courses()
	if got, err := a.neededCourses(); err != nil || len(got) != 0 {
		t.Fatalf("no courses: %v %v", got, err)
	}
	putSpec(t, root, "om-2027", "1.0.0", "[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n")
	putSpec(t, root, "om-2027", "1.1.0", "[apps]\non = [\"jupyter\"]\nfrom = \"2.0.0\"\nvariants = { jupyter = \"project-packages\" }\n")
	putSpec(t, root, "om-2027-preview", "2.0.0", "[apps]\non = [\"qdrant\"]\nfrom = \"2.0.0\"\n")
	putSpec(t, root, "plain-2027", "1.0.0", "")
	for _, filling := range []string{filepath.Join("om-2027", ".1.2.0-filling"), filepath.Join(".om-2027-preview-123", "2.0.0")} {
		if err := os.MkdirAll(filepath.Join(root, filling), 0o755); err != nil { // without a spec
			t.Fatal(err)
		}
	}
	got, err := a.neededCourses()
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, c := range got {
		seen = append(seen, c.Name+" "+strings.Join(c.On, ",")+" "+c.Variants["jupyter"])
	}
	slices.Sort(seen)
	if want := []string{"om-2027 jupyter project-packages", "om-2027 n8n ", "om-2027-preview qdrant "}; !slices.Equal(seen, want) {
		t.Errorf("courses %q, want %q", seen, want)
	}

	if err := os.WriteFile(filepath.Join(root, "om-2027", "1.0.0", course.SpecFile), []byte("version = ["), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.neededCourses(); err == nil {
		t.Error("an unreadable version: no error")
	}
}
