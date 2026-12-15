package main

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeSoffice stands in for LibreOffice with what the tests need of its
// command line: --terminate_after_init makes a profile with an empty
// Module1; a macro of the profile's Module1 appends +<name> to the file;
// --convert-to writes <outdir>/<stem>.<format>. A file named slow… takes
// 30 s, one named same… is left as it is.
const fakeSoffice = `#!/bin/sh
profile= to= outdir= macro= file= next=
for a; do
  case $next in
  to) to=$a next= ; continue ;;
  outdir) outdir=$a next= ; continue ;;
  esac
  case $a in
  -env:UserInstallation=file://*) profile=${a#-env:UserInstallation=file://} ;;
  --terminate_after_init) mkdir -p "$profile/user/basic/Standard" && echo empty > "$profile/user/basic/Standard/Module1.xba"; exit ;;
  --convert-to) next=to ;;
  --outdir) next=outdir ;;
  vnd.sun.star.script:*) macro=${a#vnd.sun.star.script:Standard.Module1.}; macro=${macro%%\?*} ;;
  -*) ;;
  *) file=$a ;;
  esac
done
case $(basename "$file") in
slow*) sleep 30 ;;
same*) exit 0 ;;
esac
if [ -n "$macro" ]; then
  grep -q "Sub $macro()" "$profile/user/basic/Standard/Module1.xba" || { echo "no macro $macro" >&2; exit 1; }
  echo "+$macro" >> "$file"
  exit
fi
stem=$(basename "$file"); stem=${stem%.*}
mkdir -p "$outdir" && { cat "$file"; echo "+$to"; } > "$outdir/$stem.$to"
`

// newOffice is kingo-office with the stand-in for LibreOffice, working in
// a folder of its own.
func newOffice(t *testing.T, timeout time.Duration) *office {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "soffice")
	if err := os.WriteFile(bin, []byte(fakeSoffice), 0o755); err != nil {
		t.Fatal(err)
	}
	return &office{soffice: bin, work: t.TempDir(), timeout: timeout, maxFile: 1 << 10, jobs: make(chan struct{}, 1)}
}

// serve serves o, with a stand-in for Gotenberg that answers every request
// with "gotenberg <path>".
func serve(t *testing.T, o *office) *httptest.Server {
	t.Helper()
	gotenberg := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "gotenberg "+r.URL.Path) })
	s := httptest.NewServer(o.routes(gotenberg))
	t.Cleanup(s.Close)
	return s
}

// server is kingo-office as it serves, and its folder.
func server(t *testing.T, timeout time.Duration) (*httptest.Server, string) {
	t.Helper()
	o := newOffice(t, timeout)
	return serve(t, o), o.work
}

// send posts a file of that name and content to path, in the form field
// field, and returns the answer's status, body and file name.
func send(t *testing.T, s *httptest.Server, path, field, name, content string) (int, string, string) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile(field, name)
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(fw, content)
	mw.Close()
	resp, err := http.Post(s.URL+path, mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b), resp.Header.Get("Content-Disposition")
}

func TestMacrosRunOnTheFile(t *testing.T) {
	s, work := server(t, 10*time.Second)
	for _, name := range macros {
		code, body, file := send(t, s, "/forms/kingo/macro/"+name, "files", "book.xlsx", "cells\n")
		if code != http.StatusOK || body != "cells\n+"+name+"\n" || !strings.Contains(file, `filename=book.xlsx`) {
			t.Errorf("%s: %d %q %q", name, code, body, file)
		}
	}
	// the profile the requests copied holds both macros, and no request
	// leaves its folder behind
	b, err := os.ReadFile(filepath.Join(work, "kingo-office-profile", "user", "basic", "Standard", "Module1.xba"))
	if err != nil || !strings.Contains(string(b), "Sub RecalculateAndSave()") || !strings.Contains(string(b), "Sub AcceptAllTrackedChanges()") {
		t.Errorf("the profile's Module1: %v\n%s", err, b)
	}
	if left, _ := filepath.Glob(filepath.Join(work, "job-*")); len(left) > 0 {
		t.Errorf("folders left behind: %v", left)
	}
}

// warm makes the template, so that the first request runs LibreOffice
// once, and leaves no folder behind.
func TestWarm(t *testing.T) {
	o := newOffice(t, 10*time.Second)
	o.warm()
	if o.template == "" {
		t.Fatal("no template after warm")
	}
	if left, _ := filepath.Glob(filepath.Join(o.work, "job-*")); len(left) > 0 {
		t.Errorf("folders left behind: %v", left)
	}
	// the stand-in now makes no profile: the request must take the template
	o.soffice = o.soffice + "-without-init"
	if err := os.WriteFile(o.soffice, []byte(strings.Replace(fakeSoffice, "--terminate_after_init)", "--terminate_after_init) exit 1;;\n  --no-such-switch)", 1)), 0o755); err != nil {
		t.Fatal(err)
	}
	code, body, _ := send(t, serve(t, o), "/forms/kingo/macro/AcceptAllTrackedChanges", "files", "changes.docx", "words\n")
	if code != http.StatusOK || body != "words\n+AcceptAllTrackedChanges\n" {
		t.Errorf("the first request after warm: %d %q", code, body)
	}
}

func TestOnlyItsOwnMacros(t *testing.T) {
	s, _ := server(t, 10*time.Second)
	code, body, _ := send(t, s, "/forms/kingo/macro/Shell", "files", "book.xlsx", "cells\n")
	if code != http.StatusNotFound || !strings.Contains(body, "RecalculateAndSave and AcceptAllTrackedChanges") {
		t.Errorf("another macro: %d %q", code, body)
	}
}

func TestConvert(t *testing.T) {
	s, _ := server(t, 10*time.Second)
	code, body, file := send(t, s, "/forms/kingo/convert/docx", "files", "old.doc", "words\n")
	if code != http.StatusOK || body != "words\n+docx\n" || !strings.Contains(file, "filename=old.docx") {
		t.Errorf("to docx: %d %q %q", code, body, file)
	}
	if code, body, _ := send(t, s, "/forms/kingo/convert/pdf", "files", "old.doc", "words\n"); code != http.StatusNotFound || !strings.Contains(body, "/forms/libreoffice/convert") {
		t.Errorf("to pdf, which is Gotenberg's: %d %q", code, body)
	}
}

func TestGotenbergGetsTheRest(t *testing.T) {
	s, _ := server(t, 10*time.Second)
	for _, path := range []string{"/health", "/forms/libreoffice/convert"} {
		resp, err := http.Get(s.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if string(b) != "gotenberg "+path {
			t.Errorf("%s: %q", path, b)
		}
	}
}

func TestAMacroMustSave(t *testing.T) {
	s, _ := server(t, 10*time.Second)
	code, body, _ := send(t, s, "/forms/kingo/macro/RecalculateAndSave", "files", "same.xlsx", "cells\n")
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "did not save") {
		t.Errorf("a file the macro did not save: %d %q", code, body)
	}
}

func TestTooLongIsStopped(t *testing.T) {
	s, _ := server(t, time.Second)
	start := time.Now()
	code, body, _ := send(t, s, "/forms/kingo/macro/RecalculateAndSave", "files", "slow.xlsx", "cells\n")
	if code != http.StatusGatewayTimeout || time.Since(start) > 15*time.Second {
		t.Errorf("a LibreOffice that takes too long: %d %q after %s", code, body, time.Since(start))
	}
}

func TestTheFileStaysInItsFolder(t *testing.T) {
	s, work := server(t, 10*time.Second)
	code, body, file := send(t, s, "/forms/kingo/macro/RecalculateAndSave", "files", "../../out.xlsx", "cells\n")
	if code != http.StatusOK || !strings.Contains(file, "filename=out.xlsx") {
		t.Errorf("a name with folders: %d %q %q", code, body, file)
	}
	for _, d := range []string{work, filepath.Dir(work)} {
		if _, err := os.Stat(filepath.Join(d, "out.xlsx")); err == nil {
			t.Errorf("the file landed in %s", d)
		}
	}
}

func TestWhatIsNoFile(t *testing.T) {
	s, _ := server(t, 10*time.Second)
	if code, body, _ := send(t, s, "/forms/kingo/macro/RecalculateAndSave", "other", "book.xlsx", "cells\n"); code != http.StatusBadRequest || !strings.Contains(body, "field files") {
		t.Errorf("no field files: %d %q", code, body)
	}
	if code, body, _ := send(t, s, "/forms/kingo/macro/RecalculateAndSave", "files", "book.xlsx", strings.Repeat("x", 2<<10)); code != http.StatusRequestEntityTooLarge {
		t.Errorf("too large: %d %q", code, body)
	}
}
