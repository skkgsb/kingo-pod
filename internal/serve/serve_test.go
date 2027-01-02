package serve

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/search"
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
	file := filepath.Join(t.TempDir(), "kingo-pod", "search-serve.toml")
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
		got.Address == nil || got.Address.Name != "search.example.org" || !slices.Equal(got.Address.From, l.Address.From) {
		t.Errorf("back: %+v %v", got, err)
	}
	if got.On = false; got.Now() != nil || got.Serves() {
		t.Error("somebody may search while it is off")
	}
	// typed by hand: as kp search serve on takes it, or the list cannot be
	// read. Nothing in the name may end a line of Caddy's file
	const at = "[address]\nname = "
	for text, want := range map[string]*Address{
		"on = maybe":                       nil,
		at + `"search.example.org {\n\tx"`: nil,
		at + `""`:                          nil,
		at + `"search.example.org"` + "\nfrom = [\"192.0.2.0/24\", \"office\"]":       nil,
		at + `"HTTPS://Search.example.org/"` + "\nfrom = [\"192.0.2.9/24\", \"::1\"]": {Name: "search.example.org", From: []string{"192.0.2.0/24", "::1/128"}},
		at + `"search.example.org"` + "\nfrom = []":                                   {Name: "search.example.org"},
	} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		switch got, err := Load(file); {
		case want == nil && (err == nil || !strings.HasPrefix(err.Error(), "kingo-pod cannot read "+file+": ")):
			t.Errorf("%q counts as %+v, %v", text, got, err)
		case want != nil && (err != nil || !reflect.DeepEqual(got.Address, want)):
			t.Errorf("%q: %+v %v, want %+v", text, got, err, want)
		}
	}
}

// Others know a folder by its last name, so no two have the same.
func TestNamesOfFolders(t *testing.T) {
	l := &List{People: []Person{{Name: "kim", Folders: []string{"/home/f/a/reports", "/home/f/papers"}}, {Name: "lee", Folders: []string{"/home/f/papers"}}}}
	for name, is := range map[string]string{"reports": "/home/f/a/reports", "papers": "/home/f/papers", "Papers": "", "a": "", "kim": "", "": ""} {
		if got := l.Called(name); got != is {
			t.Errorf("Called(%q) = %q, want %q", name, got, is)
		}
	}
	for _, c := range []struct{ dirs, clash []string }{
		{[]string{"/home/f/b/reports"}, []string{"/home/f/b/reports", "/home/f/a/reports"}},
		{[]string{"/home/f/x/new", "/home/f/y/new"}, []string{"/home/f/x/new", "/home/f/y/new"}},
		{[]string{"/home/f/papers", "/home/f/new"}, []string{"", ""}},
		{nil, []string{"", ""}},
	} {
		if one, other := l.Clash(c.dirs); one != c.clash[0] || other != c.clash[1] {
			t.Errorf("Clash(%q) = %q, %q", c.dirs, one, other)
		}
	}
	if len(l.People[0].Folders) != 2 {
		t.Errorf("the list changed: %q", l.People)
	}
}

// The search runs for others as long as it is on and somebody may come: who
// is on the list, or whoever gets on it, at the address.
func TestServes(t *testing.T) {
	people, at := []Person{{Name: "kim"}}, &Address{Name: "search.example.org"}
	for _, c := range []struct {
		l  List
		is bool
	}{
		{List{}, false}, {List{On: true}, false}, {List{On: true, People: people}, true}, {List{On: true, Address: at}, true},
		{List{People: people, Address: at}, false},
	} {
		if c.l.Serves() != c.is {
			t.Errorf("%+v: %v", c.l, !c.is)
		}
	}
}

// Other computers get in at the address of the list while it is on, and
// nowhere without one.
func TestOutside(t *testing.T) {
	at := &Address{Name: "search.example.org", From: []string{"192.0.2.0/24"}, Issuer: "internal"}
	if got, want := (&List{On: true, Address: at}).Outside(), (&search.Outside{Address: at.Name, From: at.From}); !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, want %+v", got, want)
	}
	for name, l := range map[string]List{"off": {Address: at}, "without an address": {On: true}, "a list that cannot be read": {Broken: true}} {
		if got := l.Outside(); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestUnit(t *testing.T) {
	u := Unit(`/home/a b/50%/$x/"kp"`, []string{"XDG_CONFIG_HOME=/home/a b/$c%"})
	for _, want := range []string{
		"\nExecStart=\"/home/a b/50%%/$$x/\\\"kp\\\"\" search serve keep\n",
		"\nEnvironment=\"XDG_CONFIG_HOME=/home/a b/$c%%\"\n",
		"\nRestart=on-failure\n", "\nKillMode=process\n", "\nWantedBy=default.target\n",
	} {
		if !strings.Contains(u, want) {
			t.Errorf("lacks %q:\n%s", want, u)
		}
	}
}
