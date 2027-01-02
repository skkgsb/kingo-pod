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
	tagged.Names = []string{formerImages[1], "docker.io/langflowai/langflow:1.13.2"}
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
		row("search", searchImage.Ref()),                                          // the document search's of now
		row("address", addressImage.Ref()),                                        // the web server's for its address
		row("busy", formerImages[3]),                                              // rmi fails: taken since
		other,                                                                     // someone else's name too (1)
		two,                                                                       // goes
	), inUse: map[string]bool{"busy": true}}
	var said []string
	m := newManager(t, f)
	m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
	m.Needed = func() ([]Course, error) { return []Course{{Name: "om-2027", From: "2.0.0"}}, nil } // PostgreSQL
	m.pruneOld(context.Background())
	if got := f.called("rmi"); !slices.EqualFunc(got, [][]string{{"rmi", "old"}, {"rmi", "busy"}, {"rmi", "two"}}, slices.Equal) {
		t.Errorf("rmi: %v", got)
	}
	if !slices.Equal(said, []string{"✓ kingo-pod deleted 2 images of the apps that nothing needs any more."}) {
		t.Errorf("said: %q", said)
	}
}

// Without Needed, or when it cannot tell (a course it cannot read, app
// versions it does not know), no image goes and Podman is not asked.
func TestPruneImagesWhenUnsure(t *testing.T) {
	for _, needed := range []func() ([]Course, error){
		nil,
		func() ([]Course, error) { return nil, errors.New("unreadable") },
		func() ([]Course, error) { return []Course{{Name: "new-2028", On: []string{"n8n"}, From: "9.9.9"}}, nil }, // app versions it does not know
	} {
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
// container holds, LibreOffice's and the document search's too; without it
// only the old ones.
func TestRemoveImages(t *testing.T) {
	postgres := sets["2.0.0"]["postgres"].Ref()
	held := row("held", sets["2.0.0"]["n8n"].Ref())
	held.Containers = 2
	rows := []imageRow{row("old", formerImages[0]), row("postgres", postgres), row("office", officeImage.Ref()), row("search", searchImage.Ref()), held}
	for _, tc := range []struct {
		all  bool
		gone []string
	}{{false, []string{"old"}}, {true, []string{"old", "postgres", "office", "search"}}} {
		f := &fake{images: imagesJSON(t, rows...)}
		m := newManager(t, f)
		var said []string
		m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
		m.Needed = func() ([]Course, error) { return []Course{{Name: "om-2027", From: "2.0.0"}}, nil } // PostgreSQL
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

// A name with a digest is no tag.
func TestTagged(t *testing.T) {
	for _, tc := range []struct {
		r    imageRow
		want bool
	}{
		{imageRow{}, false},
		{imageRow{Names: []string{"docker.io/n8nio/n8n@sha256:" + strings.Repeat("b", 64)}}, false},
		{imageRow{Names: []string{"docker.io/pgvector/pgvector@sha256:" + strings.Repeat("b", 64), "docker.io/pgvector/pgvector:pg16-trixie"}}, true},
	} {
		if got := tc.r.tagged(); got != tc.want {
			t.Errorf("%+v: tagged %v", tc.r, got)
		}
	}
}

// pinFiles are the files of this package that pin images.
var pinFiles = []string{"apps.toml", "office.go", "search.go", "address.go"}

// pinned are the images a version of pinFiles pins.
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

// Every image a release pinned is pinned now or in formerImages: a pin
// that changes must leave its digest there, or kingo-pod no longer knows
// the old image as its own and leaves it on every laptop (part U). It
// needs git and the releases' tags, which the CI's test job fetches; in
// the CI it fails without them, elsewhere it says why and checks nothing.
func TestFormerImagesKept(t *testing.T) {
	// the patterns read today's files as they are, or this test would
	// pass on a change of their form
	var now string
	for _, name := range pinFiles {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		now += string(data) + "\n"
	}
	if strings.Contains(now, strings.Repeat("0", 64)) {
		t.Error("an image is pinned by zeros: put its digest in once it is published")
	}
	if got := setOf(pinsIn(now)); !maps.Equal(pinnedImages(), got) {
		t.Fatalf("the patterns find %v in today's files, which pin %v", slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(pinnedImages())))
	}

	out, err := exec.Command("git", "tag", "--list", "v2.*").Output()
	tags := strings.Fields(string(out))
	if err != nil || len(tags) == 0 {
		if os.Getenv("CI") != "" {
			t.Fatalf("git knows no release of kingo-pod 2: %v (the test job fetches the tags)", err)
		}
		t.Skipf("git knows no release of kingo-pod 2 here: %v", err)
	}
	own, found := ownImages(), 0
	for _, tag := range tags {
		for _, name := range pinFiles {
			data, err := exec.Command("git", "show", tag+":internal/apps/"+name).Output()
			if err != nil {
				continue // the release had no such file yet
			}
			for _, ref := range pinsIn(string(data)) {
				found++
				if !own[ref] {
					t.Errorf("%s pinned %s in %s, which is neither pinned now nor in formerImages", tag, ref, name)
				}
			}
		}
	}
	if found == 0 {
		t.Errorf("no pin in the files of %d releases: did their form change?", len(tags))
	}
}

func setOf(list []string) map[string]bool {
	out := map[string]bool{}
	for _, s := range list {
		out[s] = true
	}
	return out
}

// Up deletes the old images once an app started, whose container holds
// the new image; when every app ran on as it was, it does not ask Podman
// for its images.
func TestUpDeletesOldImagesAfterAStart(t *testing.T) {
	c := postgresOnly(t)
	old := imagesJSON(t, row("old", formerImages[0]))
	first := &fake{ps: "[]", missing: map[string]bool{}, images: old}
	m := newManager(t, first)
	m.Needed = func() ([]Course, error) { return nil, nil }
	if err := m.Up(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if got := first.called("rmi"); len(got) != 1 || got[0][1] != "old" {
		t.Errorf("rmi after a start: %v", got)
	}
	run := slices.IndexFunc(first.calls, func(c []string) bool { return c[0] == "run" })
	if rmi := slices.IndexFunc(first.calls, func(c []string) bool { return c[0] == "rmi" }); rmi < run {
		t.Errorf("rmi before the container that holds the new image: %v", first.calls)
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

// So does a container beside the apps that is made anew, once the one of
// before is gone.
func TestSideDeletesOldImages(t *testing.T) {
	f := &fake{missing: map[string]bool{}, images: imagesJSON(t, row("old", formerImages[0]), row("office", officeImage.Ref()))}
	m := newManager(t, f)
	m.Needed = func() ([]Course, error) { return nil, nil }
	if err := m.sideClear(context.Background(), officeSide, sideIs{there: true, replaced: true}); err != nil {
		t.Fatal(err)
	}
	if got := f.called("rmi"); len(got) != 1 || got[0][1] != "old" {
		t.Errorf("rmi: %v", got)
	}
	rm := slices.IndexFunc(f.calls, func(c []string) bool { return c[0] == "rm" })
	if rmi := slices.IndexFunc(f.calls, func(c []string) bool { return c[0] == "rmi" }); rm < 0 || rmi < rm {
		t.Errorf("rmi before the container went: %v", f.calls)
	}
}

// On a Mac whose Podman machine stands still, kp uninstall deletes no
// image and says why; without a machine there is none.
func TestRemoveImagesWithoutTheMachine(t *testing.T) {
	for _, tc := range []struct {
		f    *mac
		want bool // an error that says why
	}{{&mac{exists: true}, true}, {&mac{}, false}} {
		m := newManager(t, nil)
		m.Podman, m.GOOS = tc.f, "darwin"
		if err := m.RemoveImages(context.Background(), true); (err != nil) != tc.want {
			t.Errorf("machine %+v: %v", tc.f.exists, err)
		}
		if tc.f.did("images") != 0 || tc.f.did("rmi") != 0 {
			t.Errorf("machine %v: calls %v", tc.f.exists, tc.f.calls)
		}
	}
}

// Remove deletes a course's apps, and then the images no other course
// needs.
func TestRemoveDeletesTheImagesOfTheApps(t *testing.T) {
	f := &fake{ps: "[]", images: imagesJSON(t, row("n8n", sets["2.0.0"]["n8n"].Ref()), row("postgres", sets["2.0.0"]["postgres"].Ref()))}
	m := newManager(t, f)
	m.Needed = func() ([]Course, error) { return []Course{{Name: "bi-2027", From: "2.0.0"}}, nil } // PostgreSQL only
	if err := m.Remove(context.Background(), "om-2027"); err != nil {
		t.Fatal(err)
	}
	if got := f.called("rmi"); len(got) != 1 || got[0][1] != "n8n" {
		t.Errorf("rmi: %v", got)
	}
}

// An app that a course or a project no longer has: Up and Drop take its
// container away, with n8n its runners, and leave its data and every other
// container; Drop without an app takes them all.
func TestDrop(t *testing.T) {
	was := Course{Name: "own--aaaaaaaaaa", Shown: "thesis", Offset: freeOffset(t), On: []string{"n8n", "qdrant"}, From: "2.0.0", Dir: t.TempDir()}
	var rows []string
	for _, name := range []string{was.Container("postgres"), was.Container("n8n"), was.Container("n8n-runners"), was.Container("qdrant")} {
		rows = append(rows, fmt.Sprintf(`{"Names":[%q],"State":"running","Labels":{"io.kp.course":%q}}`, name, was.Name))
	}
	rows = append(rows, `{"Names":["kingo-pod-om-2027-n8n"],"State":"exited","Labels":{"io.kp.course":"om-2027"}}`)
	for _, tc := range []struct {
		on, gone []string
		said     string
	}{
		{[]string{"n8n", "qdrant"}, nil, ""},
		{[]string{"qdrant"}, []string{"n8n", "n8n-runners"}, "✓ kingo-pod stopped what thesis no longer has: n8n. The data stays."},
		{nil, []string{"n8n", "n8n-runners", "qdrant", "postgres"}, "✓ kingo-pod stopped what thesis no longer has: PostgreSQL, n8n, Qdrant. The data stays."},
	} {
		f := &fake{ps: "[" + strings.Join(rows, ",") + "]"}
		m := newManager(t, f)
		var said []string
		m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
		c := was
		c.On = tc.on
		if err := m.Drop(context.Background(), c); err != nil {
			t.Fatal(err)
		}
		var gone []string
		for _, call := range f.called("rm") {
			for _, arg := range call {
				if strings.HasPrefix(arg, "kingo-pod-") {
					gone = append(gone, strings.TrimPrefix(arg, "kingo-pod-"+was.Name+"-"))
				}
			}
		}
		slices.Sort(gone)
		slices.Sort(tc.gone)
		if !slices.Equal(gone, tc.gone) || strings.Join(said, "\n") != tc.said {
			t.Errorf("%v: rm %v, said %q", tc.on, gone, said)
		}
		if len(f.called("volume")) != 0 {
			t.Errorf("%v: %v", tc.on, f.calls)
		}
	}
}

// The images of every project come from one question to Podman.
func TestImagesOf(t *testing.T) {
	c := Course{Name: "om-2027", On: []string{"n8n", "qdrant"}, From: "2.0.0"}
	ref := func(app string) string { img, _ := c.Image(app); return img.Ref() }
	n8n := row("n", ref("n8n"))
	n8n.RepoDigests = append(n8n.RepoDigests, "docker.io/n8nio/n8n@sha256:platform")
	n8n.Size = 1300
	pg := row("p", ref("postgres"))
	pg.Size = 400
	f := &fake{images: imagesJSON(t, n8n, pg, row("x", "docker.io/library/other@sha256:1"))}
	have, err := newManager(t, f).Images(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	size, missing, err := have.Of(c)
	if err != nil || size != 1700 || !slices.Equal(missing, []string{"n8n-runners", "qdrant"}) || len(f.calls) != 1 {
		t.Errorf("%d %v %v after %v", size, missing, err, f.calls)
	}
	if size, missing, err := Images(nil).Of(c); size != 0 || missing != nil || err != nil {
		t.Errorf("nobody knows: %d %v %v", size, missing, err)
	}
	c.From = "9.9.9"
	if _, _, err := have.Of(c); err == nil {
		t.Error("versions this kingo-pod does not know: no error")
	}
}

// Each app a student can choose says what it is for.
func TestAbout(t *testing.T) {
	for _, name := range Choosable(Latest()) {
		if a, _ := Lookup(name); a.About == "" && a.CourseFolder == "" {
			t.Errorf("%s says nothing", name)
		}
	}
}
