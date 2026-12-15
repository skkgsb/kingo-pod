//go:build apps

package apps_test

import (
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
)

// Two images an earlier kingo-pod pinned (rc.19's Mail, before the move to
// skkgsb), small and public: kp up deletes the one without a name once
// the apps run, and keeps the other, which someone named in kingo-pod's
// own repository, so only its tag keeps it (rule 2), as Kingo 1.x names
// pgvector's. The course's own images stay (part U). Should
// ghcr.io/frankhuettner's packages go one day, take two other pins of
// formerImages.
const (
	oldMail   = "ghcr.io/frankhuettner/kingo-pod-mail@sha256:4df65c2dd8c769f21ce4da40a31de8af38b04211186b22f976986cf9fd9ecc79"
	namedMail = "ghcr.io/frankhuettner/kingo-pod-mail@sha256:a0b1c2869a105cd8112ed3dd902b844a1bf2a4da59bf1b4a0800e2af0a38a35e"
)

func TestOldImagesGoInPodman(t *testing.T) {
	w := newWorld(t)
	for _, ref := range []string{oldMail, namedMail} {
		w.podmanOut(t, "pull", "-q", ref)
	}
	named := "ghcr.io/frankhuettner/kingo-pod-mail:someone-else"
	w.podmanOut(t, "tag", namedMail, named)
	// what kingo-pod reads of them: their names, by digest and by tag
	t.Logf("podman images --format json:\n%s", w.podmanOut(t, "images", "--format", "json"))
	dir := w.course("images-2027", "qdrant")
	_, errOut := w.up(t, dir)
	if !strings.Contains(errOut, "✓ kingo-pod deleted 1 image of the apps that nothing needs any more.") {
		t.Errorf("up did not say what it deleted:\n%s", errOut)
	}
	t.Logf("the images:\n%s", w.podmanOut(t, "images", "--digests", "--format", "{{.Repository}}:{{.Tag}} {{.Digest}} {{.Size}}"))
	if _, err := w.podman("", "image", "exists", oldMail); err == nil {
		t.Error("the old image without a name is still here")
	}
	for _, ref := range []string{namedMail, named} {
		if out, err := w.podman("", "image", "exists", ref); err != nil {
			t.Errorf("%s is gone: %v %s", ref, err, out)
		}
	}
	for _, app := range []string{"postgres", "qdrant"} {
		img, err := apps.Course{From: "2.0.0"}.Image(app)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := w.podman("", "image", "exists", img.Ref()); err != nil {
			t.Errorf("the course's %s is gone: %v %s", app, err, out)
		}
	}
}
