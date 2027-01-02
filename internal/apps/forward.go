package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"syscall"
	"time"
)

// On a Mac, Podman's machine forwards the apps' ports with gvproxy, which
// can keep a port after its container is gone (kingo 1.x saw it, 29 Aug
// 2026: 6333 and 6334 still taken after a clean down). The next start then
// finds the port taken. Restarting the machine would free it, but stops
// every other container in it. So kingo asks gvproxy itself to let go of
// that port, and only when no running container publishes it (1.x,
// release_leaked_forwards).

// gvproxyAPI is gvproxy's forwarder, which answers inside the machine at
// its gateway (1.x: "always reachable from INSIDE the machine at the
// gateway IP"; that is how Podman publishes ports there).
const gvproxyAPI = "http://192.168.127.1/services/forwarder"

// localAddr is how a forward's address on the Mac looks: "127.0.0.1:7706".
// Anything else kingo does not hand to the machine's shell.
var localAddr = regexp.MustCompile(`^[0-9a-fA-F.:\[\]]+$`)

// PortFree reports whether no program holds port on 127.0.0.1.
func PortFree(port int) bool { return tryPort("127.0.0.1", port) == nil }

// PortTaken reports whether another program holds port at any address of
// this computer. One that this user may not open is not taken.
func PortTaken(port int) bool { return errors.Is(tryPort("", port), syscall.EADDRINUSE) }

// tryPort opens port at host ("": every address) and closes it again.
func tryPort(host string, port int) error {
	l, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err == nil {
		l.Close()
	}
	return err
}

// freePort fails when another program holds a's port on 127.0.0.1. On a
// Mac, a port that gvproxy kept for a container that is gone it frees
// first.
func (m *Manager) freePort(ctx context.Context, a App, port int) error {
	if PortFree(port) {
		return nil
	}
	if m.GOOS == "darwin" && m.releaseForward(ctx, port) && poll(ctx, 2*time.Second, func() bool { return PortFree(port) }) {
		m.say("kingo-pod freed port %d. Podman's machine still held it for a container that is gone.", port)
		return nil
	}
	return &PortError{App: a.Label, Port: port}
}

// releaseForward asks gvproxy to let go of port, unless a running
// container publishes it, and reports whether it did. When Podman or
// gvproxy cannot say, it does nothing.
func (m *Manager) releaseForward(ctx context.Context, port int) bool {
	used, err := m.published(ctx)
	if err != nil || used[port] {
		return false
	}
	out, err := output(ctx, m.Podman, nil, "machine", "ssh", "--", "curl", "-sf", "--max-time", "3", gvproxyAPI+"/all")
	if err != nil {
		return false
	}
	var forwards []struct {
		Local string `json:"local"`
	}
	if json.Unmarshal(out, &forwards) != nil {
		return false
	}
	freed := false
	for _, f := range forwards {
		_, p, err := net.SplitHostPort(f.Local)
		if err != nil || p != strconv.Itoa(port) || !localAddr.MatchString(f.Local) {
			continue
		}
		// in single quotes: ssh hands the command to the machine's shell
		body := fmt.Sprintf(`'{"local":"%s","protocol":"tcp"}'`, f.Local)
		if _, err := output(ctx, m.Podman, nil, "machine", "ssh", "--", "curl", "-sf", "--max-time", "3", "-X", "POST", "-d", body, gvproxyAPI+"/unexpose"); err == nil {
			freed = true
		}
	}
	return freed
}

// published are the ports on the laptop that running containers publish,
// kingo's and any other's.
func (m *Manager) published(ctx context.Context) (map[int]bool, error) {
	rows, err := ps(ctx, m.Podman)
	if err != nil {
		return nil, err
	}
	used := map[int]bool{}
	for _, k := range rows {
		for _, p := range k.Ports {
			for i := range max(p.Range, 1) {
				used[p.HostPort+i] = true
			}
		}
	}
	return used, nil
}
