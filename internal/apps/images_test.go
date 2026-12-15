package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// imagesJSON is what podman images --format json says of rows.
func imagesJSON(t *testing.T, rows ...imageRow) string {
	t.Helper()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// row is an image by its ID and digest, without a tag or a container.
func row(id, ref string) imageRow {
	return imageRow{ID: id, RepoDigests: []string{ref}}
}

// The four rules of part U, each on an image of its own: only the old,
// untagged image of kingo-pod that no course needs and no container holds
// goes.
func TestPruneImagesKeepsAllButTheOld(t *testing.T) {
	postgres := sets["2.0.0"]["postgres"].Ref()
	tagged := row("tagged", formerImages[1])
	tagged.RepoTags = []string{"docker.io/langflowai/langflow:1.13.2"}
	held := row("held", formerImages[2])
	held.Containers = 1
	// the same image pulled by someone else by a name of their own
	other := row("other", formerImages[4])
	other.RepoDigests = append(other.RepoDigests, "docker.io/someone/mail@sha256:"+strings.Repeat("c", 64))
	// kingo-pod's pull: the index's digest and the platform's manifest's
	two := row("two", formerImages[5])
	repo, _, _ := strings.Cut(formerImages[5], "@")
	two.RepoDigests = append(two.RepoDigests, repo+"@sha256:"+strings.Repeat("d", 64))
	f := &fake{images: imagesJSON(t,
		row("old", formerImages[0]), // goes
		row("postgres", postgres),   // a course needs it (3)
		tagged,                      // someone named it (2)
		held,                        // a container holds it (4)
		row("theirs", "docker.io/library/alpine@sha256:"+strings.Repeat("a", 64)), // not kingo-pod's (1)
		row("office", officeImage.Ref()),                                          // LibreOffice's of now
		row("busy", formerImages[3]),                                              // rmi fails: taken since
		other,                                                                     // someone else's name too (1)
		two,                                                                       // goes
	), inUse: map[string]bool{"busy": true}}
	var said []string
	m := newManager(t, f)
	m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
	m.Needed = func() ([]Image, error) { return []Image{sets["2.0.0"]["postgres"]}, nil }
	m.pruneOld(context.Background())
	if got := f.called("rmi"); !slices.EqualFunc(got, [][]string{{"rmi", "old"}, {"rmi", "busy"}, {"rmi", "two"}}, slices.Equal) {
		t.Errorf("rmi: %v", got)
	}
	if !slices.Equal(said, []string{"✓ kingo-pod deleted 2 images of the apps that nothing needs any more."}) {
		t.Errorf("said: %q", said)
	}
}

// Without Needed, or when it cannot tell, no image goes and Podman is not
// asked.
func TestPruneImagesWhenUnsure(t *testing.T) {
	for _, needed := range []func() ([]Image, error){nil, func() ([]Image, error) { return nil, errors.New("unreadable") }} {
		f := &fake{images: imagesJSON(t, row("old", formerImages[0]))}
		m := newManager(t, f)
		m.Needed = needed
		m.pruneOld(context.Background())
		if len(f.calls) != 0 {
			t.Errorf("calls: %v", f.calls)
		}
	}
}

// kp uninstall --keys-and-data deletes every image of kingo-pod that no
// container holds, LibreOffice's too; without it only the old ones.
func TestRemoveImages(t *testing.T) {
	postgres := sets["2.0.0"]["postgres"].Ref()
	held := row("held", sets["2.0.0"]["n8n"].Ref())
	held.Containers = 2
	rows := []imageRow{row("old", formerImages[0]), row("postgres", postgres), row("office", officeImage.Ref()), held}
	for _, tc := range []struct {
		all  bool
		gone []string
	}{{false, []string{"old"}}, {true, []string{"old", "postgres", "office"}}} {
		f := &fake{images: imagesJSON(t, rows...)}
		m := newManager(t, f)
		var said []string
		m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
		m.Needed = func() ([]Image, error) { return []Image{sets["2.0.0"]["postgres"]}, nil }
		if err := m.RemoveImages(context.Background(), tc.all); err != nil {
			t.Fatal(err)
		}
		var gone []string
		for _, c := range f.called("rmi") {
			gone = append(gone, c[1])
		}
		if !slices.Equal(gone, tc.gone) {
			t.Errorf("all %v: rmi %v, want %v", tc.all, gone, tc.gone)
		}
		if want := fmt.Sprintf("deleted %d image", len(tc.gone)); len(said) != 1 || !strings.Contains(said[0], want) {
			t.Errorf("all %v: said %q", tc.all, said)
		}
	}
}

// A name with a digest, and Podman's <none>, are no tag.
func TestTagged(t *testing.T) {
	for _, tc := range []struct {
		r    imageRow
		want bool
	}{
		{imageRow{}, false},
		{imageRow{Names: []string{"docker.io/n8nio/n8n@sha256:" + strings.Repeat("b", 64)}}, false},
		{imageRow{RepoTags: []string{"<none>:<none>"}}, false},
		{imageRow{RepoTags: []string{"docker.io/pgvector/pgvector:pg16-trixie"}}, true},
		{imageRow{Names: []string{"localhost/someone-else:1"}}, true},
	} {
		if got := tc.r.tagged(); got != tc.want {
			t.Errorf("%+v: tagged %v", tc.r, got)
		}
	}
}

// pinned are the images a version of apps.toml and office.go pins.
var pinned = []*regexp.Regexp{
	regexp.MustCompile(`repo = "([^"]+)"\s*\ntag = "[^"]+"\s*\ndigest = "(sha256:[0-9a-f]{64})"`),
	regexp.MustCompile(`Repo: "([^"]+)", Tag: "[^"]+",\s*Digest: "(sha256:[0-9a-f]{64})"`),
}

func pinsIn(text string) []string {
	var out []string
	for _, re := range pinned {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			out = append(out, m[1]+"@"+m[2])
		}
	}
	return out
}

// Every image the last release pinned is pinned now or in formerImages:
// a pin that changes must leave its digest there, or kingo-pod no longer
// knows the old image as its own and leaves it on every laptop (part U).
// It needs git and the last release's tag, which the CI's test job
// fetches; without them it says why and checks nothing.
func TestFormerImagesKept(t *testing.T) {
	// the patterns read today's files as they are, or this test would
	// pass on a change of their form
	var now string
	for _, name := range []string{"apps.toml", "office.go"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		now += string(data) + "\n"
	}
	want := map[string]bool{officeImage.Ref(): true}
	for _, set := range sets {
		for img := range maps.Values(set) {
			want[img.Ref()] = true
		}
	}
	if got := pinsIn(now); !maps.Equal(want, setOf(got)) {
		t.Fatalf("the patterns find %v in today's files, which pin %v", got, slices.Sorted(maps.Keys(want)))
	}

	// from the commit before: on a release's own commit, HEAD's tag is
	// today's files
	tag, err := exec.Command("git", "describe", "--tags", "--abbrev=0", "--match", "v2.*", "HEAD^").Output()
	if err != nil {
		t.Skipf("git knows no release of kingo-pod 2 here: %v", err)
	}
	last := strings.TrimSpace(string(tag))
	own := ownImages()
	for _, name := range []string{"apps.toml", "office.go"} {
		data, err := exec.Command("git", "show", last+":internal/apps/"+name).Output()
		if err != nil {
			continue // the release had no such file yet
		}
		for _, ref := range pinsIn(string(data)) {
			if !own[ref] {
				t.Errorf("%s pinned %s in %s, which is neither pinned now nor in formerImages", last, ref, name)
			}
		}
	}
}

func setOf(list []string) map[string]bool {
	out := map[string]bool{}
	for _, s := range list {
		out[s] = true
	}
	return out
}

// Up deletes the old images once an app started, after it answers; when
// every app ran on as it was, it does not ask Podman for its images.
func TestUpDeletesOldImagesAfterAStart(t *testing.T) {
	c := postgresOnly(t)
	old := imagesJSON(t, row("old", formerImages[0]))
	first := &fake{ps: "[]", missing: map[string]bool{}, images: old}
	m := newManager(t, first)
	m.Needed = func() ([]Image, error) { return nil, nil }
	if err := m.Up(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if got := first.called("rmi"); len(got) != 1 || got[0][1] != "old" {
		t.Errorf("rmi after a start: %v", got)
	}
	if last := first.calls[len(first.calls)-1]; last[0] != "rmi" {
		t.Errorf("the last call is %v, not rmi: the apps first", last)
	}

	again := &fake{ps: psOf(first, "om-2027", "running"), images: old}
	m.Podman = again
	if err := m.Up(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if got := again.called("images"); len(got) != 0 {
		t.Errorf("podman images while nothing started: %v", got)
	}
}

// On a Mac whose Podman machine stands still, kp uninstall deletes no
// image and says why (ErrMachineStopped); without a machine there is none.
func TestRemoveImagesWithoutTheMachine(t *testing.T) {
	for _, tc := range []struct {
		f    *mac
		want error
	}{{&mac{exists: true}, ErrMachineStopped}, {&mac{}, nil}} {
		m := newManager(t, nil)
		m.Podman, m.GOOS = tc.f, "darwin"
		m.Needed = func() ([]Image, error) { return nil, nil }
		if err := m.RemoveImages(context.Background(), true); err != tc.want {
			t.Errorf("machine %+v: %v", tc.f.exists, err)
		}
		if tc.f.did("images") != 0 || tc.f.did("rmi") != 0 {
			t.Errorf("machine %v: calls %v", tc.f.exists, tc.f.calls)
		}
	}
}
