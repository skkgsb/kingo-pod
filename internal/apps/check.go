package apps

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
)

// MinPodman is the oldest Podman kingo runs the apps with: Ubuntu 24.04's,
// as WSL's Ubuntu has it; the CI's jobs apps and sandbox-apps run it.
const MinPodman = "4.9.3"

// Version is Podman's own version ("4.9.3"), which it knows without its
// machine or service.
func (m *Manager) Version(ctx context.Context) (string, error) {
	out, err := output(ctx, m.Podman, nil, "--version")
	if err != nil {
		return "", err
	}
	f := strings.Fields(string(out)) // "podman version 4.9.3"
	if len(f) == 0 {
		return "", &PodmanError{Args: []string{"--version"}, Said: "no answer"}
	}
	return f[len(f)-1], nil
}

// Images are the images in Podman by their references with a digest, each
// with its size in bytes; nil: nobody knows.
type Images map[string]uint64

// Images asks Podman for its images, once for all apps. On a Mac they are
// in its machine: without one, none is here; while it stands still, nobody
// knows.
func (m *Manager) Images(ctx context.Context) (Images, error) {
	switch down, err := m.machineState(ctx); {
	case err != nil:
		return nil, err
	case down == "stopped":
		return nil, nil
	case down == "none":
		return Images{}, nil
	}
	rows, err := m.images(ctx)
	if err != nil {
		return nil, err
	}
	have := Images{}
	for _, r := range rows {
		for _, ref := range r.RepoDigests {
			have[ref] = r.Size
		}
	}
	return have, nil
}

// Of says how much room the images of c's apps take on this laptop, in
// bytes, and which apps have none yet; nothing when nobody knows.
func (have Images) Of(c Course) (size uint64, missing []string, err error) {
	if have == nil {
		return 0, nil, nil
	}
	for _, name := range c.Names() {
		img, err := c.Image(name)
		if err != nil {
			return 0, nil, err
		}
		n, ok := have[img.Ref()]
		if !ok {
			missing = append(missing, name)
		}
		size += n
	}
	return size, missing, nil
}

// Pull downloads the images of c's apps that are not here yet, all at
// once; Say names each app before and when its image is in.
func (m *Manager) Pull(ctx context.Context, c Course) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	var todo []App
	for _, a := range c.Apps() {
		img, err := c.Image(a.Name)
		if err != nil {
			return err
		}
		have, err := exists(ctx, m.Podman, "image", img.Ref())
		if err != nil {
			return err
		}
		if !have {
			todo = append(todo, a)
		}
	}
	if err := m.room(ctx, "the apps of "+c.Title(), c, todo); err != nil {
		return err
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs []error
	for _, a := range todo {
		img, _ := c.Image(a.Name)
		m.say("kingo-pod is downloading %s %s …", a.Label, img.Tag)
		wg.Go(func() {
			_, err := output(ctx, m.Podman, nil, "pull", "-q", img.Ref())
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, fmt.Errorf("kingo-pod could not download %s: %w", a.Label, err))
				return
			}
			m.say("%s %s is on this laptop now.", a.Label, img.Tag)
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// room asks m.Room whether the images of list, named what, fit on the
// laptop.
func (m *Manager) room(ctx context.Context, what string, c Course, list []App) error {
	if m.Room == nil || len(list) == 0 {
		return nil
	}
	var names []string
	for _, a := range list {
		names = append(names, a.Name)
	}
	return m.Room(ctx, what, c.DiskNeed(names))
}

// Leftovers are what Podman holds of the course name: its containers and
// volumes, which kingo marks with the label io.kingo.course. On a Mac
// without Podman's machine there are none; while it stands still, the
// error is ErrMachineStopped.
func (m *Manager) Leftovers(ctx context.Context, name string) (names, volumes []string, err error) {
	switch down, err := m.machineState(ctx); {
	case err != nil:
		return nil, nil, err
	case down == "stopped":
		return nil, nil, ErrMachineStopped
	case down == "none":
		return nil, nil, nil
	}
	list, err := containers(ctx, m.Podman)
	if err != nil {
		return nil, nil, err
	}
	for _, k := range list {
		if k.Course == name {
			names = append(names, k.Name)
		}
	}
	out, err := output(ctx, m.Podman, nil, "volume", "ls", "--filter", "label="+labelCourse+"="+name, "--format", "{{.Name}}")
	if err != nil {
		return nil, nil, err
	}
	volumes = strings.Fields(string(out))
	return names, volumes, nil
}

// Remove deletes the apps of the course name and their data: its
// containers, its volumes (workflows, flows, its database), its network,
// and kingo's file with their passwords; not Hermes' folder on the laptop
// (part V). What is not there is no error.
// Then their images go, unless a course on the laptop needs them (part U).
func (m *Manager) Remove(ctx context.Context, name string) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	ks, vs, err := m.Leftovers(ctx, name)
	if err != nil {
		return err
	}
	if len(ks) > 0 {
		if err := stopEach(ctx, m.Podman, []string{"rm", "-f"}, ks); err != nil {
			return err
		}
	}
	if len(vs) > 0 {
		if _, err := output(ctx, m.Podman, nil, append([]string{"volume", "rm", "-f"}, vs...)...); err != nil {
			return err
		}
	}
	net := Course{Name: name}.Network()
	if have, err := exists(ctx, m.Podman, "network", net); err != nil {
		return err
	} else if have {
		if _, err := output(ctx, m.Podman, nil, "network", "rm", net); err != nil {
			return err
		}
	}
	if err := os.Remove(m.Secrets); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	m.pruneOld(ctx, name)
	return nil
}

// Courses are the courses whose apps Podman holds, by their containers and
// volumes.
func (m *Manager) Courses(ctx context.Context) ([]string, error) {
	list, err := containers(ctx, m.Podman)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, k := range list {
		names = append(names, k.Course)
	}
	out, err := output(ctx, m.Podman, nil, "volume", "ls", "--filter", "label="+labelCourse, "--format", "json")
	if err != nil {
		return nil, err
	}
	var vols []struct {
		Labels map[string]string `json:"Labels"`
	}
	if len(bytes.TrimSpace(out)) > 0 {
		if err := json.Unmarshal(out, &vols); err != nil {
			return nil, &PodmanError{Args: []string{"volume", "ls"}, Said: err.Error()}
		}
	}
	for _, v := range vols {
		names = append(names, v.Labels[labelCourse])
	}
	slices.Sort(names)
	return slices.DeleteFunc(slices.Compact(names), func(s string) bool { return s == "" }), nil
}
