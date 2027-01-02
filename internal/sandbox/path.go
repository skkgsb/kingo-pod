package sandbox

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// OpenFirst is the PATH path with the folders last that this process may
// not read: inside the sandbox, those that it closes. A shell takes the
// first program of a name that it sees there, and it sees one in a closed
// folder too (Landlock does not hide a file): it then says "Permission
// denied", also when the system has the same program in the next folder, as
// with an ffmpeg in ~/.local/share before the one in /usr/bin (2 Jan 2027).
// Under WSL the folders of Windows go last with them. They stay on the PATH,
// for a program there that the student opened by itself (--read-file).
func OpenFirst(path string) string {
	var open, closed []string
	for _, dir := range strings.Split(path, string(os.PathListSeparator)) {
		if filepath.IsAbs(dir) { // else the folder one is in; "" is that too
			f, err := os.Open(dir)
			if err == nil {
				f.Close()
			}
			if errors.Is(err, fs.ErrPermission) {
				closed = append(closed, dir)
				continue
			}
		}
		open = append(open, dir)
	}
	return strings.Join(append(open, closed...), string(os.PathListSeparator))
}
