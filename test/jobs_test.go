// Package test has no code: its folders hold what only the CI runs
// (.github/workflows/kingo2.yml).
package test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A test with the real Podman, or of the sandbox with a build tag beside
// "sandbox", runs only in a job that names it, and go test is content with
// a name that fits no test. So each of them stands in a workflow, and each
// test that a workflow names is in the repository.
func TestEachTestHasItsJob(t *testing.T) {
	jobs := ""
	for _, name := range []string{"kingo2.yml", "kingo2-ollama.yml"} {
		data, err := os.ReadFile(filepath.Join("..", ".github", "workflows", name))
		if err != nil {
			t.Fatal(err)
		}
		jobs += string(data)
	}
	jobs = regexp.MustCompile(`(?m)(^|\s)#.*$`).ReplaceAllString(jobs, "")
	named := regexp.MustCompile(`\bTest\w+`).FindAllString(jobs, -1)

	tests := map[string]bool{}
	build, test := regexp.MustCompile(`(?m)^//go:build (.*)$`), regexp.MustCompile(`(?m)^func (Test\w+)\(\w+ \*testing\.T\)`)
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
			return err
		}
		data, err := os.ReadFile(path)
		tag := build.FindStringSubmatch(string(data))
		byName := strings.HasPrefix(path, filepath.Join("..", "test")) && tag != nil && tag[1] != "sandbox"
		for _, m := range test.FindAllStringSubmatch(string(data), -1) {
			tests[m[1]] = true
			if byName && !slices.Contains(named, m[1]) {
				t.Errorf("no job runs %s in %s", m[1], path)
			}
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range named {
		if !tests[name] {
			t.Errorf("a job runs %s, which is no test", name)
		}
	}
}
