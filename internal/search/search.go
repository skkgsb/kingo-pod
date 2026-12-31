// Package search is kingo-pod's side of the document search for the agents
// (plan 3, part B; Frank, 30 Dec 2026): the folders a project's agents
// search, the name and the ID of each, a project's token, and the list
// that says which token opens which folder. The search itself runs in a
// container of its own, one for the whole laptop (apps.SearchUp), which
// only reads that list: kingo-pod writes it outside of every project, so
// that no agent opens a folder for itself.
package search

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/folder"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
)

// Default is the folder in a project that its search begins with.
const Default = "documents"

// Server is the name of the search's MCP server for the agents, as the
// server in the image names itself; its tools are search and read, and
// both only read.
const Server = "documents"

// TokenVar holds the project's token in the agent's environment: the
// agents' settings name the variable, never the token.
const TokenVar = "KINGO_DOCUMENTS_TOKEN"

// Folder is a folder whose documents a project's agents search.
type Folder struct {
	// Kept is the folder as the project's list has it: its path from the
	// project ("documents") for one in the project, its full path, links
	// resolved, for one outside.
	Kept string
	Dir  string // on the laptop
	Name string // what the agent calls it
	// ID names its index, and the folder in the container: of its place on
	// the laptop, so that two projects with the same folder share one
	// index and the documents are read once.
	ID string
}

// Inside reports whether f lies in its project.
func (f Folder) Inside() bool { return !filepath.IsAbs(f.Kept) }

// Folders are the folders of the list kept of a project in dir; without
// a list, Default in the project. A folder in the project is called by its
// path from there, one outside by its last name; a name that is taken
// gets a number.
func Folders(dir string, kept []string) []Folder {
	if len(kept) == 0 {
		kept = []string{Default}
	}
	var out []Folder
	for _, k := range kept {
		f := Folder{Kept: k, Dir: k, Name: filepath.Base(k)}
		if f.Inside() {
			f.Dir, f.Name = filepath.Join(dir, k), filepath.ToSlash(k)
		}
		for n, name := 2, f.Name; slices.ContainsFunc(out, func(o Folder) bool { return o.Name == f.Name }); n++ {
			f.Name = fmt.Sprintf("%s (%d)", name, n)
		}
		f.ID = ID(f.Dir)
		out = append(out, f)
	}
	return out
}

// ID is the ID of the folder at dir, of small letters and digits, as the
// search wants it.
func ID(dir string) string {
	sum := sha256.Sum256([]byte(dir))
	return hex.EncodeToString(sum[:])[:20]
}

// Keep is the folder dir, a full path with links resolved, as the list of
// a project in project keeps it: by its path from the project when it
// lies there (folder.Inside: also when its path is written with other
// capitals than the project's). The project itself is no folder for the
// search, and nothing hidden in it is: its agents' logins, git's files and
// kingo-pod's own lie there.
func Keep(project, dir string) (string, error) {
	rel, in := folder.Inside(dir, project)
	if !in {
		return dir, nil
	}
	if rel == "" {
		return "", errors.New("it is the project's own folder. Choose a folder in it, such as " + Default)
	}
	for part := range strings.SplitSeq(filepath.ToSlash(rel), "/") {
		if strings.HasPrefix(part, ".") {
			return "", errors.New("it is hidden, or lies in a hidden folder of the project")
		}
	}
	return rel, nil
}

// ErrLink is the error of Real for a folder that is a link, or lies behind
// one.
var ErrLink = errors.New("it is a link, or lies behind one, and kingo-pod follows no link here: an agent could have put it there to reach another folder. Give the folder it leads to instead")

// LinkIn walks the full path as the system opens it, one step at a time
// (folder.Full gives the path that kingo-pod's rules open). link is the
// first link on the way that lies in one of projects, the folders of the
// projects, where agents write: an agent may have put it there for the
// student to add. Without one, end is the folder the path leads to, with
// no link left in its path: a link outside the projects is followed (a
// cloud folder in the home folder is often one), one step of its own path
// at a time, since it may lead to a link in a project; ".." is taken from
// where the way is by then. Both are "" when a step is missing.
func LinkIn(path string, projects []string) (link, end string) {
	at, rest := string(filepath.Separator), steps(path)
	for links := 0; len(rest) > 0; {
		name := rest[0]
		rest = rest[1:]
		if name == ".." {
			at = filepath.Dir(at)
			continue
		}
		next := filepath.Join(at, name)
		fi, err := os.Lstat(next)
		if err != nil {
			return "", "" // not there: the caller's own look says so
		}
		if fi.Mode()&fs.ModeSymlink == 0 {
			at = next
			continue
		}
		// at has no link in its path, so it is a project's folder or not
		if slices.ContainsFunc(projects, func(p string) bool { _, in := folder.Inside(at, p); return in }) {
			return next, ""
		}
		target, err := os.Readlink(next)
		if links++; err != nil || links > 40 { // as the system: a link that leads to itself
			return "", ""
		}
		if filepath.IsAbs(target) {
			at = string(filepath.Separator)
		}
		rest = append(steps(target), rest...)
	}
	return "", at
}

// steps are the steps of a path, without the empty ones and ".".
func steps(path string) []string {
	return slices.DeleteFunc(strings.Split(filepath.ToSlash(path), "/"), func(s string) bool { return s == "" || s == "." })
}

// ErrGone is the error of Real for a folder that is not there.
var ErrGone = errors.New("it is gone")

// Real makes sure, before each start of the search, that f is still the
// folder kingo-pod was given, because Podman follows a link when it mounts
// a folder, at every start of the container. No step of the path of a
// folder in the project may be a link: the project's agents write there.
// With make, such a folder is made when it is missing. A folder outside
// must be there, with no link on its path. A colon in the path is
// refused, as Podman's -v would cut the path there.
func Real(project string, f Folder, make bool) error {
	if strings.Contains(f.Dir, ":") {
		return errors.New("its path has a colon, which Podman cannot mount")
	}
	if !f.Inside() {
		real, err := filepath.EvalSymlinks(f.Dir)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return ErrGone
		case err != nil:
			return err
		case real != f.Dir:
			return ErrLink
		}
		return isDir(os.Stat(f.Dir))
	}
	root, err := os.OpenRoot(project)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrGone
	}
	if err != nil {
		return err
	}
	defer root.Close()
	parts := strings.Split(filepath.ToSlash(filepath.Clean(f.Kept)), "/")
	for i := range parts {
		fi, err := root.Lstat(path.Join(parts[:i+1]...))
		switch {
		case errors.Is(err, fs.ErrNotExist) && make:
			return root.MkdirAll(f.Kept, 0o755)
		case errors.Is(err, fs.ErrNotExist):
			return ErrGone
		case err != nil:
			return err
		case fi.Mode()&fs.ModeSymlink != 0:
			return ErrLink
		}
		if err := isDir(fi, nil); err != nil {
			return err
		}
	}
	return nil
}

func isDir(fi fs.FileInfo, err error) error {
	switch {
	case err != nil:
		return err
	case !fi.IsDir():
		return errors.New("it is a file, not a folder")
	}
	return nil
}

// Secret is the secret at file, which the projects' tokens are made of;
// the first call makes it. Two kingo-pods that make it at once agree on
// one: the file comes into place whole, and is never replaced
// (fsx.WriteNew).
func Secret(file string) ([]byte, error) {
	for range 2 {
		data, err := os.ReadFile(file)
		if err == nil {
			if secret, err := hex.DecodeString(strings.TrimSpace(string(data))); err == nil && len(secret) >= 32 {
				return secret, nil
			}
			return nil, fmt.Errorf("%s does not hold kingo-pod's secret for the document search. Move the file away: kingo-pod makes a new one", file)
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		secret := make([]byte, 32)
		rand.Read(secret) // never fails (crypto/rand)
		// another kingo-pod may have been first: the next round reads its secret
		if err := fsx.WriteNew(file, []byte(hex.EncodeToString(secret)+"\n"), 0o600, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	return nil, fmt.Errorf("kingo-pod could not make %s", file)
}

// Token is the token of the project id: made of the secret, so that
// kingo-pod keeps one secret and no list of tokens, and no project's
// token tells another's. round counts how often the student turned the
// project's search on: off and on again gives a new token, and the old
// one opens nothing any more, should it have got out.
func Token(secret []byte, id string, round int) string {
	mac := hmac.New(sha256.New, secret)
	fmt.Fprintf(mac, "kingo-pod document search\n%s\n%d", id, round)
	return hex.EncodeToString(mac.Sum(nil))
}

// PersonToken is the token of a person the search is shared with (package
// share), by the person's ID: of the same secret as the projects' tokens,
// and never one of theirs.
func PersonToken(secret []byte, id string) string {
	mac := hmac.New(sha256.New, secret)
	fmt.Fprintf(mac, "kingo-pod document search, shared\n%s", id)
	return hex.EncodeToString(mac.Sum(nil))
}

// accessFile is the list of who may search what, in the folder that the
// search's container reads.
const accessFile = "access.json"

// IsOpen reports whether the list of who may search what is in the folder
// dir. A search that starts without it answers nobody and reads nothing
// (search/access.py in the image), and so kingo-pod writes it only once
// it has looked at the folders the search's container got
// (apps.SearchUp): until then a change to a project leaves it away.
func IsOpen(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, accessFile))
	return err == nil
}

// Shut takes the list away, before the search's container starts, and
// makes the folder dir, which the container mounts.
func Shut(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, accessFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// WriteAccess writes the list of who may search what into the folder dir,
// as access.json: for each token the folders it opens, by their names for
// the agent. The file holds each token's SHA-256, not the token: the
// container that reads it learns no token from it. A new file takes the
// place of the old one at once, and the search reads it again within
// seconds; an index whose folder no token opens any more, it deletes. A
// list that says the same as the file is not written again.
func WriteAccess(dir string, byToken map[string][]Folder) error {
	tokens := map[string]map[string]string{}
	for token, folders := range byToken {
		sum := sha256.Sum256([]byte(token))
		opens := map[string]string{}
		for _, f := range folders {
			opens[f.Name] = f.ID
		}
		tokens[hex.EncodeToString(sum[:])] = opens
	}
	data, err := json.MarshalIndent(map[string]any{"tokens": tokens}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	file := filepath.Join(dir, accessFile)
	if old, err := os.ReadFile(file); err == nil && bytes.Equal(old, data) {
		return nil
	}
	// 0755 and 0644: whoever the container's user is on the laptop must
	// read it, and it holds no token
	return fsx.WriteFile(file, data, 0o644, 0o755)
}
