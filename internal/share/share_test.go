package share

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCheckName(t *testing.T) {
	for _, name := range []string{"kim", "min-ji", "Lee.M", "k2", "김민지", "k"} {
		if got, err := CheckName(name); err != nil || got != name {
			t.Errorf("%q: %q %v", name, got, err)
		}
	}
	// typed on a Mac, letters may come in pieces: the list keeps one form
	if got, err := CheckName("Jose\u0301"); err != nil || got != "José" {
		t.Errorf("in pieces: %q %v", got, err)
	}
	for _, name := range []string{"", "-kim", "kim-", "min ji", "a/b", "kim\n", "\x1b[31mkim", strings.Repeat("k", 41)} {
		if _, err := CheckName(name); err == nil {
			t.Errorf("%q is a name", name)
		}
	}
}

func TestListComesBack(t *testing.T) {
	file := filepath.Join(t.TempDir(), "kingo-pod", "share.toml")
	l, err := Load(file)
	if err != nil || l.On || len(l.People) != 0 {
		t.Fatalf("no file: %+v %v", l, err)
	}
	l.On, l.People = true, []Person{{ID: "abcdefghij", Name: "kim", Folders: []string{"/home/f/papers"}}}
	l.Address = &Address{Name: "search.example.org", From: []string{"192.0.2.0/24"}}
	if err := l.Save(file); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the file: %v %v", fi.Mode(), err)
	}
	got, err := Load(file)
	if err != nil || !got.On || len(got.Now()) != 1 || got.Find("kim") == nil || got.Find("park") != nil || !slices.Equal(got.People[0].Folders, l.People[0].Folders) ||
		got.Address == nil || got.Address.URL() != "https://search.example.org" || !slices.Equal(got.Address.From, l.Address.From) {
		t.Errorf("back: %+v %v", got, err)
	}
	if got.On = false; got.Now() != nil {
		t.Error("somebody may search while it is off")
	}
	if err := os.WriteFile(file, []byte("on = maybe"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(file); err == nil {
		t.Error("a broken list counts as an empty one")
	}
}

func TestUnit(t *testing.T) {
	u := Unit(`/home/a b/50%/$x/"kp"`, []string{"XDG_CONFIG_HOME=/home/a b/$c%"})
	for _, want := range []string{
		"\nExecStart=\"/home/a b/50%%/$$x/\\\"kp\\\"\" share keep\n",
		"\nEnvironment=\"XDG_CONFIG_HOME=/home/a b/$c%%\"\n",
		"\nRestart=on-failure\n", "\nKillMode=process\n", "\nWantedBy=default.target\n",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("lacks %q:\n%s", want, u)
		}
	}
}
