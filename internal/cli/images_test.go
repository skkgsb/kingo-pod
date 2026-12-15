package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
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

// The images the courses on the laptop need: of every version kingo-pod
// keeps, with a variant, a preview's too; none of a course without apps
// or of a folder being filled, also one a preview cut short left. A version it cannot read, or of app
// versions it does not know, is an error (part U).
func TestNeededImages(t *testing.T) {
	l := newLaptop(t)
	a, _ := l.app()
	root := a.Places.Courses()
	if got, err := a.neededImages(); err != nil || len(got) != 0 {
		t.Fatalf("no courses: %v %v", got, err)
	}
	putSpec(t, root, "om-2027", "1.0.0", "[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n")
	putSpec(t, root, "om-2027", "1.1.0", "[apps]\non = [\"jupyter\"]\nfrom = \"2.0.0\"\nvariants = { jupyter = \"ml\" }\n")
	putSpec(t, root, "om-2027-preview", "2.0.0", "[apps]\non = [\"qdrant\"]\nfrom = \"2.0.0\"\n")
	putSpec(t, root, "plain-2027", "1.0.0", "")
	for _, filling := range []string{filepath.Join("om-2027", ".1.2.0-filling"), filepath.Join(".om-2027-preview-123", "2.0.0")} {
		if err := os.MkdirAll(filepath.Join(root, filling), 0o755); err != nil { // without a spec
			t.Fatal(err)
		}
	}
	got, err := a.neededImages()
	if err != nil {
		t.Fatal(err)
	}
	var refs []string
	for _, img := range got {
		refs = append(refs, img.Ref())
	}
	ref := func(app string) string {
		img, err := apps.Course{From: "2.0.0", Variants: map[string]string{"jupyter": "ml"}}.Image(app)
		if err != nil {
			t.Fatal(err)
		}
		return img.Ref()
	}
	for _, app := range []string{"postgres", "n8n", "n8n-runners", "jupyter", "qdrant"} {
		if !slices.Contains(refs, ref(app)) {
			t.Errorf("no %s: %v", app, refs)
		}
	}
	plainJupyter, _ := apps.Course{From: "2.0.0"}.Image("jupyter")
	if slices.Contains(refs, plainJupyter.Ref()) {
		t.Errorf("Jupyter without the variant, which no course chose: %v", refs)
	}

	putSpec(t, root, "new-2028", "1.0.0", "[apps]\non = [\"n8n\"]\nfrom = \"9.9.9\"\n")
	if _, err := a.neededImages(); err == nil {
		t.Error("a set this kingo-pod does not know: no error")
	}
	os.RemoveAll(filepath.Join(root, "new-2028"))
	if err := os.WriteFile(filepath.Join(root, "om-2027", "1.0.0", course.SpecFile), []byte("version = ["), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := a.neededImages(); err == nil {
		t.Error("an unreadable version: no error")
	}
}
