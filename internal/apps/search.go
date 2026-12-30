package apps

import (
	"context"
	"encoding/json"
	"fmt"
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
// (/folders/<ID>) and of its index, of small letters and digits.
type SearchFolder struct{ Dir, ID string }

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
// (sideUp), with kp's list in the folder access and with folders, in the
// caller's order. Podman cannot mount a folder into a container that
// runs: with other folders than before, the container is made anew, and
// the indexes stay in its volume. A folder that left the list counts
// before that, within seconds, by the list.
func (m *Manager) SearchUp(ctx context.Context, access string, folders []SearchFolder) error {
	return m.sideUp(ctx, searchSide, searchRun(access, folders), nil)
}

// SearchStop stops the document search's container, when it runs: at kp
// down, beside StopAll.
func (m *Manager) SearchStop(ctx context.Context) error { return m.sideStop(ctx, searchSide) }

// SearchRemove deletes the document search's container and its network,
// at kp uninstall, and with data the volume with its indexes too, which
// hold the text of the documents: as the apps' data, it stays for a
// kingo-pod that comes again, unless the student deletes kingo-pod's data.
// Its image goes with RemoveImages.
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
