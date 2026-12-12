//go:build sandbox

// A course that names its provider by the addresses of its APIs (plan
// "Anbieter mit Adresse", parts C and G): a made-up KT, which the stand-in
// for the model answers in place of its servers (KINGO_MODEL_UPSTREAM). No
// real KT: there is no key for it (Frank, 12 Dec 2026), so kingo-pod is
// untested with KT itself.
package sandbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakemodel"
)

// ktKey is the key of the provider the course names; "kingotest" in it,
// as in testKey, is what the probes look for.
const ktKey = "kt-kingotest-0123456789abcdef0123456789abcdef"

// ktModel is the course's model at KT: its own ID, without a maker in front.
const ktModel = "kt-model-1"

// ktLine is the course's line for KT, with the address of each of the
// three APIs, as a provider's docs give them.
const ktLine = `kt = { for = ["agents"], name = "KT", model = "` + ktModel + `", context = 131072, address = { anthropic = "https://api.kt.example.com/anthropic", openai-chat = "https://api.kt.example.com/v1/chat/completions", openai-responses = "https://api.kt.example.com/v1" } }`

// Each agent asks the stand-in at the path of its API, for the course's
// model, with KT's key, which nono puts into the request; OpenCode through
// its own package for the Chat Completions API.
func TestNamedProviderInTheSandbox(t *testing.T) {
	w := newWorld(t)
	w.addNamedCourse()
	for _, run := range []struct {
		agent, path string
		args        []string
	}{
		{"kpo", "/chat/completions", strictOC},
		{"kpx", "/responses", strictCX},
		{"kpc", "/v1/messages", strict},
	} {
		before := len(w.model.Notes())
		out, err := w.kingo("", 15*time.Minute, append([]string{run.agent, "~/projects/practice"}, run.args...)...)
		t.Logf("%s:\n%s", run.agent, out)
		if err != nil {
			t.Errorf("%s failed: %v", run.agent, err)
			continue
		}
		if !strings.Contains(out, fakemodel.Done) {
			t.Errorf("%s did not finish its turn", run.agent)
		}
		asked := false
		for _, n := range w.model.Notes()[before:] {
			t.Logf("%s: the model saw %s %s model=%s auth=%.16s…", run.agent, n.Kind, n.Path, n.Model, n.Auth)
			if n.Model == "" { // a key check, a count of tokens
				continue
			}
			asked = true
			if n.Model != ktModel || !strings.HasSuffix(n.Path, run.path) || n.Auth != "Bearer "+ktKey {
				t.Errorf("%s asked for %s at %s with %.16s…, not for %s at %s with KT's key", run.agent, n.Model, n.Path, n.Auth, ktModel, run.path)
			}
		}
		if !asked {
			t.Errorf("%s asked no model", run.agent)
		}
	}
	// OpenCode's package for the Chat Completions API comes with OpenCode
	// (core/src/provider.ts of 2.4.3: builtins); what it downloaded, if
	// anything, shows here
	downloaded, _ := filepath.Glob(filepath.Join(w.places.Cache, "agents", "opencode", "*", "*", "node_modules", "*"))
	t.Logf("OpenCode's node_modules in its cache: %v", downloaded)
	for _, profile := range []string{"kingo-opencode-kt-ci-course-key", "kingo-codex-kt-ci-course-key", "kingo-claude-kt-ci-course-key"} {
		w.validate(profile)
	}
}

// addNamedCourse makes a course whose key is KT's (ktLine), as a teacher
// does, installs it as a student does, adds the course's KT key, and gives
// the practice project the course and that key.
func (w *world) addNamedCourse() {
	w.t.Helper()
	src := filepath.Join(w.home, "courses", "ci-course")
	if out, err := w.kingo("", time.Minute, "course", "new", src); err != nil {
		w.t.Fatalf("course new: %v\n%s", err, out)
	}
	spec := filepath.Join(src, "kingo-course.toml")
	data, _ := os.ReadFile(spec)
	s := strings.Replace(string(data), "\nopenrouter = { for = [\"agents\"] }\n", "\n"+ktLine+"\n", 1)
	if s == string(data) {
		w.t.Fatalf("no line for OpenRouter's key in %s:\n%s", spec, data)
	}
	os.WriteFile(spec, []byte(s), 0o644)
	for _, args := range [][]string{{"course", "build", src}, {"install", filepath.Join(src, "ci-course.kp")}} {
		if out, err := w.kingo("", time.Minute, args...); err != nil {
			w.t.Fatalf("%v: %v\n%s", args, err, out)
		}
	}
	if out, err := w.kingo(ktKey+"\n", time.Minute, "keys", "add", "KT ci-course key", "--kind", "kt"); err != nil {
		w.t.Fatalf("keys add: %v\n%s", err, out)
	}
	list, err := project.Load(w.places.ProjectsFile())
	if err != nil {
		w.t.Fatal(err)
	}
	for i := range list.Projects {
		if p := &list.Projects[i]; p.Dir == w.project {
			p.Course = "ci-course"
			p.Keys = map[string]string{"kt": "kt-ci-course-key"}
		}
	}
	if err := list.Save(w.places.ProjectsFile()); err != nil {
		w.t.Fatal(err)
	}
	w.key = ktKey
}
