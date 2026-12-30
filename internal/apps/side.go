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
// one for the whole laptop: LibreOffice (office.go) and the document
// search (search.go). What they share: a network with no way out
// (--internal), a port on 127.0.0.1 only, an image by its digest, and no
// course label, so that neither ever counts as another course's app
// (others). kp down stops them with the apps.
type side struct {
	app   App    // its label, its port inside, its health address, its room on the disk
	name  string // of its container and of its network
	label string // marks both
	port  int    // on the laptop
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
	return slices.Concat([]string{"run", "-d", "--name", s.name, "--label", s.label + "=1",
		"--network", s.name, "-p", fmt.Sprintf("127.0.0.1:%d:%d", s.port, s.app.Port)}, flags)
}

// sideUp starts a side container, making what is missing: the network, the
// image and the container, anew when it was made another way (its run
// line and command, with the image). how gives the run line up to the
// image and the command, asked once kp holds the lock of the apps: two kp
// that start it at once then make it the same way. Podman must answer: on
// a Mac, ReadyFor makes and starts its machine first. It returns once the
// container answers, or after its wait.
//
// same, if given, looks at the container once it runs, at every start,
// and learns whether this start made or started it (fresh): a container
// that same does not pass is removed before it answers anyone.
func (m *Manager) sideUp(ctx context.Context, s side, how func() (run, command []string, err error), same func(ctx context.Context, fresh bool) error) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	now, err := m.sideRow(ctx, s)
	if err != nil {
		return err
	}
	run, command, err := how()
	if err != nil {
		return err
	}
	tail := slices.Concat([]string{s.image.Ref()}, command)
	sum := configSum(slices.Concat(run, tail))
	replaced := now != nil && now.Labels[labelConfig] != sum
	ran := now != nil && !replaced && now.State == "running"
	switch {
	case ran:
	case now != nil && !replaced:
		if err := m.freePort(ctx, s.app, s.port); err != nil {
			return err
		}
		if _, err := output(ctx, m.Podman, nil, "start", s.name); err != nil {
			return err
		}
	default:
		if err := m.sideImage(ctx, s); err != nil {
			return err
		}
		if replaced {
			if _, err := output(ctx, m.Podman, nil, "rm", "-f", "-t", s.app.wait(), s.name); err != nil {
				return err
			}
		}
		if err := m.freePort(ctx, s.app, s.port); err != nil {
			return err
		}
		if err := m.sideNetwork(ctx, s); err != nil {
			return err
		}
		line := slices.Concat(run, []string{"--label", labelConfig + "=" + sum}, tail)
		if _, err := output(ctx, m.Podman, nil, line...); err != nil {
			healed, herr := m.healGhost(ctx, s.name)
			if herr != nil || !healed {
				return cmp.Or(herr, err)
			}
			if _, err := output(ctx, m.Podman, nil, line...); err != nil {
				return err
			}
		}
	}
	if same != nil {
		if err := same(ctx, !ran); err != nil {
			// it must go, also when the student pressed Ctrl-C meanwhile
			output(context.WithoutCancel(ctx), m.Podman, nil, "rm", "-f", "-t", "0", s.name)
			return err
		}
	}
	wait := min(m.Wait, s.wait)
	if !poll(ctx, wait, func() bool { return m.answersAt(ctx, s.port, s.app.Health) }) {
		return fmt.Errorf("%s did not answer within %s. See what it does with: podman logs %s", s.app.Label, wait, s.name)
	}
	if replaced {
		m.pruneOld(ctx) // the image of the container of before may be old now (part U)
	}
	return nil
}

// fixed is how a side container is made that is the same at every start.
func fixed(run, command []string) func() ([]string, []string, error) {
	return func() ([]string, []string, error) { return run, command, nil }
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
// StopAll.
func (m *Manager) sideStop(ctx context.Context, s side) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	if down, err := m.machineState(ctx); err != nil || down != "" {
		return err // without the machine nothing runs
	}
	k, err := m.sideRow(ctx, s)
	if err != nil || k == nil || k.State != "running" {
		return err
	}
	_, err = output(ctx, m.Podman, nil, "stop", "-t", s.app.wait(), s.name)
	return err
}

// sideRemove deletes a side container, its network and the volumes named,
// at kp uninstall. Its image goes with RemoveImages. While Podman's
// machine stands still on a Mac, nothing can go: with volumes, which hold
// data, that is ErrMachineStopped, so that kp does not say they went.
func (m *Manager) sideRemove(ctx context.Context, s side, volumes ...string) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	switch down, err := m.machineState(ctx); {
	case err != nil:
		return err
	case down == "stopped" && len(volumes) > 0:
		return ErrMachineStopped
	case down != "":
		return nil // no machine, nothing in it; or only a container without data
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
	if ok, err := exists(ctx, m.Podman, "network", s.name); err != nil {
		return err
	} else if ok {
		if _, err := output(ctx, m.Podman, nil, "network", "rm", s.name); err != nil {
			return err
		}
	}
	for _, v := range volumes {
		if ok, err := exists(ctx, m.Podman, "volume", v); err != nil {
			return err
		} else if ok {
			if _, err := output(ctx, m.Podman, nil, "volume", "rm", v); err != nil {
				return err
			}
		}
	}
	return nil
}
