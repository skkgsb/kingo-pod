// Command kingo-office is LibreOffice for kingo-pod's agents (part S;
// Frank, 15 Dec 2026): Gotenberg as part P runs it, for PDFs, and in
// front of it what Gotenberg cannot do. Anthropic's office skills
// (anthropics/skills, Apache-2.0) run LibreOffice with a macro of theirs:
// the xlsx skill's recalc.py recalculates a workbook (RecalculateAndSave),
// the docx skill's accept_changes.py accepts tracked changes
// (AcceptAllTrackedChanges). Both skills also turn an old .doc or .ppt
// into .docx or .pptx. Gotenberg answers only with PDFs, and a request
// can set nothing of LibreOffice's.
//
// So this program listens on Gotenberg's port, 3000, starts Gotenberg
// (its command line is this program's arguments) on 3001 inside the
// container, and passes it every request but these two:
//
//	POST /forms/kingo/macro/{name}      a file, run through one of the two macros
//	POST /forms/kingo/convert/{format}  a file, turned into docx, pptx or xlsx
//
// Both take the file in the form field files, as Gotenberg does, and send
// the result back. Each runs a LibreOffice of its own, one at a time, on
// a copy of a profile that holds this program's two macros: a request
// names a macro, it never sends one. Its files stay in /tmp only while it
// runs.
package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// gotenbergPort is Gotenberg's port inside the container, behind this
// program's.
const gotenbergPort = "3001"

// macros are the two a request may name, the skills' names.
var macros = []string{"RecalculateAndSave", "AcceptAllTrackedChanges"}

// formats are what convert makes: the skills' way for .doc and .ppt.
var formats = []string{"docx", "pptx", "xlsx"}

// module is Standard.Module1 of the profile's Basic, with the two macros
// as the skills write them (recalc.py, accept_changes.py); script is its
// library's list of modules.
const module = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE script:module PUBLIC "-//OpenOffice.org//DTD OfficeDocument 1.0//EN" "module.dtd">
<script:module xmlns:script="http://openoffice.org/2000/script" script:name="Module1" script:language="StarBasic">
Sub RecalculateAndSave()
  ThisComponent.calculateAll()
  ThisComponent.store()
  ThisComponent.close(True)
End Sub

Sub AcceptAllTrackedChanges()
  Dim frame As Object
  Dim dispatcher As Object
  frame = ThisComponent.CurrentController.Frame
  dispatcher = createUnoService("com.sun.star.frame.DispatchHelper")
  dispatcher.executeDispatch(frame, ".uno:AcceptAllTrackedChanges", "", 0, Array())
  ThisComponent.store()
  ThisComponent.close(True)
End Sub
</script:module>
`

const script = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE library:library PUBLIC "-//OpenOffice.org//DTD OfficeDocument 1.0//EN" "library.dtd">
<library:library xmlns:library="http://openoffice.org/2000/library" library:name="Standard" library:readonly="false" library:passwordprotected="false">
 <library:element library:name="Module1"/>
</library:library>
`

// office runs LibreOffice for the two routes.
type office struct {
	soffice string        // LibreOffice's program
	work    string        // where each request's folder goes
	timeout time.Duration // the most one request may take
	maxFile int64         // the largest file a request may send
	// jobs lets one of kingo-office's LibreOffice runs go at a time.
	// Gotenberg's own LibreOffice runs beside it, in the same container
	// and its memory.
	jobs chan struct{}
	// template is the profile with the macros, made at the start (warm),
	// or at the first request if that failed; only while holding jobs.
	template string
}

func (o *office) routes(gotenberg http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /forms/kingo/macro/{name}", o.macro)
	mux.HandleFunc("POST /forms/kingo/convert/{format}", o.convert)
	mux.Handle("/", gotenberg)
	return mux
}

func (o *office) macro(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !slices.Contains(macros, name) {
		http.Error(w, fmt.Sprintf("no macro %q here: only %s", name, strings.Join(macros, " and ")), http.StatusNotFound)
		return
	}
	o.handle(w, r, "the macro "+name, func(in, _ string) ([]string, string) {
		return []string{"vnd.sun.star.script:Standard.Module1." + name + "?language=Basic&location=application", in}, in
	})
}

func (o *office) convert(w http.ResponseWriter, r *http.Request) {
	format := r.PathValue("format")
	if !slices.Contains(formats, format) {
		http.Error(w, fmt.Sprintf("no format %q here: only %s (a PDF: /forms/libreoffice/convert)", format, strings.Join(formats, ", ")), http.StatusNotFound)
		return
	}
	o.handle(w, r, "the turn into "+format, func(in, out string) ([]string, string) {
		stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
		return []string{"--convert-to", format, "--outdir", out, in}, filepath.Join(out, stem+"."+format)
	})
}

// handle runs one request: its file into a folder of its own, LibreOffice
// on it with what args gives (the file, a folder for what it makes), and
// back the file that args names. A macro changes the file itself: then
// LibreOffice must have saved it.
func (o *office) handle(w http.ResponseWriter, r *http.Request, what string, args func(in, out string) ([]string, string)) {
	// the time limit starts when it is this request's turn; until then it
	// waits as long as the client does
	select {
	case o.jobs <- struct{}{}:
		defer func() { <-o.jobs }()
	case <-r.Context().Done():
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), o.timeout)
	defer cancel()
	dir, err := os.MkdirTemp(o.work, "job-")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(dir)

	r.Body = http.MaxBytesReader(w, r.Body, o.maxFile)
	in, err := receive(r, filepath.Join(dir, "in"))
	if err != nil {
		code := http.StatusBadRequest
		if _, big := errors.AsType[*http.MaxBytesError](err); big {
			code = http.StatusRequestEntityTooLarge
		}
		http.Error(w, err.Error(), code)
		return
	}
	profile, err := o.profile(ctx, dir)
	if err != nil {
		log.Printf("%s: %v", what, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	argv, result := args(in, filepath.Join(dir, "out"))
	before, _ := os.Stat(in)
	out, err := o.run(ctx, dir, profile, argv...)
	switch {
	case err != nil && ctx.Err() != nil:
		log.Printf("%s %s: stopped after %s", what, filepath.Base(in), o.timeout)
		http.Error(w, fmt.Sprintf("LibreOffice took longer than %s with %s and was stopped", o.timeout, filepath.Base(in)), http.StatusGatewayTimeout)
		return
	case err != nil:
		log.Printf("%s %s: %v: %s", what, filepath.Base(in), err, out)
		http.Error(w, fmt.Sprintf("LibreOffice failed at %s with %s (%v): %s", what, filepath.Base(in), err, out), http.StatusUnprocessableEntity)
		return
	}
	after, err := os.Stat(result)
	if err == nil && result == in && before != nil && after.ModTime().Equal(before.ModTime()) && after.Size() == before.Size() {
		err = errors.New("it did not save the file")
	}
	if err != nil {
		log.Printf("%s %s: %v: %s", what, filepath.Base(in), err, out)
		http.Error(w, fmt.Sprintf("LibreOffice made nothing of %s with %s: %v. %s", filepath.Base(in), what, err, out), http.StatusUnprocessableEntity)
		return
	}
	f, err := os.Open(result)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()
	log.Printf("%s %s: done", what, filepath.Base(in))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": filepath.Base(result)}))
	io.Copy(w, f)
}

// receive saves the request's file (the form field files) in dir, under
// its own name without any folder (multipart's FileName drops it).
func receive(r *http.Request, dir string) (string, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return "", fmt.Errorf("the request holds no form with a file: %w", err)
	}
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return "", errors.New("the request has no file in the form field files")
		}
		if err != nil {
			return "", err
		}
		name := p.FileName()
		if p.FormName() != "files" || name == "" {
			continue
		}
		if name == "." || name == ".." || name == "/" {
			return "", fmt.Errorf("%q is no file's name", name)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		path := filepath.Join(dir, name)
		f, err := os.Create(path)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(f, p)
		return path, errors.Join(err, f.Close())
	}
}

// profile copies the profile with the macros into dir, making it first
// if the start could not.
func (o *office) profile(ctx context.Context, dir string) (string, error) {
	if o.template == "" {
		if err := o.makeTemplate(ctx, dir); err != nil {
			return "", err
		}
	}
	p := filepath.Join(dir, "profile")
	return p, os.CopyFS(p, os.DirFS(o.template))
}

// makeTemplate makes the profile with the macros, LibreOffice running in
// dir: LibreOffice makes a profile with an empty Module1, which the macros
// replace, as the skills do.
func (o *office) makeTemplate(ctx context.Context, dir string) error {
	t := filepath.Join(o.work, "kingo-office-profile")
	if err := os.RemoveAll(t); err != nil {
		return err
	}
	out, err := o.run(ctx, dir, t, "--terminate_after_init")
	basic := filepath.Join(t, "user", "basic", "Standard")
	if _, serr := os.Stat(basic); serr != nil {
		return fmt.Errorf("LibreOffice made no profile (%v): %s", cmp.Or(err, serr), out)
	}
	if err := errors.Join(
		os.WriteFile(filepath.Join(basic, "Module1.xba"), []byte(module), 0o644),
		os.WriteFile(filepath.Join(basic, "script.xlb"), []byte(script), 0o644),
	); err != nil {
		return err
	}
	o.template = t
	return nil
}

// warm makes the template at the start, while Gotenberg starts too, so
// that a request starts LibreOffice once, not twice: the skills wait 30 s
// for it, and accept_changes.py then says it succeeded all the same.
func (o *office) warm() {
	o.jobs <- struct{}{}
	defer func() { <-o.jobs }()
	ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
	defer cancel()
	dir, err := os.MkdirTemp(o.work, "job-")
	if err == nil {
		defer os.RemoveAll(dir)
		err = o.makeTemplate(ctx, dir)
	}
	if err != nil {
		log.Printf("the profile with the macros: %v (the first request tries again)", err)
	}
}

// run runs LibreOffice with the profile and args, in dir, which is also its
// home, and kills it with all it started when ctx ends.
func (o *office) run(ctx context.Context, dir, profile string, args ...string) ([]byte, error) {
	profileURL := (&url.URL{Scheme: "file", Path: profile}).String()
	cmd := exec.CommandContext(ctx, o.soffice, slices.Concat([]string{"--headless", "--norestore", "--nologo",
		"--nodefault", "--nolockcheck", "-env:UserInstallation=" + profileURL}, args)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "HOME="+dir, "SAL_USE_VCLPLUGIN=svp")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	return cmd.CombinedOutput()
}

func main() {
	log.SetFlags(0)
	log.SetPrefix("kingo-office: ")
	if len(os.Args) < 2 {
		log.Fatal("give it Gotenberg's command line: kingo-office gotenberg [flags]")
	}
	gotenberg := exec.Command(os.Args[1], append(os.Args[2:], "--api-port="+gotenbergPort)...)
	gotenberg.Stdout, gotenberg.Stderr = os.Stdout, os.Stderr
	if err := gotenberg.Start(); err != nil {
		log.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- gotenberg.Wait() }()

	o := &office{
		soffice: cmp.Or(os.Getenv("LIBREOFFICE_BIN_PATH"), "soffice"), // soffice.bin, as Gotenberg's image sets it
		work:    os.TempDir(),
		timeout: 300 * time.Second, // as kp's --api-timeout for Gotenberg
		maxFile: 200 << 20,
		jobs:    make(chan struct{}, 1),
	}
	go o.warm()
	back := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: "127.0.0.1:" + gotenbergPort})
	srv := &http.Server{Addr: ":3000", Handler: o.routes(back), ReadHeaderTimeout: time.Minute}
	go func() {
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			log.Print(err)
			gotenberg.Process.Signal(syscall.SIGTERM)
		}
	}()

	// podman stop reaches tini, tini this program, this program Gotenberg;
	// when Gotenberg ends, so does the container
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	var err error
	select {
	case s := <-stop:
		gotenberg.Process.Signal(s)
		err = <-ended
	case err = <-ended:
	}
	srv.Close()
	if err != nil {
		log.Fatalf("Gotenberg ended: %v", err)
	}
}
