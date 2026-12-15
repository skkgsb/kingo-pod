package apps

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// LibreOffice for the agents (part P; Frank, 15 Dec 2026: "A: eigener
// Container"). LibreOffice cannot start in the sandbox: at its start it
// binds a Unix socket of its own (/tmp/OSL_PIPE_…), which kp's lock
// refuses under Linux and Seatbelt on a Mac (CI run 49332932697). So it
// runs in a container of its own, one for the whole laptop: Gotenberg,
// LibreOffice behind a small HTTP API. The agent sends a file to its port
// (the command soffice of internal/tools) and gets the PDF back. Part S
// (Frank, 15 Dec 2026) puts kingo-office in front of Gotenberg, in an
// image of kingo-pod's own (images/libreoffice-gotenberg-recalc): it runs
// the two macros of Anthropic's office skills, which recalculate a
// workbook and accept tracked changes, and turns files into docx, pptx
// and xlsx, at the same port.
//
// What keeps it apart: a network with no way out (--internal), so a link
// in a document reaches neither the internet nor a service of this laptop;
// no volume and no folder of the laptop, so a linked file:///… finds
// nothing; a file system it can only read, so that a file that breaks into
// LibreOffice cannot settle in the container (officeRun). Gotenberg's own
// locks (officeCommand) hold for its PDFs only: kingo-office starts
// LibreOffice itself, and there a formula such as WEBSERVICE() reaches
// the container's own two ports, which tell it nothing of use. It holds
// nothing between two conversions, so there is nothing to keep apart
// between projects. It is no app of a course: it has no course label, so
// that it never counts as another course's app (others), and kp down stops
// it with the apps.

// Office is LibreOffice's container as an app: Gotenberg's port inside,
// its health address, what kp adds to the memory of Podman's machine when
// it makes the machine for it (ReadyFor; the course's apps alone want
// MachineMemory, and kp apps offers that much more), and what its image
// takes on the disk (906 MB, CI on arm64, 15 Dec 2026), with room for the
// download beside it.
var Office = App{Name: "libreoffice", Label: "LibreOffice", Port: 3000, Health: "/health", Memory: 1024, Disk: 1300}

// OfficePort is its port on the laptop, only on 127.0.0.1: none of the
// apps' ports (tools.AppPorts) and below those of every course, whose
// offset is a year (OffsetFor).
const OfficePort = 3300

// OfficeContainer is the name of its container and of its network.
const OfficeContainer = "kingo-pod-libreoffice"

// labelOffice marks its container and its network.
const labelOffice = "io.kp.office"

// officeImage is Gotenberg with LibreOffice and without Chromium, and
// kingo-office in front of it (images/libreoffice-gotenberg-recalc), by
// the digest of its index: Gotenberg 9.14.0-libreoffice (amd64 386 MB,
// arm64 381 MB to download; Docker Hub, 15 Dec 2026) and a few MB on top.
// MIT license.
var officeImage = Image{Repo: "ghcr.io/skkgsb/kingo-pod-libreoffice-gotenberg-recalc", Tag: "9.14.0-kingo3",
	Digest: "sha256:3d19ce7e202df698414cd086e0e2d5970c8c0a008c0bdb48ec1ea13c2447a565"}

// officeCommand is Gotenberg with its locks (gotenberg.dev, "Configuration"):
// no downloads from an address in a request, no webhooks, no request of
// LibreOffice's to any address; macros stay off, as by default. The
// network has no way out anyway: this is the second lock. They hold for
// Gotenberg's PDFs, not for what kingo-office runs. A long deck may take
// longer than Gotenberg's 30 s.
var officeCommand = []string{"gotenberg", "--api-disable-download-from", "--webhook-disable",
	"--libreoffice-deny-private-ips", "--libreoffice-deny-public-ips", "--api-timeout=300s"}

// officeWait is how long kp waits for Gotenberg to answer: it starts in
// seconds, and the agent waits for it (at most m.Wait).
const officeWait = time.Minute

// OfficeURL is where the agents reach it: KINGO_LIBREOFFICE_URL.
func OfficeURL() string { return fmt.Sprintf("http://127.0.0.1:%d", OfficePort) }

// officeRun is its podman run line up to the image: no capabilities, no
// new privileges, and at most 2 GB of memory, so that a huge file does not
// stall the laptop. Its file system can only be read (part S): Podman puts
// a folder in memory on /tmp, where Gotenberg and kingo-office work, and
// on a few others (--read-only-tmpfs, on by default); the home folder,
// where LibreOffice keeps a cache of fonts, gets one too.
func officeRun() []string {
	return []string{"run", "-d", "--name", OfficeContainer, "--label", labelOffice + "=1",
		"--network", OfficeContainer, "-p", fmt.Sprintf("127.0.0.1:%d:%d", OfficePort, Office.Port),
		"--memory", "2g", "--cap-drop", "all", "--security-opt", "no-new-privileges",
		"--read-only", "--tmpfs", "/home/gotenberg:rw,mode=1777",
		"--stop-timeout", Office.wait()}
}

// OfficeUp starts LibreOffice's container, making what is missing: the
// network, the image and the container, anew when it was made another
// way. Podman must answer: on a Mac, ReadyFor makes and starts its machine
// first, big enough for the course's apps beside it. It returns once
// Gotenberg answers, or after officeWait.
func (m *Manager) OfficeUp(ctx context.Context) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	now, err := m.office(ctx)
	if err != nil {
		return err
	}
	args, tail := officeRun(), slices.Concat([]string{officeImage.Ref()}, officeCommand)
	sum := configSum(slices.Concat(args, tail))
	replaced := now != nil && now.Labels[labelConfig] != sum
	if now != nil && !replaced {
		if now.State != "running" {
			if err := m.freePort(ctx, Office, OfficePort); err != nil {
				return err
			}
			if _, err := output(ctx, m.Podman, nil, "start", OfficeContainer); err != nil {
				return err
			}
		}
	} else {
		if err := m.officeImage(ctx); err != nil {
			return err
		}
		if replaced {
			if _, err := output(ctx, m.Podman, nil, "rm", "-f", "-t", Office.wait(), OfficeContainer); err != nil {
				return err
			}
		}
		if err := m.freePort(ctx, Office, OfficePort); err != nil {
			return err
		}
		if err := m.officeNetwork(ctx); err != nil {
			return err
		}
		run := slices.Concat(args, []string{"--label", labelConfig + "=" + sum}, tail)
		if _, err := output(ctx, m.Podman, nil, run...); err != nil {
			healed, herr := m.healGhost(ctx, OfficeContainer)
			if herr != nil || !healed {
				return cmp.Or(herr, err)
			}
			if _, err := output(ctx, m.Podman, nil, run...); err != nil {
				return err
			}
		}
	}
	wait := min(m.Wait, officeWait)
	if !poll(ctx, wait, func() bool { return m.answersAt(ctx, OfficePort, Office.Health) }) {
		return fmt.Errorf("LibreOffice did not answer within %s. See what it does with: podman logs %s", wait, OfficeContainer)
	}
	if replaced {
		m.pruneOld(ctx) // the image of the container of before may be old now (part U)
	}
	return nil
}

// office is LibreOffice's container as podman ps shows it; nil when there
// is none.
func (m *Manager) office(ctx context.Context) (*psRow, error) {
	rows, err := ps(ctx, m.Podman, "-a", "--filter", "label="+labelOffice)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(rows, func(r psRow) bool { return r.Names[0] == OfficeContainer }); i >= 0 {
		return &rows[i], nil
	}
	return nil, nil
}

// officeImage downloads LibreOffice's image, unless it is here, once there
// is room.
func (m *Manager) officeImage(ctx context.Context) error {
	ok, err := exists(ctx, m.Podman, "image", officeImage.Ref())
	if err != nil || ok {
		return err
	}
	if m.Room != nil {
		if err := m.Room(ctx, Office.Label, uint64(Office.Disk)<<20); err != nil {
			return err
		}
	}
	m.say("kingo-pod is downloading LibreOffice for the agents (%s, about 390 MB) …", officeImage.Tag)
	_, err = output(ctx, m.Podman, nil, "pull", "-q", officeImage.Ref())
	return err
}

// officeNetwork makes LibreOffice's network with no way out, or makes it
// anew when one of its name has a way out: the container is gone by now.
func (m *Manager) officeNetwork(ctx context.Context) error {
	out, err := output(ctx, m.Podman, nil, "network", "inspect", "--format", "{{.Internal}}", OfficeContainer)
	switch {
	case err == nil && strings.TrimSpace(string(out)) == "true":
		return nil
	case err == nil:
		if _, err := output(ctx, m.Podman, nil, "network", "rm", OfficeContainer); err != nil {
			return err
		}
	}
	_, err = output(ctx, m.Podman, nil, "network", "create", "--internal", "--label", labelOffice+"=1", OfficeContainer)
	return err
}

// OfficeStop stops LibreOffice's container, when it runs: at kp down,
// beside StopAll.
func (m *Manager) OfficeStop(ctx context.Context) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	if down, err := m.machineState(ctx); err != nil || down != "" {
		return err // without the machine nothing runs
	}
	k, err := m.office(ctx)
	if err != nil || k == nil || k.State != "running" {
		return err
	}
	_, err = output(ctx, m.Podman, nil, "stop", "-t", Office.wait(), OfficeContainer)
	return err
}

// OfficeRemove deletes LibreOffice's container and network, at kp
// uninstall; they hold no data. Its image goes with RemoveImages.
func (m *Manager) OfficeRemove(ctx context.Context) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	if down, err := m.machineState(ctx); err != nil || down != "" {
		return err // without the machine there is nothing to delete now
	}
	k, err := m.office(ctx)
	if err != nil {
		return err
	}
	if k != nil {
		if _, err := output(ctx, m.Podman, nil, "rm", "-f", "-t", Office.wait(), OfficeContainer); err != nil {
			return err
		}
	}
	if ok, err := exists(ctx, m.Podman, "network", OfficeContainer); err != nil || !ok {
		return err
	}
	_, err = output(ctx, m.Podman, nil, "network", "rm", OfficeContainer)
	return err
}
