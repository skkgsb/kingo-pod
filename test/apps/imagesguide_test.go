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

// The guide to the images (docs/IMAGES-GUIDE.md) gives a reader lines for
// the terminal. With an image that kingo-pod builds, pulled as kingo-pod
// pulls it, each shows what the guide says: one the image by the digest of
// the guide's list, one the commit of kingo-pod that the image was built
// from. A line that this test has no check for stops it.
func TestImagesGuideInPodman(t *testing.T) {
	w := newWorld(t)
	img, err := apps.Course{From: apps.Latest()}.Image("mail") // the smallest that kingo-pod builds
	if err != nil {
		t.Fatal(err)
	}
	w.podmanOut(t, "pull", "-q", img.Ref())
	guide, err := os.ReadFile(filepath.Join("..", "..", "docs", "IMAGES-GUIDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	// what a line must show, by a word that only this line has
	shows := map[string]*regexp.Regexp{
		"RepoDigests":    regexp.MustCompile(regexp.QuoteMeta(img.Ref())),
		"image.revision": regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(img.Repo) + ` [0-9a-f]{40}$`),
	}
	for _, m := range regexp.MustCompile("(?m)^```sh\n(.*)\n```$").FindAllStringSubmatch(string(guide), -1) {
		line := m[1]
		var word string
		for known := range shows {
			if strings.Contains(line, known) {
				word = known
			}
		}
		if word == "" {
			t.Errorf("the guide has a line for the terminal that this test does not try: %s", line)
			continue
		}
		cmd := exec.Command("sh", "-c", line)
		cmd.Env = w.env()
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", line, err, out)
		}
		t.Logf("%s\n%s", line, out)
		if !shows[word].Match(out) {
			t.Errorf("%s\ndoes not show %s", line, shows[word])
		}
		delete(shows, word)
	}
	for word := range shows {
		t.Errorf("the guide no longer has the line with %s: take its check out of this test", word)
	}
}
