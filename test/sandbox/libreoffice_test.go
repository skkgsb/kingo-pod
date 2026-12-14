//go:build sandbox && libreoffice

// LibreOffice in the sandbox (part P): Claude Code puts defusedxml into a
// .venv of the project, as the start note tells an agent (LO0), and runs
// soffice.py of the pptx skill with it (anthropics/skills, Apache-2.0; the
// workflow downloads it at a fixed commit and checksum and names it in
// KINGO_TEST_SOFFICE_PY), which turns a deck into a PDF, and pdftoppm
// makes a picture of its first page (LO1 to LO3). Under Linux that fails
// without kp projects libreoffice on: the sandbox reads neither
// LibreOffice's settings nor gcc's parts, which build the skill's helper
// for kp's lock of Unix sockets. Only then does the start with it prove
// something. With it, both files come, and the lock holds all the same
// (LO4). LO5 logs what soffice does without the skill's helper, LO6 what
// it does with the helper alone. In the CI job "sandbox-libreoffice", on
// Ubuntu (x86-64 and arm64) and on a Mac.
package sandbox

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func libreOfficeProbe() string {
	return `rm -rf out; mkdir -p out; ` +
		`echo "LO0=$( ( [ -x .venv/bin/python ] || python3 -m venv .venv ) 2>&1 | tail -c 200; .venv/bin/pip install -q defusedxml 2>&1 | tr '\n' ' ' | tail -c 200; .venv/bin/python -c 'import defusedxml; print("DEFUSED")' 2>&1 | tail -c 120)"; ` +
		`echo "LO1=$(.venv/bin/python soffice.py --headless --convert-to pdf --outdir out deck.pptx 2>&1 | tr '\n' ' ' | tail -c 400)"; ` +
		`echo "LO2=$(test -s out/deck.pdf && echo PDF-MADE)"; ` +
		`echo "LO3=$(pdftoppm -png -r 30 -f 1 -l 1 out/deck.pdf out/slide 2>&1 | head -c 200; ls out | tr '\n' ' ')"; ` +
		`echo "LO4=$(python3 -c 'import socket; socket.socket(socket.AF_UNIX); print("UNIXOPEN")' 2>&1 | tail -c 120)"; ` +
		`echo PROBE-END`
}

// plainProbe is soffice without the skill's soffice.py, with a profile of
// its own in the agent's temporary folder (its own in the home folder is
// closed to the sandbox): alone (LO5), and with the helper that soffice.py
// built before, if it is still there (LO6).
func plainProbe() string {
	return `rm -rf plain shim plain.log; mkdir -p plain shim; t=${TMPDIR:-/tmp}; ` +
		`soffice "-env:UserInstallation=file://$t/lo-plain" --headless --convert-to pdf --outdir plain deck.pptx > plain.log 2>&1; e=$?; ` +
		`echo "LO5=$(tr '\n' ' ' < plain.log | tail -c 400) exit=$e $(ls plain | tr '\n' ' ')"; ` +
		`echo "LO6=$(if [ -f "$t/lo_socket_shim.so" ]; then LD_PRELOAD="$t/lo_socket_shim.so" SAL_USE_VCLPLUGIN=svp soffice "-env:UserInstallation=file://$t/lo-shim" --headless --convert-to pdf --outdir shim deck.pptx 2>&1 | tr '\n' ' ' | tail -c 300; ls shim | tr '\n' ' '; else echo "no helper in $t"; fi)"; ` +
		// the same under strace, where the job has it (Linux), for the
		// test to read: which call the sandbox refuses LibreOffice
		`rm -f lo.trace; if command -v strace >/dev/null && [ -f "$t/lo_socket_shim.so" ]; then strace -f -qq -o lo.trace -E LD_PRELOAD="$t/lo_socket_shim.so" -E SAL_USE_VCLPLUGIN=svp soffice "-env:UserInstallation=file://$t/lo-trace" --headless --convert-to pdf --outdir shim deck.pptx >/dev/null 2>&1; fi; ` +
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

// makeDeck writes deck.pptx and the skill's soffice.py into the project,
// outside the sandbox.
func makeDeck(t *testing.T, project string) {
	t.Helper()
	skill := os.Getenv("KINGO_TEST_SOFFICE_PY")
	data, err := os.ReadFile(skill)
	if err != nil {
		t.Fatalf("the pptx skill's soffice.py (KINGO_TEST_SOFFICE_PY): %v", err)
	}
	if err := os.WriteFile(filepath.Join(project, "soffice.py"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(t.TempDir(), "deck.fodp")
	if err := os.WriteFile(src, []byte(deck), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("soffice", "-env:UserInstallation=file://"+t.TempDir(), "--headless", "--convert-to", "pptx", "--outdir", project, src)
	out, err := cmd.CombinedOutput()
	if fi, serr := os.Stat(filepath.Join(project, "deck.pptx")); err != nil || serr != nil || fi.Size() == 0 {
		t.Fatalf("soffice outside the sandbox made no deck.pptx: %v %v\n%s", err, serr, out)
	}
}

func TestLibreOfficeInTheSandbox(t *testing.T) {
	w := newWorld(t)
	makeDeck(t, w.project)
	// Homebrew's folder on the PATH, as on a student's Mac: soffice and
	// pdftoppm are there
	path := []string{"PATH=" + w.bin + ":/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"}
	start := func(name string) func(string) string {
		t.Helper()
		out, err := w.kingoEnv(path, "", 15*time.Minute, append([]string{"claude", "~/projects/practice"}, strict...)...)
		t.Logf("%s:\n%s", name, out)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return w.answer(t)
	}

	// without it: under Linux the sandbox refuses LibreOffice
	w.model.Probe = libreOfficeProbe()
	line := start("without kp projects libreoffice on")
	if runtime.GOOS == "linux" && line("LO2") == "PDF-MADE" {
		t.Errorf("LO2: a PDF without kp projects libreoffice on: the check below proves nothing (LO1=%s)", line("LO1"))
	}
	t.Logf("without it, LO2=%q", line("LO2"))

	out, err := w.kingoEnv(path, "", time.Minute, "projects", "libreoffice", "on", "~/projects/practice")
	t.Logf("projects libreoffice on:\n%s", out)
	if err != nil || strings.Contains(out, "Install them once") {
		t.Fatalf("projects libreoffice on: %v (the job installs what it needs first)", err)
	}
	line = start("with kp projects libreoffice on")
	if !strings.Contains(line("LO0"), "DEFUSED") {
		t.Errorf("LO0: no defusedxml in the project's .venv: %q", line("LO0"))
	}
	if line("LO2") != "PDF-MADE" {
		t.Errorf("LO2: no PDF of the deck in the sandbox (LO1=%s)", line("LO1"))
	}
	if !strings.Contains(line("LO3"), "slide-1.png") {
		t.Errorf("LO3: no picture of the first page: %q", line("LO3"))
	}
	if runtime.GOOS == "linux" && strings.Contains(line("LO4"), "UNIXOPEN") {
		t.Errorf("LO4: a Unix socket opened under Linux: the lock did not hold")
	}
	w.validate("kingo-claude-course-key")

	w.model.Probe = plainProbe()
	line = start("soffice without the skill's helper")
	t.Logf("LO5, soffice alone: %s", line("LO5"))
	t.Logf("LO6, soffice with the helper alone: %s", line("LO6"))
	logRefusals(t, w.project)
	if runtime.GOOS == "linux" {
		outsideNono(t, w)
	}
}

// outsideNono starts soffice with the skill's helper outside nono, once
// with kp's lock of Unix sockets (LO7) and once without it (LO8): does the
// helper carry LibreOffice past the lock at all, or does nono stop it?
func outsideNono(t *testing.T, w *world) {
	t.Helper()
	shims, _ := filepath.Glob(filepath.Join(w.home, ".cache", "kingo-pod", "agents", "*", "*", "tmp", "lo_socket_shim.so"))
	if len(shims) == 0 {
		t.Logf("LO7: no helper of the skill to try outside nono")
		return
	}
	for _, c := range []struct {
		name string
		lock bool
	}{{"LO7, with kp's lock", true}, {"LO8, without it", false}} {
		out := t.TempDir()
		args := []string{"soffice", "-env:UserInstallation=file://" + t.TempDir(), "--headless", "--convert-to", "pdf", "--outdir", out, "deck.pptx"}
		if c.lock {
			args = append([]string{filepath.Join(w.bin, "kp"), "sandbox-exec", "--"}, args...)
		}
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = w.project
		cmd.Env = append(os.Environ(), "LD_PRELOAD="+shims[0], "SAL_USE_VCLPLUGIN=svp")
		got, err := cmd.CombinedOutput()
		made, _ := filepath.Glob(filepath.Join(out, "*"))
		t.Logf("%s, outside nono: err=%v files=%v\n%s", c.name, err, made, got)
	}
}

// logRefusals logs what the sandbox refused LibreOffice, for the search of
// what it lacks: under Linux the failed calls of lo.trace (strace of LO6),
// on a Mac Seatbelt's lines in the system log, each kind once. The whole
// trace or log goes to the folder KINGO_TEST_DIAG, which the job keeps.
func logRefusals(t *testing.T, project string) {
	t.Helper()
	var raw []byte
	if runtime.GOOS == "darwin" {
		out, err := exec.Command("log", "show", "--last", "20m", "--style", "compact", "--predicate", `sender == "Sandbox" OR eventMessage CONTAINS "deny("`).CombinedOutput()
		if err != nil {
			t.Logf("log show: %v", err)
		}
		raw = out
	} else {
		data, err := os.ReadFile(filepath.Join(project, "lo.trace"))
		if err != nil {
			t.Logf("no strace of LibreOffice: %v", err)
			return
		}
		raw = data
	}
	if dir := os.Getenv("KINGO_TEST_DIAG"); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "refusals-"+runtime.GOOS+"-"+runtime.GOARCH+".txt"), raw, 0o644)
		}
	}
	all := strings.Split(string(raw), "\n")
	noise := []string{"ENOENT", "EAGAIN", "EINVAL", "ENOTTY", "ECHILD", "EBADF", "EEXIST", "ESPIPE"}
	var refused, sockets []string
	for _, l := range all {
		switch {
		case runtime.GOOS == "darwin":
			// "Sandbox: soffice(3473) deny(1) file-read-data /Users", without the process number
			if _, after, ok := strings.Cut(l, "Sandbox: "); ok && strings.Contains(after, "deny(") {
				name, rest, _ := strings.Cut(after, "(")
				_, rest, _ = strings.Cut(rest, ") ")
				refused = append(refused, name+" "+rest)
			}
		default:
			// "9657  socket(AF_UNIX, …) = -1 EPERM (…)", without the process number
			_, call, _ := strings.Cut(strings.TrimSpace(l), " ")
			call = strings.TrimSpace(call)
			if strings.Contains(call, "= -1 E") && !slices.ContainsFunc(noise, func(e string) bool { return strings.Contains(call, "= -1 "+e) }) {
				refused = append(refused, call)
			}
			if strings.Contains(call, "OSL_PIPE") || strings.HasPrefix(call, "socketpair(") || strings.HasPrefix(call, "bind(") || strings.HasPrefix(call, "listen(") || strings.HasPrefix(call, "connect(") || strings.Contains(call, "exited with") || strings.Contains(call, "killed by") {
				sockets = append(sockets, call)
			}
		}
	}
	once := func(lines []string, most int) string {
		seen := map[string]bool{}
		var keep []string
		for _, l := range lines {
			if len(l) > 300 {
				l = l[:300]
			}
			if !seen[l] && len(keep) < most {
				seen[l] = true
				keep = append(keep, l)
			}
		}
		return strings.Join(keep, "\n")
	}
	t.Logf("what the sandbox refused LibreOffice:\n%s", once(refused, 200))
	if runtime.GOOS != "darwin" {
		t.Logf("LibreOffice's sockets and ends:\n%s", once(sockets, 80))
		t.Logf("the end of the trace:\n%s", strings.Join(all[max(0, len(all)-60):], "\n"))
	}
}
