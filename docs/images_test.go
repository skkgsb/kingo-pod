package docs

import (
	"cmp"
	"flag"
	"fmt"
	"maps"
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
	{"jupyter:project-packages", "`jupyter`, variant `project-packages`"},
	{"mail", "`mail`"},
	{"hermes", "`hermes`"},
	{"libreoffice", "LibreOffice for the agents"},
	{"document-search", "The document search for the agents"},
	{"address", "The address of a team's document search"},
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
	{"jupyter-uv-project-packages", "Jupyter with the packages of the project"},
	{"mailbox-postgres-sync", "The mail service"},
	{"libreoffice-gotenberg-recalc", "LibreOffice for the agents"},
	{"document-search-docling-qwen", "The document search"},
	{"address-caddy-cloudflare", "The address of a team's document search"},
}

// said are words of the guide's text that a build file decides: when the
// file stops saying its words, the guide's sentence is wrong.
var said = []struct{ guide, file, words string }{
	{"/opt/kingo-packages.txt", "images/mailbox-postgres-sync/Dockerfile", "apk info -v | sort > /opt/kingo-packages.txt"},
	{"org.opencontainers.image.revision", ".github/workflows/kingo2-images.yml", `--label "org.opencontainers.image.revision=$rev"`},
	{"org.opencontainers.image.source", ".github/workflows/kingo2-images.yml", `--label "org.opencontainers.image.source=$GITHUB_SERVER_URL/$GITHUB_REPOSITORY"`},
	{"`amd64`", ".github/workflows/kingo2-images.yml", `"$name@$(cat digests/amd64)" "$name@$(cat digests/arm64)"`},
	{"the build stops before a version", ".github/workflows/kingo2-images.yml", `the version $tag names another image already`},
}

// systems are the programs that install an operating system's packages, as
// this test knows them: the command that installs, and whose packages they
// are.
type system struct{ command, whose string }

var systems = []system{
	{"apt-get install", "Debian's packages, with `apt-get`"},
	{"apk add", "Alpine's packages, with `apk`"},
	{"microdnf install", "Red Hat's packages, with `microdnf`"},
}

// installers are the programs that bring software from outside into a
// build. A command of one of them that this test does not know stops it
// (install): what the command brings would be missing from the guide
// without a word.
var installers = strings.Fields("apt apt-get apk dnf microdnf yum pip pip3 pipx uv uvx conda mamba npm npx pnpm yarn go xcaddy cargo gem curl wget git")

// beforeCommand are the shell's words that stand in front of a command.
var beforeCommand = strings.Fields("! if then elif else do while until time exec env sudo")

var (
	tableLines = regexp.MustCompile(`(?m)(^\|.*\n)+`)
	listLines  = regexp.MustCompile("(?m)^```text\n(?:.*\n)*?```\n")
	headings   = regexp.MustCompile(`(?m)^#{1,6} (.+)$`)
	notInSlug  = regexp.MustCompile(`[^\p{L}\p{N} _-]`)
	comments   = regexp.MustCompile(`(?m)^[ \t]*#.*\n?`)
	// where the shell ends one command of a RUN line and starts the next;
	// with ")", so that a command after the pattern of a case is one too
	nextCommand = regexp.MustCompile(`&&|[;|(){}]`)
	fromFlag    = regexp.MustCompile(`(?:--|,)from=([^\s,]+)`)
	pkgCall     = regexp.MustCompile(`\bPkg\.(\w+)`)
	// a download: Julia as its makers build it, a file by its checksum, the
	// source of a Python package (cyipopt-1.7.0.tar.gz), a commit
	juliaDownload = regexp.MustCompile(`https://julialang-s3\.julialang\.org/\S*/julia-(\d+\.\d+\.\d+)-linux`)
	checksum      = regexp.MustCompile(` --checksum=sha256:[0-9a-f]{64} `)
	sourceOnPyPI  = regexp.MustCompile(`^files\.pythonhosted\.org/.*/([^/]+)-([^/-]+)\.tar\.gz$`)
	commit        = regexp.MustCompile(`^[0-9a-f]{40}$`)
	// a module that xcaddy builds into Caddy, in one version
	caddyModule = regexp.MustCompile(`^([\w./-]+)@(v\d+\.\d+\.\d+)$`)
	// a line of requirements.txt ("numpy==2.4.1"), of requirements.in
	// ("lfx-bundles[qdrant]==1.2.0"), and what a lock writes as "-" in a name
	pin         = regexp.MustCompile(`(?m)^([A-Za-z0-9._-]+)==(\S+)`)
	requirement = regexp.MustCompile(`^[A-Za-z0-9._-]+(\[[^\]]+\])?`)
	separators  = regexp.MustCompile(`[-_.]+`)
)

func TestImagesGuide(t *testing.T) {
	b, err := os.ReadFile(imagesGuide)
	if err != nil {
		t.Fatal(err)
	}
	doc := string(b)
	// The guide lists the images of the newest set of apps.toml. A course on
	// an older set downloads others, which the guide would not name.
	if sets := apps.Sets(); len(sets) != 1 {
		t.Errorf("kingo-pod has the sets %v, and %s lists the images of the newest only: say there what a course on another set gets", sets, imagesGuide)
	}
	// as in the workflow that builds them (kingo2-images.yml): a folder
	// without a Dockerfile, shared, is not an image
	folders, err := os.ReadDir(filepath.Join("..", "images"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		if _, err := os.Stat(filepath.Join("..", "images", f.Name(), "Dockerfile")); err == nil && headingOf(f.Name()) == "" {
			t.Errorf("images/%s has no part in %s: give it one in builtImages and in the guide", f.Name(), imagesGuide)
		}
	}

	// what the files say, each under its heading of the guide
	type made struct {
		heading string
		lines   *regexp.Regexp
		want    string
	}
	table, list := pinned(t)
	all := []made{
		{"## The images", tableLines, table},
		{"## Check an image on your laptop", listLines, list},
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

	// images/README.md says nothing of an image a second time: its row for
	// the folder links to the image's part here.
	readme, err := os.ReadFile(filepath.Join("..", "images", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range builtImages {
		row, link := "| `"+b.folder+"` |", fmt.Sprintf("(../docs/%s#%s)", imagesGuide, slug(b.heading))
		if !slices.ContainsFunc(strings.Split(string(readme), "\n"), func(line string) bool {
			return strings.HasPrefix(line, row) && strings.Contains(line, link)
		}) {
			t.Errorf("images/README.md has no row %s … that links to the image's part of the guide, %s", row, link)
		}
	}

	// Each link goes somewhere: to a heading of this guide or of another, or
	// to a file of the repository. The website's build stops at a link to no
	// heading too (chapters and linkGuides in site/src/lib/guides.mjs); this
	// says so before a push.
	slugs := map[string][]string{}
	for _, m := range regexp.MustCompile(`\]\(([\w.-]+\.md)?#([^)]+)\)`).FindAllStringSubmatch(doc, -1) {
		file := cmp.Or(m[1], imagesGuide)
		if _, read := slugs[file]; !read {
			b, err := os.ReadFile(file)
			if err != nil {
				t.Errorf("%s links to %s: %v", imagesGuide, file, err)
			}
			slugs[file] = []string{}
			for _, h := range headings.FindAllStringSubmatch(string(b), -1) {
				slugs[file] = append(slugs[file], slug(h[1]))
			}
		}
		if !slices.Contains(slugs[file], m[2]) {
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

// slug is the address of a heading on GitHub and on the website (which
// makes it with github-slugger): "The code runner of n8n" is
// #the-code-runner-of-n8n. Not for a heading that a guide has twice: there
// the second gets a number.
func slug(heading string) string {
	return strings.ReplaceAll(notInSlug.ReplaceAllString(strings.ToLower(heading), ""), " ", "-")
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
	if next := headings.FindStringIndex(part); next != nil {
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

// pinned is every image kingo-pod downloads (apps.Pinned), twice: as the
// guide's first table, with the app, the image's version and who makes it;
// and as the list of the images as Podman names them, by their digests,
// which a reader compares with the images on their laptop.
func pinned(t *testing.T) (table, list string) {
	images := apps.Pinned()
	var rows [][]string
	refs := []string{"```text"}
	for _, r := range pinnedRows {
		img, ok := images[r.name]
		if !ok {
			t.Errorf("kingo-pod pins no image for %q any more: take it out of pinnedRows", r.name)
			continue
		}
		delete(images, r.name)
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
		refs = append(refs, img.Ref())
	}
	for name := range images {
		t.Errorf("kingo-pod pins an image for %q, which %s does not list: give it a row in pinnedRows", name, imagesGuide)
	}
	return markdown("| App | Version of the image | Who makes the image |", rows), strings.Join(append(refs, "```"), "\n") + "\n"
}

// built is one folder of images/ while the table of its image is made.
type built struct {
	t      *testing.T
	folder string
}

// has says whether the folder holds a file of this name ("*/go.sum": in
// one of its folders).
func (b built) has(name string) bool {
	found, _ := filepath.Glob(filepath.Join("..", "images", b.folder, name))
	return len(found) > 0
}

// read is a file of the folder that the build needs.
func (b built) read(name string) string {
	text, err := os.ReadFile(filepath.Join("..", "images", b.folder, name))
	if err != nil {
		b.t.Fatal(err)
	}
	return string(text)
}

// link is a link to a file of the folder on GitHub.
func (b built) link(file string) string {
	return fmt.Sprintf("[`%s`](%sblob/main/images/%s/%s)", file, repoURL, b.folder, file)
}

// errorf fails the test with words about the image's Dockerfile.
func (b built) errorf(format string, args ...any) {
	b.t.Helper()
	b.t.Errorf("images/%s/Dockerfile %s", b.folder, fmt.Sprintf(format, args...))
}

// partsTable is the table of an image that kingo-pod builds, read from its
// folder of images/: the image's version, the images its Dockerfile starts
// from, the system's packages, the packages kingo-pod chose with the
// versions the locks hold, and the files the Dockerfile downloads.
func partsTable(t *testing.T, folder string) string {
	b := built{t, folder}
	// Between the change to an image and the commit that enters its digest
	// in kingo-pod, the folder is ahead of what kingo-pod downloads.
	tag := strings.TrimSpace(b.read("tag"))
	version := "`" + tag + "`"
	for _, img := range apps.Pinned() {
		if img.Repo == ownRepo+folder && img.Tag != tag {
			version += ", which kingo-pod does not download yet: it downloads `" + img.Tag + "`"
		}
	}
	rows := [][]string{{"this image", version,
		fmt.Sprintf("kingo-pod builds it from its %s; [its page on GitHub](%spkgs/container/kingo-pod-%s)", b.link("Dockerfile"), repoURL, folder)}}

	// What a step installs is in the image, or it serves the build. The
	// system's packages are in the image when the last step installs them.
	// An environment of Python or of Julia is a folder that the Dockerfile
	// hands on, so its packages are in the image when the step's files
	// arrive there.
	const forBuild = ", for a step of the build"
	steps := b.stages(b.read("Dockerfile"))
	arrives := arriving(steps)
	var image, build installs
	for i, s := range steps {
		in := b.installs(s)
		if i == len(steps)-1 {
			image.system = in.system
		} else {
			build.system = append(build.system, in.system...)
		}
		to := &build
		if arrives[i] {
			to = &image
		}
		to.locks, to.julia, to.caddy = append(to.locks, in.locks...), to.julia || in.julia, append(to.caddy, in.caddy...)
	}
	rows = append(rows, b.fromRows(steps)...)
	rows = append(rows, systemRows(image.system, "")...)
	rows = append(rows, systemRows(build.system, forBuild)...)
	for _, lock := range image.locks {
		rows = append(rows, b.pythonRows(lock, "")...)
	}
	for _, lock := range build.locks {
		rows = append(rows, b.pythonRows(lock, forBuild)...)
	}
	rows = append(rows, b.downloadRows(steps)...)
	for _, m := range append(image.caddy, build.caddy...) {
		rows = append(rows, []string{"the module `" + m[0] + "`, built into Caddy", "`" + m[1] + "`", "its source, with Go, which checks it with Go's database of checksums"})
	}
	if build.julia {
		b.errorf("installs Julia's packages in a step whose files do not go into the image: say here what for")
	}
	if image.julia {
		rows = append(rows, b.juliaRows()...)
	}
	return markdown("| What | Version | Where it comes from |", rows)
}

// stage is a step of a Dockerfile: its FROM line's image or earlier step,
// its name (AS), and its instructions up to the next FROM.
type stage struct {
	from, name string
	lines      []string
}

// copies are the COPY lines of a step, each as its words after COPY.
func (s stage) copies() [][]string {
	var all [][]string
	for _, line := range s.lines {
		if words := strings.Fields(line); strings.EqualFold(words[0], "COPY") {
			all = append(all, words[1:])
		}
	}
	return all
}

// instructions are the instructions of a Dockerfile, each on one line,
// without the comments.
func instructions(dockerfile string) []string {
	var all []string
	for line := range strings.SplitSeq(strings.ReplaceAll(comments.ReplaceAllString(dockerfile, ""), "\\\n", " "), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			all = append(all, line)
		}
	}
	return all
}

// stages are the steps of a Dockerfile. A FROM line that this cannot read
// stops the test: its image would be missing from the guide without a word.
func (b built) stages(dockerfile string) []stage {
	var all []stage
	for _, line := range instructions(dockerfile) {
		words := strings.Fields(line)
		if !strings.EqualFold(words[0], "FROM") {
			if len(all) > 0 { // before the first FROM, a Dockerfile may only set variables
				all[len(all)-1].lines = append(all[len(all)-1].lines, line)
			}
			continue
		}
		words = slices.DeleteFunc(words[1:], func(w string) bool { return strings.HasPrefix(w, "--") })
		switch {
		case len(words) == 1:
			all = append(all, stage{from: words[0]})
		case len(words) == 3 && strings.EqualFold(words[1], "AS"):
			all = append(all, stage{from: words[0], name: words[2]})
		default:
			b.t.Fatalf("images/%s/Dockerfile: this test cannot read %s", b.folder, line)
		}
	}
	if len(all) == 0 {
		b.t.Fatalf("images/%s/Dockerfile has no FROM line", b.folder)
	}
	return all
}

// arriving says of each step whether its files go into the image: the last
// step does, and so does a step that such a step starts from or copies
// from.
func arriving(steps []stage) []bool {
	arrives := make([]bool, len(steps))
	taken := map[string]bool{}
	for i := len(steps) - 1; i >= 0; i-- {
		s := steps[i]
		if arrives[i] = i == len(steps)-1 || s.name != "" && taken[s.name]; !arrives[i] {
			continue
		}
		taken[s.from] = true
		for _, words := range s.copies() {
			for _, w := range words {
				if from, ok := strings.CutPrefix(w, "--from="); ok {
					taken[from] = true
				}
			}
		}
	}
	return arrives
}

// fromRows are the images a Dockerfile names, each by tag and digest: first
// the one the image itself starts from, the last. Another one gives a step
// of the build its tools, unless the last step copies files straight from
// it, as uv from uv's image: then they are in the image.
func (b built) fromRows(steps []stage) [][]string {
	type image struct{ repo, tag string }
	var all []image
	var final image
	asItIs := map[image][]string{} // the steps that are an image and nothing more
	names := map[string]bool{"scratch": true}
	for i, s := range steps {
		switch before, _, variable := strings.Cut(s.from, "$"); {
		case variable:
			// "llama-${TARGETARCH}" is one of the earlier steps llama-amd64 and
			// llama-arm64; any other name with a variable could be any image
			if before == "" || !slices.ContainsFunc(steps[:i], func(e stage) bool { return strings.HasPrefix(e.name, before) }) {
				b.errorf("has FROM %s, which names no earlier step, and no image by tag and digest", s.from)
			}
		case names[s.from]: // an earlier step of this build
		default:
			ref, _, pinned := strings.Cut(s.from, "@sha256:")
			j := strings.LastIndex(ref, ":")
			if !pinned || j < 0 {
				b.errorf("has FROM %s, which names no tag with a digest", s.from)
				break
			}
			img := image{ref[:j], ref[j+1:]}
			if !slices.Contains(all, img) {
				all = append(all, img)
			}
			if s.name != "" && len(s.lines) == 0 {
				asItIs[img] = append(asItIs[img], s.name)
			}
			if i == len(steps)-1 {
				final = img
			}
		}
		names[s.name] = true
	}
	if final == (image{}) {
		b.errorf("names no image in its last FROM")
	}
	// files come from a step, or from the build context "shared"
	// (images/shared): an image named only here would have no row
	for _, s := range steps {
		for _, m := range fromFlag.FindAllStringSubmatch(strings.Join(s.lines, "\n"), -1) {
			if !names[m[1]] && m[1] != "shared" {
				b.errorf("takes files from %s, which is no step of it: give the image a FROM line with its digest", m[1])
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
			b.errorf("takes %s: say here which registry that is", name)
		}
		row := []string{"", "`" + img.tag + "`", where + ", by its digest"}
		if img == final {
			row[0] = "the image `" + name + "`, which this one starts from"
			rows = append([][]string{row}, rows...)
			continue
		}
		var takes []string
		for _, words := range steps[len(steps)-1].copies() {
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

// installs are what the RUN lines of a step install: packages of the
// system, each with the command that installs it (systems); Python
// packages, by the lock that names them ("uv.lock", "requirements.txt");
// Julia's packages, which Manifest.toml names; and Caddy's modules, each
// with its version.
type installs struct {
	system [][2]string
	locks  []string
	julia  bool
	caddy  [][2]string
}

// installs reads what a step installs from its RUN lines, command by
// command.
func (b built) installs(s stage) installs {
	var in installs
	for _, line := range s.lines {
		if !strings.EqualFold(strings.Fields(line)[0], "RUN") {
			continue
		}
		for _, m := range pkgCall.FindAllStringSubmatch(line, -1) {
			switch m[1] {
			case "instantiate": // the packages of Manifest.toml, each by its checksum
				in.julia = true
			case "precompile":
			default:
				b.errorf("calls Julia's Pkg.%s, a way to install that this test does not know", m[1])
			}
		}
		for _, command := range nextCommand.Split(line[len("RUN"):], -1) {
			w := strings.Fields(command)
			// in front of a command: a flag of RUN, a variable, a word of the shell
			for len(w) > 0 && (strings.Contains(w[0], "=") || slices.Contains(beforeCommand, w[0])) {
				w = w[1:]
			}
			if len(w) > 0 && !b.install(w, &in) {
				b.errorf("installs in a way this test does not know: %s", strings.Join(w, " "))
			}
		}
	}
	return in
}

// install adds to in what one command installs, by its words, and says
// whether this test knows the command: every command of a program that is
// no installer, and of the installers the forms below. Each form takes
// only what a lock or a checksum of the Dockerfile names, or the system's
// packages by name.
func (b built) install(w []string, in *installs) bool {
	has := func(flag string) bool { return slices.Contains(w, flag) }
	command := path.Base(w[0])
	if !slices.Contains(installers, command) {
		return !has("pip") // python -m pip
	}
	if len(w) > 1 {
		command += " " + w[1]
	}
	switch {
	case slices.ContainsFunc(systems, func(s system) bool { return s.command == command }):
		for _, name := range w[2:] {
			if !strings.HasPrefix(name, "-") {
				in.system = append(in.system, [2]string{command, name})
			}
		}
		return true
	case slices.Contains([]string{"apt-get update", "apk info", "microdnf clean"}, command):
		return true
	case command == "uv sync": // the packages of pyproject.toml, as uv.lock names them
		in.locks = append(in.locks, "uv.lock")
		return has("--locked")
	case command == "uv build": // compiles a source with the packages that are there
		return has("--no-build-isolation")
	case command == "uv pip" && len(w) > 2 && w[2] == "check":
		return true
	case command == "uv pip" && len(w) > 2 && w[2] == "install":
		if i := slices.Index(w, "-r"); i >= 0 && i+1 < len(w) {
			in.locks = append(in.locks, path.Base(w[i+1]))
			return has("--require-hashes")
		}
		// files of the build and nothing they ask for: a package that a
		// step compiled, a source that ADD downloaded
		known := has("--no-deps")
		for i := 3; i < len(w); i++ {
			switch {
			case w[i] == "--python":
				i++ // and where Python is
			case strings.HasPrefix(w[i], "-"):
			case !strings.Contains(w[i], "/"), strings.HasSuffix(w[i], ".tar.gz") && !has("--no-build-isolation"):
				known = false
			}
		}
		return known
	case slices.Contains([]string{"go vet", "go test", "go build"}, command):
		// without a go.sum, Go takes no module from outside
		return !b.has("go.sum") && !b.has("*/go.sum")
	case command == "xcaddy build": // the Caddy of its image, with modules
		for i, flag := range w {
			if flag != "--with" {
				continue
			}
			m := caddyModule.FindStringSubmatch(strings.Join(w[i+1:min(i+2, len(w))], ""))
			if m == nil {
				return false // the newest of the day
			}
			in.caddy = append(in.caddy, [2]string{m[1], m[2]})
		}
		return true
	}
	return false
}

// systemRows are the packages a Dockerfile installs from the system of its
// image, by name only, so the build takes the newest of that day: a row for
// each system. what says what they are for when they are not in the image.
func systemRows(packages [][2]string, what string) [][]string {
	var rows [][]string
	for _, sys := range systems {
		var names []string
		for _, p := range packages {
			if name := "`" + p[1] + "`"; p[0] == sys.command && !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			rows = append(rows, []string{strings.Join(names, ", ") + what, "the newest on the day of the build", sys.whose})
		}
	}
	return rows
}

// pythonRows are the Python packages that a build installs by a lock: the
// ones kingo-pod chose (pyproject.toml for uv.lock, requirements.in for
// requirements.txt), each with the version the lock holds, and a row for
// the lock, which names every package with its checksum. A lock without a
// list of the chosen ones (build.txt) has a row for each of its packages.
// what says what they are for when they are not in the image.
func (b built) pythonRows(lock, what string) [][]string {
	type locked struct{ version, from string }
	var chosen []string
	versions := map[string][]locked{}
	every := []string{"every Python package kingo-pod installs: these and the ones they need" + what, "", b.link(lock) + ", each with its checksum"}
	if lock == "uv.lock" {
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
		if err := toml.Unmarshal([]byte(b.read("pyproject.toml")), &p); err != nil {
			b.t.Fatalf("images/%s/pyproject.toml: %v", b.folder, err)
		}
		if err := toml.Unmarshal([]byte(b.read(lock)), &l); err != nil {
			b.t.Fatalf("images/%s/%s: %v", b.folder, lock, err)
		}
		chosen = p.Project.Dependencies
		for _, pkg := range l.Package {
			from := "`" + strings.TrimPrefix(pkg.Source.Registry, "https://") + "`"
			if pkg.Source.Registry == "https://pypi.org/simple" {
				from = "PyPI"
			}
			versions[pkg.Name] = append(versions[pkg.Name], locked{pkg.Version, from})
		}
	} else {
		pins, list, from := b.read(lock), strings.TrimSuffix(lock, path.Ext(lock))+".in", "PyPI"
		if strings.Contains(pins, "index-url") || strings.Contains(pins, "find-links") {
			b.t.Errorf("images/%s/%s takes packages from another place than PyPI: say here which", b.folder, lock)
		}
		if !b.has(list) {
			from, every = "PyPI, by its checksum in "+b.link(lock), nil
		}
		for _, m := range pin.FindAllStringSubmatch(pins, -1) {
			versions[packageName(m[1])] = append(versions[packageName(m[1])], locked{m[2], from})
			if every == nil {
				chosen = append(chosen, m[1])
			}
		}
		if every != nil {
			for line := range strings.SplitSeq(b.read(list), "\n") {
				if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
					chosen = append(chosen, line)
				}
			}
		}
	}
	var rows [][]string
	for _, line := range chosen {
		name := requirement.FindString(line)
		bare, _, _ := strings.Cut(name, "[")
		found := versions[packageName(bare)]
		if len(found) != 1 {
			b.t.Errorf("images/%s: %s holds %d versions of %s, not one", b.folder, lock, len(found), bare)
			continue
		}
		name = "`" + name + "`"
		switch _, marker, _ := strings.Cut(line, ";"); strings.TrimSpace(marker) {
		case "":
		case "platform_machine == 'x86_64'":
			name += ", for Intel and AMD processors"
		case "platform_machine == 'aarch64'":
			name += ", for ARM processors"
		default:
			b.t.Errorf("images/%s: say here in plain words when %s is installed", b.folder, line)
		}
		rows = append(rows, []string{name + what, found[0].version, found[0].from})
	}
	if every != nil {
		rows = append(rows, every)
	}
	return rows
}

// packageName is a Python package's name as a lock writes it:
// "scikit_learn" and "Scikit.Learn" are scikit-learn.
func packageName(name string) string {
	return separators.ReplaceAllString(strings.ToLower(name), "-")
}

// juliaRows are the Julia packages kingo-pod chose (Project.toml), each
// with the version of Manifest.toml, which names every package.
func (b built) juliaRows() [][]string {
	var p struct {
		Deps map[string]string `toml:"deps"`
	}
	var m struct {
		Deps map[string][]struct {
			Version string `toml:"version"`
		} `toml:"deps"`
	}
	if err := toml.Unmarshal([]byte(b.read("Project.toml")), &p); err != nil {
		b.t.Fatalf("images/%s/Project.toml: %v", b.folder, err)
	}
	if err := toml.Unmarshal([]byte(b.read("Manifest.toml")), &m); err != nil {
		b.t.Fatalf("images/%s/Manifest.toml: %v", b.folder, err)
	}
	var rows [][]string
	for _, name := range slices.Sorted(maps.Keys(p.Deps)) {
		if len(m.Deps[name]) != 1 || m.Deps[name][0].Version == "" {
			b.t.Errorf("images/%s: Manifest.toml holds no one version of %s", b.folder, name)
			continue
		}
		rows = append(rows, []string{"`" + name + "`, for Julia", m.Deps[name][0].Version, "Julia's registry of packages"})
	}
	return append(rows, []string{"every Julia package kingo-pod installs: these and the ones they need", "", b.link("Manifest.toml") + ", each with its checksum"})
}

// juliaVersion is the version of Julia that a RUN line downloads from
// julialang.org and takes only with the checksum the line names; "" for
// any other line. It is the one download this test knows outside ADD.
func juliaVersion(line string) string {
	m := juliaDownload.FindStringSubmatch(line)
	if m == nil || strings.Count(line, "://") != 1 || !strings.Contains(line, "| sha256sum -c") || !strings.EqualFold(strings.Fields(line)[0], "RUN") {
		return ""
	}
	return m[1]
}

// downloadRows are the files a Dockerfile downloads, each by its checksum:
// models, data, a program as its makers build it, a package's source. One
// row for the files of one place in one version. A download without a
// checksum, or one in a way that this test does not know, stops the test.
func (b built) downloadRows(steps []stage) [][]string {
	type place struct{ version, from string }
	var places []place
	files := map[place][]string{}
	for _, s := range steps {
		for _, line := range s.lines {
			words := strings.Fields(line)
			i := slices.IndexFunc(words, func(w string) bool { return strings.Contains(w, "://") })
			if i < 0 {
				continue // downloads nothing
			}
			at, https := strings.CutPrefix(words[i], "https://")
			at = strings.TrimPrefix(at, "www.")
			what, p := "`"+path.Base(at)+"`", place{from: "`" + path.Dir(at) + "`"}
			if julia := juliaVersion(line); julia != "" {
				what, p = "Julia", place{julia, "`julialang.org`"}
			} else if !strings.EqualFold(words[0], "ADD") || !https || strings.Count(line, "://") != 1 || !checksum.MatchString(line) {
				b.errorf("downloads in a way this test does not know, or without a checksum: %.120s", line)
				continue
			} else if m := sourceOnPyPI.FindStringSubmatch(at); m != nil {
				what, p = "`"+packageName(m[1])+"`, built from its source", place{m[2], "PyPI"}
			}
			for _, mark := range []string{"/resolve/", "/releases/download/"} { // a model's files, a release
				if repo, rest, ok := strings.Cut(at, mark); ok {
					version, _, _ := strings.Cut(rest, "/")
					p = place{"`" + version + "`", "`" + repo + "`"}
					if commit.MatchString(version) {
						p.version = "the commit `" + version[:12] + "`"
					}
				}
			}
			if _, seen := files[p]; !seen {
				places = append(places, p)
			}
			files[p] = append(files[p], what)
		}
	}
	var rows [][]string
	for _, p := range places {
		rows = append(rows, []string{strings.Join(files[p], ", "), p.version, p.from + ", by its checksum"})
	}
	return rows
}
