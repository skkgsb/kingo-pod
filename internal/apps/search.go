package apps

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
var Search = App{Name: "document-search", Label: "The document search", Port: 8080, Health: "/health", Memory: 3072, Disk: 4600}

// SearchPort is its port on the laptop, only on 127.0.0.1: beside
// LibreOffice's, none of the apps' ports and below those of every course.
const SearchPort = 3301

// SearchContainer is the name of its container, of its network and of the
// volume with its indexes.
const SearchContainer = "kingo-pod-document-search"

// labelSearch marks its container and its network.
const labelSearch = "io.kp.search"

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

// SearchFolder is a folder with documents: Dir on the laptop, the full
// path with links resolved, and ID, its name in the container
// (/folders/<ID>) and of its index, of small letters and digits. A folder
// in a project, where an agent can write, has Root, the folder of the
// outermost project that holds it, and Path, its path from there
// (searchSame); one in no project has neither.
type SearchFolder struct{ Dir, ID, Root, Path string }

// searchRun is its podman run line up to the image, as the image's own
// test starts it (tests/whole.py): at most 4 GB of memory and no swap
// beside it, so that a huge document does not stall the laptop; no
// capabilities, no new privileges, a file system it can only read (Podman
// puts a folder in memory on /tmp); the volume with the indexes; the
// folder access with kp's list, as a folder, because kp writes a new file
// and renames it; and each of folders, only to read.
func searchRun(access string, folders []SearchFolder) []string {
	args := searchSide.runLine("--memory", "4g", "--memory-swap", "4g", "--cap-drop", "all", "--security-opt", "no-new-privileges",
		"--read-only", "--stop-timeout", Search.wait(),
		"-v", SearchContainer+":/data", "-v", access+":/access:ro")
	for _, f := range folders {
		args = append(args, "-v", f.Dir+":/folders/"+f.ID+":ro")
	}
	return args
}

// SearchUp starts the document search's container, making what is missing
// (sideUp), with kp's list in the folder access and with the folders that
// folders gives, in its order: asked under the lock of the apps, so that
// the container gets the folders of the projects as they are then, not as
// they were before a download. Podman cannot mount a folder into a
// container that runs: with other folders than before, the container is
// made anew, and the indexes stay in its volume. A folder that left the
// list counts before that, within seconds, by the list.
//
// At every start kp makes sure that the container holds the right folders
// (searchSame). One that does not is removed, with what it noted under
// that folder's ID; when it had been running since an earlier start, the
// folder may just have been replaced since, and the container is made
// anew once.
func (m *Manager) SearchUp(ctx context.Context, access string, folders func() ([]SearchFolder, error)) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	for try := 0; ; try++ {
		var now []SearchFolder
		err := m.sideUp(ctx, searchSide, func() ([]string, []string, error) {
			var err error
			now, err = folders()
			return searchRun(access, now), nil, err
		}, func(ctx context.Context, fresh bool) error { return m.searchSame(ctx, now, fresh) })
		var other *otherFolder
		if !errors.As(err, &other) {
			return err
		}
		m.searchForget(context.WithoutCancel(ctx), other.ids)
		if other.fresh || try > 0 {
			return err
		}
	}
}

// otherFolder is the error of searchSame: the search's container holds
// another folder than the one at that place on the laptop.
type otherFolder struct {
	dir   string   // the first such folder
	ids   []string // of each
	fresh bool     // the container was made or started at this start
}

func (e *otherFolder) Error() string {
	return fmt.Sprintf("the search's container got another folder in the place of %s: the folder changed while the container started, as an agent can do with a link to reach another folder of yours. kingo-pod removed the container. Start the agent again", e.dir)
}

// searchOnce is the podman run line, up to what it mounts, of a container
// of the search's image for one look or one step alone: no network,
// nothing to write but what it mounts, no capability, and gone at its
// end. Python is in the image.
func searchOnce() []string {
	return []string{"run", "--rm", "--label", labelSearch + "=1", "--network", "none", "--read-only",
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
		m.say("! kingo-pod could not delete what the document search noted under a wrong folder: %v. To delete all it noted: kp projects search off in every project, then on again", err)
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
// can write nothing and ends at once (searchOnce).
func (m *Manager) searchSame(ctx context.Context, folders []SearchFolder, fresh bool) error {
	var roots []string
	has := []string{"exec", SearchContainer, "python", "-c", sameScript}
	var pairs []string
	var asked []SearchFolder
	for _, f := range folders {
		if f.Root == "" {
			continue
		}
		if !slices.Contains(roots, f.Root) {
			roots = append(roots, f.Root)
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
	should = slices.Concat(should, []string{searchImage.Ref(), "-c", sameScript}, pairs)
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
	if err := cmp.Or(want.err, in.err); err != nil {
		return fmt.Errorf("kingo-pod could not make sure that the search's container holds the right folders: %w", err)
	}
	other := &otherFolder{fresh: fresh}
	for i, f := range asked {
		if i >= len(want.lines) || i >= len(in.lines) || want.lines[i] == "-" || want.lines[i] != in.lines[i] {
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
func (m *Manager) SearchStop(ctx context.Context) error { return m.sideStop(ctx, searchSide) }

// SearchRemove deletes the document search's container and its network,
// at kp uninstall, and with data the volume with its indexes too, which
// hold the text of the documents: as the apps' data, it stays for a
// kingo-pod that comes again, unless the student deletes kingo-pod's data.
// Its image goes with RemoveImages. With data, while Podman's machine
// stands still, the error is ErrMachineStopped: the indexes are still
// there.
func (m *Manager) SearchRemove(ctx context.Context, data bool) error {
	if data {
		return m.sideRemove(ctx, searchSide, SearchContainer)
	}
	return m.sideRemove(ctx, searchSide)
}

// SearchIndex is what the index of one folder holds (search/status.py of
// the image).
type SearchIndex struct {
	// Looked: the folder was looked at since the container's start; until
	// then, what is new in it is not known.
	Looked bool `json:"looked"`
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
	Pages       int            `json:"pages"`
}

// SearchStatus asks the document search what its indexes hold, by the
// folders' IDs; running is false, and nothing is asked, while its
// container does not run.
func (m *Manager) SearchStatus(ctx context.Context) (indexes map[string]SearchIndex, running bool, err error) {
	if down, err := m.machineState(ctx); err != nil || down != "" {
		return nil, false, err // without the machine nothing runs
	}
	k, err := m.sideRow(ctx, searchSide)
	if err != nil || k == nil || k.State != "running" {
		return nil, false, err
	}
	out, err := output(ctx, m.Podman, nil, "exec", SearchContainer, "python", "-m", "search.status")
	if err != nil {
		return nil, true, err
	}
	if err := json.Unmarshal(out, &indexes); err != nil {
		return nil, true, fmt.Errorf("the document search's status cannot be read: %w", err)
	}
	return indexes, true, nil
}
