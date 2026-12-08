//go:build unix

package sandbox

import (
	"errors"
	"fmt"
	"os/exec"
	"syscall"
)

// Exec starts argv in kingo's place, with env. On a Mac nono itself keeps
// the agent from Unix sockets; under Linux ExecLocked locks them first.
func Exec(argv, env []string) error {
	if len(argv) == 0 {
		return errors.New("there is no program to start")
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return fmt.Errorf("kingo-pod cannot find %s: %w", argv[0], err)
	}
	return syscall.Exec(path, argv, env)
}
