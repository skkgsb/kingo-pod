package settings

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestMissingFileGivesDefaults(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "settings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(s, Defaults()) {
		t.Errorf("got %+v", s)
	}
}

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kingo", "settings.toml")
	in := Settings{TabCompletion: false, Commits: true, NonoList: true, RightClick: []string{"kpo"}}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Errorf("got %+v, want %+v", out, in)
	}
	data, _ := os.ReadFile(path)
	if !strings.HasPrefix(string(data), "# kingo-pod's settings.") {
		t.Errorf("no header:\n%s", data)
	}
}

func TestPartialFileKeepsDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	os.WriteFile(path, []byte("nono-list = true\n"), 0o644)
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	want := Defaults()
	want.NonoList = true
	if !reflect.DeepEqual(s, want) {
		t.Errorf("got %+v", s)
	}
}

// The right-click entries with letters of kp 2.0.0-rc.25 and before
// (kpcyl was a default) become their agent's (parts N and O), each once;
// an empty list stays empty.
func TestFormerEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	os.WriteFile(path, []byte("right-click = [\"kpcyl\", \"kpcy\", \"kpxr\", \"kpc\", \"kpoy\"]\n"), 0o644)
	s, err := Load(path)
	if err != nil || !reflect.DeepEqual(s.RightClick, []string{"kpc", "kpx", "kpo"}) {
		t.Errorf("%v %v", s.RightClick, err)
	}
	// the defaults then, as kp setup kept them: today's
	os.WriteFile(path, []byte("right-click = [\"kpc\", \"kpcyl\", \"kpoy\"]\n"), 0o644)
	if s, err := Load(path); err != nil || !reflect.DeepEqual(s.RightClick, []string{"kpc", "kpo", "kpx", "kpp"}) {
		t.Errorf("the defaults of rc.25: %v %v", s.RightClick, err)
	}
	os.WriteFile(path, []byte("right-click = []\n"), 0o644)
	if s, err := Load(path); err != nil || s.RightClick == nil || len(s.RightClick) != 0 {
		t.Errorf("an empty list: %#v %v", s.RightClick, err)
	}
}

func TestErrors(t *testing.T) {
	cases := map[string]string{
		"unknown":    "tab-complete = true\n",
		"wrong type": "commits = \"yes\"\n",
		"bad entry":  "right-click = [\"kpc\", \"kol\"]\n",
	}
	for name, body := range cases {
		path := filepath.Join(t.TempDir(), "settings.toml")
		os.WriteFile(path, []byte(body), 0o644)
		s, err := Load(path)
		if err == nil {
			t.Errorf("%s: no error", name)
		}
		if !reflect.DeepEqual(s, Defaults()) {
			t.Errorf("%s: settings not the defaults after an error", name)
		}
	}
}
