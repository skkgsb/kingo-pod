package search

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/folder"
)

func home(t *testing.T) string {
	t.Helper()
	h, err := filepath.EvalSymlinks(t.TempDir()) // macOS: /var is a link to /private/var
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// A project's folders: documents in the project without a list; one in
// the project by its path from there, one outside by its last name; a
// name that is taken gets a number; the ID is of the place, so two
// projects with the same folder share an index.
func TestFolders(t *testing.T) {
	if got := Folders("", nil); got != nil {
		t.Errorf("no folders: %+v", got)
	}
	got := Folders("/home/a/thesis", []string{Default})
	if len(got) != 1 || got[0].Kept != "documents" || got[0].Dir != "/home/a/thesis/documents" || got[0].Name != "documents" || !got[0].Inside() {
		t.Errorf("one in the project: %+v", got)
	}
	got = Folders("/home/a/thesis", []string{"papers/2026", "/home/a/OneDrive/Chair", "/home/a/old/Chair", "/home/b/Chair"})
	var names []string
	for _, f := range got {
		names = append(names, f.Name)
		if !regexp.MustCompile(`^[a-z0-9]{1,40}$`).MatchString(f.ID) {
			t.Errorf("%s: the search takes no ID %q", f.Dir, f.ID)
		}
	}
	if strings.Join(names, "|") != "papers/2026|Chair|Chair (2)|Chair (3)" || got[0].Dir != "/home/a/thesis/papers/2026" || got[1].Inside() {
		t.Errorf("names: %q, %+v", names, got)
	}
	other := Folders("/home/a/admin", []string{"/home/a/OneDrive/Chair"})
	if other[0].ID != got[1].ID || got[1].ID == got[2].ID {
		t.Errorf("the same folder in two projects: %s and %s; another folder: %s", other[0].ID, got[1].ID, got[2].ID)
	}
	// a folder that one project has in it and another names from outside
	if in, out := Folders("/home/a/thesis", []string{Default})[0], Folders("/home/a/admin", []string{"/home/a/thesis/documents"})[0]; in.ID != out.ID {
		t.Errorf("in one project, outside for another: %s and %s", in.ID, out.ID)
	}
}

// What a project's list keeps of a folder: its path from the project when
// it lies there; the project itself and what is hidden in it are no
// folders for the search.
func TestKeep(t *testing.T) {
	for _, tc := range []struct{ dir, want, err string }{
		{"/home/a/thesis/documents", "documents", ""},
		{"/home/a/thesis/papers/2026", "papers/2026", ""},
		{"/home/a/OneDrive/Chair", "/home/a/OneDrive/Chair", ""},
		{"/home/a/thesis-old", "/home/a/thesis-old", ""}, // beside it, with its name as a beginning
		{"/home/a", "/home/a", ""},                       // the caller refuses a folder that holds the project
		{"/home/a/thesis", "", "the project's own folder"},
		{"/home/a/thesis/.git", "", "hidden"},
		{"/home/a/thesis/notes/.cache/x", "", "hidden"},
	} {
		got, err := Keep("/home/a/thesis", tc.dir)
		if got != tc.want || (err == nil) != (tc.err == "") || err != nil && !strings.Contains(err.Error(), tc.err) {
			t.Errorf("%s: %q %v, want %q %q", tc.dir, got, err, tc.want, tc.err)
		}
	}
	// a Mac takes Thesis for thesis: the folder lies in the project, also
	// by that name, and what is hidden there stays out
	project := filepath.Join(home(t), "thesis")
	os.MkdirAll(filepath.Join(project, "notes"), 0o755)
	os.MkdirAll(filepath.Join(project, ".git"), 0o755)
	other := filepath.Join(filepath.Dir(project), "Thesis")
	if _, err := os.Stat(other); err != nil {
		t.Log("this disk tells Thesis from thesis: nothing more to try")
		return
	}
	if got, err := Keep(project, filepath.Join(other, "notes")); got != "notes" || err != nil {
		t.Errorf("by other capitals: %q %v", got, err)
	}
	if _, err := Keep(project, filepath.Join(other, ".git")); err == nil {
		t.Error("by other capitals, a hidden folder of the project passed")
	}
}

// Before each start of the search: a folder in the project is made when
// asked, and a link on its way is refused, as is a file; a folder outside
// must be there, and no link.
func TestReal(t *testing.T) {
	h := home(t)
	project := filepath.Join(h, "thesis")
	secrets := filepath.Join(h, "secrets")
	for _, d := range []string{project, secrets, filepath.Join(h, "papers")} {
		os.MkdirAll(d, 0o755)
	}
	in := func(kept string) Folder { return Folders(project, []string{kept})[0] }

	if err := Real(project, in("documents"), false); !errors.Is(err, ErrGone) {
		t.Errorf("a folder that is not there, without make: %v", err)
	}
	if err := Real(project, in("papers/2026"), true); err != nil {
		t.Fatalf("make: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(project, "papers", "2026")); err != nil || !fi.IsDir() {
		t.Fatalf("it made no folder: %v", err)
	}
	if err := Real(project, in("papers/2026"), false); err != nil {
		t.Errorf("a folder that is there: %v", err)
	}

	// what an agent could do in its project: a link in the folder's place,
	// or on its way
	os.Symlink(secrets, filepath.Join(project, "documents"))
	if err := Real(project, in("documents"), true); !errors.Is(err, folder.ErrLink) {
		t.Errorf("a link in its place: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(project, "documents")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("kingo-pod touched the link: %v", err)
	}
	os.Symlink(secrets, filepath.Join(project, "way"))
	if err := Real(project, in("way/in"), true); !errors.Is(err, folder.ErrLink) {
		t.Errorf("a link on its way: %v", err)
	}
	if _, err := os.Stat(filepath.Join(secrets, "in")); err == nil {
		t.Error("kingo-pod made a folder behind the link")
	}
	os.WriteFile(filepath.Join(project, "notes"), []byte("x"), 0o644)
	if err := Real(project, in("notes"), true); err == nil || !strings.Contains(err.Error(), "a file, not a folder") {
		t.Errorf("a file: %v", err)
	}

	out := func(dir string) Folder { return Folders(project, []string{dir})[0] }
	if err := Real(project, out(filepath.Join(h, "papers")), false); err != nil {
		t.Errorf("a folder outside: %v", err)
	}
	if err := Real(project, out(filepath.Join(h, "gone")), true); !errors.Is(err, ErrGone) {
		t.Errorf("one that is gone: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h, "gone")); err == nil {
		t.Error("kingo-pod made a folder outside the project")
	}
	os.Symlink(secrets, filepath.Join(h, "linked"))
	if err := Real(project, out(filepath.Join(h, "linked")), false); !errors.Is(err, folder.ErrLink) {
		t.Errorf("a link outside: %v", err)
	}
	os.MkdirAll(filepath.Join(h, "a:b"), 0o755)
	if err := Real(project, out(filepath.Join(h, "a:b")), false); err == nil || !strings.Contains(err.Error(), "colon") {
		t.Errorf("a colon: %v", err)
	}
	if err := Real(filepath.Join(h, "no-project"), Folders(filepath.Join(h, "no-project"), []string{Default})[0], true); !errors.Is(err, ErrGone) {
		t.Errorf("a project whose folder is gone: %v", err)
	}
}

// The secret is made once and read after that; each project's token is of
// it, and no two are the same.
func TestSecretAndToken(t *testing.T) {
	file := filepath.Join(home(t), "config", "search-secret")
	first, err := Secret(file)
	if err != nil || len(first) != 32 {
		t.Fatalf("made: %d %v", len(first), err)
	}
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("only the student reads it: %v %v", fi.Mode().Perm(), err)
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(file), ".search-secret-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	again, err := Secret(file)
	if err != nil || string(again) != string(first) {
		t.Errorf("a second time: %v", err)
	}
	a, b := Token(first, "abcdefghij", 1), Token(first, "bcdefghijk", 1)
	if a == b || len(a) != 64 || a != Token(again, "abcdefghij", 1) {
		t.Errorf("tokens: %s %s", a, b)
	}
	if other := Token([]byte(strings.Repeat("x", 32)), "abcdefghij", 1); other == a {
		t.Error("another secret gives the same token")
	}
	// off and on again: a new token; and no round reads as another's project
	if Token(first, "abcdefghij", 2) == a || Token(first, "abcdefghij\n1", 0) == a || Token(first, "abcdefghij", 11) == Token(first, "abcdefghij\n1", 1) {
		t.Error("another round gives the same token")
	}
	os.WriteFile(file, []byte("not a secret\n"), 0o600)
	if _, err := Secret(file); err == nil || !strings.Contains(err.Error(), "Move the file away") {
		t.Errorf("a file that is none: %v", err)
	}
}

// The list the search reads: the SHA-256 of each token, never the token,
// with the folders it opens by their names.
func TestWriteAccess(t *testing.T) {
	dir := filepath.Join(home(t), "state", "search", "access")
	thesis := Folders("/home/a/thesis", []string{"documents", "/home/a/OneDrive/Chair"})
	if err := WriteAccess(dir, []Row{{Token: "token-of-thesis", Folders: thesis}, {Token: "token-of-admin"}}, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "access.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Tokens map[string]map[string]string `json:"tokens"`
	}
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("token-of-thesis"))
	opens := got.Tokens[hex.EncodeToString(sum[:])]
	if len(got.Tokens) != 2 || len(opens) != 2 || opens["documents"] != thesis[0].ID || opens["Chair"] != thesis[1].ID || strings.Contains(string(data), "token-of-") {
		t.Errorf("access.json: %s", data)
	}
	// the same list again: the file stays the one it is, so the search
	// does not read it again
	before, _ := os.Stat(filepath.Join(dir, "access.json"))
	if err := WriteAccess(dir, []Row{{Token: "token-of-thesis", Folders: thesis}, {Token: "token-of-admin"}}, nil); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.Stat(filepath.Join(dir, "access.json")); !os.SameFile(before, after) {
		t.Error("the same list was written again")
	}
	// folders that nobody searches now: the search keeps what it noted of
	// them, and no token opens them
	if err := WriteAccess(dir, []Row{{Token: "token-of-thesis", Folders: thesis[:1]}, {Folders: thesis}}, nil); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, "access.json"))
	got.Tokens = nil
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if kept := got.Tokens["kept"]; len(got.Tokens) != 2 || len(kept) != len(thesis) || kept[thesis[1].ID] != thesis[1].ID {
		t.Errorf("with folders kept: %s", data)
	}
	if ids := Listed(dir); len(ids) != 1+len(thesis) || !slices.ContainsFunc(ids, func(f Folder) bool { return f.ID == thesis[1].ID }) {
		t.Errorf("the folders listed: %+v", ids)
	}
	// other computers: these at an address, all there, or none; with the
	// search key of a person, not with a project's token. The search reads
	// no list with null for the keys (access.py).
	sum = sha256.Sum256([]byte("token-of-kim"))
	kim := hex.EncodeToString(sum[:])
	for want, c := range map[string]struct {
		others *Outside
		people []Row
	}{
		`"outside":{"address":"search.example.org","from":["192.0.2.0/24","2001:db8::/32"],"keys":["` + kim + `"]}`: {&Outside{"search.example.org", []string{"192.0.2.0/24", "2001:db8::/32"}}, []Row{{Token: "token-of-kim", Folders: thesis}, {Folders: thesis}}},
		`"outside":{"address":"search.example.org","keys":[]}`:                                                      {&Outside{"search.example.org", []string{}}, nil},
		"": {nil, []Row{{Token: "token-of-kim", Folders: thesis}}},
	} {
		others := c.others
		if err := WriteAccess(dir, append([]Row{{Project: "abcdefghij", Token: "token-of-thesis", Folders: thesis}}, c.people...), others); err != nil {
			t.Fatal(err)
		}
		data, _ = os.ReadFile(filepath.Join(dir, "access.json"))
		if all := strings.Join(strings.Fields(string(data)), ""); !strings.HasSuffix(all, cmp.Or(want, "}")+"}") || strings.Contains(all, "outside") != (want != "") {
			t.Errorf("for %+v: %s", others, data)
		}
	}
	// nobody: the search then deletes every index
	if err := WriteAccess(dir, nil, nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "access.json")); !strings.Contains(string(data), `"tokens": {}`) {
		t.Errorf("for nobody: %s", data)
	}
	// shut: the list is away, the folder stays for the container to mount
	if !IsOpen(dir) {
		t.Error("the list is there, and IsOpen says no")
	}
	for range 2 {
		if err := Shut(dir); err != nil {
			t.Fatal(err)
		}
	}
	if fi, err := os.Stat(dir); IsOpen(dir) || err != nil || !fi.IsDir() {
		t.Errorf("after Shut: open %v, the folder: %v", IsOpen(dir), err)
	}
	fresh := filepath.Join(home(t), "never", "access")
	if err := Shut(fresh); err != nil || IsOpen(fresh) {
		t.Errorf("Shut where there was no folder: %v", err)
	}
	if fi, err := os.Stat(fresh); err != nil || !fi.IsDir() {
		t.Errorf("Shut did not make the folder: %v", err)
	}
}
