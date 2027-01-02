package apps

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// noSearch is a list on which nobody is left: folders says so, after a look
// of the test.
type noSearch struct{ look func() }

var errNobody = errors.New("nobody searches any more")

func (l noSearch) Folders() ([]SearchFolder, error) {
	l.look()
	return nil, errNobody
}
func (noSearch) Shut() error            { return nil }
func (noSearch) Open() error            { return nil }
func (noSearch) Left([]string) []string { return nil }

// The search's folder is there before SearchUp reads the list: whoever takes
// the last one off it from then on sees that a search comes. Without a
// container, a folder that SearchUp made goes again; one of before stays, as
// it says that Podman may hold what the search noted.
func TestSearchUpFolder(t *testing.T) {
	access := filepath.Join(t.TempDir(), "search", "access")
	there := func() bool {
		fi, err := os.Stat(access)
		return err == nil && fi.IsDir()
	}
	list := noSearch{func() {
		if !there() {
			t.Error("SearchUp read the list before the folder was there")
		}
	}}
	if err := new(Manager).SearchUp(t.Context(), access, list); err != errNobody || there() {
		t.Errorf("the first start: %v, and the folder stays: %v", err, there())
	}
	if err := os.MkdirAll(access, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := new(Manager).SearchUp(t.Context(), access, list); err != errNobody || !there() {
		t.Errorf("a later start: %v, and the folder stays: %v", err, there())
	}
}
