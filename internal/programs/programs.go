// Package programs looks for the programs of the system that a course
// needs on the laptop ([programs] in kingo-pod-course.toml), such as
// ffmpeg, and names what installs them: apt-get under Linux, Homebrew on a
// Mac.
package programs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// folders are where such a program is for the agents: the system's folders
// with programs that the sandbox opens (nono's groups system_read_linux_core,
// system_read_macos and homebrew_macos). A copy in the home folder does not
// count, for the sandbox closes most of that: an agent got "Permission
// denied" for an ffmpeg in ~/.local/share (2 Jan 2027). Nor does a snap's,
// which needs snapd's socket.
func folders(goos string) []string {
	all := []string{"/usr/local/bin", "/usr/bin", "/bin", "/usr/local/sbin", "/usr/sbin", "/sbin"}
	if goos == "darwin" {
		return append([]string{"/opt/homebrew/bin"}, all...)
	}
	return all
}

// Has reports whether the agents have the program name on this laptop.
func Has(goos, name string) bool { return in(folders(goos), name) }

func in(dirs []string, name string) bool {
	for _, d := range dirs {
		if fi, err := os.Stat(filepath.Join(d, name)); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

// Brew is Homebrew's program on this Mac, or "": also when the terminal's
// PATH lacks it, as right after its installation.
func Brew() string {
	if p, err := exec.LookPath("brew"); err == nil {
		return p
	}
	for _, p := range []string{"/opt/homebrew/bin/brew", "/usr/local/bin/brew"} {
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return ""
}

// InstallLine is the line that installs pkgs, for the student to type.
func InstallLine(goos string, pkgs []string) string {
	if goos == "darwin" {
		return "brew install " + strings.Join(pkgs, " ")
	}
	return "sudo apt-get install -y " + strings.Join(pkgs, " ")
}
