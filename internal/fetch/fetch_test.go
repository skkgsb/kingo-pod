package fetch

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func tgz(t *testing.T, name string, body []byte) []byte {
	return treeTgz(t, []entry{{name: "README", body: "hi", mode: 0o644}, {name: name, body: string(body), mode: 0o755}})
}

func zipped(t *testing.T, name string, body []byte) []byte {
	return treeZip(t, []entry{{name: name, body: string(body), mode: 0o755}})
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

func serve(t *testing.T, files map[string][]byte) (*httptest.Server, *int) {
	hits := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		b, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return srv, hits
}

func TestGetArchivesAndPlain(t *testing.T) {
	prog := []byte("#!/bin/sh\necho nono\n")
	tarball := tgz(t, "nono-v0.82.0-aarch64-apple-darwin/nono", prog)
	zipfile := zipped(t, "opencode", prog)
	srv, hits := serve(t, map[string][]byte{"/nono.tar.gz": tarball, "/oc.zip": zipfile, "/claude": prog})
	share, cache := t.TempDir(), t.TempDir()
	ctx := context.Background()

	items := []Item{
		{Name: "nono", Version: "0.82.0", URL: srv.URL + "/nono.tar.gz", SHA256: sum(tarball), Member: "nono-v0.82.0-aarch64-apple-darwin/nono"},
		{Name: "opencode", Version: "2.4.2", URL: srv.URL + "/oc.zip", SHA256: sum(zipfile), Member: "opencode"},
		{Name: "claude", Version: "2.1.340", URL: srv.URL + "/claude", SHA256: sum(prog)},
	}
	for _, it := range items {
		p, err := Get(ctx, srv.Client(), it, share, cache)
		if err != nil {
			t.Fatalf("%s: %v", it.Name, err)
		}
		got, _ := os.ReadFile(p)
		fi, _ := os.Stat(p)
		if !bytes.Equal(got, prog) || fi.Mode().Perm() != 0o755 {
			t.Errorf("%s: %q %v", it.Name, got, fi.Mode())
		}
		if !it.Have(share) {
			t.Errorf("%s: Have is false after Get", it.Name)
		}
	}
	before := *hits
	if _, err := Get(ctx, srv.Client(), items[0], share, cache); err != nil || *hits != before {
		t.Errorf("second Get downloaded again: %v, hits %d → %d", err, before, *hits)
	}
	if left, _ := os.ReadDir(cache); len(left) != 0 {
		t.Errorf("downloads left in the cache: %v", left)
	}
}

func TestGetRejectsWrongChecksum(t *testing.T) {
	prog := []byte("evil")
	srv, _ := serve(t, map[string][]byte{"/claude": prog})
	share := t.TempDir()
	it := Item{Name: "claude", Version: "1", URL: srv.URL + "/claude", SHA256: strings.Repeat("0", 64)}
	_, err := Get(context.Background(), srv.Client(), it, share, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "threw it away") {
		t.Fatalf("err %v", err)
	}
	if _, err := os.Stat(it.Program(share)); err == nil {
		t.Error("a file with the wrong checksum was installed")
	}
}

// The version before stays, for a session that still runs from it; older
// ones go.
func TestGetRemovesOldVersions(t *testing.T) {
	prog := []byte("x")
	srv, _ := serve(t, map[string][]byte{"/c": prog})
	share := t.TempDir()
	older := filepath.Join(share, "claude", "2.1.0")
	before := filepath.Join(share, "claude", "2.1.1")
	os.MkdirAll(older, 0o755)
	os.MkdirAll(before, 0o755)
	os.Chtimes(older, time.Now().Add(-48*time.Hour), time.Now().Add(-48*time.Hour))
	it := Item{Name: "claude", Version: "2.1.2", URL: srv.URL + "/c", SHA256: sum(prog)}
	if _, err := Get(context.Background(), srv.Client(), it, share, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(older); err == nil {
		t.Error("the older version is still there")
	}
	if _, err := os.Stat(before); err != nil {
		t.Error("the version before went")
	}
}

func TestOpen(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Date", "Tue, 02 Mar 2027 11:40:00 GMT")
		w.Header().Set("Age", "290")
		if r.URL.Path == "/gone" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("hi"))
	}))
	defer srv.Close()
	want := time.Date(2027, 3, 2, 11, 44, 50, 0, time.UTC)
	body, date, err := Open(context.Background(), srv.Client(), srv.URL+"/x")
	if err != nil || !date.Equal(want) {
		t.Fatalf("%v %v", date, err)
	}
	body.Close()
	if _, date, err := Open(context.Background(), srv.Client(), srv.URL+"/gone"); err == nil || !strings.Contains(err.Error(), "answered with the error 404") || !date.Equal(want) {
		t.Errorf("gone: %v %v", date, err)
	}
	file := filepath.Join(t.TempDir(), "a b")
	os.WriteFile(file, []byte("x"), 0o644)
	for _, src := range []string{"file://" + file, "file:" + file} {
		body, _, err := Open(context.Background(), nil, src)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		body.Close()
	}
}

func TestGetMissingMemberAndNoURL(t *testing.T) {
	tarball := tgz(t, "other", []byte("x"))
	srv, _ := serve(t, map[string][]byte{"/n.tar.gz": tarball})
	it := Item{Name: "nono", Version: "1", URL: srv.URL + "/n.tar.gz", SHA256: sum(tarball), Member: "nono"}
	if _, err := Get(context.Background(), srv.Client(), it, t.TempDir(), t.TempDir()); err == nil {
		t.Error("archive without the program accepted")
	}
	if _, err := Get(context.Background(), srv.Client(), Item{Name: "x", Version: "1"}, t.TempDir(), t.TempDir()); err == nil {
		t.Error("item without URL accepted")
	}
}

// entry is one file of a test archive: a link when link is set, a hard
// link (tgz only) when hard is set.
type entry struct {
	name, body, link, hard string
	mode                   int64
}

func treeZip(t *testing.T, files []entry) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range files {
		h := &zip.FileHeader{Name: f.name, Method: zip.Deflate}
		mode := os.FileMode(f.mode)
		body := f.body
		if f.link != "" {
			mode, body = os.ModeSymlink|0o777, f.link
		}
		h.SetMode(mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	return b.Bytes()
}

func treeTgz(t *testing.T, files []entry) []byte {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for _, f := range files {
		h := &tar.Header{Name: f.name, Mode: f.mode, Size: int64(len(f.body)), Typeflag: tar.TypeReg}
		switch {
		case f.link != "":
			h.Typeflag, h.Linkname, h.Size = tar.TypeSymlink, f.link, 0
		case f.hard != "":
			h.Typeflag, h.Linkname, h.Size = tar.TypeLink, f.hard, 0
		}
		tw.WriteHeader(h)
		tw.Write([]byte(f.body))
	}
	tw.Close()
	gz.Close()
	return b.Bytes()
}

// A whole folder: the browser with its libraries (zip), an npm package (tgz).
func TestGetTree(t *testing.T) {
	browser := treeZip(t, []entry{
		{name: "chrome-headless-shell-mac-arm64/chrome-headless-shell", body: "#!/bin/sh\n", mode: 0o755},
		{name: "chrome-headless-shell-mac-arm64/libEGL.dylib", body: "lib", mode: 0o755},
		{name: "chrome-headless-shell-mac-arm64/resources/a/b.js", body: "js", mode: 0o644},
		{name: "chrome-headless-shell-mac-arm64/current", link: "resources/a"},
		{name: "elsewhere/README", body: "not kept", mode: 0o644},
	})
	pkg := treeTgz(t, []entry{
		{name: "package/package.json", body: `{"name":"playwright-core"}`, mode: 0o644},
		{name: "package/lib/server/x.js", body: "x", mode: 0o644},
	})
	srv, _ := serve(t, map[string][]byte{"/b.zip": browser, "/p.tgz": pkg})
	share := t.TempDir()
	b := Item{Name: "browser", Version: "159", URL: srv.URL + "/b.zip", SHA256: sum(browser),
		Tree: "chrome-headless-shell-mac-arm64", Main: "chrome-headless-shell"}
	got, err := Get(context.Background(), srv.Client(), b, share, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if got != filepath.Join(share, "browser", "159", "chrome-headless-shell") || !b.Have(share) {
		t.Errorf("program %s, have %v", got, b.Have(share))
	}
	dir := b.Dir(share)
	if data, _ := os.ReadFile(filepath.Join(dir, "current", "b.js")); string(data) != "js" {
		t.Errorf("the link inside: %q", data)
	}
	if fi, _ := os.Stat(filepath.Join(dir, "libEGL.dylib")); fi == nil || fi.Mode().Perm() != 0o755 {
		t.Errorf("the mode of a library: %v", fi)
	}
	if _, err := os.Stat(filepath.Join(dir, "README")); err == nil {
		t.Error("a file outside the folder was kept")
	}
	if left, _ := filepath.Glob(filepath.Join(share, "browser", ".159-*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}

	p := Item{Name: "playwright", Version: "1.65.1", URL: srv.URL + "/p.tgz", SHA256: sum(pkg),
		Tree: "package", Into: "node_modules/playwright-core", Main: "node_modules/playwright-core/package.json", Data: true}
	if _, err := Get(context.Background(), srv.Client(), p, share, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if !p.Have(share) {
		t.Error("playwright-core is not there")
	}
	if _, err := os.Stat(filepath.Join(p.Dir(share), "node_modules", "playwright-core", "lib", "server", "x.js")); err != nil {
		t.Error(err)
	}
}

// pnpm's archive has no folder at its top and holds hard links; Node.js's
// links bin/npm to ../lib/node_modules/npm/bin/npm-cli.js (part T).
func TestGetTreeWholeArchiveAndLinks(t *testing.T) {
	pnpm := treeTgz(t, []entry{
		{name: "pnpm", body: "#!/bin/sh\n", mode: 0o755},
		{name: "dist/node_modules/nopt/LICENSE", body: "ISC", mode: 0o644},
		{name: "dist/node_modules/semver/LICENSE", hard: "dist/node_modules/nopt/LICENSE"},
	})
	node := treeTgz(t, []entry{
		{name: "node-v26/bin/npm", link: "../lib/node_modules/npm/bin/npm-cli.js"},
		{name: "node-v26/bin/node", body: "#!/bin/sh\n", mode: 0o755},
		{name: "node-v26/lib/node_modules/npm/bin/npm-cli.js", body: "npm", mode: 0o755},
	})
	srv, _ := serve(t, map[string][]byte{"/pnpm.tgz": pnpm, "/node.tgz": node})
	share := t.TempDir()
	p := Item{Name: "pnpm", Version: "12", URL: srv.URL + "/pnpm.tgz", SHA256: sum(pnpm), Tree: ".", Main: "pnpm"}
	if got, err := Get(context.Background(), srv.Client(), p, share, t.TempDir()); err != nil || got != filepath.Join(share, "pnpm", "12", "pnpm") {
		t.Fatalf("%s %v", got, err)
	}
	a, _ := os.Stat(filepath.Join(p.Dir(share), "dist", "node_modules", "nopt", "LICENSE"))
	b, _ := os.Stat(filepath.Join(p.Dir(share), "dist", "node_modules", "semver", "LICENSE"))
	if a == nil || b == nil || !os.SameFile(a, b) {
		t.Errorf("the hard link: %v %v", a, b)
	}
	n := Item{Name: "node", Version: "26", URL: srv.URL + "/node.tgz", SHA256: sum(node), Tree: "node-v26", Main: "bin/node"}
	if _, err := Get(context.Background(), srv.Client(), n, share, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(filepath.Join(n.Dir(share), "bin", "npm")); string(data) != "npm" || !n.Have(share) {
		t.Errorf("npm through its link: %q, have %v", data, n.Have(share))
	}
}

// Names and links that lead out of the folder stop the unpacking; nothing
// is left.
func TestGetTreeRefusesWaysOut(t *testing.T) {
	for name, files := range map[string][]entry{
		"dot-dot":       {{name: "pkg/../../evil", body: "x", mode: 0o644}, {name: "pkg/main", body: "m", mode: 0o755}},
		"absolute link": {{name: "pkg/main", body: "m", mode: 0o755}, {name: "pkg/l", link: "/etc"}},
		"link up":       {{name: "pkg/main", body: "m", mode: 0o755}, {name: "pkg/l", link: "../../x"}},
		// each link stays inside on paper, together they lead out (/code-review, 30 Nov)
		"chain of links": {{name: "pkg/main", body: "m", mode: 0o755}, {name: "pkg/x/y", link: ".."},
			{name: "pkg/z", link: "x/y/.."}, {name: "pkg/z/evil", body: "x", mode: 0o644}},
		// a link with .. is made last, and must stay in as os.Root follows it
		"up from a linked folder": {{name: "pkg/main", body: "m", mode: 0o755}, {name: "pkg/deep/er/f", body: "f", mode: 0o644},
			{name: "pkg/s", link: "deep/er"}, {name: "pkg/s/t", link: "../../.."}},
		"up to nothing":     {{name: "pkg/main", body: "m", mode: 0o755}, {name: "pkg/bin/npm", link: "../lib/npm-cli.js"}},
		"up and down again": {{name: "pkg/main", body: "m", mode: 0o755}, {name: "pkg/bin/x", link: "../a/../../evil"}},
	} {
		for _, kind := range []string{"zip", "tgz"} {
			var data []byte
			url := "/a." + kind
			if kind == "zip" {
				data = treeZip(t, files)
			} else {
				data = treeTgz(t, files)
			}
			srv, _ := serve(t, map[string][]byte{url: data})
			share := t.TempDir()
			it := Item{Name: "x", Version: "1", URL: srv.URL + url, SHA256: sum(data), Tree: "pkg", Main: "main"}
			if _, err := Get(context.Background(), srv.Client(), it, share, t.TempDir()); err == nil || !strings.Contains(err.Error(), "of its folder") {
				t.Errorf("%s (%s): %v", name, kind, err)
			}
			for _, outside := range []string{filepath.Join(filepath.Dir(share), "evil"), filepath.Join(share, "evil"), filepath.Join(share, "x", "evil")} {
				if _, err := os.Stat(outside); err == nil {
					t.Errorf("%s (%s): a file outside: %s", name, kind, outside)
				}
			}
			if left, _ := os.ReadDir(filepath.Join(share, "x")); len(left) != 0 && !(len(left) == 1 && left[0].Name() == ".lock") {
				t.Errorf("%s (%s): left %v", name, kind, left)
			}
		}
	}
}

// A hard link to something that is no file of the folder before it stops
// the unpacking.
func TestGetTreeRefusesHardLinks(t *testing.T) {
	for name, files := range map[string][]entry{
		"outside":   {{name: "pkg/main", body: "m", mode: 0o755}, {name: "other/f", body: "f", mode: 0o644}, {name: "pkg/h", hard: "other/f"}},
		"up":        {{name: "pkg/main", body: "m", mode: 0o755}, {name: "pkg/h", hard: "pkg/../../etc/passwd"}},
		"to a link": {{name: "pkg/main", body: "m", mode: 0o755}, {name: "pkg/l", link: "main"}, {name: "pkg/h", hard: "pkg/l"}},
		"not yet":   {{name: "pkg/h", hard: "pkg/main"}, {name: "pkg/main", body: "m", mode: 0o755}},
	} {
		data := treeTgz(t, files)
		srv, _ := serve(t, map[string][]byte{"/a.tgz": data})
		share := t.TempDir()
		it := Item{Name: "x", Version: "1", URL: srv.URL + "/a.tgz", SHA256: sum(data), Tree: "pkg", Main: "main"}
		if _, err := Get(context.Background(), srv.Client(), it, share, t.TempDir()); err == nil || !strings.Contains(err.Error(), "hard link") {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := os.Stat(it.Dir(share)); err == nil {
			t.Errorf("%s: the folder is there", name)
		}
	}
}

// A download that stops bringing data ends after a while, not after the
// whole time kingo allows (a Wi-Fi that hangs; /code-review, 30 Nov).
func TestDownloadStalls(t *testing.T) {
	old := stall
	stall = 200 * time.Millisecond
	t.Cleanup(func() { stall = old })
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("a bit"))
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	start := time.Now()
	_, err := Download(context.Background(), srv.Client(), Item{Name: "x", URL: srv.URL, SHA256: strings.Repeat("0", 64)}, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "the server sent nothing for a minute") || time.Since(start) > 5*time.Second {
		t.Errorf("%v after %v", err, time.Since(start))
	}
}

// A program larger than kingo allows is refused, not cut short.
func TestInstallRefusesTooLarge(t *testing.T) {
	big := filepath.Join(t.TempDir(), "big")
	f, _ := os.Create(big)
	f.Truncate(MaxSize + 1)
	f.Close()
	dest := filepath.Join(t.TempDir(), "prog")
	if err := install(big, Item{Name: "x"}, dest); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("%v", err)
	}
	if _, err := os.Stat(dest); err == nil {
		t.Error("a cut program is there")
	}
}
