package cli

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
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
	if r := l.in(other, "search", "add", "documents"); r.code != 0 {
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
// for the document search alone.
func TestMemoryOfTheSearchAlone(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	doctor := func() string { return l.run("", "doctor").out }
	if out := doctor(); strings.Contains(out, "Podman") {
		t.Errorf("nothing needs Podman:\n%s", out)
	}
	if r := l.in(dir, "search", "add", "documents"); r.code != 0 {
		t.Fatal(r.err)
	}
	if out := doctor(); !strings.Contains(out, "The document search needs Podman, which is not on this laptop") {
		t.Errorf("without Podman:\n%s", out)
	}
	l.podman = &fakePodman{version: "4.3.1"}
	if out := doctor(); !strings.Contains(out, "Podman 4.3.1 is older than 4.9.3, which the document search needs.") {
		t.Errorf("an old Podman:\n%s", out)
	}
	l.podman = &fakePodman{machines: "[]"}
	if out := doctor(); !strings.Contains(out, "✓ Podman has no machine for the document search yet. kingo-pod makes it at the next start of an agent") {
		t.Errorf("no machine yet:\n%s", out)
	}
	l.podman = &fakePodman{machines: machineOf(gb2)}
	if out := doctor(); !strings.Contains(out, "✓ Podman's machine podman-machine-default, for the document search, has 2 GB of memory and runs") || !strings.Contains(out, "✓ Podman 4.9.3 runs the document search") ||
		!strings.Contains(out, "! The document search wants 3 GB of memory, and Podman's machine has 2 GB. To give it more, type kp search and choose Give Podman's machine more memory") {
		t.Errorf("a small machine:\n%s", out)
	}
	if r := l.run("", "projects", "libreoffice", "on", dir); r.code != 0 {
		t.Fatal(r.err)
	}
	l.cwd = dir
	if r := l.run("", "status"); !strings.Contains(r.out, "LibreOffice and the document search want 4 GB of memory, and Podman's machine has 2 GB. "+
		"To give it more, type kp search and choose Give Podman's machine more memory") {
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
	om, _, _ := appsCoursePreview(t, l, "om-2027")
	appsCoursePreview(t, l, "ai-mba-2027")
	f := &fakePodman{ps: `[{"Names":["kingo-pod-om-2027-preview-n8n"],"State":"running","Labels":{"io.kp.course":"om-2027-preview"}},` +
		`{"Names":["kingo-pod-document-search"],"State":"running","Labels":{"io.kp.search":"1"}},{"Names":["thesis-db"],"State":"running","Labels":{}}]`}
	l.podman = f
	if r := l.in(other, "search", "add", "documents"); r.code != 0 {
		t.Fatal(r.err)
	}
	a, _ := l.app()
	list := projects(t, l)
	m, err := a.manager("")
	if err != nil {
		t.Fatal(err)
	}
	const (
		stops  = "Podman's machine restarts for this, so everything in it stops for about a minute."
		search = " The document search will be back when you next start an agent."
		thesis = " These containers, which are not kingo-pod's, stop too and do not start again by themselves: thesis-db."
	)
	says := func(what, again, want string, running bool) inMachine {
		t.Helper()
		in := a.inMachine(t.Context(), m, list, running)
		got := ""
		if in.again != nil {
			got = in.again.Course
		}
		if said := a.sayRestart(in, a.wantsMemory(list, nil)); got != again || said != want {
			t.Errorf("%s: starts %q again, not %q\n%s\nnot\n%s", what, got, again, said, want)
		}
		return in
	}
	in := says("apps run", "om-2027-preview", stops+" kingo-pod starts the apps of om-2027-preview again."+search+thesis, true)

	// the size is for the apps that run, also when the student looks at a
	// project without apps, or else for those used last
	if c := a.countedApps(list, nil, in.again); c == nil || c.Title() != "om-2027-preview" {
		t.Errorf("the apps that run count: %+v", c)
	}
	if c := a.countedApps(list, nil, nil); c == nil {
		t.Error("no apps run: those used last count")
	}
	if c := a.countedApps(&project.List{}, nil, nil); c != nil {
		t.Errorf("no project has apps: %+v", c)
	}
	looked, err := a.projectApps(list.ByCourse("ai-mba-2027-preview"))
	if err != nil {
		t.Fatal(err)
	}
	if c := a.countedApps(list, &looked, in.again); c != &looked {
		t.Errorf("the apps the student looks at count: %+v", c)
	}

	// the folder has another name now: nothing can start its apps again
	if err := os.Rename(om, om+"-old"); err != nil {
		t.Fatal(err)
	}
	says("their folder is gone", "", stops+" The apps of om-2027-preview stop too. kingo-pod cannot start them again, because it does not find their project any more."+search+thesis, true)
	f.psFails = errors.New("podman ps")
	says("Podman does not say", "", stops+" Podman did not say what runs in it now."+search, true)
	says("the machine stands still", "", stops+search, false)
	f.psFails, f.ps = nil, "[]"
	says("nothing runs", "", stops+search, true)

	// the sizes say what they are for
	sizes := memorySizes(4096, 9216, a.wantsMemory(list, nil))
	if len(sizes) != 5 || slices.ContainsFunc(sizes, func(c choice) bool { return strings.Contains(c.label, "what") }) {
		t.Errorf("4 GB are enough for the search: %v", sizes)
	}
	if sizes = memorySizes(2048, 9216, a.wantsMemory(list, nil)); sizes[0].label != "3 GB  (what the document search wants)" {
		t.Errorf("the size the search wants: %v", sizes)
	}
	// a project whose folder is gone starts no agent
	if a.beside() != apps.Search.Memory {
		t.Errorf("beside: %d", a.beside())
	}
	if err := os.Rename(other, other+"-old"); err != nil {
		t.Fatal(err)
	}
	if a.beside() != 0 {
		t.Errorf("beside, with the folder gone: %d", a.beside())
	}
	// a list that cannot be read: a machine made now has the apps' memory
	if err := os.Rename(other+"-old", other); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.places.ProjectsFile(), []byte("[[project"), 0o600); err != nil {
		t.Fatal(err)
	}
	if a.beside() != 0 {
		t.Errorf("beside, with a broken list: %d", a.beside())
	}
}

// The search's menu has the line for more memory on a Mac only, and says
// what to do while there is no machine whose memory could grow.
func TestMoreMemoryInTheSearchsMenu(t *testing.T) {
	l := newLaptop(t)
	dir := practice(t, l)
	f := &fakePodman{machines: "[]"}
	l.podman = f
	l.must(dir, "search", "add", "documents")
	a, _ := l.app()
	if r, saw := l.answering(dir, []string{moreMemoryChoice}, "search"); len(saw) != 1 || !strings.Contains(r.err, "makes it at the next start of an agent, with memory for the document search") {
		t.Errorf("a Mac: %d %q, %q", r.code, r.err, saw)
	}
	m, err := a.manager("")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.moreMemory(t.Context(), m, projects(t, l), nil); err == nil || !strings.Contains(err.Error(), "makes it at the next start of an agent, with memory for the document search") {
		t.Errorf("no machine, and no apps: %v", err)
	}
	if err := a.moreMemory(t.Context(), m, projects(t, l), &apps.Course{}); !errors.Is(err, apps.ErrNoMachine) {
		t.Errorf("no machine, with apps: %v", err)
	}
	l.goos = "linux"
	if _, saw := l.answering(dir, []string{"esc"}, "search"); strings.Contains(saw[0], moreMemoryChoice) {
		t.Errorf("Linux has no machine: %s", saw[0])
	}
}

// After the student's yes the machine gets the memory, and the apps that
// ran in it start again: those, and no others.
func TestGiveTheMachineMemory(t *testing.T) {
	l := newLaptop(t)
	if r := l.run(goodKey+"\n", "keys", "add", "course key"); r.code != 0 {
		t.Fatalf("keys add: %q", r.err)
	}
	dir, _, serve := appsCoursePreview(t, l, "ai-mba-2027")
	l.cwd = l.places.Home
	const n8n = "kingo-pod-ai-mba-2027-preview-n8n"
	f := &fakePodman{onRun: func(args []string) {
		if slices.Contains(args, n8n) {
			serve()
		}
	}}
	l.podman = f
	a, out := l.app()
	m, err := a.manager("")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.giveMemory(t.Context(), m, 6144, nil); err != nil {
		t.Fatal(err)
	}
	if f.called("machine", "set", "--memory", "6144") != 1 || f.called("run", "-d", "--name", n8n) != 0 {
		t.Errorf("no apps ran: %v", f.calls)
	}
	p, _ := projects(t, l).Find(dir, l.places.Home)
	if err := a.giveMemory(t.Context(), m, 7168, p); err != nil {
		t.Fatal(err)
	}
	if f.called("machine", "set", "--memory", "7168") != 1 || f.called("run", "-d", "--name", n8n) != 1 {
		t.Errorf("the apps start again: %v", f.calls)
	}
	contains(t, "out", out.String(), "✓ Podman's machine has 7 GB now.\n")
}
