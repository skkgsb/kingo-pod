package apps

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakeapps"
)

func TestJupyterHooks(t *testing.T) {
	c := Course{Name: "om-2027", Offset: 2028, On: []string{"jupyter"}, From: "2.0.0", Dir: t.TempDir(),
		Keys: []Key{testKey("openrouter", "sk-model", "n8n", "langflow")}}
	var sec Secrets
	sec.Postgres.Agent = "agentpw"
	sec.App = map[string]map[string]string{"jupyter": {"token": "jt"}}
	a, _ := Lookup("jupyter")
	args, env := (&Manager{TZ: "Asia/Seoul"}).runArgs(c, a, sec, true, map[string]string{"jupyter": "10.89.3.16"})
	line := strings.Join(args, " ")
	if !strings.Contains(line, "-v "+filepath.Join(c.Dir, "notebooks")+":/home/jovyan/work -v "+filepath.Join(c.Dir, FilesForApps)+":/home/jovyan/files-for-apps ") || !strings.Contains(line, "--userns keep-id:uid=1000,gid=100") {
		t.Errorf("args: %s", line)
	}
	for _, want := range []string{"JUPYTER_TOKEN=jt", "PGUSER=agent", "PGPASSWORD=agentpw", "PGHOST=postgres"} {
		if !slices.Contains(env, want) {
			t.Errorf("no %s in %v", want, env)
		}
	}
	// no key for models: the agent runs code there
	if strings.Contains(strings.Join(env, " "), "sk-model") {
		t.Errorf("a key in Jupyter: %v", env)
	}
	access := AgentAccess(c, sec)
	if access.Env["JUPYTER_URL"] != "http://127.0.0.1:10916" || access.Env["JUPYTER_TOKEN"] != "jt" ||
		access.MCP["jupyter"] != (MCP{URL: "http://127.0.0.1:10916/mcp", TokenVar: "JUPYTER_TOKEN"}) {
		t.Errorf("the agent: %+v", access)
	}
	if OpenPage(a, sec) != "/lab?token=jt" {
		t.Errorf("open: %s", OpenPage(a, sec))
	}
	if login, _ := Login("jupyter", sec); !slices.Equal(login, [][2]string{{"Token", "jt"}}) {
		t.Errorf("login: %v", login)
	}
	if q, _ := Lookup("qdrant"); OpenPage(q, sec) != "/dashboard" {
		t.Errorf("Qdrant opens %s", OpenPage(q, sec))
	}
	// without n8n, no address for it
	if _, has := access.Env["N8N_JUPYTER_MCP_URL"]; has {
		t.Errorf("n8n's address without n8n: %+v", access.Env)
	}
}

// n8n reaches jupyter-mcp (part 6o): the credential jupyter, with the
// token, only for Jupyter's name in the course's network, and the agent
// knows that address.
func TestJupyterForN8n(t *testing.T) {
	c := Course{Name: "om-2027", Offset: 2028, On: []string{"n8n", "jupyter"}, From: "2.0.0", Dir: t.TempDir()}
	var sec Secrets
	sec.App = map[string]map[string]string{"jupyter": {"token": "jt"}}
	creds := wantedCredentials(c, sec)
	i := slices.IndexFunc(creds, func(x n8nCredential) bool { return x.Name == CredJupyter })
	if i < 0 || creds[i].Type != "httpBearerAuth" || creds[i].Data["token"] != "jt" ||
		creds[i].Data["allowedHttpRequestDomains"] != "domains" || creds[i].Data["allowedDomains"] != "jupyter,kingo-pod-om-2027-jupyter" {
		t.Errorf("n8n's credentials: %+v", creds)
	}
	if got := AgentAccess(c, sec).Env["N8N_JUPYTER_MCP_URL"]; got != "http://jupyter:8888/mcp" {
		t.Errorf("the address for n8n: %q", got)
	}
	// a variant: the same app, the same address (part 6m)
	c.Variants = map[string]string{"jupyter": ProjectPackages}
	if got := AgentAccess(c, sec).Env["N8N_JUPYTER_MCP_URL"]; got != "http://jupyter:8888/mcp" {
		t.Errorf("the address for n8n with a variant: %q", got)
	}
	// a course without Jupyter: no credential for it
	c.On = []string{"n8n"}
	if slices.ContainsFunc(wantedCredentials(c, sec), func(x n8nCredential) bool { return x.Name == CredJupyter }) {
		t.Error("the credential jupyter in a course without Jupyter")
	}
}

// A variant of Jupyter (part 6m) is the same app with another image:
// its port, token, MCP server and hooks stay; its image, memory and disk
// are the variant's.
func TestJupyterVariant(t *testing.T) {
	c := Course{Name: "ml-2027", Offset: 2040, On: []string{"jupyter"}, From: "2.0.0", Dir: t.TempDir(),
		Variants: map[string]string{"jupyter": ProjectPackages}}
	if got := VariantsOf("2.0.0", "jupyter"); !slices.Equal(got, []string{ProjectPackages}) {
		t.Errorf("variants of jupyter: %v", got)
	}
	if got := VariantsOf("2.0.0", "n8n"); got != nil {
		t.Errorf("variants of n8n: %v", got)
	}
	img, _ := c.Image("jupyter")
	plain, _ := Course{From: "2.0.0"}.Image("jupyter")
	// a variant this kingo-pod does not know: no empty image for podman pull
	if _, err := (Course{Name: "ml-2027", From: "2.0.0", Variants: map[string]string{"jupyter": "gpu"}}).Image("jupyter"); err == nil ||
		err.Error() != "the course ml-2027 chooses the variant gpu of jupyter, and this kingo-pod does not know it. Get a newer kingo-pod with: kp update" {
		t.Errorf("an unknown variant: %v", err)
	}
	// one that an earlier kingo-pod had: what to do instead, for a course
	// and for a project of the student's own
	gone := Course{Name: "ml-2027", From: "2.0.0", Variants: map[string]string{"jupyter": "ml"}}
	if _, err := gone.Image("jupyter"); err == nil || !strings.Contains(err.Error(), "the course ml-2027 has Jupyter with TensorFlow (the variant ml), which kingo-pod no longer brings. Ask your teacher") {
		t.Errorf("a course with the variant ml: %v", err)
	}
	gone.Name, gone.Shown = "own--1", "thesis"
	if _, err := gone.Image("jupyter"); err == nil || !strings.Contains(err.Error(), "the project thesis has Jupyter with TensorFlow (jupyter:ml), which kingo-pod no longer brings. Run: kp projects apps add jupyter:project-packages") {
		t.Errorf("a project with the variant ml: %v", err)
	}
	if img.Repo != "ghcr.io/skkgsb/kingo-pod-jupyter-uv-project-packages" || plain.Repo != "ghcr.io/skkgsb/kingo-pod-jupyter-python-julia-jump-ipopt" {
		t.Errorf("images: %+v, without the variant %+v", img, plain)
	}
	base, _ := Lookup("jupyter")
	variant := base.Variants[ProjectPackages]
	a := c.Apps()[1]
	if a.Name != "jupyter" || a.Memory != variant.Memory || a.Disk != variant.Disk || a.Port != base.Port {
		t.Errorf("the app: %+v", a)
	}
	if got := c.DiskNeed([]string{"jupyter"}); got != uint64(variant.Disk)<<20 {
		t.Errorf("disk: %d", got)
	}
	var sec Secrets
	sec.Postgres.Agent = "agentpw"
	sec.App = map[string]map[string]string{"jupyter": {"token": "mt"}}
	_, env := (&Manager{TZ: "Asia/Seoul"}).runArgs(c, a, sec, true, map[string]string{"jupyter": "10.89.3.16"})
	if !slices.Contains(env, "JUPYTER_TOKEN=mt") || !slices.Contains(env, "PGUSER=agent") {
		t.Errorf("env: %v", env)
	}
	access := AgentAccess(c, sec)
	if access.Env["JUPYTER_URL"] != "http://127.0.0.1:10928" || access.MCP["jupyter"] != (MCP{URL: "http://127.0.0.1:10928/mcp", TokenVar: "JUPYTER_TOKEN"}) {
		t.Errorf("the agent: %+v", access)
	}
}

// The variant project-packages sees the project read-only, with notebooks/
// and files-for-apps/ writable in it, and keeps the packages in a volume;
// the others see only these two folders and have no volume. In each, a
// notebook finds the files of n8n and Langflow at ../files-for-apps. kp up gets the packages before a notebook asks
// for them, and a failure stops nothing.
func TestJupyterProjectPackages(t *testing.T) {
	c := Course{Name: "py-2027", Offset: 2041, On: []string{"jupyter"}, From: "2.0.0", Dir: t.TempDir(),
		Variants: map[string]string{"jupyter": ProjectPackages}}
	mounts := func(c Course) (out []string) {
		args, _ := (&Manager{}).runArgs(c, c.Apps()[1], Secrets{}, true, map[string]string{"jupyter": "10.89.3.16"})
		for i, arg := range args {
			if arg == "-v" {
				out = append(out, strings.ReplaceAll(args[i+1], c.Dir, "DIR"))
			}
		}
		return out
	}
	if got := mounts(c); !slices.Equal(got, []string{"kingo-pod-py-2027-jupyter:/home/jovyan", "DIR:/home/jovyan/project:ro", "DIR/notebooks:/home/jovyan/project/notebooks", "DIR/files-for-apps:/home/jovyan/project/files-for-apps"}) {
		t.Errorf("mounts: %q", got)
	}
	plain := c
	plain.Variants = nil
	if got := mounts(plain); !slices.Equal(got, []string{"DIR/notebooks:/home/jovyan/work", "DIR/files-for-apps:/home/jovyan/files-for-apps"}) {
		t.Errorf("mounts without the variant: %q", got)
	}

	f := &fake{}
	m := newManager(t, f)
	var said []string
	m.Say = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
	now := time.Now()
	if err := m.projectPackages(t.Context(), plain, now); err != nil || len(f.calls) != 0 {
		t.Errorf("without the variant: %v %q", err, f.calls)
	}
	if err := m.projectPackages(t.Context(), c, now); err != nil || len(f.called("exec", "kingo-pod-py-2027-jupyter", "/opt/kingo/packages")) != 1 || said != nil {
		t.Errorf("the packages: %v %q %q", err, f.calls, said)
	}
	m.PackagesLater = true
	if err := m.projectPackages(t.Context(), c, now); err != nil || len(f.called("exec", "-d", "kingo-pod-py-2027-jupyter", "/opt/kingo/packages")) != 1 {
		t.Errorf("in the background: %v %q", err, f.calls)
	}
	m.PackagesLater = false
	f.execFail = []string{"/opt/kingo/packages"}
	os.WriteFile(filepath.Join(c.Dir, "pyproject.toml"), nil, 0o644)
	if err := m.projectPackages(t.Context(), c, now); err != nil || !slices.Equal(said, []string{"! Jupyter did not get the packages of pyproject.toml. A notebook starts all the same, and its first cell says why."}) {
		t.Errorf("a failure: %v %q", err, said)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := m.projectPackages(ctx, c, now); err == nil || len(said) != 1 {
		t.Errorf("Ctrl-C: %v %q", err, said)
	}
}

// notebooks/ is a real folder before each start, as files-for-apps/ is: a
// link the agent put there does not hand Jupyter what it points to.
func TestNotebooksFolder(t *testing.T) {
	c := Course{Name: "om-2027", On: []string{"jupyter"}, From: "2.0.0", Dir: t.TempDir()}
	outside := t.TempDir()
	os.Symlink(outside, filepath.Join(c.Dir, "notebooks"))
	var said []string
	m := &Manager{Say: func(f string, a ...any) { said = append(said, f) }}
	if err := m.filesForApps(c); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"notebooks", FilesForApps} {
		if fi, err := os.Lstat(filepath.Join(c.Dir, f)); err != nil || !fi.IsDir() {
			t.Errorf("%s: %v %v", f, fi, err)
		}
	}
	if len(said) == 0 {
		t.Error("nothing said of the link")
	}
}

// Up gets the packages once Jupyter answers, and leaves a Jupyter that ran
// on alone: a notebook may be at work there (code review of J2).
func TestUpGetsPackagesOnlyAtAStart(t *testing.T) {
	c := postgresOnly(t)
	c.On, c.Variants = []string{"jupyter"}, map[string]string{"jupyter": ProjectPackages}
	jupyter, _ := Lookup("jupyter")
	f := &fake{live: true, apps: map[string]func() func(){c.Container("jupyter"): func() func() {
		return fakeapps.Serve(t, c.HostPort(jupyter), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	}}}
	m := newManager(t, f)
	got := func() int { return len(f.called("exec", c.Container("jupyter"), "/opt/kingo/packages")) }
	if err := m.Up(t.Context(), c); err != nil || got() != 1 {
		t.Fatalf("the first start: %v, %d times", err, got())
	}
	if err := m.Up(t.Context(), c); err != nil || got() != 1 {
		t.Errorf("a Jupyter that ran on: %v, %d times", err, got())
	}
}
