//go:build sandbox && libreoffice

// The files for part S's probes (LO6 to LO9): a workbook with a stale
// value and a formula error, a document with tracked changes, an old .doc,
// and Anthropic's office skills at a fixed commit, as the agents run them.
package sandbox

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/fetch"
	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
)

// skillsCommit is anthropics/skills (Apache-2.0) at 4 Dec 2026: the xlsx
// skill's recalc.py and the docx skill's accept_changes.py, with their
// scripts/office/soffice.py.
const skillsCommit = "c82f95bc9d46711013adb11f692bcd915f559ce0"

// zipOf is a zip of the files, name and content, in this order.
func zipOf(t *testing.T, files ...[2]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range files {
		w, err := zw.Create(f[0])
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, f[1])
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const xmlHead = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// ooxml is an Office Open XML package of the parts, name and content:
// main, the first, is the document's, and types gives each part its
// content type.
func ooxml(t *testing.T, types map[string]string, parts ...[2]string) []byte {
	ct := xmlHead + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>`
	for _, part := range parts {
		if typ, ok := types[part[0]]; ok {
			ct += `<Override PartName="/` + part[0] + `" ContentType="` + typ + `"/>`
		}
	}
	rels := xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
		`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="` + parts[0][0] + `"/>` +
		`</Relationships>`
	return zipOf(t, append([][2]string{{"[Content_Types].xml", ct + `</Types>`}, {"_rels/.rels", rels}}, parts...)...)
}

// book is a workbook of one sheet: A1 2, A2 3, A3 =A1+A2 with the value
// a3, and A4 =1/0 with the value a4: none for "", an error cell for one
// that starts with #.
func book(t *testing.T, a3, a4 string) []byte {
	a4cell := `<c r="A4"><f>1/0</f></c>`
	if strings.HasPrefix(a4, "#") {
		a4cell = `<c r="A4" t="e"><f>1/0</f><v>` + a4 + `</v></c>`
	}
	sheet := xmlHead + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>` +
		`<row r="1"><c r="A1"><v>2</v></c></row><row r="2"><c r="A2"><v>3</v></c></row>` +
		`<row r="3"><c r="A3"><f>A1+A2</f><v>` + a3 + `</v></c></row><row r="4">` + a4cell + `</row>` +
		`</sheetData></worksheet>`
	return ooxml(t, map[string]string{
		"xl/workbook.xml":          "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml",
		"xl/worksheets/sheet1.xml": "application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml",
	},
		[2]string{"xl/workbook.xml", xmlHead + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" ` +
			`xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="Sheet1" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		[2]string{"xl/_rels/workbook.xml.rels", xmlHead + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`</Relationships>`},
		[2]string{"xl/worksheets/sheet1.xml", sheet},
	)
}

// document is a .docx of one paragraph: "Kept text, " and the runs in
// body (w:r, w:ins, w:del).
func document(t *testing.T, body string) []byte {
	return ooxml(t, map[string]string{
		"word/document.xml": "application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml",
	},
		[2]string{"word/document.xml", xmlHead + `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
			`<w:p><w:r><w:t xml:space="preserve">Kept text, </w:t></w:r>` + body + `</w:p></w:body></w:document>`},
	)
}

// tracked are the changes of changes.docx: "new words" put in, "old
// words" taken out; accepted is what stays of them.
const (
	tracked = `<w:ins w:id="1" w:author="kingo" w:date="2026-12-15T00:00:00Z"><w:r><w:t>new words</w:t></w:r></w:ins>` +
		`<w:del w:id="2" w:author="kingo" w:date="2026-12-15T00:00:00Z"><w:r><w:delText>old words</w:delText></w:r></w:del>`
	accepted = `<w:r><w:t>new words</w:t></w:r>`
)

// checkPy reads the probes' results back, one line each.
const checkPy = `import re, sys, zipfile
what = sys.argv[1]
if what == "book":
    s = zipfile.ZipFile("book.xlsx").read("xl/worksheets/sheet1.xml").decode()
    m = re.search(r'<c r="A3"[^>]*>(?:(?!</c>).)*?<v>([^<]*)</v>', s, re.S)
    print("A3=" + (m.group(1) if m else "none"))
elif what == "accepted":
    s = zipfile.ZipFile("out/accepted.docx").read("word/document.xml").decode()
    print("INS=%d DEL=%d NEW=%d OLD=%d" % (s.count("<w:ins "), s.count("<w:del "), s.count("new words"), s.count("old words")))
elif what == "old":
    print("DOCX" if "word/document.xml" in zipfile.ZipFile("out/old.docx").namelist() else "NO DOCX")
`

// officeFiles writes the probes' files into the project: the workbook
// with A3 stale (99) and A4 without a value, changes.docx, check.py, and
// the two skills' scripts. old.doc, which needs LibreOffice outside the
// sandbox, comes from runnerSoffice.
func officeFiles(t *testing.T, project string) {
	t.Helper()
	writeFiles(t, project, map[string][]byte{
		"book.xlsx":    book(t, "99", ""),
		"changes.docx": document(t, tracked),
		"check.py":     []byte(checkPy),
	})
	fetchSkills(t, project)
}

// writeFiles writes the files, by name, into dir.
func writeFiles(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// fetchSkills puts scripts/ of the xlsx and the docx skill at
// skillsCommit into the project's skills/.
func fetchSkills(t *testing.T, project string) {
	t.Helper()
	body, _, err := fetch.Open(t.Context(), http.DefaultClient, "https://codeload.github.com/anthropics/skills/tar.gz/"+skillsCommit)
	if err != nil {
		t.Fatalf("anthropics/skills at %s: %v", skillsCommit, err)
	}
	defer body.Close()
	gz, err := gzip.NewReader(body)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	n := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		_, name, _ := strings.Cut(h.Name, "/") // the archive's top folder
		if h.Typeflag != tar.TypeReg || !(strings.HasPrefix(name, "skills/xlsx/scripts/") || strings.HasPrefix(name, "skills/docx/scripts/")) {
			continue
		}
		if err := fsx.Write(filepath.Join(project, filepath.FromSlash(name)), tr, 0o644, 0o755); err != nil {
			t.Fatal(err)
		}
		n++
	}
	for _, need := range []string{"skills/xlsx/scripts/recalc.py", "skills/docx/scripts/accept_changes.py", "skills/xlsx/scripts/office/soffice.py"} {
		if _, err := os.Stat(filepath.Join(project, need)); err != nil {
			t.Fatalf("anthropics/skills at %s has no %s (%d files)", skillsCommit, need, n)
		}
	}
}

// oldDoc is a text of one paragraph as one XML file (flat ODF), which
// LibreOffice turns into old.doc outside the sandbox (runnerSoffice).
const oldDoc = `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0"
 xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0"
 office:version="1.3" office:mimetype="application/vnd.oasis.opendocument.text">
 <office:body><office:text><text:p>An old document</text:p></office:text></office:body>
</office:document>
`
