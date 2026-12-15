package libreoffice

import (
	"slices"
	"strings"
	"testing"
)

func TestMissing(t *testing.T) {
	has := func(names ...string) func(string) bool {
		return func(n string) bool { return slices.Contains(names, n) }
	}
	for _, c := range []struct {
		name      string
		goos      string
		installed func(string) bool
		onPath    func(string) bool
		want      []string
	}{
		{"Linux, all there", "linux", has("poppler-utils", "python3-venv", "gcc", "libc6-dev"), has(), nil},
		// dpkg counts, not the PATH: python3-venv and libc6-dev have no command
		{"Linux, no venv", "linux", has("poppler-utils", "gcc", "libc6-dev"), has("pdftoppm", "gcc"), []string{"python3-venv"}},
		{"Linux, no compiler", "linux", has("poppler-utils", "python3-venv"), has("pdftoppm"), []string{"gcc", "libc6-dev"}},
		{"Linux, fresh", "linux", has(), has(), []string{"poppler-utils", "python3-venv", "gcc", "libc6-dev"}},
		{"Linux without dpkg", "linux", nil, has("gcc"), []string{"poppler-utils"}},
		{"Mac, all there", "darwin", nil, has("pdftoppm"), nil},
		{"Mac, fresh", "darwin", nil, has(), []string{"poppler"}},
		{"another system", "windows", nil, has(), nil},
	} {
		if got := missing(c.goos, c.installed, c.onPath); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLacks(t *testing.T) {
	if got := Lacks("linux", []string{"poppler-utils", "python3-venv"}); !strings.HasSuffix(got, "Install them once: sudo apt-get install -y poppler-utils python3-venv") {
		t.Errorf("linux: %q", got)
	}
	if got := Lacks("darwin", []string{"poppler"}); !strings.Contains(got, "Install it once: brew install poppler") {
		t.Errorf("mac: %q", got)
	}
}

// dpkg-query's answer for the packages: installed, removed with its
// settings left (rc), and one of them for two architectures.
func TestInstalledIn(t *testing.T) {
	got := installedIn("poppler-utils ii \ngcc rc \nlibc6-dev ii \nlibc6-dev un \n")
	if !got["poppler-utils"] || got["gcc"] || !got["libc6-dev"] || got["python3-venv"] {
		t.Errorf("installed: %v", got)
	}
}
