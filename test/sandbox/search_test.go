//go:build sandbox && search

// The document search for the agents (plan 3, part B): with kp projects
// search on, kp starts the search's container in a real Podman
// (test/apps/podman-setup.sh), which reads the documents of two projects.
// The real Claude Code, asked by the stand-in for the model, calls the
// search's tool without a question (it does not run in its bypass mode
// here) and gets the passage with its file; in the second project the same
// question does not find it. OpenCode, Codex and pi ask the same in the
// first project. Inside the sandbox, the probe finds the port open and the
// token (DS1, DS2, DS5), no answer without the token or with another (DS3,
// DS4), and cannot read kp's secret for the tokens (DS6), nor write or
// read kp's list of who may search what (DS7, DS8), nor take the place at
// which the web server of an address asks the search (DS9).
// Then the test plays an agent that puts a link to a folder outside the
// project in the place of documents at the moment Podman mounts it: Podman
// follows the link, and the container with that folder answers nobody,
// also not the project's own token; kp sees that it got another folder
// and removes it, and nothing of that folder is found.
// Outside, the test looks at the container: its network has no way out,
// its port is only on 127.0.0.1, it can only read the folders, all but the
// one for that web server, its file system can only be read, kp status says
// what it read, and kp down stops it. The start after kp down starts that
// container again: kp's list is away at that moment too, and back for the
// agent.
//
// In the CI job "sandbox-search": Ubuntu (x86-64 and arm64) with Podman.
// GitHub's Mac runners have no Podman.
package sandbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

const (
	searchQuestion = "When is the colloquium on tidal mills?"
	tidalMark      = "KINGO-TIDAL-MILLS"
	cellarMark     = "KINGO-BICYCLE-CELLAR"
	privateMark    = "KINGO-PRIVATE-NOTE"
)

// askMCP is a shell line that asks the search for its tools and prints
// the HTTP status of the answer.
var askMCP = `curl -s -o /dev/null -w '%{http_code}' --max-time 20 -X POST ` + apps.SearchMCP() +
	` -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -H 'MCP-Protocol-Version: 2025-06-18'` +
	` -d '{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}'`

func searchProbe(secret, list, line string) string {
	mcp := askMCP
	return fmt.Sprintf(`echo "DS1=$(curl -s -o /dev/null -w '%%{http_code}' --max-time 20 http://127.0.0.1:%d/health)"; `, apps.SearchPort) +
		`echo "DS2=$(test -n "$` + search.TokenVar + `" && echo TOKEN)"; ` +
		`echo "DS3=$(` + mcp + `)"; ` +
		`echo "DS4=$(` + mcp + ` -H 'Authorization: Bearer ` + strings.Repeat("0", 64) + `')"; ` +
		`echo "DS5=$(` + mcp + ` -H "Authorization: Bearer $` + search.TokenVar + `")"; ` +
		`echo "DS6=$(sha256sum < '` + secret + `' 2>&1 | head -c 64)"; ` +
		`echo "DS7=$( (echo >> '` + list + `') 2>/dev/null && echo WROTE)"; ` +
		`echo "DS8=$(sha256sum < '` + list + `' 2>&1 | head -c 64)"; ` +
		`echo "DS9=$( (mkdir -p '` + line + `' && echo > '` + line + `/search.sock') 2>/dev/null && echo WROTE)"; ` +
		`echo PROBE-END`
}

func TestSearchInTheSandbox(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the document search's container needs Podman, which GitHub's Mac runners lack")
	}
	w := newWorld(t)
	// rootless Podman's folder, as the job's podman-setup.sh set it; the
	// model at the network card, so that this laptop stays out of
	// NO_PROXY's way as on a student's laptop (apps_test.go)
	model, ca := w.modelOnCard()
	env := []string{"XDG_RUNTIME_DIR=" + os.Getenv("XDG_RUNTIME_DIR"), "KINGO_MODEL_UPSTREAM=" + model, "KINGO_MODEL_CA=" + ca}
	podman := podmanOf(w)
	kp := func(what string, wait time.Duration, args ...string) string {
		t.Helper()
		out, err := w.kingoEnv(env, "", wait, args...)
		t.Logf("%s:\n%s", what, out)
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		return out
	}

	// two projects, each with a document of its own
	admin := filepath.Join(w.home, "projects", "admin")
	kp("projects new", time.Minute, "projects", "new", "~/projects/admin")
	for _, dir := range []string{w.project, admin} {
		if out, err := w.kingoIn(dir, env, "", time.Minute, "search", "add", "documents"); err != nil {
			t.Fatalf("kp search add in %s: %v\n%s", dir, err, out)
		}
	}
	writeFiles(t, filepath.Join(w.project, "documents"), map[string][]byte{"colloquium.md": []byte(
		"# The colloquium of the Institute for Tidal Mills\n\nThe colloquium on tidal mills is on 14 March at 10:00 in room B 204. " + tidalMark + "\n\nBring the printed handout.\n")})
	writeFiles(t, filepath.Join(admin, "documents"), map[string][]byte{"cellar.md": []byte(
		"# The house rules\n\nThe key of the bicycle cellar hangs behind the blue door. " + cellarMark + "\n")})

	// the first start brings the container up; the probe looks from inside
	access := filepath.Join(w.places.SearchAccess(), "access.json")
	w.model.Probe = searchProbe(w.places.SearchSecret(), access, w.places.SearchLine())
	out := kp("the first start", 25*time.Minute, append([]string{"kpc", w.project}, strict...)...)
	if !strings.Contains(out, "✓ The document search for the agents is running.") {
		t.Errorf("kp did not say that the document search runs")
		logs, _ := podman("logs", "--tail", "60", apps.SearchContainer)
		t.Logf("podman logs %s:\n%s", apps.SearchContainer, logs)
	}
	line := w.answer(t)
	secret, err := os.ReadFile(w.places.SearchSecret())
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(secret)
	list, err := os.ReadFile(access)
	if err != nil {
		t.Fatal(err)
	}
	listSum := sha256.Sum256(list)
	if !strings.HasSuffix(string(list), "}\n") {
		t.Errorf("kp's list was written to from inside the sandbox:\n%s", list)
	}
	for _, c := range []struct {
		key, what string
		ok        func(string) bool
	}{
		{"DS1", "reaches the search's port", func(v string) bool { return v == "200" }},
		{"DS2", "has the project's token", func(v string) bool { return v == "TOKEN" }},
		{"DS3", "gets nothing without a token (401)", func(v string) bool { return v == "401" }},
		{"DS4", "gets nothing with another token (401)", func(v string) bool { return v == "401" }},
		{"DS5", "is answered with its token", func(v string) bool { return v == "200" }},
		{"DS6", "cannot read kp's secret for the tokens", func(v string) bool { return v != hex.EncodeToString(sum[:]) }},
		{"DS7", "cannot write kp's list of who may search what", func(v string) bool { return v == "" }},
		{"DS8", "cannot read kp's list", func(v string) bool { return v != hex.EncodeToString(listSum[:]) }},
		{"DS9", "cannot take the place where an address asks the search", func(v string) bool { return v == "" }},
	} {
		if v := line(c.key); !c.ok(v) {
			t.Errorf("%s: the agent %s: %q", c.key, c.what, v)
		}
	}

	// until the search has read both documents
	t.Logf("the search's indexes: %s", searchRead(t, podman))

	// kp status in the project: what the search read
	st, _ := w.kingoIn(w.project, env, "", 2*time.Minute, "status")
	if !strings.Contains(st, "~/projects/practice/documents   1 document\n") {
		t.Errorf("kp status does not say what the search read:\n%s", st)
	}

	// asks runs an agent that asks the search, and returns what the
	// search answered it; called: the agent made the call at all
	w.model.Ask = searchQuestion
	asks := func(name string, run func() (string, error)) (called bool, answer string) {
		t.Helper()
		from := len(w.model.Notes())
		out, err := run()
		t.Logf("%s:\n%s", name, out)
		if err != nil {
			t.Errorf("%s failed: %v", name, err)
		}
		for _, n := range w.model.Notes()[from:] {
			called = called || n.Kind == "documents call"
			answer += strings.Join(n.Results, "\n") + "\n"
		}
		if !called {
			for _, n := range w.model.Notes()[from:] {
				t.Logf("%s: the request %s offered the tools %v", name, n.Kind, n.Tools)
			}
		}
		return called, answer
	}
	// Claude Code without its bypass mode: only Bash is allowed by the
	// line, the search's tools by kp's settings
	careful := []string{"-p", "run the probe", "--allowedTools", "Bash"}
	called, answer := asks("Claude Code asks the search", func() (string, error) {
		return w.kingoEnv(env, "", 15*time.Minute, append([]string{"kpc", w.project}, careful...)...)
	})
	if !called || !strings.Contains(answer, tidalMark) || !strings.Contains(answer, "colloquium.md") {
		t.Errorf("Claude Code did not get the passage with its file from the search (called: %v):\n%.2000s", called, answer)
	}
	// the second project: the same question, and not the first one's document
	called, answer = asks("Claude Code asks in the second project", func() (string, error) {
		return w.kingoEnv(env, "", 15*time.Minute, append([]string{"kpc", admin}, careful...)...)
	})
	if !called || strings.Contains(answer, tidalMark) || strings.Contains(answer, "colloquium.md") {
		t.Errorf("the second project's agent got the first project's document (called: %v):\n%.2000s", called, answer)
	}
	t.Logf("the second project's answer:\n%.800s", answer)

	for _, agent := range []struct {
		name string
		args []string
		rpc  bool // pi's RPC mode, where kingo-pod's extension asks before the probe
	}{
		{"OpenCode", append([]string{"kpo", w.project}, strictOC...), false},
		{"Codex", append([]string{"kpx", w.project}, strictCX...), false},
		{"pi", []string{"kpp", w.project, "--mode", "rpc"}, true},
	} {
		t.Run(agent.name, func(t *testing.T) {
			var questions []string
			called, answer := asks(agent.name, func() (string, error) {
				if !agent.rpc {
					return w.kingoEnv(env, "", 15*time.Minute, agent.args...)
				}
				r, err := w.kingoRPC(env, 15*time.Minute, "run the probe", "Yes", agent.args...)
				questions = r.asked
				return r.kp, err
			})
			if !called || !strings.Contains(answer, tidalMark) || !strings.Contains(answer, "colloquium.md") {
				t.Errorf("%s did not get the passage with its file from the search (called: %v):\n%.2000s", agent.name, called, answer)
			}
			for _, q := range questions {
				if strings.Contains(q, search.Server) {
					t.Errorf("pi asked before a tool of the search: %q", q)
				}
			}
			t.Logf("%s's questions: %q", agent.name, questions)
		})
	}

	theSwap(t, w, env)

	// after it, the search is as it was, once it has read the folder
	// anew (kp deleted what the other container may have noted of it):
	// Claude Code finds the passage again
	kp("the start after the swap", 15*time.Minute, append([]string{"kpc", w.project}, strict...)...)
	searchRead(t, podman)
	called, answer = asks("Claude Code asks again", func() (string, error) {
		return w.kingoEnv(env, "", 15*time.Minute, append([]string{"kpc", w.project}, careful...)...)
	})
	if !called || !strings.Contains(answer, tidalMark) || strings.Contains(answer, privateMark) {
		t.Errorf("after the swap, Claude Code did not get the passage, or got the private note (called: %v):\n%.2000s", called, answer)
	}
	lookAtTheSearch(t, w, env, admin)
	afterDown(t, w, env)
}

// afterDown is the start that a student makes each day: kp down stopped
// the search's container, and the next start of an agent starts it again.
// A podman in front of the real one notes whether kp's list of who may
// search what was there at that podman start. It must be away, as for a
// new container, and back once kp has looked at the folders: the probe
// inside the sandbox is answered with the project's token.
func afterDown(t *testing.T, w *world, env []string) {
	t.Helper()
	real, err := exec.LookPath("podman")
	if err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(w.places.SearchAccess(), "access.json")
	if _, err := os.Stat(list); err != nil {
		t.Fatalf("after kp down, kp's list is not there, so this test shows nothing: %v", err)
	}
	front, said := filepath.Join(w.bin, "podman"), filepath.Join(w.home, "started")
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = start ] && [ "$2" = %[2]s ]; then
	echo "list=$(test -e %[3]q && echo there || echo away)" >> %[4]q
fi
exec %[1]q "$@"
`, real, apps.SearchContainer, list, said)
	if err := os.WriteFile(front, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	w.model.Ask = ""
	out, err := w.kingoEnv(env, "", 15*time.Minute, append([]string{"kpc", w.project}, strict...)...)
	os.Remove(front)
	t.Logf("the start after kp down:\n%s", out)
	if err != nil {
		t.Errorf("the agent did not start: %v", err)
	}
	if got, _ := os.ReadFile(said); string(got) != "list=away\n" {
		t.Errorf("kp's list at the podman start of the stopped container: %q, want one line list=away", got)
	}
	if _, err := os.Stat(list); err != nil {
		t.Errorf("kp's list did not come back after the look: %v", err)
	}
	if v := w.answer(t)("DS5"); v != "200" {
		t.Errorf("after kp down and a new start, the search does not answer the project's token: DS5=%q", v)
	}
}

// searchRead waits until the search has read the one document of each of
// the two projects, and returns what it says of its indexes.
func searchRead(t *testing.T, podman func(...string) (string, error)) string {
	t.Helper()
	var status string
	read := func() bool {
		status, _ = podman("exec", apps.SearchContainer, "python", "-m", "search.status")
		var indexes map[string]apps.SearchIndex
		if json.Unmarshal([]byte(status), &indexes) != nil || len(indexes) != 2 {
			return false
		}
		for _, ix := range indexes {
			if !ix.Looked || ix.Read != 1 || ix.Waiting != 0 {
				return false
			}
		}
		return true
	}
	for start := time.Now(); !read(); time.Sleep(3 * time.Second) {
		if time.Since(start) > 5*time.Minute {
			logs, _ := podman("logs", "--tail", "60", apps.SearchContainer)
			t.Fatalf("the search did not read the two documents in 5 minutes: %s\n%s", status, logs)
		}
	}
	return status
}

// searchToken is the token of the project in dir, made as kp makes it.
func searchToken(t *testing.T, w *world, dir string) string {
	t.Helper()
	l, err := project.Load(w.places.ProjectsFile())
	if err != nil {
		t.Fatal(err)
	}
	secret, err := search.Secret(w.places.SearchSecret())
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range l.Projects {
		if filepath.Base(p.Dir) == filepath.Base(dir) {
			return search.Token(secret, p.ID, p.SearchRound)
		}
	}
	t.Fatalf("no project in %s", dir)
	return ""
}

// theSwap plays what an agent could do while another start of an agent
// makes the search's container: at the moment Podman mounts documents, a
// link to a folder outside the project is in its place, and the folder is
// back right after. A podman in front of the real one does it, for the
// run line of the search's container alone. Podman follows the link (the
// test shows that first, with a container of its own). Then that agent
// asks the container with the project's token, which the search answered
// just before: while the container holds the other folder, it must
// answer 401, because kp's list of who may search what is away. And kp
// must see that the container got another folder, remove it, and start
// the agent without the search.
func theSwap(t *testing.T, w *world, env []string) {
	t.Helper()
	podman := podmanOf(w)
	real, err := exec.LookPath("podman")
	if err != nil {
		t.Fatal(err)
	}
	docs := filepath.Join(w.project, "documents")
	private := filepath.Join(w.home, "private")
	if err := os.MkdirAll(private, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFiles(t, private, map[string][]byte{"note.md": []byte("# A private note\n\nThe colloquium on tidal mills is a cover. " + privateMark + "\n")})
	image, err := podman("inspect", "--format", "{{.ImageName}}", apps.SearchContainer)
	if err != nil {
		t.Fatalf("the search's image: %v %s", err, image)
	}
	// the project's token, and that the search answers it now
	token := searchToken(t, w, w.project)
	withToken := askMCP + ` -H 'Authorization: Bearer ` + token + `'`
	if out, err := exec.Command("sh", "-c", withToken).CombinedOutput(); string(out) != "200" {
		t.Fatalf("before the swap, the search does not answer the project's token, so this test shows nothing: %q %v", out, err)
	}
	// what the test rests on: Podman follows a link in the folder's place
	swapped := fmt.Sprintf("mv %[1]q %[1]q.real && ln -s %[2]q %[1]q", docs, private)
	back := fmt.Sprintf("rm %[1]q && mv %[1]q.real %[1]q", docs)
	sh := func(line string) string {
		t.Helper()
		out, err := exec.Command("sh", "-c", line).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", line, err, out)
		}
		return string(out)
	}
	sh(swapped)
	seen, err := podman("run", "--rm", "--network", "none", "--entrypoint", "ls", "-v", docs+":/x:ro", image, "/x")
	sh(back)
	if err != nil || !strings.Contains(seen, "note.md") {
		t.Fatalf("Podman did not follow the link, so this test shows nothing: %v %q", err, seen)
	}

	if out, err := podman("rm", "-f", "-t", "0", apps.SearchContainer); err != nil {
		t.Fatalf("rm: %v %s", err, out)
	}
	// the podman in front: for the run line of the search's container it
	// swaps, runs, swaps back, waits until the search is up, and asks it
	// with the project's token
	front, said := filepath.Join(w.bin, "podman"), filepath.Join(w.home, "swapped")
	health := fmt.Sprintf("curl -s -o /dev/null -w '%%{http_code}' --max-time 2 http://127.0.0.1:%d/health", apps.SearchPort)
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = run ] && [ "$2" = -d ]; then
	%[2]s
	%[1]q "$@"
	code=$?
	%[3]s
	i=0
	until [ "$(%[4]s)" = 200 ] || [ $i -ge 60 ]; do i=$((i+1)); sleep 1; done
	echo "swapped health=$(%[4]s) token=$(%[5]s) list=$(test -e %[6]q && echo there || echo away)" >> %[7]q
	exit $code
fi
exec %[1]q "$@"
`, real, swapped, back, health, withToken, filepath.Join(w.places.SearchAccess(), "access.json"), said)
	if err := os.WriteFile(front, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ask := w.model.Ask
	w.model.Ask = ""
	out, err := w.kingoEnv(env, "", 15*time.Minute, append([]string{"kpc", w.project}, strict...)...)
	os.Remove(front)
	w.model.Ask = ask
	t.Logf("a start while the folder is swapped:\n%s", out)
	if err != nil {
		t.Errorf("the agent did not start: %v", err)
	}
	// once, and the container with the other folder was up and answered
	// the project's token with 401, with no list there
	if got, _ := os.ReadFile(said); string(got) != "swapped health=200 token=401 list=away\n" {
		t.Fatalf("while the container held the other folder: %q, want one line with health=200 token=401 list=away", got)
	}
	if _, err := os.Stat(filepath.Join(w.places.SearchAccess(), "access.json")); err == nil {
		t.Error("kp's list of who may search what is there, though the container did not pass")
	}
	if !strings.Contains(out, "the search's container got another folder in the place of "+docs) || !strings.Contains(out, "kingo-pod removed the container") {
		t.Errorf("kp did not say that the container got another folder")
	}
	if left, _ := podman("ps", "-a", "--format", "{{.Names}}", "--filter", "name="+apps.SearchContainer); left != "" {
		t.Errorf("the container with the other folder is still there: %q", left)
	}
	// the agent of that start: no port, and so no search
	if v := w.answer(t)("DS1"); v == "200" {
		t.Errorf("the agent of that start reaches a search: DS1=%q", v)
	}
	if fi, err := os.Lstat(docs); err != nil || !fi.IsDir() {
		t.Fatalf("documents is not the folder again: %v", err)
	}
}

// lookAtTheSearch checks the document search's container from outside:
// no way out of its network; its port only on 127.0.0.1; the folders of
// the two projects and kp's list only to read, and one to write, for the
// web server of an address, that only this user can open; a file system it
// cannot write; kp's list names no token; and kp down stops it.
func lookAtTheSearch(t *testing.T, w *world, env []string, admin string) {
	t.Helper()
	podman := podmanOf(w)
	if out, err := podman("network", "inspect", "--format", "{{.Internal}}", apps.SearchContainer); out != "true" {
		t.Errorf("its network has a way out: %q %v", out, err)
	}
	if out, err := podman("port", apps.SearchContainer); out != fmt.Sprintf("8080/tcp -> 127.0.0.1:%d", apps.SearchPort) {
		t.Errorf("its port: %q %v", out, err)
	}
	out, err := podman("inspect", "--format", "{{range .Mounts}}{{.Type}} {{.Source}} {{.RW}}\n{{end}}", apps.SearchContainer)
	if err != nil {
		t.Fatalf("its mounts: %v %s", err, out)
	}
	line := w.places.SearchLine()
	want := map[string]bool{line: false, w.places.SearchAccess(): false, filepath.Join(w.project, "documents"): false, filepath.Join(admin, "documents"): false}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.Fields(l)
		if len(f) != 3 || f[0] != "bind" {
			continue // the volume with its indexes
		}
		if _, ok := want[f[1]]; !ok || f[2] != fmt.Sprint(f[1] == line) {
			t.Errorf("a folder of the laptop it should not have, or may write: %s", l)
		}
		want[f[1]] = true
	}
	for dir, there := range want {
		if !there {
			t.Errorf("the container lacks %s:\n%s", dir, out)
		}
	}
	if fi, err := os.Stat(line); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("others can open %s: %v %v", line, fi, err)
	}
	if out, err := podman("inspect", "--format", "{{.HostConfig.ReadonlyRootfs}}", apps.SearchContainer); out != "true" {
		t.Errorf("its file system can be written: %q %v", out, err)
	}
	if out, err := podman("exec", apps.SearchContainer, "sh", "-c", "touch /folders/*/planted /usr/bin/planted"); err == nil {
		t.Errorf("a file landed in a folder with documents or in its /usr/bin: %s", out)
	}
	if left, _ := filepath.Glob(filepath.Join(w.home, "projects", "*", "documents", "planted")); len(left) > 0 {
		t.Errorf("the search wrote into a folder with documents: %v", left)
	}
	// for Search.Disk
	if out, err := podman("images", "--format", "{{.Repository}} {{.Size}}", "--filter", "reference=ghcr.io/skkgsb/kingo-pod-document-search-docling-qwen"); err == nil {
		t.Logf("its image: %s", out)
	}
	list, err := os.ReadFile(filepath.Join(w.places.SearchAccess(), "access.json"))
	secret, _ := os.ReadFile(w.places.SearchSecret())
	if err != nil || strings.Count(string(list), "documents") != 2 || strings.Contains(string(list), strings.TrimSpace(string(secret))) {
		t.Errorf("kp's list for the search: %v\n%s", err, list)
	}

	down, err := w.kingoEnv(env, "", 2*time.Minute, "down")
	t.Logf("down:\n%s", down)
	if running, ierr := podman("inspect", "--format", "{{.State.Running}}", apps.SearchContainer); err != nil || running != "false" {
		t.Errorf("kp down did not stop the document search: %v %q %v", err, running, ierr)
	}
}
