package apps

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// Old images (part U; Frank, 15 Dec 2026: "alte Images aufräumen",
// "Automatisch"). kingo-pod pulls every image by its digest and never gave
// one a name, so without this an image stayed on the laptop for good: each
// release candidate's set 2.0.0, a course's older set after it moved on,
// all of them after kp uninstall. An image goes only when all four rules
// hold:
//
//  1. kingo-pod pinned exactly this digest: in a set of apps.toml, as
//     LibreOffice's image, or earlier (formerImages), and every name the
//     image has is in that repository. An image someone else pulled, also
//     the same one by another name, is not kingo-pod's to delete.
//  2. It has no tag. A tag means someone else pulled the same image by
//     name: Kingo 1.x pulls pgvector/pgvector:pg16-trixie, which can be
//     kingo-pod's PostgreSQL.
//  3. No course on this laptop needs it (Manager.Needed): every version
//     kingo-pod keeps of each course, its preview too. When kingo-pod
//     cannot tell, nothing goes.
//  4. No container holds it, also no stopped one: kingo-pod runs
//     podman rmi without -f, so the apps of another course and Kingo 1.x's
//     containers keep theirs.
//
// The apps' data is in volumes, which this never touches; an image that a
// course needs again is downloaded again.

// formerImages are the images an earlier kingo-pod pinned and this one no
// longer does: until v2.0.0, a release candidate could change the set
// 2.0.0 (apps.toml) and LibreOffice's image (office.go). A pin that goes
// moves here, which TestFormerImagesKept checks against the last release.
var formerImages = []string{
	"docker.io/gotenberg/gotenberg@sha256:7b425f6948d86f49c521e486e7777de836e8975b4a195fda6158a9d0c69098ae",                            // 9.13.1-libreoffice
	"docker.io/langflowai/langflow@sha256:4cfba8c49c4dba081964f9096bc8b9169f99f7c720000a9563a2fd1296a35e9f",                            // 1.13.2
	"ghcr.io/frankhuettner/kingo-pod-jupyter-ml@sha256:2340c060e898c0835b6274afd4d0cffc61b449ec4993d6c26604d2ea186ca692",               // 2026-12-06-tf2.22.0-kingo3
	"ghcr.io/frankhuettner/kingo-pod-jupyter-ml@sha256:2df970d470dea4ef7b21d7f9d1a9817164572a24b31f34cd19762608495e129b",               // 2026-12-05-tf2.22.0-kingo2
	"ghcr.io/frankhuettner/kingo-pod-jupyter-ml@sha256:53e9a1765ddc56b317d2d38c779581c4225e6e9cc94a905a7ade95978d709bfe",               // 2026-12-06-tf2.22.0-kingo5
	"ghcr.io/frankhuettner/kingo-pod-jupyter-ml@sha256:7c024d63dd9c171a8a1fa5b8ad9070e2b9ecd7ec23529f44ca0d1909315d9c7d",               // 2026-12-06-tf2.22.0-kingo4
	"ghcr.io/frankhuettner/kingo-pod-jupyter@sha256:4b3631f2d2bd576a3e14aff48a4a51f12b185e545703bbdcc8a22260ff786e75",                  // 2026-12-06-kingo4
	"ghcr.io/frankhuettner/kingo-pod-jupyter@sha256:5f160550be31e952a0b9e7d3dfbf22a902eadb5d27a90ee44f20e32cbf1f5906",                  // 2026-12-06-kingo3
	"ghcr.io/frankhuettner/kingo-pod-jupyter@sha256:67c605603dfbd0e398065fc3fbc04161e92226a56894f36d2be2ea362114a150",                  // 2026-12-03-kingo1
	"ghcr.io/frankhuettner/kingo-pod-jupyter@sha256:8b89a41b42dc80167a703ab05e509915ebd9120e26b0c179850ddf06570dcee4",                  // 2026-12-05-kingo2
	"ghcr.io/frankhuettner/kingo-pod-jupyter@sha256:d5dd70c2513eff560e4d9fb9e44fe4294ed864a5c83ba38c14baf749cb01777e",                  // 2026-12-06-kingo5
	"ghcr.io/frankhuettner/kingo-pod-langflow@sha256:3e495037f46ec6a219cfbe0768e035b05aeebd50f47ccb8ac7b59a8dea9d2a37",                 // 1.13.2-kingo1
	"ghcr.io/frankhuettner/kingo-pod-langflow@sha256:47db4d4ab35acbdb756bb5ccfe60eb64bbb8a850a417320b2d4c02e716886c07",                 // 1.13.2-kingo1
	"ghcr.io/frankhuettner/kingo-pod-langflow@sha256:66ff7d9d05b233a8f07da4dd2d475539e9c2b2c5e1999fb445d36b7a5e92199b",                 // 1.13.2-kingo2
	"ghcr.io/frankhuettner/kingo-pod-mail@sha256:4df65c2dd8c769f21ce4da40a31de8af38b04211186b22f976986cf9fd9ecc79",                     // 1.0.0
	"ghcr.io/frankhuettner/kingo-pod-mail@sha256:63ed05aab523c52307ef06c8c58ac52cdf24dc49d2a4854442a6c93b00282981",                     // 1.0.0
	"ghcr.io/frankhuettner/kingo-pod-mail@sha256:839b2201fbc88a13d8501e851d96008741452afe677a6508207815ccb974d4b1",                     // 1.0.0
	"ghcr.io/frankhuettner/kingo-pod-mail@sha256:876d4a7771e089f3950492016438befcb13900b5feb029d3109adea2be73014a",                     // 1.0.0
	"ghcr.io/frankhuettner/kingo-pod-mail@sha256:a0b1c2869a105cd8112ed3dd902b844a1bf2a4da59bf1b4a0800e2af0a38a35e",                     // 1.0.0-kingo2
	"ghcr.io/frankhuettner/kingo-pod-mail@sha256:c0ecdb98960211a1106ee63427dd02ae711a8a6a337f389d6ae7dd122b99cd82",                     // 1.0.0
	"ghcr.io/frankhuettner/kingo-pod-n8n-runners@sha256:222886d4ef1d41a8935007127bccd076af3e3e7dbcee32d48f0d4b538392b131",              // 2.47.7-kingo2
	"ghcr.io/frankhuettner/kingo-pod-n8n-runners@sha256:f9b3116e749e2cb87ab54dd62bbd40215818f44b3e3a4148bcffda40ad7b62a5",              // 2.47.7-kingo1
	"ghcr.io/skkgsb/kingo-pod-document-search-docling-qwen@sha256:b8c73c0152e6250a46e311858b4beaaaf32c15ccb6abfc5250ea56453d9fbf5c",    // 1.0.0
	"ghcr.io/skkgsb/kingo-pod-jupyter-python-julia-jump-ipopt@sha256:46d968288f3aeaae8b550ad6479e98a6ea3ee7f8132de46b37f91ee107524bde", // 2026-12-06-kingo5
	"ghcr.io/skkgsb/kingo-pod-jupyter-python-julia-jump-ipopt@sha256:959c7a0d3c53c0453f247c8b005dd55bf0815e2741729fbd6d4fb1467b121716", // 2026-12-08-kingo6
	"ghcr.io/skkgsb/kingo-pod-jupyter-tensorflow-mnist@sha256:170a3bc679716f45941da224c5510ee643c4a3af260bac43b502714b68500c97",        // 2026-12-08-tf2.22.0-kingo6
	"ghcr.io/skkgsb/kingo-pod-jupyter-tensorflow-mnist@sha256:89669f76af38cb0e7b25624b89d2293bba9a2d5baa0ba23af001729831f7b530",        // 2026-12-06-tf2.22.0-kingo5
	"ghcr.io/skkgsb/kingo-pod-jupyter-tensorflow-mnist@sha256:aa140f0237e2b38773d376b5d8f828ecaeaff780f84155e52eafa83b6eabbfc7",        // 2026-12-08-tf2.22.0-kingo6, the last one
	"ghcr.io/skkgsb/kingo-pod-jupyter-uv-project-packages@sha256:e59f57f8462d61d9ae526b8d35936865d14cc8263ff55f0982ee6ade8c43749c",     // 2026-12-30-kingo1, in no release: builds of main had it
	"ghcr.io/skkgsb/kingo-pod-libreoffice-gotenberg-recalc@sha256:5c758b51a34073ca30c29e46dcb2a53335aac9ceb9f41a8155e5cbfa706e2f9a",    // 9.14.0-kingo2
	"ghcr.io/skkgsb/kingo-pod-libreoffice-gotenberg-recalc@sha256:c07eee6aa667d5a5e0e702f0749efaa4dd7bc207dad525fabb52cc9cdd217465",    // 9.14.0-kingo1
	"ghcr.io/skkgsb/kingo-pod-mailbox-postgres-sync@sha256:2ffdb5bea7a4c8656f15510e756b9ec01e422460977aba97b5a1c6406cb4fd99",           // 1.0.0-kingo2
	"ghcr.io/skkgsb/kingo-pod-mailbox-postgres-sync@sha256:f469fa8808a5c448c15e6801591b86f28e5ada9405e089db656d1746f1d4ec3f",           // 1.0.0-kingo3
}

// sideImages are the images of kingo-pod's own containers beside the apps
// (side.go), by the names Pinned gives them: no apps.toml names them, and
// every list of kingo-pod's images takes them from here.
func sideImages() map[string]Image {
	return map[string]Image{"libreoffice": officeImage, "document-search": searchImage, "address": addressImage}
}

// Pinned are the images this kingo-pod downloads for a course on the newest
// set, by their names in apps.toml ("jupyter:project-packages"), and those
// of its own containers beside the apps, as "libreoffice",
// "document-search" and "address". docs/IMAGES-GUIDE.md lists them, and its
// test reads them here.
func Pinned() map[string]Image {
	pinned := maps.Clone(sets[Latest()])
	maps.Copy(pinned, sideImages())
	return pinned
}

// pinnedImages are the references of the images this kingo-pod pins: those
// of its own containers beside the apps and every set's.
func pinnedImages() map[string]bool {
	pinned := map[string]bool{}
	for _, img := range sideImages() {
		pinned[img.Ref()] = true
	}
	for _, set := range sets {
		for _, img := range set {
			pinned[img.Ref()] = true
		}
	}
	return pinned
}

// ownImages are the references of every image this kingo-pod or an
// earlier one pinned (rule 1).
func ownImages() map[string]bool {
	own := pinnedImages()
	for _, ref := range formerImages {
		own[ref] = true
	}
	return own
}

// imageRow is an image as podman images --format json shows it: a tag
// is in Names (RepoTags stays null), beside the names by digest; each
// name by digest is in RepoDigests, by the index's digest and by the
// platform manifest's (CI run 49537539861, Podman 4.9.3).
type imageRow struct {
	ID          string   `json:"Id"`
	RepoDigests []string `json:"RepoDigests"`
	Names       []string `json:"Names"`
	Containers  int      `json:"Containers"`
	Size        uint64   `json:"Size"` // in bytes
}

// images are all images in Podman, in one question for them all.
func (m *Manager) images(ctx context.Context) ([]imageRow, error) {
	out, err := output(ctx, m.Podman, nil, "images", "--format", "json")
	if err != nil {
		return nil, err
	}
	var rows []imageRow
	return rows, json.Unmarshal(out, &rows)
}

// tagged reports whether someone gave the image a name (rule 2): a name
// without a digest.
func (r imageRow) tagged() bool {
	return slices.ContainsFunc(r.Names, func(name string) bool { return !strings.Contains(name, "@") })
}

// mine reports whether kingo-pod pinned the image (rule 1): one of its
// names is a pin of own, and each of its names is in a repository of such
// a pin.
func (r imageRow) mine(own map[string]bool) bool {
	repos := map[string]bool{}
	for _, d := range r.RepoDigests {
		if own[d] {
			repo, _, _ := strings.Cut(d, "@")
			repos[repo] = true
		}
	}
	if len(repos) == 0 {
		return false
	}
	for _, d := range r.RepoDigests {
		if repo, _, _ := strings.Cut(d, "@"); !repos[repo] {
			return false
		}
	}
	return true
}

// pruneImages deletes kingo-pod's images that keep does not name, by the
// four rules, and says how many went, as one line; nothing when none went.
// Not the room: an old version shares most of its layers with the new one.
// Podman's errors leave an image where it is, for the next time.
func (m *Manager) pruneImages(ctx context.Context, keep map[string]bool) {
	rows, err := m.images(ctx)
	if err != nil {
		return
	}
	own, n := ownImages(), 0
	for _, r := range rows {
		if r.Containers > 0 || r.tagged() || !r.mine(own) || slices.ContainsFunc(r.RepoDigests, func(d string) bool { return keep[d] }) {
			continue
		}
		if _, err := output(ctx, m.Podman, nil, "rmi", r.ID); err == nil { // else a container took it since
			n++
		}
	}
	switch {
	case n == 1:
		m.say("✓ kingo-pod deleted 1 image of the apps that nothing needs any more.")
	case n > 1:
		m.say("✓ kingo-pod deleted %d images of the apps that nothing needs any more.", n)
	}
}

// pruneOld deletes the images that nothing on this laptop needs any more:
// all but those of kingo-pod's own containers beside the apps (LibreOffice,
// the document search and its address, which one word turns on) and those
// of the courses Needed names (rule 3), without gone, whose data is
// deleted. Without Needed, or when it cannot tell, nothing goes.
func (m *Manager) pruneOld(ctx context.Context, gone ...string) {
	if m.Needed == nil {
		return
	}
	courses, err := m.Needed()
	if err != nil {
		return
	}
	keep := map[string]bool{}
	for _, img := range sideImages() {
		keep[img.Ref()] = true
	}
	for _, c := range courses {
		if slices.Contains(gone, c.Name) {
			continue
		}
		for _, a := range c.Apps() {
			img, err := c.Image(a.Name)
			if err != nil { // app versions this kingo-pod does not know
				return
			}
			keep[img.Ref()] = true
		}
	}
	m.pruneImages(ctx, keep)
}

// RemoveImages deletes kingo-pod's images at kp uninstall: the old ones,
// and with all every one that no container holds, LibreOffice's and the
// document search's too. It
// says one line when some went. While Podman's machine stands still,
// nothing goes, and it says so.
func (m *Manager) RemoveImages(ctx context.Context, all bool) error {
	release, err := m.Hold()
	if err != nil {
		return err
	}
	defer release()
	switch down, err := m.machineState(ctx); {
	case err != nil:
		return err
	case down == "stopped":
		return ErrMachineStopped
	case down == "none": // no machine, no images
		return nil
	}
	if all {
		m.pruneImages(ctx, nil)
	} else {
		m.pruneOld(ctx)
	}
	return nil
}
