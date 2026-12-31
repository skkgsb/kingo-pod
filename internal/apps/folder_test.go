package apps

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
)

// swapping is Podman on a laptop where an agent puts a link in the place of
// the project's folder, right after Podman command number at.
type swapping struct {
	Runner
	mu      sync.Mutex // kingo-pod asks for the images in parallel
	at, n   int
	swapped bool
	late    []string // containers that started after it
}

func (s *swapping) Run(ctx context.Context, in io.Reader, out, errOut io.Writer, args ...string) error {
	s.mu.Lock()
	if s.swapped && slices.Contains([]string{"run", "start", "restart"}, args[0]) {
		s.late = append(s.late, strings.Join(args, " "))
	}
	s.mu.Unlock()
	err := s.Runner.Run(ctx, in, out, errOut, args...)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.n++; s.n == s.at {
		s.swapped = true
	}
	return err
}

// Whenever the project's folder is swapped, no container of the course
// starts with it any more: Podman would mount the folder behind the link.
func TestNoStartInASwappedFolder(t *testing.T) {
	ctx := context.Background()
	for name, do := range map[string]func(m *Manager, c Course) error{
		"up":               func(m *Manager, c Course) error { return m.Up(ctx, c) },
		"restart":          func(m *Manager, c Course) error { return m.Restart(ctx, c, "n8n") },
		"restart postgres": func(m *Manager, c Course) error { return m.Restart(ctx, c, "postgres") },
		"restore":          func(m *Manager, c Course) error { return m.Restore(ctx, c, "n8n", strings.NewReader("the dump")) },
		"anew": func(m *Manager, c Course) error {
			return m.anew(ctx, c, "langflow", func() error { return nil })
		},
	} {
		t.Run(name, func(t *testing.T) {
			c, f, m, _, _ := upWithApps(t)
			refused := errors.New("a link")
			for at := 0; ; at++ {
				if name == "up" { // from nothing
					for _, a := range c.Apps() {
						f.Run(ctx, nil, io.Discard, io.Discard, "rm", "-f", c.Container(a.Name))
					}
				}
				s := &swapping{Runner: f, at: at, swapped: at == 0}
				m.Podman = s
				m.Folder = func(dir string) error {
					if dir != c.Dir {
						t.Errorf("asked about %q", dir)
					}
					if s.swapped {
						return refused
					}
					return nil
				}
				err := do(m, c)
				if len(s.late) > 0 {
					t.Errorf("swapped after command %d, then: %q", at, s.late)
				}
				if at == 0 && !errors.Is(err, refused) {
					t.Errorf("swapped before: %v", err)
				}
				if at == 0 && name == "anew" && s.n > 0 {
					t.Error("something went before kingo-pod looked")
				}
				if !s.swapped { // it was through before
					if err != nil {
						t.Errorf("not swapped: %v", err)
					}
					t.Logf("%d commands", at-1)
					break
				}
			}
		})
	}
}
