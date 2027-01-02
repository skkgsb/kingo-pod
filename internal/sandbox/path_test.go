package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenFirst(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may read every folder")
	}
	open, closed := t.TempDir(), filepath.Join(t.TempDir(), "closed")
	if err := os.Mkdir(closed, 0); err != nil {
		t.Fatal(err)
	}
	path := func(dirs ...string) string { return strings.Join(dirs, string(os.PathListSeparator)) }
	// a folder that is not there yet stays: a program may come there
	gone := filepath.Join(open, "gone")
	if got, want := OpenFirst(path(closed, open, "", gone, "bin")), path(open, "", gone, "bin", closed); got != want {
		t.Errorf("%q, not %q", got, want)
	}
	if got := OpenFirst(""); got != "" {
		t.Errorf("an empty PATH became %q", got)
	}
}
