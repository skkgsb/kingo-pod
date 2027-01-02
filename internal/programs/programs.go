// Package programs looks for the programs of the system that a course
// needs on the laptop ([programs] in kingo-pod-course.toml), such as
// ffmpeg, and names what installs them: apt-get under Linux, Homebrew on a
// Mac.
package programs

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/skkgsb/kingo-pod/v2/internal/shell"
)

// brews are Homebrew's folders with programs, on Apple's chips and Intel's.
var brews = []string{"/opt/homebrew/bin", "/usr/local/bin"}

// folders are where a program of the package pkg is for the agents: the
// system's folders with programs that the sandbox opens (nono's groups
// system_read_linux_core, system_read_macos and homebrew_macos). A copy in
// the home folder does not count, for the sandbox closes most of that: an
// agent got "Permission denied" for an ffmpeg in ~/.local/share (2 Jan 2027).
// Nor does a snap's, which needs snapd's socket.
func folders(goos, pkg string) []string {
	if goos != "darwin" {
		return []string{"/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"}
	}
	return append(slices.Clone(brews),
		// what Homebrew keeps out of its bin/, such as openjdk's java
		"/opt/homebrew/opt/"+pkg+"/bin", "/usr/local/opt/"+pkg+"/bin",
		"/Library/TeX/texbin",
		"/Library/Developer/CommandLineTools/usr/bin",
		"/Library/Java/JavaVirtualMachines/*/Contents/Home/bin",
		"/usr/bin", "/bin", "/usr/sbin", "/sbin")
}

// Find is the program name, which comes with the package pkg, where the
// agents may run it, or "".
func Find(goos, name, pkg string) string {
	return in(folders(goos, pkg), name, func(p string) bool { return goos == "darwin" && standIn(p) })
}

func in(dirs []string, name string, leaveOut func(string) bool) string {
	for _, pattern := range dirs {
		found, _ := filepath.Glob(pattern)
		for _, dir := range found {
			if p := shell.LookPath(name, dir); p != "" && !leaveOut(p) {
				return p
			}
		}
	}
	return ""
}

// standIn reports whether p is one of a Mac's stand-ins in /usr/bin: java,
// git, python3, make and others are there on every Mac, and only offer to
// get the real one (which folders names too). Each is one file under many
// names, 37 and 78 on macOS 27; the other programs there have one.
func standIn(p string) bool {
	fi, err := os.Stat(p)
	if err != nil || filepath.Dir(p) != "/usr/bin" {
		return false
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && st.Nlink > 20
}

// Brew is Homebrew's program on this Mac, or "": also when the terminal's
// PATH lacks it, as right after its installation.
func Brew() string {
	return shell.LookPath("brew", strings.Join(append([]string{os.Getenv("PATH")}, brews...), string(os.PathListSeparator)))
}

// BrewOnPath puts Homebrew's folder at the end of this program's PATH, and so
// of the agents', on a Mac where it lacks it: in a terminal that was open
// before Homebrew came (kp gets it, or brew.sh's script, whose last step many
// leave out).
func BrewOnPath() {
	path := os.Getenv("PATH")
	if fi, err := os.Stat(brews[0]); err != nil || !fi.IsDir() || slices.Contains(filepath.SplitList(path), brews[0]) {
		return
	}
	os.Setenv("PATH", path+string(os.PathListSeparator)+brews[0])
}

// InstallLine is the line that installs pkgs, for the student to type:
// without kp's -y, so that apt-get asks before it removes anything.
func InstallLine(goos string, pkgs []string) string {
	if goos == "darwin" {
		return "brew install " + strings.Join(pkgs, " ")
	}
	return "sudo apt-get install " + strings.Join(pkgs, " ")
}
