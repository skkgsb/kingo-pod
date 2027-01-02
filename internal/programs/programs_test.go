package programs

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestFind(t *testing.T) {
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
	write(system, "java", 0o755) // as a Mac's stand-in
	none := func(p string) bool { return filepath.Base(p) == "java" }
	for name, want := range map[string]bool{"ffmpeg": true, "avconv": true, "readme": false, "folder": false, "pandoc": false, "java": false} {
		// a pattern, as for Java's folders on a Mac
		if got := in([]string{filepath.Join(system, "gone"), filepath.Dir(system) + "/*"}, name, none) != ""; got != (want || name == "pandoc") {
			t.Errorf("%s: %v, not %v", name, got, want)
		}
		if got := in([]string{system}, name, none) != ""; got != want {
			t.Errorf("%s: %v, not %v", name, got, want)
		}
	}
	if slices.Contains(folders("linux", "x"), "/opt/homebrew/bin") || !slices.Contains(folders("darwin", "openjdk"), "/opt/homebrew/opt/openjdk/bin") {
		t.Error("Homebrew's folders are a Mac's only")
	}
	if Find(runtime.GOOS, "sh", "sh") == "" || Find(runtime.GOOS, "no-such-program-of-kp", "x") != "" {
		t.Error("sh is on every laptop, and no-such-program-of-kp on none")
	}
	if runtime.GOOS == "darwin" && (!standIn("/usr/bin/java") || !standIn("/usr/bin/git") || standIn("/usr/bin/zip")) {
		t.Error("on a Mac, java and git in /usr/bin are stand-ins, and zip is none")
	}
	if !Starts(filepath.Join(system, "avconv"), filepath.Join(system, "ffmpeg")) || Starts(filepath.Join(home, "pandoc"), filepath.Join(system, "ffmpeg")) || Starts("", filepath.Join(system, "ffmpeg")) {
		t.Error("a link starts its program, another one and none do not")
	}
	for at, want := range map[string]bool{"/Library/Java/JavaVirtualMachines/jdk-21.jdk/Contents/Home/bin/java": true, xcode + "/git": true, "/opt/homebrew/opt/openjdk/bin/java": false} {
		if leads(at) != want {
			t.Errorf("a stand-in leads to %s: %v", at, !want)
		}
	}
}

func TestInstallLine(t *testing.T) {
	for goos, want := range map[string]string{"linux": "sudo apt-get install ffmpeg pandoc", "darwin": "brew install ffmpeg pandoc"} {
		if got := InstallLine(goos, []string{"ffmpeg", "pandoc"}); got != want {
			t.Errorf("%s: %q", goos, got)
		}
	}
}
