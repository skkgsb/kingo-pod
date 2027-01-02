package programs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestHas(t *testing.T) {
	system, home := t.TempDir(), t.TempDir()
	write := func(dir, name string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"), mode); err != nil {
			t.Fatal(err)
		}
	}
	write(system, "ffmpeg", 0o755)
	write(system, "readme", 0o644)
	write(home, "pandoc", 0o755)
	if err := os.Mkdir(filepath.Join(system, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Ubuntu's links to another name count (update-alternatives)
	if err := os.Symlink(filepath.Join(system, "ffmpeg"), filepath.Join(system, "avconv")); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"ffmpeg": true, "avconv": true, "readme": false, "folder": false, "pandoc": false} {
		if got := in([]string{filepath.Join(system, "gone"), system}, name); got != want {
			t.Errorf("%s: %v, not %v", name, got, want)
		}
	}
	if slices.Contains(folders("linux"), "/opt/homebrew/bin") || !slices.Contains(folders("darwin"), "/opt/homebrew/bin") {
		t.Error("Homebrew's folder is a Mac's only")
	}
	if !Has("linux", "sh") || Has("linux", "no-such-program-of-kp") {
		t.Error("sh is on every laptop, and no-such-program-of-kp on none")
	}
}

func TestInstallLine(t *testing.T) {
	for goos, want := range map[string]string{"linux": "sudo apt-get install -y ffmpeg pandoc", "darwin": "brew install ffmpeg pandoc"} {
		if got := InstallLine(goos, []string{"ffmpeg", "pandoc"}); got != want {
			t.Errorf("%s: %q", goos, got)
		}
	}
}
