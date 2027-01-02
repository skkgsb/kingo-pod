package sandbox

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// OpenPath is the PATH path without the folders that this process may not
// read: inside the sandbox, those that it closes. A shell takes the first
// program of a name that it sees there, and it sees one in a closed folder
// too (Landlock does not hide a file): it then says "Permission denied", also
// when the system has the same program in the next folder, as with an ffmpeg
// in ~/.local/share before the one in /usr/bin (2 Jan 2027). Under WSL the
// folders of Windows go with them.
func OpenPath(path string) string {
	dirs := slices.DeleteFunc(strings.Split(path, string(os.PathListSeparator)), func(dir string) bool {
		if !filepath.IsAbs(dir) {
			return false // the folder one is in; an empty one is that too
		}
		f, err := os.Open(dir)
		if err == nil {
			f.Close()
		}
		return errors.Is(err, fs.ErrPermission)
	})
	return strings.Join(dirs, string(os.PathListSeparator))
}
