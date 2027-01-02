package apps

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// side is a container of kingo-pod's own beside the apps of the courses,
// one for the whole laptop: LibreOffice (office.go), the document search
// (search.go) and, where others search too, the search's address (address.go).
// What they share: an image by its digest, and no course label, so that
// none ever counts as another course's app (others). The first two have a
// network with no way out (--internal) and a port on 127.0.0.1 only; the
// address is there for other computers (host). kp down stops them with the
// apps, unless others search here.
type side struct {
	app   App    // its label, its port inside, its health address, its room on the disk
	name  string // of its container and of its network
	label string // marks both
	port  int    // on the laptop
	// host: it is in the computer's own network, and answers other
	// computers at its port
	host  bool
	image Image
	// what kp says while the image comes, with the image's tag:
	// "LibreOffice for the agents (%s, about 390 MB)"
	download string
	// wait is how long kp waits for it to answer (at most m.Wait)
	wait time.Duration
}

// runLine is its podman run line up to the image: the name, the label, the
// network and the port, then flags, which say what else holds it in.
func (s side) runLine(flags ...string) []string {
	net := []string{"--network", s.name, "-p", fmt.Sprintf("127.0.0.1:%d:%d", s.port, s.app.Port)}
	if s.host {
		net = []string{"--network", "host"}
	}
	return slices.Concat([]string{"run", "-d", "--name", s.name, "--label", s.label + "=1"}, net, flags)
}

// sideUp starts a side container, making what is missing: the network,
// the image and the container, anew when it was made another way (its
// run line up to the image, the image and its command). Podman must
// answer: on a Mac, Ready makes and starts its machine first. It
// returns once the container answers, or after its wait. Its steps are
// apart for the document search, which shuts its list before the start
// and looks at its container before the answer (SearchUp).
func (m *Manager) sideUp(ctx context.Context, s side, run, command []string) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	is, err := m.sideLook(ctx, s, run, command)
	if err != nil {
		return err
	}
	if !is.runs {
		if err := m.sideClear(ctx, s, is); err != nil {
			return err
		}
		if err := m.sideStart(ctx, s, is); err != nil {
			return err
		}
	}
	return m.sideWait(ctx, s)
}

// sideIs is how a side container stands against how it should be made.
type sideIs struct {
	runs     bool     // it runs, made this way
	there    bool     // a container of its name is there
	replaced bool     // made another way: it goes, and one is made anew
	now      *psRow   // that container; nil: none
	line     []string // its whole podman run line
}

// sideLook says how the side container s stands against run, its run line
// up to the image, and its command.
func (m *Manager) sideLook(ctx context.Context, s side, run, command []string) (sideIs, error) {
	now, err := m.sideRow(ctx, s)
	if err != nil {
		return sideIs{}, err
	}
	tail := slices.Concat([]string{s.image.Ref()}, command)
	sum := configSum(slices.Concat(run, tail))
	is := sideIs{now: now, line: slices.Concat(run, []string{"--label", labelConfig + "=" + sum}, tail)}
	if now != nil {
		is.there, is.replaced = true, now.Labels[labelConfig] != sum
		is.runs = !is.replaced && now.State == "running"
	}
	return is, nil
}

// sideClear gets the image for a side container that is made anew
// (sideLook), and only then takes the one of before away: without the
// image, that one runs on. After it, no container of the name runs, and
// the image of that one is gone when nothing needs it any more (part U).
func (m *Manager) sideClear(ctx context.Context, s side, is sideIs) error {
	if is.there && !is.replaced {
		return nil
	}
	if err := m.sideImage(ctx, s); err != nil {
		return err
	}
	if is.replaced {
		if _, err := output(ctx, m.Podman, nil, "rm", "-f", "-t", s.app.wait(), s.name); err != nil {
			return err
		}
		m.pruneOld(ctx)
	}
	return nil
}

// sideStart starts a side container after sideClear: the one that is
// there, or a new one, with its network.
func (m *Manager) sideStart(ctx context.Context, s side, is sideIs) error {
	if s.host {
		if PortTaken(s.port) {
			return &PortError{App: s.app.Label, Port: s.port}
		}
	} else if err := m.freePort(ctx, s.app, s.port); err != nil {
		return err
	}
	if is.there && !is.replaced {
		_, err := output(ctx, m.Podman, nil, "start", s.name)
		return err
	}
	if !s.host {
		if err := m.sideNetwork(ctx, s); err != nil {
			return err
		}
	}
	if _, err := output(ctx, m.Podman, nil, is.line...); err != nil {
		healed, herr := m.healGhost(ctx, s.name)
		if herr != nil || !healed {
			return cmp.Or(herr, err)
		}
		_, err = output(ctx, m.Podman, nil, is.line...)
		return err
	}
	return nil
}

// sideWait waits until a side container answers, for its wait at most.
func (m *Manager) sideWait(ctx context.Context, s side) error {
	wait := min(m.Wait, s.wait)
	if !poll(ctx, wait, func() bool { return m.answersAt(ctx, s.port, s.app.Health) }) {
		return fmt.Errorf("%s did not answer within %s. See what it does with: podman logs %s", s.app.Label, wait, s.name)
	}
	return nil
}

// sideRow is a side container as podman ps shows it; nil when there is
// none.
func (m *Manager) sideRow(ctx context.Context, s side) (*psRow, error) {
	rows, err := ps(ctx, m.Podman, "-a", "--filter", "label="+s.label)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(rows, func(r psRow) bool { return r.Names[0] == s.name }); i >= 0 {
		return &rows[i], nil
	}
	return nil, nil
}

// sideImage downloads a side container's image, unless it is here, once
// there is room.
func (m *Manager) sideImage(ctx context.Context, s side) error {
	ok, err := exists(ctx, m.Podman, "image", s.image.Ref())
	if err != nil || ok {
		return err
	}
	if m.Room != nil {
		if err := m.Room(ctx, s.app.Label, uint64(s.app.Disk)<<20); err != nil {
			return err
		}
	}
	m.say("kingo-pod is downloading "+s.download+" …", s.image.Tag)
	_, err = output(ctx, m.Podman, nil, "pull", "-q", s.image.Ref())
	return err
}

// sideNetwork makes a side container's network with no way out, or makes
// it anew when one of its name has a way out: the container is gone by
// now.
func (m *Manager) sideNetwork(ctx context.Context, s side) error {
	out, err := output(ctx, m.Podman, nil, "network", "inspect", "--format", "{{.Internal}}", s.name)
	switch {
	case err == nil && strings.TrimSpace(string(out)) == "true":
		return nil
	case err == nil:
		if _, err := output(ctx, m.Podman, nil, "network", "rm", s.name); err != nil {
			return err
		}
	}
	_, err = output(ctx, m.Podman, nil, "network", "create", "--internal", "--label", s.label+"=1", s.name)
	return err
}

// sideStop stops a side container, when it runs: at kp down, beside
// StopAll. It reports whether it ran.
func (m *Manager) sideStop(ctx context.Context, s side) (bool, error) {
	release, err := m.Hold()
	if err != nil {
		return false, err
	}
	defer release()
	if runs, err := m.sideRuns(ctx, s); err != nil || !runs {
		return false, err
	}
	_, err = output(ctx, m.Podman, nil, "stop", "-t", s.app.wait(), s.name)
	return err == nil, err
}

// sideRuns reports whether a side container runs.
func (m *Manager) sideRuns(ctx context.Context, s side) (bool, error) {
	k, err := m.sideRunning(ctx, s)
	return k != nil, err
}

// sideRunning is a side container that runs, as podman ps shows it; nil
// when it does not. Without Podman's machine nothing does.
func (m *Manager) sideRunning(ctx context.Context, s side) (*psRow, error) {
	if down, err := m.machineState(ctx); err != nil || down != "" {
		return nil, err
	}
	k, err := m.sideRow(ctx, s)
	if err != nil || k == nil || k.State != "running" {
		return nil, err
	}
	return k, nil
}

// sideRemove deletes a side container and its network, and with data its
// volume too: all of one name. Its image goes with RemoveImages. While
// Podman's machine stands still on a Mac, nothing can go:
// ErrMachineStopped.
func (m *Manager) sideRemove(ctx context.Context, s side, data bool) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	switch down, err := m.machineState(ctx); {
	case err != nil:
		return err
	case down == "stopped":
		return ErrMachineStopped
	case down != "":
		return nil // no machine, nothing in it
	}
	k, err := m.sideRow(ctx, s)
	if err != nil {
		return err
	}
	if k != nil {
		if _, err := output(ctx, m.Podman, nil, "rm", "-f", "-t", s.app.wait(), s.name); err != nil {
			return err
		}
	}
	rest := []string{"network"}
	if data {
		rest = append(rest, "volume")
	}
	for _, what := range rest {
		if ok, err := exists(ctx, m.Podman, what, s.name); err != nil {
			return err
		} else if ok {
			if _, err := output(ctx, m.Podman, nil, what, "rm", s.name); err != nil {
				return err
			}
		}
	}
	return nil
}
