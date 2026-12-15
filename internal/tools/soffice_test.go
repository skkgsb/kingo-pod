package tools

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The agent's soffice (parts P and S) against a stand-in for the
// container, which answers each route with "<route> <file's name>
// <content>", and with 422 for a file named bad.
func TestSoffice(t *testing.T) {
	dir, err := Write(t.TempDir(), Paths{})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []string
	office := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f, h, err := r.FormFile("files")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(f)
		mu.Lock()
		got = append(got, r.URL.Path+" "+h.Filename)
		mu.Unlock()
		if strings.HasPrefix(h.Filename, "bad") {
			http.Error(w, "LibreOffice could not", http.StatusUnprocessableEntity)
			return
		}
		io.WriteString(w, r.URL.Path+" "+h.Filename+" "+string(b))
	}))
	defer office.Close()

	work, tmp := t.TempDir(), t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(work, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	read := func(name string) string {
		b, _ := os.ReadFile(filepath.Join(work, name))
		return string(b)
	}
	soffice := func(withURL bool, args ...string) (string, int) {
		t.Helper()
		mu.Lock()
		got = nil
		mu.Unlock()
		cmd := exec.Command(filepath.Join(dir, "bin", "soffice"), args...)
		cmd.Dir = work
		cmd.Env = []string{"PATH=/usr/bin:/bin", "TMPDIR=" + tmp, "LD_PRELOAD=" + filepath.Join(work, "no-shim.so")}
		if withURL {
			cmd.Env = append(cmd.Env, "KINGO_LIBREOFFICE_URL="+office.URL)
		}
		out, _ := cmd.CombinedOutput()
		return string(out), cmd.ProcessState.ExitCode()
	}
	sent := func() string {
		mu.Lock()
		defer mu.Unlock()
		return strings.Join(got, "; ")
	}

	// the skills' first call makes the profile's folder for their macro,
	// %-decoded, also where LibreOffice does not run
	profile := filepath.Join(work, "a b", "profile")
	address := (&url.URL{Scheme: "file", Path: profile}).String()
	if out, code := soffice(false, "--headless", "--terminate_after_init", "-env:UserInstallation="+address); code != 0 {
		t.Errorf("--terminate_after_init: %d %s", code, out)
	}
	if fi, err := os.Stat(filepath.Join(profile, "user", "basic", "Standard")); err != nil || !fi.IsDir() {
		t.Errorf("no folder for the macro in %s: %v", address, err)
	}
	// file://localhost/…, and a \ in the address, which stays one
	odd := filepath.Join(work, `x\tz`, "profile")
	if out, code := soffice(false, "--terminate_after_init", "-env:UserInstallation=file://localhost"+odd); code != 0 {
		t.Errorf("--terminate_after_init at file://localhost%s: %d %s", odd, code, out)
	}
	if fi, err := os.Stat(filepath.Join(odd, "user", "basic", "Standard")); err != nil || !fi.IsDir() {
		t.Errorf("no folder for the macro in %s: %v", odd, err)
	}

	// a PDF from Gotenberg, docx (with LibreOffice's filter) from kingo-office
	write("deck.pptx", "slides")
	out, code := soffice(true, "--headless", "--convert-to", "pdf", "--outdir", "out", "deck.pptx")
	if code != 0 || read("out/deck.pdf") != "/forms/libreoffice/convert deck.pptx slides" || !strings.Contains(out, "convert deck.pptx -> out/deck.pdf") {
		t.Errorf("to pdf: %d %q %q", code, out, read("out/deck.pdf"))
	}
	write("old.doc", "words")
	if out, code := soffice(true, "--headless", "--convert-to", "docx:MS Word 2007 XML", "--outdir", "out", "old.doc"); code != 0 || read("out/old.docx") != "/forms/kingo/convert/docx old.doc words" {
		t.Errorf("to docx: %d %q %q", code, out, read("out/old.docx"))
	}

	// a macro of the skills: the file comes back in its place, and the
	// macro the skill wrote goes
	macro := "vnd.sun.star.script:Standard.Module1.RecalculateAndSave?language=Basic&location=application"
	module := write("a b/profile/user/basic/Standard/Module1.xba", "Sub RecalculateAndSave()")
	write("copy/book.xlsx", "cells")
	if out, code := soffice(true, "--headless", "--norestore", "-env:UserInstallation="+address, macro, filepath.Join(work, "copy", "book.xlsx")); code != 0 || read("copy/book.xlsx") != "/forms/kingo/macro/RecalculateAndSave book.xlsx cells" {
		t.Errorf("the macro: %d %q %q", code, out, read("copy/book.xlsx"))
	}
	if _, err := os.Stat(module); err == nil {
		t.Errorf("the skill's macro is still in its profile")
	}
	if left, _ := os.ReadDir(tmp); len(left) > 0 {
		t.Errorf("left behind in TMPDIR: %v", left)
	}

	// what does not run here
	write("a b/profile/user/basic/Standard/Module1.xba", "Sub RecalculateAndSave()")
	out, code = soffice(false, "-env:UserInstallation="+address, macro, "copy/book.xlsx")
	if code != 1 || !strings.Contains(out, "kp projects libreoffice on") {
		t.Errorf("a macro without LibreOffice: %d %q", code, out)
	}
	if _, err := os.Stat(module); err == nil {
		t.Errorf("the skill's macro stays when LibreOffice does not run, and under Linux it could not read it back")
	}
	for _, args := range [][]string{
		{"vnd.sun.star.script:Standard.Module1.Shell?language=Basic&location=application", "copy/book.xlsx"},
		{macro},
		{"--convert-to", "png", "deck.pptx"},
		{"--version"},
	} {
		if out, code := soffice(true, args...); code != 2 || sent() != "" {
			t.Errorf("%q: %d %q, sent %q", args, code, out, sent())
		}
	}

	// the container's answer when LibreOffice fails, and no file
	write("bad.pptx", "slides")
	out, code = soffice(true, "--convert-to", "pdf", "--outdir", "out", "bad.pptx")
	if code != 1 || !strings.Contains(out, "LibreOffice could not") || read("out/bad.pdf") != "" {
		t.Errorf("a file LibreOffice fails at: %d %q", code, out)
	}
	if left, _ := os.ReadDir(tmp); len(left) > 0 {
		t.Errorf("left behind in TMPDIR: %v", left)
	}
	// LD_PRELOAD, set by the skills, does not reach curl: under Linux the
	// loader names a preload it cannot load, once per program
	if strings.Count(out, "no-shim.so") > 1 {
		t.Errorf("LD_PRELOAD reached curl:\n%s", out)
	}
}
