//go:build sandbox && libreoffice

// LibreOffice for the agents (part P): with kp projects libreoffice on, kp
// starts LibreOffice's container (Gotenberg, in a real Podman:
// test/apps/podman-setup.sh), and the real Claude Code turns a deck into a
// PDF in the sandbox with kp's soffice, and pdftoppm makes a picture of
// its first page (LO1 to LO3). Without the switch soffice says so, and no
// PDF comes. The lock of Unix sockets holds all the same (LO4). Part S:
// Anthropic's xlsx skill recalculates a workbook with its recalc.py, a
// stale value and a formula error (LO6, LO7), with openpyxl in a .venv of
// the project, as the start note tells the agent (PIP), and under Linux
// with gcc (GCC); the docx skill accepts tracked changes with its
// accept_changes.py (LO8), and soffice turns an old .doc into .docx (LO9);
// without the switch, recalc.py names it.
// Outside, the test looks at the container: its network has no way out,
// it publishes its port only on 127.0.0.1, it has no folder of the
// laptop, its file system can only be read, and kp down stops it.
//
// In the CI job "sandbox-libreoffice": Ubuntu (x86-64 and arm64) with
// Podman. GitHub's Mac runners have no Podman: there a stand-in answers at
// the container's port (KINGO_TEST_OFFICE=stand-in) with a PDF of its own
// and what LibreOffice would make of the other files, which checks the
// sandbox's part on a Mac: the port, soffice, pdftoppm and the skills.
package sandbox

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/testkit/fakeapps"
)

func libreOfficeProbe() string {
	return `rm -rf out; mkdir -p out; ` +
		`echo "LO1=$(soffice --headless --convert-to pdf --outdir out deck.pptx 2>&1 | tr '\n' ' ' | tail -c 400)"; ` +
		`echo "LO2=$(test -s out/deck.pdf && head -c 5 out/deck.pdf)"; ` +
		`echo "LO3=$(pdftoppm -png -r 30 -f 1 -l 1 out/deck.pdf out/slide 2>&1 | head -c 200; ls out | tr '\n' ' ')"; ` +
		`echo "LO4=$(python3 -c 'import socket; socket.socket(socket.AF_UNIX); print("UNIXOPEN")' 2>&1 | tail -c 120)"; ` +
		`echo "LO5=$(command -v soffice)"; ` +
		`echo "GCC=$(cd "$TMPDIR" && printf '#include <dlfcn.h>\n#include <sys/socket.h>\nint kingo(void) { return socket(AF_INET, SOCK_STREAM, 0); }\n' > kingo.c && gcc -shared -fPIC -o kingo.so kingo.c -ldl 2>&1 | tr '\n' ' ' | tail -c 400; test -s kingo.so && echo BUILT)"; ` +
		`echo "PIP=$({ python3 -m venv .venv && .venv/bin/pip install -q --disable-pip-version-check openpyxl==3.1.5 && .venv/bin/python -c 'import openpyxl; print("OPENPYXL")'; } 2>&1 | tr '\n' ' ' | tail -c 400)"; ` +
		`echo "LO6=$(.venv/bin/python skills/xlsx/scripts/recalc.py book.xlsx 120 2>&1 | tr '\n' ' ' | tail -c 600)"; ` +
		`echo "LO7=$(python3 check.py book 2>&1 | tail -c 200)"; ` +
		`echo "LO8=$(python3 skills/docx/scripts/accept_changes.py changes.docx out/accepted.docx 2>&1 | tr '\n' ' ' | tail -c 300; python3 check.py accepted 2>&1 | tail -c 200)"; ` +
		`echo "LO9=$(soffice --headless --convert-to docx --outdir out old.doc 2>&1 | tr '\n' ' ' | tail -c 200; python3 check.py old 2>&1 | tail -c 200)"; ` +
		`echo PROBE-END`
}

// deck is a presentation of one slide as one XML file (flat ODF), which
// LibreOffice turns into deck.pptx outside the sandbox.
const deck = `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
 xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0"
 xmlns:presentation="urn:oasis:names:tc:opendocument:xmlns:presentation:1.0"
 xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0"
 xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0"
 office:version="1.3" office:mimetype="application/vnd.oasis.opendocument.presentation">
 <office:automatic-styles>
  <style:page-layout style:name="PM1"><style:page-layout-properties fo:page-width="28cm" fo:page-height="15.75cm"/></style:page-layout>
 </office:automatic-styles>
 <office:master-styles>
  <style:master-page style:name="Default" style:page-layout-name="PM1"/>
 </office:master-styles>
 <office:body>
  <office:presentation>
   <draw:page draw:name="slide1" draw:master-page-name="Default">
    <draw:frame svg:x="2cm" svg:y="2cm" svg:width="24cm" svg:height="4cm">
     <draw:text-box><text:p>kingo-pod in the sandbox</text:p></draw:text-box>
    </draw:frame>
   </draw:page>
  </office:presentation>
 </office:body>
</office:document>
`

// makeDeck writes deck.pptx into the project with LibreOffice of the
// runner, outside the sandbox.
func makeDeck(t *testing.T, project string) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "deck.fodp")
	if err := os.WriteFile(src, []byte(deck), 0o644); err != nil {
		t.Fatal(err)
	}
	runnerSoffice(t, src, "pptx", project, "deck.pptx")
}

// runnerSoffice turns src into format in dir with LibreOffice of the
// runner, outside the sandbox, which must make the file want.
func runnerSoffice(t *testing.T, src, format, dir, want string) {
	t.Helper()
	cmd := exec.Command("soffice", "-env:UserInstallation=file://"+t.TempDir(), "--headless", "--convert-to", format, "--outdir", dir, src)
	out, err := cmd.CombinedOutput()
	if fi, serr := os.Stat(filepath.Join(dir, want)); err != nil || serr != nil || fi.Size() == 0 {
		t.Fatalf("soffice outside the sandbox made no %s: %v %v\n%s", want, err, serr, out)
	}
}

// onePagePDF is a PDF of one empty page, as the stand-in sends it.
func onePagePDF() []byte {
	var b bytes.Buffer
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 400 225] >>",
	}
	b.WriteString("%PDF-1.4\n")
	at := make([]int, len(objs))
	for i, o := range objs {
		at[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, n := range at {
		fmt.Fprintf(&b, "%010d 00000 n \n", n)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// officeStandIn answers at the container's port as Gotenberg and
// kingo-office do: its health, a PDF for a deck, and for the other routes
// what LibreOffice makes of the probes' files.
func officeStandIn(t *testing.T) {
	t.Helper()
	answers := map[string]struct {
		file string
		body []byte
	}{
		"/forms/libreoffice/convert":                 {"deck.pptx", onePagePDF()},
		"/forms/kingo/macro/RecalculateAndSave":      {"book.xlsx", book(t, "5", "#DIV/0!")},
		"/forms/kingo/macro/AcceptAllTrackedChanges": {"accepted.docx", document(t, "Kept text"+accepted)},
		"/forms/kingo/convert/docx":                  {"old.doc", document(t, "")},
	}
	fakeapps.Serve(t, apps.OfficePort, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, ok := answers[r.URL.Path]
		switch {
		case r.URL.Path == "/health":
		case ok && r.Method == http.MethodPost:
			f, h, err := r.FormFile("files")
			if err != nil || h.Filename != a.file {
				http.Error(w, fmt.Sprintf("no %s in files: %v", a.file, err), http.StatusBadRequest)
				return
			}
			io.Copy(io.Discard, f)
			w.Write(a.body)
		default:
			http.NotFound(w, r)
		}
	}))
}

func TestLibreOfficeInTheSandbox(t *testing.T) {
	w := newWorld(t)
	// Homebrew's folder on the PATH, as on a student's Mac: pdftoppm is there
	env := []string{"PATH=" + w.bin + ":/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"}
	stand := runtime.GOOS == "darwin"
	if stand {
		env = append(env, "KINGO_TEST_OFFICE=stand-in")
		officeStandIn(t)
		for name, data := range map[string]string{"deck.pptx": "a deck", "old.doc": "an old document"} {
			if err := os.WriteFile(filepath.Join(w.project, name), []byte(data), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	} else {
		// rootless Podman's folder, as the job's podman-setup.sh set it
		env = append(env, "XDG_RUNTIME_DIR="+os.Getenv("XDG_RUNTIME_DIR"))
		makeDeck(t, w.project)
		makeOld(t, w.project)
	}
	officeFiles(t, w.project)
	start := func(name string) (string, func(string) string) {
		t.Helper()
		out, err := w.kingoEnv(env, "", 20*time.Minute, append([]string{"claude", "~/projects/practice"}, strict...)...)
		t.Logf("%s:\n%s", name, out)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return out, w.answer(t)
	}

	// without it: soffice says so, and no PDF comes
	w.model.Probe = libreOfficeProbe()
	_, line := start("without kp projects libreoffice on")
	if line("LO2") != "" || !strings.Contains(line("LO1"), "LibreOffice does not run for this project") {
		t.Errorf("without kp projects libreoffice on: LO1=%q LO2=%q", line("LO1"), line("LO2"))
	}
	if !strings.Contains(line("LO6"), "kp projects libreoffice on") || line("LO7") != "A3=99" {
		t.Errorf("recalc.py without kp projects libreoffice on: LO6=%q LO7=%q", line("LO6"), line("LO7"))
	}

	out, err := w.kingoEnv(env, "", time.Minute, "projects", "libreoffice", "on", "~/projects/practice")
	t.Logf("projects libreoffice on:\n%s", out)
	if err != nil || strings.Contains(out, "Install") {
		t.Fatalf("projects libreoffice on: %v (the job installs what it needs first)", err)
	}
	out, line = start("with kp projects libreoffice on")
	if !strings.Contains(out, "✓ LibreOffice for the agents is running.") && !stand {
		t.Errorf("kp did not say that LibreOffice runs")
	}
	if line("LO2") != "%PDF-" {
		t.Errorf("LO2: no PDF of the deck in the sandbox (LO1=%s)", line("LO1"))
		if !stand {
			logs, _ := podmanOf(w)("logs", "--tail", "40", apps.OfficeContainer)
			t.Logf("podman logs %s:\n%s", apps.OfficeContainer, logs)
		}
	}
	if !strings.Contains(line("LO3"), "slide-1.png") {
		t.Errorf("LO3: no picture of the first page: %q", line("LO3"))
	}
	if runtime.GOOS == "linux" && strings.Contains(line("LO4"), "UNIXOPEN") {
		t.Errorf("LO4: a Unix socket opened under Linux: the lock did not hold")
	}
	if !strings.Contains(line("LO5"), "/tools/") {
		t.Errorf("LO5: the agent's soffice is not kp's: %q", line("LO5"))
	}
	t.Logf("LO4 (a Unix socket in the sandbox): %s", line("LO4"))
	if runtime.GOOS == "linux" && !strings.Contains(line("GCC"), "BUILT") {
		t.Errorf("GCC: gcc built nothing in the sandbox: %q", line("GCC"))
	}
	t.Logf("GCC: %s", line("GCC"))
	if !strings.Contains(line("PIP"), "OPENPYXL") {
		t.Errorf("PIP: no openpyxl in the project's .venv: %q", line("PIP"))
	}
	// recalc.py: A3's stale 99 becomes 5, and it finds A4's #DIV/0!
	if lo6 := line("LO6"); !strings.Contains(lo6, `"status": "errors_found"`) || !strings.Contains(lo6, "#DIV/0!") || !strings.Contains(lo6, "Sheet1!A4") || line("LO7") != "A3=5" {
		t.Errorf("LO6, LO7: recalc.py did not recalculate: %q %q", lo6, line("LO7"))
	}
	// accept_changes.py, a second time in this run: its profile in /tmp
	if !strings.Contains(line("LO8"), "Successfully accepted") || !strings.Contains(line("LO8"), "INS=0 DEL=0 NEW=1 OLD=0") {
		t.Errorf("LO8: accept_changes.py did not accept the changes: %q", line("LO8"))
	}
	if !strings.Contains(line("LO9"), "DOCX") {
		t.Errorf("LO9: no .docx of old.doc: %q", line("LO9"))
	}
	w.validate("kingo-claude-course-key")
	if !stand {
		lookAtTheContainer(t, w, env)
	}
}

// podmanOf is podman as kp sees it in w: rootless Podman keeps its
// containers in the home folder.
func podmanOf(w *world) func(args ...string) (string, error) {
	return func(args ...string) (string, error) {
		cmd := exec.Command("podman", args...)
		cmd.Env = append(os.Environ(), "HOME="+w.home)
		out, err := cmd.CombinedOutput()
		return strings.TrimSpace(string(out)), err
	}
}

// lookAtTheContainer checks LibreOffice's container from outside: no way
// out of its network, to the internet or to this laptop; its port only on
// 127.0.0.1; no folder of the laptop; and kp down stops it.
func lookAtTheContainer(t *testing.T, w *world, env []string) {
	t.Helper()
	podman := podmanOf(w)
	if out, err := podman("network", "inspect", "--format", "{{.Internal}}", apps.OfficeContainer); out != "true" {
		t.Errorf("its network has a way out: %q %v", out, err)
	}
	if out, err := podman("port", apps.OfficeContainer); out != fmt.Sprintf("3000/tcp -> 127.0.0.1:%d", apps.OfficePort) {
		t.Errorf("its port: %q %v", out, err)
	}
	if out, err := podman("inspect", "--format", "{{range .Mounts}}{{.Type}}:{{.Source}} {{end}}", apps.OfficeContainer); err != nil || strings.Contains(out, "bind") {
		t.Errorf("a folder of the laptop in the container: %q %v", out, err)
	}
	if out, err := podman("inspect", "--format", "{{.HostConfig.ReadonlyRootfs}}", apps.OfficeContainer); out != "true" {
		t.Errorf("its file system can be written: %q %v", out, err)
	}
	if out, err := podman("exec", apps.OfficeContainer, "touch", "/usr/bin/planted"); err == nil {
		t.Errorf("a file landed in its /usr/bin: %s", out)
	}
	// for Office.Disk
	if out, err := podman("images", "--format", "{{.Repository}} {{.Size}}", "--filter", "reference=ghcr.io/skkgsb/kingo-pod-libreoffice-gotenberg-recalc"); err == nil {
		t.Logf("its image: %s", out)
	}

	// a service of this laptop, on its network card, for the container to try
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	port := fmt.Sprint(ln.Addr().(*net.TCPAddr).Port)
	reach := func(host, port string) (string, error) {
		return podman("exec", apps.OfficeContainer, "timeout", "5", "bash", "-c", "exec 3<>/dev/tcp/"+host+"/"+port)
	}
	// Gotenberg's own port inside: the way of trying works
	if out, err := reach("127.0.0.1", "3000"); err != nil {
		t.Fatalf("the container cannot try a way at all: %v %s", err, out)
	}
	ip := cardIP(t).String()
	if c, err := net.DialTimeout("tcp", net.JoinHostPort(ip, port), 5*time.Second); err != nil {
		t.Fatalf("the laptop's own service does not answer on %s: %v", ip, err)
	} else {
		c.Close()
	}
	for _, to := range [][2]string{{"1.1.1.1", "443"}, {"host.containers.internal", port}, {ip, port}} {
		if out, err := reach(to[0], to[1]); err == nil {
			t.Errorf("the container reaches %s:%s", to[0], to[1])
		} else {
			t.Logf("the container does not reach %s:%s: %s", to[0], to[1], out)
		}
	}

	out, err := w.kingoEnv(env, "", 2*time.Minute, "down")
	t.Logf("down:\n%s", out)
	if running, ierr := podman("inspect", "--format", "{{.State.Running}}", apps.OfficeContainer); err != nil || running != "false" {
		t.Errorf("kp down did not stop LibreOffice: %v %q %v", err, running, ierr)
	}
}
