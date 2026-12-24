package cli

import (
	"slices"
	"strings"
	"testing"
)

// kp hermes runs Hermes' own command, with every word after it (its
// flags too), in the container of the Hermes that runs; its exit code is
// kp's (part V). It waits for Hermes' gateway first, but not for hermes
// gateway … or --help.
func TestHermesCommand(t *testing.T) {
	l := newLaptop(t)
	f := &fakePodman{ps: `[{"Names":["kingo-pod-om-2027-hermes"],"State":"running","Labels":{"io.kp.course":"om-2027","io.kp.app":"hermes"}}]`}
	l.podman = f
	l.exitCode = 3
	r := l.run("", "hermes", "cron", "list", "--all")
	if r.code != 3 || !slices.Equal(l.exec, []string{"podman", "exec", "-i", "kingo-pod-om-2027-hermes", "/opt/hermes/bin/hermes", "cron", "list", "--all"}) {
		t.Errorf("%d %v %s", r.code, l.exec, r.err)
	}
	ensure := []string{"exec", "kingo-pod-om-2027-hermes", "/opt/hermes/bin/hermes", "gateway", "ensure"}
	if f.called(ensure...) != 1 {
		t.Errorf("no wait before cron list: %v", f.calls)
	}
	if r := l.run("", "hermes"); r.code != 3 || f.called(ensure...) != 2 || l.exec[len(l.exec)-1] != "/opt/hermes/bin/hermes" {
		t.Errorf("a chat: %d %v %v", r.code, l.exec, f.calls)
	}
	if r := l.run("", "hermes", "gateway", "setup"); r.code != 3 || f.called(ensure...) != 2 {
		t.Errorf("a wait before gateway setup: %d %v", r.code, f.calls)
	}
	l.exitCode = 0
	if r := l.run("", "hermes", "--help"); r.code != 0 || l.exec[len(l.exec)-1] != "--help" || strings.Contains(r.out, "kp hermes") {
		t.Errorf("--help is Hermes': %d %v %s", r.code, l.exec, r.out)
	}

	l.exec = nil
	f.ps = `[{"Names":["kingo-pod-om-2027-hermes"],"State":"exited","Labels":{"io.kp.course":"om-2027","io.kp.app":"hermes"}}]`
	if r := l.run("", "hermes"); r.code != 1 || !strings.Contains(r.err, "Hermes is not running. It runs with the apps of a project that has it") || l.exec != nil {
		t.Errorf("not running: %d %s %v", r.code, r.err, l.exec)
	}
	l.podman = nil
	if r := l.run("", "hermes"); r.code != 1 || !strings.Contains(r.err, "Hermes runs in Podman, which is not on this laptop") {
		t.Errorf("no Podman: %d %s", r.code, r.err)
	}
}
