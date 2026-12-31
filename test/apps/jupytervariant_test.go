//go:build apps

package apps_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/course"
)

// mnist is a first neural network as a course's notebook builds it (part
// 6m; Frank, 5 Dec, a colleague's notebook): MNIST from Keras, scaled,
// one-hot labels, fixed seeds, two Dense layers, rmsprop, a validation
// split, the test set and the predictions.
const mnist = `import tensorflow as tf
import numpy as np
from tensorflow.keras.datasets import mnist
from tensorflow.keras.utils import to_categorical
from tensorflow.keras import models, layers
(x, y), (xt, yt) = mnist.load_data()
x, xt = x.astype('float32') / 255, xt.astype('float32') / 255
y, yt = to_categorical(y), to_categorical(yt)
tf.keras.utils.set_random_seed(123)
tf.config.experimental.enable_op_determinism()
net = models.Sequential()
net.add(layers.Flatten(input_shape=[28, 28]))
net.add(layers.Dense(512, activation='sigmoid'))
net.add(layers.Dense(10, activation='softmax'))
net.compile(optimizer='rmsprop', loss='categorical_crossentropy', metrics=['accuracy'])
net.fit(x, y, epochs=3, batch_size=128, validation_split=0.2, verbose=2)
loss, acc = net.evaluate(xt, yt, verbose=0)
wrong = (net.predict(xt, verbose=0).argmax(axis=1) != yt.argmax(axis=1)).sum()
print('test accuracy', round(acc, 3), 'wrong', wrong)`

// A first neural network in a course whose list of packages names
// TensorFlow, as docs/TEACHER-GUIDE.md says it: Jupyter had an image of its
// own for this, the variant ml, until v2.0.0-rc.40. A new container has the
// packages and MNIST from Jupyter's volume, and trains the network within
// the memory that kingo-pod counts for the variant.
func TestTensorFlowFromTheListInPodman(t *testing.T) {
	w := newWorld(t)
	dir := w.courseApps("ml-2027", "on = [\"jupyter\"]\nfrom = \"2.0.0\"\nvariants = { jupyter = \"project-packages\" }\n") // ports +2040
	jup := box("ml-2027-preview", "jupyter")
	if err := os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte("[project]\nname = \"ml-2027\"\nversion = \"0.1.0\"\nrequires-python = \"==3.13.*\"\ndependencies = [\"tensorflow==2.22.0\", \"numpy<2.6\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, errOut := w.up(t, dir)
	t.Logf("kp up with the packages took %s", time.Since(start).Round(time.Second))
	for _, want := range []string{"kingo-pod is downloading Jupyter 2026-12-30-kingo2 …", "kingo-pod is getting the packages of pyproject.toml for Jupyter …", "✓ Jupyter is running at http://localhost:10928"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("up did not say %q:\n%s", want, errOut)
		}
	}
	if strings.Contains(errOut, "! Jupyter") {
		t.Errorf("up: %s", errOut)
	}

	os.WriteFile(filepath.Join(dir, "notebooks", "mnist.ipynb"), []byte(notebook("python3", "python", mnist)), 0o644)
	run := func(when string) {
		t.Helper()
		start := time.Now()
		out, err := w.podman("", "exec", "-w", "/home/jovyan/project/notebooks", jup, "/opt/venv/bin/jupyter", "nbconvert", "--to", "notebook",
			"--execute", "--ExecutePreprocessor.timeout=900", "--ExecutePreprocessor.startup_timeout=300", "--stdout", "mnist.ipynb")
		t.Logf("%s, the network trained in %s", when, time.Since(start).Round(time.Second))
		if err != nil || !strings.Contains(out, "test accuracy 0.9") {
			t.Errorf("%s: %v %.3000s", when, err, out)
		}
	}
	run("the first time")
	// a new container has the packages and MNIST from the volume
	w.down(t, dir)
	if _, errOut := w.up(t, dir); strings.Contains(errOut, "! Jupyter") {
		t.Errorf("the second up: %s", errOut)
	}
	if out, err := w.podman("", "exec", jup, "ls", "/home/jovyan/.keras/datasets"); err != nil || !strings.Contains(out, "mnist.npz") {
		t.Errorf("MNIST did not stay: %v %s", err, out)
	}
	// kingo-pod sets no limit: it makes Podman's machine large enough
	// (Variant.Memory), so the test sets one
	jupyter, _ := apps.Lookup("jupyter")
	w.podmanOut(t, "update", "--memory", fmt.Sprintf("%dm", jupyter.Variants[apps.ProjectPackages].Memory), jup)
	run("after a new start")
	peak, _ := w.podman("", "exec", jup, "cat", "/sys/fs/cgroup/memory.peak") // cgroup v2, the container's own
	limit, _ := w.podman("", "exec", jup, "cat", "/sys/fs/cgroup/memory.max")
	t.Logf("memory of Jupyter with TensorFlow: peak %s bytes, limit %s", strings.TrimSpace(peak), strings.TrimSpace(limit))
	if strings.TrimSpace(limit) == "max" {
		t.Error("the limit of memory was not set, so the run proves nothing about it")
	}
}

// agentInNotebook opens the notebook at path in the Jupyter of c at url, as
// the agent does over jupyter-mcp, and runs its first cell, which prints
// want.
func agentInNotebook(t *testing.T, w *world, c, url, path, want string) {
	t.Helper()
	sec, err := apps.LoadSecrets(w.places.AppsSecrets(c))
	if err != nil {
		t.Fatal(err)
	}
	token := sec.Get("jupyter", "token")
	session := mcpSession(t, url, token)
	var out string
	for i, call := range []string{
		fmt.Sprintf(`{"name":"use_notebook","arguments":{"notebook_path":%q,"notebook_name":%q}}`, path, path),
		`{"name":"execute_cell","arguments":{"cell_index":0,"timeout":60}}`,
	} {
		var code int
		code, _, out = mcpCallAt(url, token, session, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":%s}`, 2+i, call))
		if code != 200 || strings.Contains(out, `"isError":true`) {
			t.Errorf("%s: %d %.1000s", call, code, out)
		}
	}
	if !strings.Contains(out, want) {
		t.Errorf("the cell in %s: %.1000s", path, out)
	}
}

// Jupyter in a project of the student's own (part J2 of the plan of 30 Dec
// 2026): kp up gets the packages of the project's list before a notebook
// asks for them, a notebook reads the project by the agent's paths and
// writes only in notebooks/ and files-for-apps/, a package that the agent
// adds is there at the next start of a kernel, and a list that cannot be
// had stops nothing. The image's own test
// (images/jupyter-uv-project-packages/tests) does the rest, with the
// agent's jupyter-mcp.
func TestJupyterProjectPackagesInPodman(t *testing.T) {
	w := newWorld(t)
	dir := filepath.Join(w.home, "projects", "marketing")
	if code, _, errOut := w.kingo(w.home, "projects", "new", dir); code != 0 {
		t.Fatal(errOut)
	}
	w.giveKey(dir)
	list := func(packages string) {
		t.Helper()
		text := "[project]\nname = \"marketing\"\nversion = \"0\"\nrequires-python = \">=3.12\"\ndependencies = [" + packages + "]\n"
		if err := os.WriteFile(filepath.Join(dir, "pyproject.toml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	list(`"humanize"`)
	os.MkdirAll(filepath.Join(dir, "data"), 0o755)
	os.WriteFile(filepath.Join(dir, "data", "sales.csv"), []byte("1234567\n"), 0o644)
	if code, out, errOut := w.kingo(dir, "projects", "apps", "add", "jupyter"); code != 0 || !strings.Contains(out, "✓ The project marketing has these apps now: Jupyter, with PostgreSQL.") {
		t.Fatalf("add: %d %s %s", code, out, errOut)
	}
	_, errOut := w.up(t, dir)
	if !strings.Contains(errOut, "kingo-pod is downloading Jupyter 2026-12-30-kingo2 …") || strings.Contains(errOut, "! Jupyter") {
		t.Errorf("up: %s", errOut)
	}
	_, p := w.project(dir)
	c := p.AppsName()
	jup := box(c, "jupyter")
	if out, err := w.podman("", "exec", jup, "/home/jovyan/.venv/bin/python", "-c", "import humanize"); err != nil {
		t.Errorf("kp up did not get the packages: %v %s", err, out)
	}

	// run runs code in a notebook, from its folder as Jupyter does
	run := func(code string) string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "notebooks", "sales.ipynb"), []byte(notebook("python3", "python", code)), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := w.podman("", "exec", "-w", "/home/jovyan/project/notebooks", jup, "/opt/venv/bin/jupyter", "nbconvert", "--to", "notebook",
			"--execute", "--ExecutePreprocessor.startup_timeout=300", "--stdout", "sales.ipynb")
		if err != nil {
			t.Errorf("the notebook: %v %.3000s", err, out)
		}
		return out
	}
	out := run(`import humanize
n = humanize.intcomma(open('../data/sales.csv').read().strip())
open('result.txt', 'w').write(n)
open('../files-for-apps/for-n8n.txt', 'w').write(n)
try:
    open('../data/new.csv', 'w')
except OSError as e:
    print('the project is', e.strerror)`)
	if !strings.Contains(out, "the project is Read-only file system") {
		t.Errorf("outside notebooks/: %.2000s", out)
	}
	for _, result := range []string{filepath.Join(dir, "notebooks", "result.txt"), filepath.Join(dir, "files-for-apps", "for-n8n.txt")} {
		if data, err := os.ReadFile(result); err != nil || string(data) != "1,234,567" {
			t.Errorf("the notebook's file: %v %q", err, data)
		}
		if err := os.WriteFile(result, nil, 0o644); err != nil {
			t.Errorf("the student cannot change a file that a notebook made: %v", err)
		}
	}

	// the agent over jupyter-mcp, by the notebook's path in the project
	os.WriteFile(filepath.Join(dir, "notebooks", "week-1.ipynb"), []byte(notebook("python3", "python", "import humanize; print(humanize.intcomma(98765))")), 0o644)
	agentInNotebook(t, w, c, fmt.Sprintf("http://127.0.0.1:%d", 8888+p.Apps.Offset), "notebooks/week-1.ipynb", "98,765")

	list(`"humanize", "tabulate"`)
	if out := run("import tabulate; print('tabulate', tabulate.__version__)"); !strings.Contains(out, "tabulate 0.") {
		t.Errorf("a package added since: %.2000s", out)
	}
	if peak, err := w.podman("", "exec", jup, "cat", "/sys/fs/cgroup/memory.peak"); err == nil {
		t.Logf("memory of Jupyter: peak %s bytes", strings.TrimSpace(peak))
	}

	// a list that nobody can get: kp up says so, and the apps run
	w.down(t, dir)
	list(`"kingo-pod-has-no-such-package"`)
	code, _, errOut := w.kingo(dir, "up")
	if code != 0 || !strings.Contains(errOut, "! Jupyter did not get the packages of pyproject.toml.") {
		t.Errorf("up with a wrong list: %d %s", code, errOut)
	}
	if up := strings.Fields(w.podmanOut(t, "ps", "--format", "{{.Names}}")); !slices.Contains(up, jup) {
		t.Errorf("running: %v", up)
	}
}

// A course for Jupyter as a teacher of Python makes it (part J3 of the plan
// of 30 Dec 2026): the course brings the list of packages, the notebooks
// and the data, they run in each student's Jupyter as they are, and a new
// version of a notebook comes beside the one the student changed, while
// Jupyter runs.
func TestCourseNotebooksInPodman(t *testing.T) {
	const name, url = "marketing-2027", "http://127.0.0.1:10928" // ports +2040
	w := newWorld(t)
	dir := w.courseApps(name, "on = [\"jupyter\"]\nfrom = \"2.0.0\"\nvariants = { jupyter = \"project-packages\" }\n")
	src := filepath.Join(w.home, "courses", name)
	put := func(name, text string) {
		t.Helper()
		os.MkdirAll(filepath.Dir(filepath.Join(src, name)), 0o755)
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	preview := func() string {
		t.Helper()
		code, _, errOut := w.kingo(w.home, "course", "preview", src)
		if code != 0 {
			t.Fatal(errOut)
		}
		return errOut
	}
	code := func(text string) string {
		return notebook("python3", "python", "import humanize\nrows = open('../course-material/data.csv').read().split()\nprint('"+text+"', humanize.apnumber(len(rows)), 'lines')")
	}
	put("pyproject.toml", "[project]\nname = \"marketing\"\nversion = \"0\"\nrequires-python = \">=3.12\"\ndependencies = [\"humanize\"]\n")
	put("notebooks/week-1.ipynb", code("week 1:"))
	put("notebooks/week-2.ipynb", code("week 2:"))
	preview()
	w.giveKey(dir)
	w.up(t, dir)
	c := name + "-preview"
	agentInNotebook(t, w, c, url, "notebooks/week-1.ipynb", "week 1: two lines")

	// the student works in week 2; then the course's version 1.1.0 brings
	// both anew
	mine := filepath.Join(dir, "notebooks", "week-2.ipynb")
	os.WriteFile(mine, []byte(code("my own week 2:")), 0o644)
	put("notebooks/week-2.ipynb", code("week 2, better:"))
	put("notebooks/week-3.ipynb", code("week 3:"))
	spec, _ := os.ReadFile(filepath.Join(src, course.SpecFile))
	put(course.SpecFile, strings.Replace(string(spec), `version = "1.0.0"`, `version = "1.1.0"`, 1))
	if errOut := preview(); !strings.Contains(errOut, "yours stay as they are: notebooks/week-2.ipynb.") {
		t.Errorf("version 1.1.0: %s", errOut)
	}
	if data, _ := os.ReadFile(mine); string(data) != code("my own week 2:") {
		t.Errorf("the student's week 2: %s", data)
	}
	agentInNotebook(t, w, c, url, "notebooks/week-2.ipynb", "my own week 2: two lines")
	agentInNotebook(t, w, c, url, "notebooks/week-2 (course v1.1.0).ipynb", "week 2, better: two lines")
	agentInNotebook(t, w, c, url, "notebooks/week-3.ipynb", "week 3: two lines")
}
