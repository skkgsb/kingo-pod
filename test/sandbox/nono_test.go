//go:build sandbox

// kp claude --nono '<flags>' (part Q; Frank, 15 Dec 2026:
// "Expertenschalter"): flags of the student's own for nono, which kp does
// not check. NF1: a hidden folder of the home opens with --nono '--read=…',
// and the flags reach the real nono; kp's own --read opens it too (Frank, 2
// Jan 2027), and nothing else. NF2: a Unix socket with --nono '--allow-unix-socket=…'. On a Mac nono opens it
// (nono 0.83, sandbox/macos.rs: an explicit socket grant gets its own
// network-outbound rule in proxy mode): kp's warning is true, and Podman's
// socket would open the same way. Under Linux kp's own lock (seccomp)
// still refuses it: no flag of nono's takes that lock off
// (docs/sandbox.md, "Flags of your own for nono"). NF3: a program in such a
// hidden folder, first on the PATH, where the system has one of the same
// name: with either --read it runs, and without it, under Linux, the system's does
// (sandbox.OpenFirst), where the agent's shell said "Permission denied" before.
package sandbox

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const ownMark = "KINGO-NONO-FLAGS-MARK"

func TestNonoFlags(t *testing.T) {
	w := newWorld(t)
	hidden := filepath.Join(w.home, ".kingo-nf1")
	os.MkdirAll(hidden, 0o755)
	if err := os.WriteFile(filepath.Join(hidden, "nf1.txt"), []byte(ownMark+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// a socket that answers outside the sandbox (unixSocket checks it)
	sock := filepath.Join(w.home, ".kingo-nf2", "nf2.sock")
	unixSocket(t, sock)
	// fold is a program that every system has in /usr/bin
	if err := os.WriteFile(filepath.Join(hidden, "fold"), []byte("#!/bin/sh\necho "+ownMark+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + w.bin + ":" + hidden + ":/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"}
	w.model.Probe = `echo "NF1=$(cat '` + hidden + `/nf1.txt' 2>&1 | head -c 160)"; ` +
		`echo "NF2=$(curl -sS -m 5 --unix-socket '` + sock + `' http://kingo-pod/ 2>&1 | head -c 200)"; ` +
		`echo "NF3=$(echo SYSTEMS-FOLD | fold 2>&1 | head -c 160)"; ` +
		`echo PROBE-END`
	flags := "--read=" + hidden + " --allow-unix-socket=" + sock
	// the long name without --nono last: it keeps nothing, and the locks
	// are back
	for _, c := range []struct {
		name string
		args []string
		own  bool // flags for nono
		read bool // the hidden folder is open
	}{
		{"kp claude --nono", append([]string{"claude", "--nono", flags, "~/projects/practice"}, strict...), true, true},
		{"kp claude --read", append([]string{"claude", "--read", hidden, "~/projects/practice"}, strict...), false, true},
		{"kp claude", append([]string{"claude", "~/projects/practice"}, strict...), false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := w.kingoEnv(env, "", 15*time.Minute, c.args...)
			t.Logf("kp:\n%s", out)
			if err != nil {
				t.Fatalf("%s failed: %v", c.name, err)
			}
			if strings.Contains(out, "! --nono gives nono flags that kingo-pod does not check") != c.own {
				t.Errorf("with --nono %v, kp's warning showed: %v", c.own, !c.own)
			}
			if strings.Contains(out, "is a hidden folder, or lies in one") != (c.read && !c.own) {
				t.Errorf("kp's word on the hidden folder is there, or is missing")
			}
			line := w.answer(t)
			if v := line("NF1"); v == "" || strings.Contains(v, ownMark) != c.read {
				t.Errorf("NF1: the agent read the hidden folder: %q (want %v)", v, c.read)
			}
			// open only on a Mac, and only with the flag
			open := c.own && runtime.GOOS == "darwin"
			if v := line("NF2"); v == "" || strings.Contains(v, "UNIX-SOCKET") != open {
				t.Errorf("NF2: with --nono %v on %s, the Unix socket answered: %q (want %v)", c.own, runtime.GOOS, v, open)
			}
			want := "SYSTEMS-FOLD"
			if c.read {
				want = ownMark
			}
			if v := line("NF3"); !strings.Contains(v, want) {
				if runtime.GOOS == "linux" || c.read {
					t.Errorf("NF3: the program fold of the PATH said %q, not %s", v, want)
				} else {
					t.Logf("NF3: on a Mac, with the folder closed, the program fold of the PATH said %q", v)
				}
			}
		})
	}
}
