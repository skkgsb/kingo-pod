package docs

import (
	"cmp"
	"flag"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
)

// The guide to the images (IMAGES-GUIDE.md) says who makes each image, what
// is in it and in which version (Frank, 30 Dec 2026: "mach nachvollziehbare
// docs"). Nobody types its tables: TestImagesGuide makes them from the files
// that decide, internal/apps/apps.toml and each folder of images/ with its
// Dockerfile and its locks, and fails when the guide has other ones. This
// writes them into the guide:
//
//	go test ./docs -run TestImagesGuide -update
var update = flag.Bool("update", false, "write the tables of IMAGES-GUIDE.md anew from the files that build the images")

const (
	imagesGuide = "IMAGES-GUIDE.md"
	// the repository on GitHub: a link of the guide must work on the website too
	repoURL = "https://github.com/skkgsb/kingo-pod/"
	// the repository of an image that kingo-pod builds, before its folder's name
	ownRepo = "ghcr.io/skkgsb/kingo-pod-"
)

// pinnedRows are the rows of the guide's first table, in its order: each
// image of apps.Pinned, with the words for its app.
var pinnedRows = []struct{ name, app string }{
	{"postgres", "PostgreSQL, with every app"},
	{"n8n", "`n8n`"},
	{"n8n-runners", "`n8n`, the runner of its Code node"},
	{"langflow", "`langflow`"},
	{"qdrant", "`qdrant`"},
	{"cloudbeaver", "`cloudbeaver`"},
	{"metabase", "`metabase`"},
	{"jupyter", "`jupyter`"},
	{"jupyter:ml", "`jupyter`, variant `ml`"},
	{"jupyter:project-packages", "`jupyter`, variant `project-packages`"},
	{"mail", "`mail`"},
	{"hermes", "`hermes`"},
	{"libreoffice", "LibreOffice for the agents"},
}

// makers says who makes an image that kingo-pod takes as it is, by its
// repository on Docker Hub.
var makers = map[string]string{
	"docker.io/pgvector/pgvector":         "the pgvector project",
	"docker.io/n8nio/n8n":                 "n8n",
	"docker.io/qdrant/qdrant":             "Qdrant",
	"docker.io/dbeaver/cloudbeaver":       "DBeaver",
	"docker.io/metabase/metabase":         "Metabase",
	"docker.io/nousresearch/hermes-agent": "Nous Research",
}

// builtImages are the images that kingo-pod builds: each folder of images/
// with the heading of its part of the guide, in the guide's order.
var builtImages = []struct{ folder, heading string }{
	{"langflow-ragas-guardrails-qdrant", "Langflow"},
	{"n8n-runners-highs-pyomo-pulp", "The code runner of n8n"},
	{"jupyter-python-julia-jump-ipopt", "Jupyter with Python and Julia"},
	{"jupyter-tensorflow-mnist", "Jupyter with TensorFlow"},
	{"jupyter-uv-project-packages", "Jupyter with the packages of the project"},
	{"mailbox-postgres-sync", "The mail service"},
	{"libreoffice-gotenberg-recalc", "LibreOffice for the agents"},
	{"document-search-docling-qwen", "The document search"},
}

// said are words of the guide's text that a build file decides: when the
// file stops saying its words, the guide's sentence is wrong.
var said = []struct{ guide, file, words string }{
	{"/opt/kingo-packages.txt", "images/mailbox-postgres-sync/Dockerfile", "apk info -v | sort > /opt/kingo-packages.txt"},
	{"org.opencontainers.image.revision", ".github/workflows/kingo2-images.yml", `--label "org.opencontainers.image.revision=$rev"`},
	{"org.opencontainers.image.source", ".github/workflows/kingo2-images.yml", `--label "org.opencontainers.image.source=$GITHUB_SERVER_URL/$GITHUB_REPOSITORY"`},
	{"`amd64`", ".github/workflows/kingo2-images.yml", `"$name@$(cat digests/amd64)" "$name@$(cat digests/arm64)"`},
}

var (
	tableLines = regexp.MustCompile(`(?m)(^\|.*\n)+`)
	listLines  = regexp.MustCompile("(?m)^```text\n(?:.*\n)*?```\n")
	headings   = regexp.MustCompile(`(?m)^#{1,6} (.+)$`)
)

func TestImagesGuide(t *testing.T) {
	b, err := os.ReadFile(imagesGuide)
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	folders, err := os.ReadDir(filepath.Join("..", "images"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		if f.IsDir() && f.Name() != "shared" && headingOf(f.Name()) == "" {
			t.Errorf("images/%s has no part in %s: give it one in builtImages and in the guide", f.Name(), imagesGuide)
		}
	}

	// what the files say, each under its heading of the guide
	type made struct {
		heading string
		lines   *regexp.Regexp
		want    string
	}
	all := []made{
		{"## The images", tableLines, pinnedTable(t)},
		{"## Check an image on your laptop", listLines, pinnedList()},
	}
	for _, b := range builtImages {
		all = append(all, made{"### " + b.heading, tableLines, partsTable(t, b.folder)})
	}
	changed := false
	for _, m := range all {
		start, end, ok := under(doc, m.heading, m.lines)
		switch {
		case !ok:
			t.Errorf("%s has no table or list under %q", imagesGuide, m.heading)
		case doc[start:end] == m.want:
		case *update:
			doc, changed = doc[:start]+m.want+doc[end:], true
		default:
			t.Errorf("%s, under %q: not what the files that build the images say.\n%s\nWrite the guide's tables anew with: go test ./docs -run TestImagesGuide -update",
				imagesGuide, m.heading, firstDifference(doc[start:end], m.want))
		}
	}
	if changed {
		if err := os.WriteFile(imagesGuide, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, s := range said {
		file, err := os.ReadFile(filepath.Join("..", s.file))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(doc, s.guide) {
			t.Errorf("%s no longer says %q: take its line out of said", imagesGuide, s.guide)
		}
		if !strings.Contains(string(file), s.words) {
			t.Errorf("%s says %q, but %s no longer has %q", imagesGuide, s.guide, s.file, s.words)
		}
	}

	// Each link goes somewhere: to a heading of this guide or of another
	// (the website's build stops at any other), or to a file of the
	// repository.
	for _, m := range regexp.MustCompile(`\]\(([\w.-]+\.md)?#([^)]+)\)`).FindAllStringSubmatch(doc, -1) {
		file, in := cmp.Or(m[1], imagesGuide), doc
		if file != imagesGuide {
			b, err := os.ReadFile(file)
			if err != nil {
				t.Errorf("%s links to %s: %v", imagesGuide, file, err)
				continue
			}
			in = string(b)
		}
		if !slices.ContainsFunc(headings.FindAllStringSubmatch(in, -1), func(h []string) bool { return slug(h[1]) == m[2] }) {
			t.Errorf("%s links to %s#%s, which is no heading there", imagesGuide, m[1], m[2])
		}
	}
	for _, m := range regexp.MustCompile(regexp.QuoteMeta(repoURL)+`(?:blob|tree)/main/([^)\s#]+)`).FindAllStringSubmatch(doc, -1) {
		if _, err := os.Stat(filepath.Join("..", filepath.FromSlash(m[1]))); err != nil {
			t.Errorf("%s links to %s, which is no file of the repository", imagesGuide, m[1])
		}
	}
}

// headingOf is the heading of the guide's part for the image of folder; ""
// for a folder that has none.
func headingOf(folder string) string {
	for _, b := range builtImages {
		if b.folder == folder {
			return b.heading
		}
	}
	return ""
}

// slug is the address of a heading on GitHub and on the website:
// "The code runner of n8n" is #the-code-runner-of-n8n.
func slug(heading string) string {
	s := regexp.MustCompile(`[^\p{L}\p{N} _-]`).ReplaceAllString(strings.ToLower(heading), "")
	return strings.ReplaceAll(s, " ", "-")
}

// markdown is a table: its first line and a line for each row.
func markdown(head string, rows [][]string) string {
	lines := []string{head, "|" + strings.Repeat("---|", strings.Count(head, "|")-1)}
	for _, r := range rows {
		lines = append(lines, "| "+strings.Join(r, " | ")+" |")
	}
	return strings.Join(lines, "\n") + "\n"
}

// andList joins words as a sentence does: "a", "a and b", "a, b and c".
func andList(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// under finds, in the part of doc under heading (a whole line such as
// "## The images"), the first lines that match: where they begin and end.
// The part ends at the next heading.
func under(doc, heading string, lines *regexp.Regexp) (start, end int, ok bool) {
	i := strings.Index(doc, "\n"+heading+"\n")
	if i < 0 {
		return 0, 0, false
	}
	from := i + len(heading) + 2
	part := doc[from:]
	if next := regexp.MustCompile(`(?m)^#{1,6} `).FindStringIndex(part); next != nil {
		part = part[:next[0]]
	}
	found := lines.FindStringIndex(part)
	if found == nil {
		return 0, 0, false
	}
	return from + found[0], from + found[1], true
}

// firstDifference shows the first line in which the guide and what the
// files say differ.
func firstDifference(have, want string) string {
	h, w := strings.Split(have, "\n"), strings.Split(want, "\n")
	for i := range max(len(h), len(w)) {
		var a, b string
		if i < len(h) {
			a = h[i]
		}
		if i < len(w) {
			b = w[i]
		}
		if a != b {
			return fmt.Sprintf("  the guide has: %s\n  the files say: %s", a, b)
		}
	}
	return ""
}

// pinnedTable is the table of every image kingo-pod downloads (apps.Pinned):
// the app, the image's version, and who makes it.
func pinnedTable(t *testing.T) string {
	pinned := apps.Pinned()
	var rows [][]string
	for _, r := range pinnedRows {
		img, ok := pinned[r.name]
		if !ok {
			t.Errorf("kingo-pod pins no image for %q any more: take it out of pinnedRows", r.name)
			continue
		}
		delete(pinned, r.name)
		var by string
		if folder, own := strings.CutPrefix(img.Repo, ownRepo); own {
			heading := headingOf(folder)
			if heading == "" {
				t.Errorf("%s: images/%s has no part in builtImages", r.name, folder)
			}
			by = fmt.Sprintf("kingo-pod: [%s](#%s)", heading, slug(heading))
		} else {
			hub, onHub := strings.CutPrefix(img.Repo, "docker.io/")
			if makers[img.Repo] == "" || !onHub {
				t.Errorf("%s: say in makers who makes %s, an image on Docker Hub", r.name, img.Repo)
			}
			by = fmt.Sprintf("%s: [`%s`](https://hub.docker.com/r/%s) on Docker Hub", makers[img.Repo], hub, hub)
		}
		rows = append(rows, []string{r.app, "`" + img.Tag + "`", by})
	}
	for name := range pinned {
		t.Errorf("kingo-pod pins an image for %q, which %s does not list: give it a row in pinnedRows", name, imagesGuide)
	}
	return markdown("| App | Version of the image | Who makes the image |", rows)
}

// pinnedList is every image kingo-pod downloads as Podman names it, by its
// digest: what a reader compares with the images on their laptop.
func pinnedList() string {
	pinned := apps.Pinned()
	lines := []string{"```text"}
	for _, r := range pinnedRows {
		if img, ok := pinned[r.name]; ok {
			lines = append(lines, img.Ref())
		}
	}
	return strings.Join(append(lines, "```"), "\n") + "\n"
}

// partsTable is the table of an image that kingo-pod builds, read from its
// folder of images/: the image's version, the images its Dockerfile starts
// from, the system's packages, the packages kingo-pod chose with the
// versions the locks hold, and the files the Dockerfile downloads.
func partsTable(t *testing.T, folder string) string {
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "images", folder, name))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(b)
	}
	in := func(file string) string {
		return fmt.Sprintf("[`%s`](%sblob/main/images/%s/%s)", file, repoURL, folder, file)
	}
	dockerfile := read("Dockerfile")
	steps := stages(t, folder, dockerfile)
	last := instructions(steps[len(steps)-1].body)

	// Between the change to an image and the commit that enters its digest
	// in kingo-pod, the folder is ahead of what kingo-pod downloads.
	version := "`" + strings.TrimSpace(read("tag")) + "`"
	for _, img := range apps.Pinned() {
		if img.Repo == ownRepo+folder && "`"+img.Tag+"`" != version {
			version += ", which kingo-pod does not download yet: it downloads `" + img.Tag + "`"
		}
	}
	rows := [][]string{{"this image", version,
		fmt.Sprintf("kingo-pod builds it from its %s; [its page on GitHub](%spkgs/container/kingo-pod-%s)", in("Dockerfile"), repoURL, folder)}}
	rows = append(rows, fromRows(t, folder, steps, last)...)
	rows = append(rows, systemRows(steps)...)
	rows = append(rows, pythonRows(t, folder, read, in)...)
	rows = append(rows, juliaRows(t, folder, dockerfile, read, in)...)
	rows = append(rows, downloadRows(t, folder, dockerfile)...)
	return markdown("| What | Version | Where it comes from |", rows)
}

// stage is a step of a Dockerfile: its FROM line's image or earlier step,
// its name (AS), and the lines up to the next FROM.
type stage struct{ from, name, body string }

// stages are the steps of a Dockerfile. A FROM line that this cannot read
// stops the test: its image would be missing from the guide without a word.
func stages(t *testing.T, folder, dockerfile string) []stage {
	var all []stage
	found := regexp.MustCompile(`(?mi)^FROM[ \t]+(?:--\S+[ \t]+)*(\S+)(?:[ \t]+AS[ \t]+(\S+))?[ \t]*$`).FindAllStringSubmatchIndex(dockerfile, -1)
	if lines := regexp.MustCompile(`(?mi)^[ \t]*FROM\b`).FindAllString(dockerfile, -1); len(found) == 0 || len(found) != len(lines) {
		t.Fatalf("images/%s/Dockerfile has %d FROM lines, of which this test can read %d", folder, len(lines), len(found))
	}
	for i, m := range found {
		end := len(dockerfile)
		if i+1 < len(found) {
			end = found[i+1][0]
		}
		s := stage{from: dockerfile[m[2]:m[3]], body: dockerfile[m[1]:end]}
		if m[4] >= 0 {
			s.name = dockerfile[m[4]:m[5]]
		}
		all = append(all, s)
	}
	return all
}

// instructions are the instructions of a step, each on one line, without
// the comments.
func instructions(body string) string {
	var lines []string
	for line := range strings.SplitSeq(strings.ReplaceAll(body, "\\\n", " "), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// fromRows are the images a Dockerfile names, each by tag and digest: first
// the one the image itself starts from, the last. Another one gives a step
// of the build its tools, unless the last step copies files straight from
// it, as uv from uv's image: then they are in the image.
func fromRows(t *testing.T, folder string, steps []stage, last string) [][]string {
	type image struct{ repo, tag string }
	var all []image
	var final image
	asItIs := map[image][]string{} // the steps that are an image and nothing more
	names := map[string]bool{"scratch": true}
	for _, s := range steps {
		final = image{}
		// "llama-${TARGETARCH}" is one of the earlier steps llama-amd64 and
		// llama-arm64; any other name with a variable could be any image
		if before, _, variable := strings.Cut(s.from, "$"); variable {
			if before == "" || !slices.ContainsFunc(steps, func(e stage) bool { return names[e.name] && strings.HasPrefix(e.name, before) }) {
				t.Errorf("images/%s/Dockerfile: FROM %s names no earlier step, and no image by tag and digest", folder, s.from)
			}
		} else if !names[s.from] { // not an earlier step of this build: an image
			ref, _, pinned := strings.Cut(s.from, "@sha256:")
			i := strings.LastIndex(ref, ":")
			if !pinned || i < 0 {
				t.Errorf("images/%s/Dockerfile: FROM %s names no tag with a digest", folder, s.from)
				names[s.name] = true
				continue
			}
			if final = (image{ref[:i], ref[i+1:]}); !slices.Contains(all, final) {
				all = append(all, final)
			}
			if s.name != "" && instructions(s.body) == "" {
				asItIs[final] = append(asItIs[final], s.name)
			}
		}
		names[s.name] = true
	}
	if final == (image{}) {
		t.Errorf("images/%s/Dockerfile: its last FROM names no image", folder)
	}
	// files come from a step, or from the build context "shared"
	// (images/shared): an image named only here would have no row
	for _, s := range steps {
		for _, m := range regexp.MustCompile(`(?:--|,)from=([^\s,]+)`).FindAllStringSubmatch(instructions(s.body), -1) {
			if !names[m[1]] && m[1] != "shared" {
				t.Errorf("images/%s/Dockerfile takes files from %s, which is no step of it: give the image a FROM line with its digest", folder, m[1])
			}
		}
	}
	var rows [][]string
	for _, img := range all {
		name, where := img.repo, "Docker Hub"
		switch {
		case strings.HasPrefix(name, "ghcr.io/"):
			where = "GitHub's registry"
		case strings.HasPrefix(name, "docker.io/"):
			name = strings.TrimPrefix(strings.TrimPrefix(name, "docker.io/"), "library/")
		case strings.Contains(strings.SplitN(name, "/", 2)[0], "."):
			t.Errorf("images/%s/Dockerfile: say here which registry %s is", folder, name)
		}
		row := []string{"", "`" + img.tag + "`", where + ", by its digest"}
		if img == final {
			row[0] = "the image `" + name + "`, which this one starts from"
			rows = append([][]string{row}, rows...)
			continue
		}
		var takes []string
		for _, m := range regexp.MustCompile(`(?m)^COPY\s+(.*)$`).FindAllStringSubmatch(last, -1) {
			words := strings.Fields(m[1])
			if !slices.ContainsFunc(asItIs[img], func(step string) bool { return slices.Contains(words, "--from="+step) }) {
				continue
			}
			words = slices.DeleteFunc(words, func(w string) bool { return strings.HasPrefix(w, "--") })
			for _, file := range words[:len(words)-1] { // the last is where they go
				takes = append(takes, "`"+file+"`")
			}
		}
		row[0] = "the image `" + name + "`, for a step of the build"
		if len(takes) > 0 {
			row[0] = "the image `" + name + "`, from which this one takes " + andList(takes)
		}
		rows = append(rows, row)
	}
	return rows
}

// systemRows are the packages a Dockerfile installs from the system of its
// image, by name only, so the build takes the newest of that day: first
// those of the last step, which are in the image, then those of the earlier
// steps, which compile what goes into it.
func systemRows(steps []stage) [][]string {
	systems := []struct{ install, whose string }{
		{"apt-get install", "Debian's packages, with `apt-get`"},
		{"apk add", "Alpine's packages, with `apk`"},
		{"microdnf install", "Red Hat's packages, with `microdnf`"},
	}
	var rows [][]string
	for _, part := range []struct {
		steps []stage
		what  string
	}{{steps[len(steps)-1:], ""}, {steps[:len(steps)-1], ", for a step of the build"}} {
		for _, system := range systems {
			var names []string
			// the words of one instruction up to its next command
			install := regexp.MustCompile(regexp.QuoteMeta(system.install) + `((?:[ \t]+[^\s&;|]+)+)`)
			for _, s := range part.steps {
				for _, m := range install.FindAllStringSubmatch(instructions(s.body), -1) {
					for _, word := range strings.Fields(m[1]) {
						if name := "`" + word + "`"; !strings.HasPrefix(word, "-") && !slices.Contains(names, name) {
							names = append(names, name)
						}
					}
				}
			}
			if len(names) > 0 {
				rows = append(rows, []string{strings.Join(names, ", ") + part.what, "the newest on the day of the build", system.whose})
			}
		}
	}
	return rows
}

// pythonRows are the Python packages kingo-pod chose for the image
// (pyproject.toml, or requirements.in), each with the version its lock
// holds (uv.lock, or requirements.txt), and a row for the lock, which
// names every package with its checksum.
func pythonRows(t *testing.T, folder string, read func(string) string, in func(string) string) [][]string {
	type locked struct{ version, from string }
	var chosen []string
	var lock string
	versions := map[string][]locked{}
	if pyproject := read("pyproject.toml"); pyproject != "" {
		var p struct {
			Project struct {
				Dependencies []string `toml:"dependencies"`
			} `toml:"project"`
		}
		var l struct {
			Package []struct {
				Name    string `toml:"name"`
				Version string `toml:"version"`
				Source  struct {
					Registry string `toml:"registry"`
				} `toml:"source"`
			} `toml:"package"`
		}
		lock = "uv.lock"
		if err := toml.Unmarshal([]byte(pyproject), &p); err != nil {
			t.Fatalf("images/%s/pyproject.toml: %v", folder, err)
		}
		if err := toml.Unmarshal([]byte(read(lock)), &l); err != nil {
			t.Fatalf("images/%s/%s: %v", folder, lock, err)
		}
		chosen = p.Project.Dependencies
		for _, pkg := range l.Package {
			from := "`" + strings.TrimPrefix(pkg.Source.Registry, "https://") + "`"
			if pkg.Source.Registry == "https://pypi.org/simple" {
				from = "PyPI"
			}
			versions[pkg.Name] = append(versions[pkg.Name], locked{pkg.Version, from})
		}
	} else if list := read("requirements.in"); list != "" {
		lock = "requirements.txt"
		for line := range strings.SplitSeq(list, "\n") {
			if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
				chosen = append(chosen, line)
			}
		}
		pins := read(lock)
		if strings.Contains(pins, "index-url") || strings.Contains(pins, "find-links") {
			t.Errorf("images/%s/%s takes packages from another place than PyPI: say here which", folder, lock)
		}
		for _, m := range regexp.MustCompile(`(?m)^([A-Za-z0-9._-]+)==(\S+)`).FindAllStringSubmatch(pins, -1) {
			versions[packageName(m[1])] = append(versions[packageName(m[1])], locked{m[2], "PyPI"})
		}
	}
	if lock == "" {
		return nil
	}
	var rows [][]string
	for _, line := range chosen {
		name := regexp.MustCompile(`^[A-Za-z0-9._-]+(\[[^\]]+\])?`).FindString(line)
		bare, _, _ := strings.Cut(name, "[")
		found := versions[packageName(bare)]
		if len(found) != 1 {
			t.Errorf("images/%s: %s holds %d versions of %s, not one", folder, lock, len(found), bare)
			continue
		}
		what := "`" + name + "`"
		switch _, marker, _ := strings.Cut(line, ";"); strings.TrimSpace(marker) {
		case "":
		case "platform_machine == 'x86_64'":
			what += ", for Intel and AMD processors"
		case "platform_machine == 'aarch64'":
			what += ", for ARM processors"
		default:
			t.Errorf("images/%s: say here in plain words when %s is installed", folder, line)
		}
		rows = append(rows, []string{what, found[0].version, found[0].from})
	}
	return append(rows, []string{"every Python package kingo-pod installs: these and the ones they need", "", in(lock) + ", each with its checksum"})
}

// packageName is a Python package's name as a lock writes it:
// "scikit_learn" and "Scikit.Learn" are scikit-learn.
func packageName(name string) string {
	return regexp.MustCompile(`[-_.]+`).ReplaceAllString(strings.ToLower(name), "-")
}

// juliaRows are Julia, in the version the Dockerfile downloads, and the
// Julia packages kingo-pod chose (Project.toml), each with the version of
// Manifest.toml, which names every package.
func juliaRows(t *testing.T, folder, dockerfile string, read func(string) string, in func(string) string) [][]string {
	project := read("Project.toml")
	if project == "" {
		return nil
	}
	var p struct {
		Deps map[string]string `toml:"deps"`
	}
	var m struct {
		Deps map[string][]struct {
			Version string `toml:"version"`
		} `toml:"deps"`
	}
	if err := toml.Unmarshal([]byte(project), &p); err != nil {
		t.Fatalf("images/%s/Project.toml: %v", folder, err)
	}
	if err := toml.Unmarshal([]byte(read("Manifest.toml")), &m); err != nil {
		t.Fatalf("images/%s/Manifest.toml: %v", folder, err)
	}
	julia := regexp.MustCompile(`julialang\.org/\S*/julia-(\d+\.\d+\.\d+)-linux`).FindStringSubmatch(dockerfile)
	if julia == nil || !strings.Contains(dockerfile, "sha256sum -c") {
		t.Fatalf("images/%s/Dockerfile no longer downloads Julia from julialang.org by a checksum", folder)
	}
	rows := [][]string{{"Julia", julia[1], "`julialang.org`, by its checksum"}}
	names := make([]string, 0, len(p.Deps))
	for name := range p.Deps {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if len(m.Deps[name]) != 1 || m.Deps[name][0].Version == "" {
			t.Errorf("images/%s: Manifest.toml holds no one version of %s", folder, name)
			continue
		}
		rows = append(rows, []string{"`" + name + "`, for Julia", m.Deps[name][0].Version, "Julia's registry of packages"})
	}
	return append(rows, []string{"every Julia package kingo-pod installs: these and the ones they need", "", in("Manifest.toml") + ", each with its checksum"})
}

// downloadRows are the files a Dockerfile downloads with ADD, each by its
// checksum: models, data, a program as its makers build it, a package's
// source. One row for the files of one place in one version. A download
// without a checksum, or one in a RUN line that this test does not know
// (it knows Julia's, see juliaRows), stops the test.
func downloadRows(t *testing.T, folder, dockerfile string) [][]string {
	type place struct{ what, version, from string }
	var places []place
	files := map[place][]string{}
	for line := range strings.SplitSeq(instructions(dockerfile), "\n") {
		words := strings.Fields(line)
		at, ok := "", false
		for _, w := range words[1:] {
			if rest, web := strings.CutPrefix(w, "https://"); web || strings.HasPrefix(w, "http://") {
				at, ok = strings.TrimPrefix(rest, "www."), web
			}
		}
		switch {
		case !strings.Contains(line, "://"):
			continue
		case strings.EqualFold(words[0], "RUN") && strings.Contains(line, "julialang.org/") && strings.Contains(line, "sha256sum -c"):
			continue
		case !strings.EqualFold(words[0], "ADD") || !ok || !regexp.MustCompile(` --checksum=sha256:[0-9a-f]{64} `).MatchString(line):
			t.Errorf("images/%s/Dockerfile downloads in a way this test does not know, or without a checksum: %.120s", folder, line)
			continue
		}
		file := path.Base(at)
		p := place{from: "`" + path.Dir(at) + "`"}
		if strings.HasPrefix(at, "files.pythonhosted.org/") { // a package's source: cyipopt-1.7.0.tar.gz
			name := strings.TrimSuffix(file, ".tar.gz")
			i := strings.LastIndex(name, "-")
			p, file = place{what: "`" + packageName(name[:i]) + "`, built from its source", version: name[i+1:], from: "PyPI"}, ""
		}
		for _, mark := range []string{"/resolve/", "/releases/download/"} { // a model's files, a release
			if repo, rest, ok := strings.Cut(at, mark); ok {
				version, _, _ := strings.Cut(rest, "/")
				p.from, p.version = "`"+repo+"`", "`"+version+"`"
				if regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(version) {
					p.version = "the commit `" + version[:12] + "`"
				}
			}
		}
		if _, seen := files[p]; !seen {
			places, files[p] = append(places, p), nil
		}
		if file != "" {
			files[p] = append(files[p], "`"+file+"`")
		}
	}
	var rows [][]string
	for _, p := range places {
		if p.what == "" {
			p.what = strings.Join(files[p], ", ")
		}
		rows = append(rows, []string{p.what, p.version, p.from + ", by its checksum"})
	}
	return rows
}
