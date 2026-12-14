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
		{"Linux, all there", "linux", has("libreoffice-impress", "gcc", "poppler-utils", "python3-venv"), has(), nil},
		// dpkg counts, not the PATH: a soffice of LibreOffice Writer alone opens no .pptx
		{"Linux, Writer alone", "linux", has("gcc", "poppler-utils", "python3-venv"), has("soffice", "gcc", "pdftoppm"), []string{"libreoffice-impress"}},
		{"Linux, fresh", "linux", has(), has(), []string{"libreoffice-impress", "gcc", "poppler-utils", "python3-venv"}},
		{"Linux without dpkg", "linux", nil, has("soffice"), []string{"gcc", "poppler-utils"}},
		{"Mac, all there", "darwin", nil, has("soffice", "pdftoppm"), nil},
		{"Mac, fresh", "darwin", nil, has(), []string{"libreoffice", "poppler"}},
		{"another system", "windows", nil, has(), nil},
	} {
		if got := missing(c.goos, c.installed, c.onPath); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLacks(t *testing.T) {
	if got := Lacks("linux", []string{"gcc", "poppler-utils"}); !strings.HasSuffix(got, "Install them once: sudo apt-get install -y gcc poppler-utils") {
		t.Errorf("linux: %q", got)
	}
	if got := Lacks("darwin", []string{"libreoffice", "poppler"}); !strings.Contains(got, "Install them once: brew install --cask libreoffice && brew install poppler") {
		t.Errorf("mac, both: %q", got)
	}
	if got := Lacks("darwin", []string{"poppler"}); !strings.Contains(got, "Install them once: brew install poppler") || strings.Contains(got, "--cask") {
		t.Errorf("mac, poppler: %q", got)
	}
}
