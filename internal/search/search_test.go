package search

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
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
	got := Folders("/home/a/thesis", nil)
	if len(got) != 1 || got[0].Kept != "documents" || got[0].Dir != "/home/a/thesis/documents" || got[0].Name != "documents" || !got[0].Inside() {
		t.Errorf("without a list: %+v", got)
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
	if in, out := Folders("/home/a/thesis", nil)[0], Folders("/home/a/admin", []string{"/home/a/thesis/documents"})[0]; in.ID != out.ID {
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
	if err := Real(project, in("documents"), true); !errors.Is(err, ErrLink) {
		t.Errorf("a link in its place: %v", err)
	}
	if fi, err := os.Lstat(filepath.Join(project, "documents")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("kingo-pod touched the link: %v", err)
	}
	os.Symlink(secrets, filepath.Join(project, "way"))
	if err := Real(project, in("way/in"), true); !errors.Is(err, ErrLink) {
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
	if err := Real(project, out(filepath.Join(h, "linked")), false); !errors.Is(err, ErrLink) {
		t.Errorf("a link outside: %v", err)
	}
	os.MkdirAll(filepath.Join(h, "a:b"), 0o755)
	if err := Real(project, out(filepath.Join(h, "a:b")), false); err == nil || !strings.Contains(err.Error(), "colon") {
		t.Errorf("a colon: %v", err)
	}
	if err := Real(filepath.Join(h, "no-project"), Folders(filepath.Join(h, "no-project"), nil)[0], true); !errors.Is(err, ErrGone) {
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
	if err := WriteAccess(dir, map[string][]Folder{"token-of-thesis": thesis, "token-of-admin": nil}); err != nil {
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
	if err := WriteAccess(dir, map[string][]Folder{"token-of-thesis": thesis, "token-of-admin": nil}); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.Stat(filepath.Join(dir, "access.json")); !os.SameFile(before, after) {
		t.Error("the same list was written again")
	}
	// nobody: the search then deletes every index
	if err := WriteAccess(dir, nil); err != nil {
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

// A link in a project on the way to a folder: an agent may have put it
// there for the student to add. One outside the projects is the
// student's own, as a cloud folder in the home folder is; it is followed
// one step at a time, since it may lead to a link in a project. Without
// a link in a project, the walk ends at the folder with no link left.
func TestLinkIn(t *testing.T) {
	home := home(t)
	project := filepath.Join(home, "projects", "practice")
	second := filepath.Join(home, "projects", "thesis")
	taxes := filepath.Join(home, "Documents", "Taxes")
	for _, dir := range []string{filepath.Join(project, "documents", "sub"), second, taxes, filepath.Join(home, "cloud-real", "papers")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, at string) string {
		t.Helper()
		if err := os.Symlink(target, at); err != nil {
			t.Fatal(err)
		}
		return at
	}
	papers := link(taxes, filepath.Join(project, "papers"))
	all := link(filepath.Join(home, "Documents"), filepath.Join(project, "documents", "all"))
	up := link("../../../Documents", filepath.Join(project, "documents", "up")) // by a path from where it is
	inSecond := link(taxes, filepath.Join(second, "taxes"))
	link(filepath.Join(home, "cloud-real"), filepath.Join(home, "Cloud"))
	link("Cloud", filepath.Join(home, "Cloud2")) // a link to a link, by a path from where it is
	link(project, filepath.Join(home, "p"))      // the project by another way
	link(papers, filepath.Join(home, "shortcut"))
	link("loop", filepath.Join(home, "loop"))
	projects := []string{project, second}
	type ends struct{ link, end string }
	cases := map[string]ends{
		filepath.Join(project, "documents"):        {"", filepath.Join(project, "documents")},
		filepath.Join(project, "documents") + "/":  {"", filepath.Join(project, "documents")},
		filepath.Join(project, "documents", "sub"): {"", filepath.Join(project, "documents", "sub")},
		papers: {papers, ""},
		filepath.Join(project, "documents", "all/Taxes"): {all, ""},
		filepath.Join(up, "Taxes"):                       {up, ""},
		inSecond:                                         {inSecond, ""},
		filepath.Join(home, "Cloud", "papers"):           {"", filepath.Join(home, "cloud-real", "papers")},
		filepath.Join(home, "Cloud2", "papers"):          {"", filepath.Join(home, "cloud-real", "papers")},
		filepath.Join(home, "p", "papers"):               {papers, ""},
		filepath.Join(home, "p") + "/./documents//sub":   {"", filepath.Join(project, "documents", "sub")},
		// a link outside the projects that leads to the link in the project
		filepath.Join(home, "shortcut"): {papers, ""},
		// the system goes to the link first, then up: Documents/Taxes/..
		project + "/papers/../Taxes": {papers, ""},
		// up from a folder that is no link: nothing of the project's
		project + "/documents/sub/../../../../Documents/Taxes": {"", taxes},
		// up from a link outside the projects: from where it leads
		home + "/Cloud/../Documents/Taxes": {"", taxes},
		// a step that is missing: the system opens nothing there, whatever
		// comes after it; kingo-pod's rules take such a path only cleaned
		// (folder.Full), and then it is the link
		project + "/nope/../papers":                    {"", ""},
		filepath.Join(project, "nope", "..", "papers"): {papers, ""},
		filepath.Join(project, "missing"):              {"", ""},
		filepath.Join(home, "loop", "x"):               {"", ""},
		taxes:                                          {"", taxes},
	}
	// a Mac takes Practice for practice: the link is in the project all
	// the same
	if other := filepath.Join(home, "projects", "Practice"); isThere(other) {
		cases[filepath.Join(other, "papers")] = ends{filepath.Join(other, "papers"), ""}
		cases[filepath.Join(other, "documents")] = ends{"", filepath.Join(other, "documents")}
	}
	for dir, want := range cases {
		if link, end := LinkIn(dir, projects); link != want.link || end != want.end {
			t.Errorf("LinkIn(%s) = %q, %q, want %q, %q", dir, link, end, want.link, want.end)
		}
		// where the walk ends is where the system ends, link by link
		if real, err := filepath.EvalSymlinks(dir); want.end != "" && (err != nil || real != want.end) {
			t.Errorf("%s: the system ends at %q (%v), the walk at %q", dir, real, err, want.end)
		}
	}
}

func isThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
