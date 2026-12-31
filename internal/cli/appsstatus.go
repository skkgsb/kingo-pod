package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/browser"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/version"
)

// appsLook is what status knows of the apps of a project (plan of step 4,
// part 4d).
type appsLook struct {
	c       apps.Course
	podman  string // its version
	states  []apps.AppState
	size    uint64        // the room of their images
	missing []string      // apps without their image yet
	err     error         // apps.ErrNoPodman, or what Podman said
	done    bool          // Podman answered in time
	machine *apps.Machine // a Mac's, where the apps run; nil: none, or not known
}

// lookAtApps asks Podman how the apps of p are, for at most wait; nil when
// it has none.
func (a *App) lookAtApps(ctx context.Context, p *project.Project, wait time.Duration) *appsLook {
	if p == nil {
		return nil
	}
	c, err := a.projectApps(p)
	if err != nil {
		return nil
	}
	al := &appsLook{c: c}
	m, err := a.manager(c.Name)
	if err != nil {
		al.err, al.done = err, true
		return al
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if al.podman, al.err = m.Version(ctx); al.err == nil {
		var imagesErr error
		var wg sync.WaitGroup
		wg.Go(func() {
			var have apps.Images
			if have, imagesErr = m.Images(ctx); imagesErr == nil {
				al.size, al.missing, imagesErr = have.Of(c)
			}
		})
		if a.GOOS == "darwin" {
			wg.Go(func() {
				if list, err := m.Machines(ctx); err == nil {
					al.machine = apps.TheMachine(list)
				}
			})
		}
		al.states, al.err = m.States(ctx, c)
		wg.Wait()
		al.err = cmp.Or(al.err, imagesErr)
	}
	al.done = ctx.Err() == nil
	return al
}

// newerPodmanHow says how to get a Podman new enough for the apps. Under
// Linux, apt-get gives the one of the Ubuntu: 22.04 has 3.4, 24.04 has
// 4.9.3 (code review of step 5).
func (a *App) newerPodmanHow() string {
	switch {
	case a.GOOS != "linux":
		return "Get a newer one with " + a.podmanHow()
	case a.WSL:
		return "Ubuntu 24.04 has it. To get Ubuntu 24.04, type wsl --install -d Ubuntu-24.04 in Windows' PowerShell. Then paste kingo-pod's line into the new Ubuntu"
	}
	return "On Ubuntu 24.04, sudo apt-get install podman gets one that is new enough. For another Linux, see podman.io/docs/installation"
}

// podmanHow says how to get Podman on this laptop.
func (a *App) podmanHow() string {
	if a.GOOS == "darwin" {
		return "the installer from podman.io (once, with your admin password)"
	}
	return browser.InstallLine([]string{"podman"})
}

// appsText is the row Apps of status; away is the folder of their project
// when the student is in the folder of a project without apps, and kpc:
// it opens that project.
func (a *App) appsText(al *appsLook, away string, kpc bool) string {
	cmd, start := "kp apps", "kp up starts them"
	if kpc {
		start = "kpc starts them"
	}
	if away != "" {
		cmd, start = "cd "+away+" && kp apps", "kp up "+away+" starts them"
	}
	switch {
	case errors.Is(al.err, apps.ErrNoPodman):
		return "need Podman, which is not on this laptop"
	case !al.done:
		return "Podman did not answer in time: " + cmd
	case al.err != nil:
		return "Podman said: " + al.err.Error()
	}
	var parts []string
	made := false
	state := map[string]string{}
	for _, s := range al.states {
		state[s.Name] = s.State
		// a sidecar only when something is wrong with it: n8n's runner
		// that stopped while n8n runs (a sidecar comes after its app)
		if s.With != "" && (s.State == "runs" || s.State == state[s.With]) {
			continue
		}
		parts = append(parts, s.Label+" "+stateWords[s.State])
		made = made || s.State != "not made yet"
	}
	if !made {
		return "not started yet: " + start
	}
	return strings.Join(parts, " · ") + " · " + cmd
}

// appsFinding is status's line when the apps need Podman: without it, kc
// starts the agent without them.
func (a *App) appsFinding(al *appsLook) finding {
	if al != nil && errors.Is(al.err, apps.ErrNoPodman) {
		return finding{warn, fmt.Sprintf("The apps of %s need Podman, which is not on this laptop. Until you get it, kpc starts the agent without the apps. Get it with %s", al.c.Title(), a.podmanHow())}
	}
	return finding{}
}

// appsRows are the apps in status --all: Podman's version, the set of
// versions, and each app with its image and state.
func (a *App) appsRows(al *appsLook) []string {
	if al == nil {
		return nil
	}
	if al.err != nil || !al.done {
		return []string{al.c.Title() + ": " + a.appsText(al, "", true)}
	}
	out := []string{fmt.Sprintf("%s · the versions of kingo-pod %s · Podman %s", al.c.Title(), al.c.From, al.podman)}
	if mc := al.machine; mc != nil {
		state := "stopped"
		if mc.Running {
			state = "runs"
		}
		out = append(out, fmt.Sprintf("Podman's machine %s: %s of memory · %s", mc.Name, apps.GiB(int(mc.Memory>>20)), state))
	}
	for _, s := range al.states {
		img, _ := al.c.Image(s.Name)
		state := stateWords[s.State]
		if slices.Contains(al.missing, s.Name) {
			state += ", not downloaded"
		}
		port := ""
		if s.Port > 0 {
			port = fmt.Sprintf(" · port %d", s.Port)
		}
		out = append(out, fmt.Sprintf("%s: %s%s · %s", s.Label, img.Repo, port, state))
	}
	return out
}

// appsFindings are what the apps of the projects on this laptop need (plan
// of step 4, part 4d): Podman, new enough; under Linux the IDs that
// rootless Podman gives its containers; on a Mac its machine; and room for
// the images not downloaded yet. Without apps, the same for kingo-pod's own
// containers for the agents, when a project has them.
func (a *App) appsFindings(ctx context.Context, lk *looked) []finding {
	var cs []apps.Course
	for i := range lk.projects.Projects {
		if c, err := a.projectApps(&lk.projects.Projects[i]); err == nil && !slices.ContainsFunc(cs, func(x apps.Course) bool { return x.Name == c.Name }) {
			cs = append(cs, c)
		}
	}
	need, runs, name := a.wantsMemory(lk.projects, nil), "the apps", ""
	switch {
	case len(cs) > 0:
		names := make([]string, len(cs))
		for i, c := range cs {
			names[i] = c.Title()
		}
		need, name = wants{apps: "the apps of " + strings.Join(names, " and ")}, cs[0].Name
	case len(need.own) > 0:
		runs = andList(need.own)
	default:
		return nil
	}
	m, err := a.manager(name)
	if err != nil {
		return []finding{{bad, fmt.Sprintf("%s Podman, which is not on this laptop. Get it with %s", upper(need.say("need")), a.podmanHow())}}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	v, err := m.Version(ctx)
	if err != nil {
		return []finding{{bad, "Podman does not answer: " + err.Error()}}
	}
	if c, err := version.Compare(v, apps.MinPodman); err == nil && c < 0 {
		return []finding{{bad, fmt.Sprintf("Podman %s is older than %s, which %s. %s", v, apps.MinPodman, need.say("need"), a.newerPodmanHow())}}
	}
	out := []finding{{good, "Podman " + v + " runs " + runs}}
	switch a.GOOS {
	case "linux":
		out = append(out, a.subIDsFinding(), a.systemdFinding()) // doctor leaves out an empty one
	case "darwin":
		out = append(out, a.machineFindings(ctx, m, lk, cs, runs)...)
	}
	have, _ := m.Images(ctx) // nil: nobody knows, and doctor says nothing
	for _, c := range cs {
		_, missing, err := have.Of(c)
		if err != nil || len(missing) == 0 {
			continue
		}
		need := c.DiskNeed(missing)
		if err := a.roomForApps(ctx, lk.laptop, "the apps of "+c.Title(), need); err != nil {
			out = append(out, finding{bad, upper(err.Error())})
		} else {
			out = append(out, finding{warn, fmt.Sprintf("The apps of %s are not downloaded yet. They take about %s. kpc gets them at its next start in their project. To get them now, run: kp up", c.Title(), size(need, 1e9))})
		}
	}
	return out
}

// subIDsFinding: rootless Podman gives each container a range of IDs that
// /etc/subuid and /etc/subgid name for the student; without them it
// cannot start one.
func (a *App) subIDsFinding() finding {
	user := a.Getenv("USER")
	for _, f := range subIDFiles {
		data, _ := os.ReadFile(f)
		if user == "" || !hasSubIDs(data, user) {
			return finding{bad, fmt.Sprintf("Podman needs IDs for your containers in %s, and there are none for %s. Add them: sudo usermod --add-subuids 100000-165535 --add-subgids 100000-165535 %s", f, cmp.Or(user, "you"), cmp.Or(user, "$USER"))}
		}
	}
	return finding{good, "Your containers have their IDs (/etc/subuid, /etc/subgid)"}
}

// systemdFinding: rootless Podman leans on systemd for the student's
// session and the containers' cgroups (Gesamtbild, step 0: "doctor prüft
// zuerst Uhr, systemd, Podman und Speicher"). A WSL that kingo's line went
// into with wsl --install has it; an older one may not.
func (a *App) systemdFinding() finding {
	if fi, err := os.Stat(systemdDir); err == nil && fi.IsDir() {
		return finding{}
	}
	how := "Start this Linux with systemd, as most Linux systems start. The help of your Linux says how"
	if a.WSL {
		how = "Add the two lines [boot] and systemd=true to /etc/wsl.conf. You can open that file with sudo nano /etc/wsl.conf. Then type wsl --shutdown in Windows' PowerShell, and open Ubuntu again"
	}
	return finding{warn, "systemd does not run in this Linux, and Podman leans on it for your containers. " + how}
}

// systemdDir is there when systemd runs (sd_booted(3); a test points
// elsewhere).
var systemdDir = "/run/systemd/system"

// subIDFiles are where Linux keeps them (a test points elsewhere).
var subIDFiles = []string{"/etc/subuid", "/etc/subgid"}

func hasSubIDs(data []byte, user string) bool {
	for _, l := range bytes.Split(data, []byte("\n")) {
		if name, _, ok := bytes.Cut(bytes.TrimSpace(l), []byte(":")); ok && string(name) == user {
			return true
		}
	}
	return false
}

// machineFindings: on a Mac the apps run in Podman's machine, which kingo
// makes and starts itself (plan of step 4, part 4e); doctor says how it is,
// and whether it has the memory that is wanted of it at one time: by the
// largest apps of cs, only one of which run, and by kingo-pod's own
// containers. runs names what runs in it, "the apps" or those containers.
func (a *App) machineFindings(ctx context.Context, m *apps.Manager, lk *looked, cs []apps.Course, runs string) []finding {
	list, err := m.Machines(ctx)
	mc := apps.TheMachine(list)
	switch {
	case err != nil:
		return []finding{{warn, "Podman cannot list its machines: " + err.Error()}}
	case mc == nil && len(cs) == 0:
		return []finding{{good, "Podman has no machine for " + runs + " yet. kingo-pod makes it at the next start of an agent"}}
	case mc == nil:
		return []finding{{good, "Podman has no machine for the apps yet. kingo-pod makes it when the apps start for the first time"}}
	}
	state := " and runs"
	if !mc.Running {
		state = ". It does not run now, but kpc starts it"
	}
	out := []finding{{good, fmt.Sprintf("Podman's machine %s, for %s, has %s of memory%s", mc.Name, runs, apps.GiB(int(mc.Memory>>20)), state)}}
	var most *apps.Course
	for i := range cs {
		if most == nil || apps.MachineMemory(cs[i]) > apps.MachineMemory(*most) {
			most = &cs[i]
		}
	}
	if f := memoryFinding(a.wantsMemory(lk.projects, most), *mc, lk.laptop.MemTotal, false); f.text != "" {
		out = append(out, f)
	}
	return out
}
