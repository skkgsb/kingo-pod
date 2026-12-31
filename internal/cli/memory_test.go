package cli

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
)

func machineOf(mib string) string {
	return `[{"Name":"podman-machine-default*","Default":true,"Running":true,"Memory":"` + mib + `"}]`
}

const (
	gb2 = "2147483648"
	gb4 = "4294967296"
	gb8 = "8589934592"
)

// LibreOffice and the document search run beside a course's apps, one each
// for the laptop, so Podman's machine should have memory for them as soon
// as any project has them: in the size of a machine made now, in kp status
// and in kp doctor (Frank, 31 Dec 2026).
func TestMemoryCountsTheAgentsContainers(t *testing.T) {
	l := newLaptop(t)
	other := practice(t, l)
	dir, _, _ := appsCoursePreview(t, l, "ai-mba-2027") // its apps want 3 GB
	l.cwd = dir
	f := &fakePodman{machines: machineOf(gb4)}
	l.podman = f
	advice := func(who, want string) string {
		return upper(who) + " " + want + " of memory, and Podman's machine has 4 GB. To give it more, "
	}
	if r := l.run("", "status"); strings.Contains(r.out, "of memory, and") {
		t.Errorf("the apps alone fit:\n%s", r.out)
	}
	// 3 GB, and 1 GB for LibreOffice of another project: still 4 GB
	if r := l.run("", "projects", "libreoffice", "on", other); r.code != 0 {
		t.Fatal(r.err)
	}
	if r := l.run("", "status"); strings.Contains(r.out, "of memory, and") {
		t.Errorf("the apps and LibreOffice fit:\n%s", r.out)
	}
	if r := l.run("", "projects", "search", "on", other); r.code != 0 {
		t.Fatal(r.err)
	}
	all := advice("the apps of ai-mba-2027-preview, LibreOffice and the document search want", "7 GB") + "run kp apps and choose Give the apps more memory"
	for _, cmd := range []string{"status", "doctor"} {
		if r := l.run("", cmd); !strings.Contains(r.out, all) {
			t.Errorf("%s in the course's project:\n%s", cmd, r.out)
		}
	}
	f.machines = machineOf(gb8)
	for _, cmd := range []string{"status", "doctor"} {
		if r := l.run("", cmd); strings.Contains(r.out, "of memory, and") {
			t.Errorf("%s with 8 GB:\n%s", cmd, r.out)
		}
	}
	l.goos = "linux"
	f.machines = machineOf(gb2)
	if r := l.run("", "status"); strings.Contains(r.out, "Podman's machine") {
		t.Errorf("Linux has no machine:\n%s", r.out)
	}
	l.goos = "darwin"

	// a machine made now, for the apps alone, has room for the others too
	f = &fakePodman{noImages: true, machines: "[]"}
	l.podman = f
	a, _ := l.app()
	list := projects(t, l)
	p, _ := list.Find(dir, l.places.Home)
	a.getApps(t.Context(), p)
	if f.called("machine", "init", "--memory", "7168", "--now") != 1 {
		t.Errorf("a machine made now: %v", f.calls)
	}
}

// Without any project with apps, kp doctor checks Podman and its machine
// for the document search alone, and the search's menu gives more memory.
func TestMemoryOfTheSearchAlone(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	doctor := func() string { return l.run("", "doctor").out }
	if out := doctor(); strings.Contains(out, "Podman") {
		t.Errorf("nothing needs Podman:\n%s", out)
	}
	if r := l.run("", "projects", "search", "on", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	if out := doctor(); !strings.Contains(out, "The document search needs Podman, which is not on this laptop") {
		t.Errorf("without Podman:\n%s", out)
	}
	l.podman = &fakePodman{version: "4.3.1"}
	if out := doctor(); !strings.Contains(out, "Podman 4.3.1 is older than 4.9.3, which the document search needs.") {
		t.Errorf("an old Podman:\n%s", out)
	}
	l.podman = &fakePodman{machines: machineOf(gb2)}
	if out := doctor(); !strings.Contains(out, "✓ Podman 4.9.3 runs the document search") ||
		!strings.Contains(out, "! The document search wants 3 GB of memory, and Podman's machine has 2 GB. To give it more, run kp projects, choose practice, ") {
		t.Errorf("a small machine:\n%s", out)
	}
	if r := l.run("", "projects", "libreoffice", "on", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, "LibreOffice and the document search want 4 GB of memory, and Podman's machine has 2 GB. "+
		"To give it more, run kp projects, choose practice, then Choose the documents its agents search, then Give Podman's machine more memory") {
		t.Errorf("status:\n%s", r.out)
	}
	l.machine.MemTotal = 5 << 30
	if out := doctor(); !strings.Contains(out, "That is all this Mac can spare, because macOS keeps 3 GB for itself. The search may be slow.") {
		t.Errorf("a small Mac:\n%s", out)
	}
}

// Before a restart of Podman's machine kp says what stops and what starts
// again: the apps that run, whichever project's they are, and not those of
// the project the student looks at.
func TestBeforeTheMachineRestarts(t *testing.T) {
	l := newLaptop(t)
	other := practice(t, l)
	appsCoursePreview(t, l, "om-2027")
	appsCoursePreview(t, l, "ai-mba-2027")
	f := &fakePodman{ps: `[{"Names":["kingo-pod-om-2027-preview-n8n"],"State":"running","Labels":{"io.kp.course":"om-2027-preview"}},` +
		`{"Names":["kingo-pod-document-search"],"State":"running","Labels":{"io.kp.search":"1"}},{"Names":["thesis-db"],"State":"running","Labels":{}}]`}
	l.podman = f
	if r := l.run("", "projects", "search", "on", other); r.code != 0 {
		t.Fatal(r.err)
	}
	a, _ := l.app()
	list := projects(t, l)
	m, err := a.manager("")
	if err != nil {
		t.Fatal(err)
	}
	ran, what := a.beforeRestart(t.Context(), m, list, a.wantsMemory(list, nil))
	if want := "Podman's machine restarts for this, so everything in it stops for about a minute. kingo-pod starts the apps of om-2027-preview again. " +
		"The document search will be back when you next start an agent. " +
		"These containers, which are not kingo-pod's, stop too and do not start again by themselves: thesis-db."; ran == nil || ran.Course != "om-2027-preview" || what != want {
		t.Errorf("apps run: %+v\n%s\nnot\n%s", ran, what, want)
	}
	f.ps = "[]"
	if ran, what = a.beforeRestart(t.Context(), m, list, wants{apps: "the apps of x"}); ran != nil || what != "Podman's machine restarts for this, so everything in it stops for about a minute." {
		t.Errorf("nothing runs: %+v %s", ran, what)
	}

	// the sizes say what they are for
	sizes := memorySizes(4096, 9216, a.wantsMemory(list, nil))
	if len(sizes) != 5 || slices.ContainsFunc(sizes, func(c choice) bool { return strings.Contains(c.label, "what") }) {
		t.Errorf("4 GB are enough for the search: %v", sizes)
	}
	if sizes = memorySizes(2048, 9216, a.wantsMemory(list, nil)); sizes[0].label != "3 GB  (what the document search wants)" {
		t.Errorf("the size the search wants: %v", sizes)
	}
	// a list that cannot be read: a machine made now has the apps' memory
	if a.beside() != apps.Search.Memory {
		t.Errorf("beside: %d", a.beside())
	}
	if err := os.WriteFile(l.places.ProjectsFile(), []byte("[[project"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a.beside() != 0 {
		t.Errorf("beside, with a broken list: %d", a.beside())
	}
}
