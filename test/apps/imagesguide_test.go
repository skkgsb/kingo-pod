//go:build apps

package apps_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
)

// The guide to the images (docs/IMAGES-GUIDE.md, "Check an image on your
// laptop") gives a reader two lines for Podman. With an image that
// kingo-pod pins, pulled as kingo-pod pulls it, they show what the guide
// says: the first the image by the digest of the guide's list, the second
// the commit of kingo-pod that the image was built from.
func TestImagesGuideInPodman(t *testing.T) {
	w := newWorld(t)
	img := apps.Pinned()["mail"] // the smallest that kingo-pod builds
	w.podmanOut(t, "pull", "-q", img.Ref())
	guide, err := os.ReadFile(filepath.Join("..", "..", "docs", "IMAGES-GUIDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	lines := regexp.MustCompile("(?m)^```sh\n(podman images .*)\n```$").FindAllStringSubmatch(string(guide), -1)
	if len(lines) != 2 {
		t.Fatalf("the guide has %d lines with podman images, not the two this test knows", len(lines))
	}
	run := func(line string) string {
		t.Helper()
		cmd := exec.Command("sh", "-c", line)
		cmd.Env = w.env()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", line, err, out)
		}
		t.Logf("%s\n%s", line, out)
		return string(out)
	}
	if out := run(lines[0][1]); !strings.Contains(out, img.Ref()) {
		t.Errorf("the first line does not show %s", img.Ref())
	}
	if out := run(lines[1][1]); !regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(img.Repo) + ` [0-9a-f]{40}$`).MatchString(out) {
		t.Errorf("the second line does not show %s with the commit it was built from", img.Repo)
	}
}
