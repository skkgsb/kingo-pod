package apps

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

// oneSearches is a list with one person, until another terminal takes that
// one off it (gone).
type oneSearches struct {
	access string
	gone   bool
}

var errNobody = errors.New("nobody searches any more")

func (l *oneSearches) now() error {
	if l.gone {
		return errNobody
	}
	return nil
}
func (l *oneSearches) Folders() ([]SearchFolder, error) { return nil, l.now() }
func (l *oneSearches) Shut() error {
	if err := l.now(); err != nil {
		return err
	}
	return search.Shut(l.access)
}
func (*oneSearches) Open() error            { return nil }
func (*oneSearches) Left([]string) []string { return nil }

// noImage is a Podman that has no image yet, and no container.
type noImage struct{ onPull func() error }

type exits int

func (exits) Error() string   { return "exit status" }
func (e exits) ExitCode() int { return int(e) }

func (p noImage) Run(_ context.Context, _ io.Reader, _, _ io.Writer, args ...string) error {
	switch args[0] {
	case "image":
		return exits(1)
	case "pull":
		return p.onPull()
	case "run":
		return errors.New("a container")
	}
	return nil
}

// The folder of the search's list says that there may be a container. So it
// is not there during the first download, and neither after one that failed,
// nor when the last one went off the list meanwhile: no container comes then.
// (That it is there from podman run on: TestServeOffInTheFirstDownload of
// package cli, as a start looks at the port of the search first.)
func TestSearchUpFolder(t *testing.T) {
	offline := errors.New("no network")
	for name, c := range map[string]struct {
		pulls error // what the download ends with
		goes  bool  // the last one off the list, during the download
		want  error
	}{
		"no network":     {offline, false, offline},
		"nobody is left": {nil, true, errNobody},
	} {
		list := &oneSearches{access: filepath.Join(t.TempDir(), "search", "access")}
		there := func() bool { _, err := os.Stat(list.access); return err == nil }
		m := &Manager{GOOS: "linux", Say: func(string, ...any) {}, Podman: noImage{func() error {
			if there() {
				t.Errorf("%s: the folder is there during the download", name)
			}
			list.gone = c.goes
			return c.pulls
		}}}
		if err := m.SearchUp(t.Context(), list.access, list); !errors.Is(err, c.want) || there() {
			t.Errorf("%s: %v, and the folder is there: %v", name, err, there())
		}
	}
}
