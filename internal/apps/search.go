package apps

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The document search for the agents (plan 3, part B; Frank, 30 Dec 2026:
// "Dokumentensuche Teil B"). One container for the whole laptop, as
// LibreOffice's is (side.go), from kingo-pod's own image
// (images/document-search-docling-qwen): it reads the documents of the
// folders kp mounts into it, keeps an index of each in its volume, and
// answers the agents over MCP. Who may search which folder is kp's list
// (access.json, which the container can only read): each project has a
// token of its own, and a folder that a token does not open is, for its
// agent, one that does not exist.
//
// What keeps it apart: a network with no way out, so that nothing of a
// document leaves the laptop from here; the folders only to read; no
// capability; a file system it can only read, but its volume. Unlike
// LibreOffice's it holds data, the indexes, which are made again from the
// documents: no backup takes them, and kp uninstall deletes them.

// Search is the document search's container as an app: its port inside,
// its health address, what kp adds to the memory of Podman's machine when
// it makes the machine for it (at most 3.0 GB while it reads big
// documents, about 1 GB with nothing to read; 30 Dec 2026), and what its
// image takes on the disk (2.9 GB), with room for the download beside it.
var Search = App{Name: "document-search", Label: "the document search", Port: 8080, Health: "/health", Memory: 3072, Disk: 4600}

// SearchPort is its port on the laptop, only on 127.0.0.1: beside
// LibreOffice's, none of the apps' ports and below those of every course.
const SearchPort = 3301

// SearchContainer is the name of its container, of its network and of the
// volume with its indexes.
const SearchContainer = "kingo-pod-document-search"

// labelSearch marks its container and its network.
const labelSearch = "io.kp.search"

// labelSearchLeft names, on its container, the IDs of the folders it runs
// without, because Podman may not open them.
const labelSearchLeft = "io.kp.search.left"

// labelSearchIs names, on its container, which folder each place held when
// it was made (SearchFolder.Is).
const labelSearchIs = "io.kp.search.is"

// searchImage is Docling with RapidOCR, llama.cpp with Qwen3-Embedding and
// kingo-pod's own server (images/document-search-docling-qwen), by the
// digest of its index: 1.64 GB to download on amd64, 1.56 GB on arm64
// (ghcr.io, 30 Dec 2026).
var searchImage = Image{Repo: "ghcr.io/skkgsb/kingo-pod-document-search-docling-qwen", Tag: "1.0.0",
	Digest: "sha256:b8c73c0152e6250a46e311858b4beaaaf32c15ccb6abfc5250ea56453d9fbf5c"}

// searchWait is how long kp waits for it to answer: it loads its model
// first (the image's own test waits a minute too).
const searchWait = time.Minute

// searchSide is the document search as a side container.
var searchSide = side{app: Search, name: SearchContainer, label: labelSearch, port: SearchPort, image: searchImage,
	download: "the document search for the agents (%s, about 1.6 GB)", wait: searchWait}

// SearchMCP is where the agents reach it, with their project's token.
func SearchMCP() string { return fmt.Sprintf("http://127.0.0.1:%d/mcp", SearchPort) }

// searchLine is the folder m.SearchLine in the containers of the search and
// of its address: the search (search/server.py in the image) listens at a
// socket in it for other computers, and the web server passes their
// requests on there (serve.Address). Not at SearchPort: while the search's
// container is away, as when it is made anew, another program could take
// that port, and the search keys of the others with it.
const searchLine = "/line"

// SearchFolder is a folder with documents: Dir on the laptop, the full
// path with links resolved, and ID, its name in the container
// (/folders/<ID>) and of its index, of small letters and digits. Is is the
// number of the folder that is at that place now: a container that runs
// keeps the folder it was given, also when another took its place since, as
// with a disk that came later or a cloud's program that made its folder
// anew. A folder where an agent can write, in a project or elsewhere, also
// has Root, the outermost folder that agents write and that holds it, and
// Path, its path from there (searchSame).
type SearchFolder struct{ Dir, ID, Root, Path, Is string }

// searchRun is its podman run line up to the image, as the image's own
// test starts it (tests/whole.py): at most 4 GB of memory and no swap
// beside it, so that a huge document does not stall the laptop; no
// capabilities, no new privileges, a file system it can only read (Podman
// puts a folder in memory on /tmp); the volume with the indexes; the
// folder access with kp's list, as a folder, because kp writes a new file
// and renames it; the line (searchLine), also while this computer has no
// address, so that an address does not make the search anew; and each of
// folders, only to read, but those of the IDs left (labelSearchLeft).
func (m *Manager) searchRun(access string, folders []SearchFolder, left []string) []string {
	args := searchSide.runLine("--memory", "4g", "--memory-swap", "4g", "--cap-drop", "all", "--security-opt", "no-new-privileges",
		"--read-only", "--stop-timeout", Search.wait(),
		"-v", SearchContainer+":/data", "-v", access+":/access:ro")
	if m.SearchLine != "" {
		args = append(args, "-v", m.SearchLine+":"+searchLine)
	}
	var is []string
	for _, f := range folders {
		if !slices.Contains(left, f.ID) {
			args = append(args, "-v", f.Dir+":/folders/"+f.ID+":ro")
			if f.Is != "" {
				is = append(is, f.ID+"="+f.Is)
			}
		}
	}
	if len(is) > 0 { // in the run line, so that another folder makes the container anew
		args = append(args, "--label", labelSearchIs+"="+strings.Join(is, ","))
	}
	if len(left) > 0 {
		args = append(args, "--label", labelSearchLeft+"="+strings.Join(left, ","))
	}
	return args
}

// SearchList is kingo-pod's list for the document search, as its keeper
// reads it from the projects: the folders the container mounts, and the
// list of who may search what, which the container reads from the folder
// access.
type SearchList interface {
	// Folders are the folders with documents, as the projects are now;
	// an error when no project searches any more.
	Folders() ([]SearchFolder, error)
	// Shut takes the list of who may search what away: a search that
	// starts without it answers nobody and reads nothing.
	Shut() error
	// Open writes that list.
	Open() error
	// Left is what to tell the student of the folders with these IDs,
	// which Podman may not open: the search goes on without them.
	Left(ids []string) []string
}

// SearchUp starts the document search's container, making what is missing
// (sideUp's steps), with the folder access and the folders of list: read
// under the lock of the apps, so that two kp that start it at once make
// it one after the other, each with the projects as they are then. Podman
// cannot mount a folder into a container that runs: with other folders
// than before, the container is made anew, and the indexes stay in its
// volume. A folder that left the list counts before that, within seconds,
// by the list of who may search what.
//
// A container answers nobody before kp has seen that it holds the right
// folders (searchSame): before one starts, the list of who may search
// what goes (Shut), and it comes back only after that look (Open). So a
// kp that ends in between, by Ctrl-C or a closed terminal, leaves a
// search that is shut, and the next start looks again. The list goes
// only once no container runs (sideClear): a search that runs keeps the
// list it read, so with the list away, a project that turned its search
// off meanwhile would stay in it. A container that does not pass is
// removed, with what it noted under that folder's ID. The look is taken
// at every start, also at a container that runs: one whose folder was
// replaced since is made anew once.
//
// The folder access says that the search is here, or comes: it is there
// before SearchUp reads the list and downloads anything. So a kp that takes
// the last one off the list meanwhile sees it, waits for this start, and
// ends the search then. When the first start fails before there is a
// container, the folder goes again.
func (m *Manager) SearchUp(ctx context.Context, access string, list SearchList) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	_, never := os.Stat(access)
	if err := os.MkdirAll(access, 0o755); err != nil {
		return err
	}
	shut := func() error {
		never = nil
		return list.Shut()
	}
	defer func() {
		if never != nil {
			os.Remove(access) // one that is not empty stays
		}
	}()
	var told []string
	for try := 0; ; try++ {
		folders, err := list.Folders()
		if err != nil {
			return err
		}
		is, left, err := m.searchStart(ctx, access, folders, shut)
		if len(left) > 0 && !slices.Equal(left, told) {
			told = left
			for _, line := range list.Left(left) {
				m.say("%s", line)
			}
		}
		if err != nil {
			return err
		}
		err = m.searchSame(ctx, slices.DeleteFunc(slices.Clone(folders), func(f SearchFolder) bool { return slices.Contains(left, f.ID) }))
		if err == nil {
			if err := list.Open(); err != nil {
				return err
			}
			return m.sideWait(ctx, searchSide)
		}
		// it must go, also when the student pressed Ctrl-C meanwhile
		gone := context.WithoutCancel(ctx)
		if _, rerr := output(gone, m.Podman, nil, "rm", "-f", "-t", "0", SearchContainer); rerr != nil {
			return fmt.Errorf("%w. kingo-pod could not remove the container either (%v). Remove it with: podman rm -f %s", err, rerr, SearchContainer)
		}
		var other *otherFolder
		if !errors.As(err, &other) {
			return fmt.Errorf("%w. kingo-pod removed the container", err)
		}
		m.searchForget(gone, other.ids)
		if !is.runs || try > 0 {
			return fmt.Errorf("%w. kingo-pod removed the container. Start the agent again", err)
		}
	}
}

// searchStart makes the search's container run with folders, after shut.
// Podman makes no container at all when it may not open one of them: on a
// Mac, macOS keeps the folders of OneDrive and iCloud Drive closed to it
// (tried 31 Dec 2026). The one container is for every project, so it
// starts without such a folder; left has their IDs, in the order of
// folders. A container that runs without some keeps doing so; a new
// start, as after kp down, tries them again.
func (m *Manager) searchStart(ctx context.Context, access string, folders []SearchFolder, shut func() error) (is sideIs, left []string, err error) {
	if is, left, err = m.searchLook(ctx, access, folders); err != nil || is.runs {
		return is, left, err
	}
	for {
		if err := m.sideClear(ctx, searchSide, is); err != nil {
			return is, left, err
		}
		if err := shut(); err != nil {
			return is, left, err
		}
		if m.SearchLine != "" {
			if err := os.MkdirAll(m.SearchLine, 0o700); err != nil {
				return is, left, err
			}
		}
		failed := m.sideStart(ctx, searchSide, is)
		if failed == nil {
			return is, left, nil
		}
		id := notOpened(failed, folders, left)
		if id == "" {
			return is, left, failed
		}
		before := left
		left = nil
		for _, f := range folders {
			if f.ID == id || slices.Contains(before, f.ID) {
				left = append(left, f.ID)
			}
		}
		if len(left) == len(folders) {
			return is, left, failed
		}
		if is, err = m.sideLook(ctx, searchSide, m.searchRun(access, folders, left), nil); err != nil {
			return is, left, err
		}
	}
}

// searchLook says how the search's container stands against folders. One
// that runs without some of them, as Podman may not open those, runs as
// it should: left has their IDs.
func (m *Manager) searchLook(ctx context.Context, access string, folders []SearchFolder) (is sideIs, left []string, err error) {
	is, err = m.sideLook(ctx, searchSide, m.searchRun(access, folders, nil), nil)
	if err != nil || is.runs || is.now == nil || is.now.State != "running" || is.now.Labels[labelSearchLeft] == "" {
		return is, nil, err
	}
	left = strings.Split(is.now.Labels[labelSearchLeft], ",")
	if without, err := m.sideLook(ctx, searchSide, m.searchRun(access, folders, left), nil); err != nil || without.runs {
		return without, left, err
	}
	return is, nil, nil
}

// SearchRuns reports whether the search's container runs as SearchUp
// would start it now, with the folders of list: one question to Podman,
// for kp search serve keep, which asks it each minute.
func (m *Manager) SearchRuns(ctx context.Context, access string, list SearchList) (bool, error) {
	folders, err := list.Folders()
	if err != nil {
		return false, err
	}
	is, _, err := m.searchLook(ctx, access, folders)
	return is.runs, err
}

// notOpened is the ID of the folder, of folders but those of the IDs
// left, that Podman names in err as the one it cannot open ("statfs
// <folder>: operation not permitted"); "" for another error. Of a folder
// and one in it, it is the one in it.
func notOpened(err error, folders []SearchFolder, left []string) string {
	var said *PodmanError
	if !errors.As(err, &said) {
		return ""
	}
	id, dir := "", ""
	for _, f := range folders {
		if !slices.Contains(left, f.ID) && strings.Contains(said.line, f.Dir) && len(f.Dir) > len(dir) {
			id, dir = f.ID, f.Dir
		}
	}
	return id
}

// otherFolder is the error of searchSame: the search's container holds
// another folder than the one at that place on the laptop.
type otherFolder struct {
	dir string   // the first such folder
	ids []string // of each
}

func (e *otherFolder) Error() string {
	return fmt.Sprintf("the search's container got another folder in the place of %s: the folder changed while the container started, as an agent can do with a link to reach another folder of yours", e.dir)
}

// searchOnce is the podman run line, up to what it mounts, of a container
// of the search's image for one look or one step alone: no network,
// nothing to write but what it mounts, no capability, and gone at its
// end. Python is in the image, and the image is here: it never downloads
// one.
func searchOnce() []string {
	return []string{"run", "--rm", "--pull", "never", "--label", labelSearch + "=1", "--network", "none", "--read-only",
		"--cap-drop", "all", "--security-opt", "no-new-privileges", "--entrypoint", "python"}
}

// forgetScript deletes the indexes named from the search's volume
// (search/worker.py: /data/<ID>.sqlite, with SQLite's files beside it).
const forgetScript = `import glob, os, sys
for id in sys.argv[1:]:
    for f in glob.glob("/data/" + id + ".sqlite*"):
        os.remove(f)
`

// searchForget deletes the indexes of the folders ids from the search's
// volume, once its container is gone: it held another folder under such
// an ID, and may have noted something of it.
func (m *Manager) searchForget(ctx context.Context, ids []string) {
	args := slices.Concat(searchOnce(), []string{"-v", SearchContainer + ":/data", searchImage.Ref(), "-c", forgetScript}, ids)
	if _, err := output(ctx, m.Podman, nil, args...); err != nil {
		m.say("! kingo-pod could not delete what the document search noted under a wrong folder: %v. To delete all it noted: take every folder off the lists of your projects, with kp search, and then add them again", err)
	}
}

// sameScript prints, for each pair of a folder and a path below it, which
// folder is there, as device:inode; "-" where a step of the path is no
// folder, or is a link. It follows no link: each step is opened from the
// one before (Python is in the search's image).
const sameScript = `import os, sys
a = sys.argv[1:]
for root, rel in zip(a[::2], a[1::2]):
    try:
        fd = os.open(root, os.O_PATH | os.O_DIRECTORY | os.O_NOFOLLOW)
        for part in [p for p in rel.split("/") if p not in ("", ".")]:
            nxt = os.open(part, os.O_PATH | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=fd)
            os.close(fd)
            fd = nxt
        s = os.fstat(fd)
        os.close(fd)
        print(f"{s.st_dev}:{s.st_ino}")
    except OSError:
        print("-")
`

// searchSame makes sure that the search's container holds, for each
// folder in a project, the folder that is at that place now. Podman
// follows a link when it mounts a folder, some time after kp looked at
// the path (search.Real in package search): an agent that runs in the
// project meanwhile could put a link to another folder of the student's
// there for that moment, and its token would open that folder (tried on a
// Mac, 31 Dec 2026). So kp asks the container which folder it has, and a
// second container, for this look alone, which folder lies at the path
// from the project's folder, with no link followed; an agent cannot
// replace the project's folder itself. Both see the folders through the
// same kernel, on a Mac that of Podman's machine, where a folder's number
// is another than on the Mac itself. The second container has no network,
// can write nothing and ends at once (searchOnce). It also says the
// number of each project's folder: a machine that gave every folder the
// same number would pass any folder, and does not pass here.
func (m *Manager) searchSame(ctx context.Context, folders []SearchFolder) error {
	var roots []string
	has := []string{"exec", SearchContainer, "python", "-c", sameScript}
	var pairs, tops []string
	var asked []SearchFolder
	for _, f := range folders {
		if f.Root == "" {
			continue
		}
		if !slices.Contains(roots, f.Root) {
			roots = append(roots, f.Root)
			tops = append(tops, fmt.Sprintf("/projects/%d", len(roots)-1), ".")
		}
		asked = append(asked, f)
		has = append(has, "/folders/"+f.ID, ".")
		pairs = append(pairs, fmt.Sprintf("/projects/%d", slices.Index(roots, f.Root)), filepath.ToSlash(f.Path))
	}
	if len(asked) == 0 {
		return nil
	}
	should := searchOnce()
	for i, root := range roots {
		should = append(should, "-v", fmt.Sprintf("%s:/projects/%d:ro", root, i))
	}
	should = slices.Concat(should, []string{searchImage.Ref(), "-c", sameScript}, pairs, tops)
	type answer struct {
		lines []string
		err   error
	}
	ask := func(args []string) answer {
		out, err := output(ctx, m.Podman, nil, args...)
		return answer{strings.Fields(string(out)), err}
	}
	got := make(chan answer, 1)
	go func() { got <- ask(has) }()
	want, in := ask(should), <-got
	err := cmp.Or(want.err, in.err)
	if err == nil && (len(want.lines) != len(asked)+len(roots) || len(in.lines) != len(asked)) {
		err = errors.New("the look gave another answer than kingo-pod asked for")
	}
	if err != nil {
		return fmt.Errorf("kingo-pod could not make sure that the search's container holds the right folders: %w", err)
	}
	other := &otherFolder{}
	for i, f := range asked {
		top := want.lines[len(asked)+slices.Index(roots, f.Root)]
		if want.lines[i] == "-" || want.lines[i] == top || want.lines[i] != in.lines[i] {
			other.dir = cmp.Or(other.dir, f.Dir)
			other.ids = append(other.ids, f.ID)
		}
	}
	if len(other.ids) > 0 {
		return other
	}
	return nil
}

// SearchStop stops the document search's container, when it runs: at kp
// down, beside StopAll.
func (m *Manager) SearchStop(ctx context.Context) (bool, error) { return m.sideStop(ctx, searchSide) }

// SearchAnswers reports whether the search answers now.
func (m *Manager) SearchAnswers(ctx context.Context) bool {
	return m.answersAt(ctx, SearchPort, searchSide.app.Health)
}

// SearchRemove deletes the document search's container and its network,
// and with data the volume with its indexes too, which hold the text of
// the documents: once no project searches any more, and at kp uninstall,
// where the volume stays as the apps' data does, for a kingo-pod that
// comes again, unless the student deletes kingo-pod's data. Its image
// goes with RemoveImages. While Podman's machine stands still, the error
// is ErrMachineStopped: all of it is still there.
func (m *Manager) SearchRemove(ctx context.Context, data bool) error {
	return m.sideRemove(ctx, searchSide, data)
}

// SearchIndex is what the index of one folder holds (search/status.py of
// the image).
type SearchIndex struct {
	// Looked: the folder was looked at since the container's start; until
	// then, what is new in it is not known.
	Looked bool `json:"looked"`
	// Later: the container does not have the folder, and gets it at the next
	// start of an agent: it came on kp's list after the container's start,
	// or could not be mounted then.
	Later bool `json:"-"`
	// Closed is what of it could not be opened, {"rules/": why}, with ""
	// for the folder itself.
	Closed map[string]string `json:"closed"`
	// Read and Waiting count documents; Unsupported counts those of a kind
	// it cannot read, by their ending; Errors are documents with a
	// problem, each [name, what], also one that was read in part.
	Read        int            `json:"read"`
	Waiting     int            `json:"waiting"`
	Unsupported map[string]int `json:"unsupported"`
	Errors      [][]string     `json:"errors"`
}

// SearchStatus asks the document search what its indexes hold, by the
// folders' IDs; running is false, and nothing is asked, while its
// container does not run.
func (m *Manager) SearchStatus(ctx context.Context) (indexes map[string]SearchIndex, running bool, err error) {
	k, err := m.sideRunning(ctx, searchSide)
	if err != nil || k == nil {
		return nil, false, err
	}
	out, err := output(ctx, m.Podman, nil, "exec", SearchContainer, "python", "-m", "search.status")
	if err != nil {
		return nil, true, err
	}
	if err := json.Unmarshal(out, &indexes); err != nil {
		return nil, true, fmt.Errorf("the document search's status cannot be read: %w", err)
	}
	if is := k.Labels[labelSearchIs]; is != "" {
		left := strings.Split(k.Labels[labelSearchLeft], ",")
		for id, ix := range indexes {
			ix.Later = !strings.Contains(","+is, ","+id+"=") && !slices.Contains(left, id)
			indexes[id] = ix
		}
	}
	return indexes, true, nil
}
