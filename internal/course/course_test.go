package course

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/provider"
)

const good = `title = "Applied Business Projects"
version = "1.2.0"
changes = "Workbook 3 is new."

[keys]
openrouter = { for = ["agents", "langflow"] }
naver = { for = ["n8n"] }

[gitignore]
lines = ["data/raw/", "*.parquet"]
`

func TestParseGood(t *testing.T) {
	s, err := Parse([]byte(good))
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "Applied Business Projects" || s.Version != "1.2.0" || s.Changes != "Workbook 3 is new." {
		t.Errorf("%+v", s)
	}
	if len(s.Keys) != 2 || len(s.Keys["openrouter"].For) != 2 || s.Keys["naver"].For[0] != "n8n" {
		t.Errorf("keys %+v", s.Keys)
	}
	if len(s.Ignore.Lines) != 2 {
		t.Errorf("lines %v", s.Ignore.Lines)
	}
}

// A course may give its agents LibreOffice (part P); without the line, it
// does not.
func TestParseAgents(t *testing.T) {
	head := "title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n"
	if s, err := Parse([]byte(head)); err != nil || s.Agents.LibreOffice {
		t.Errorf("without [agents]: %+v %v", s.Agents, err)
	}
	if s, err := Parse([]byte(head + "\n[agents]\nlibreoffice = true\n")); err != nil || !s.Agents.LibreOffice {
		t.Errorf("with it: %+v %v", s.Agents, err)
	}
	if _, err := Parse([]byte(head + "\n[agents]\nlibreoffice = \"yes\"\n")); err == nil || !strings.Contains(err.Error(), "the value of agents.libreoffice has the wrong kind") {
		t.Errorf("a word for a switch: %v", err)
	}
	// and the document search (plan 3, part B)
	if s, err := Parse([]byte(head)); err != nil || s.Agents.Search {
		t.Errorf("without [agents]: %+v %v", s.Agents, err)
	}
	if s, err := Parse([]byte(head + "\n[agents]\nsearch = true\n")); err != nil || !s.Agents.Search || s.Agents.LibreOffice {
		t.Errorf("with search: %+v %v", s.Agents, err)
	}
}

// The course's key may name the model of its agents (part 7q).
func TestParseModel(t *testing.T) {
	s, err := Parse([]byte(strings.Replace(good, `openrouter = { for = ["agents", "langflow"] }`, `openrouter = { for = ["agents", "langflow"], model = "openai/gpt-oss-20b", context = 131072 }`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if use := s.Keys["openrouter"]; use.Model != "openai/gpt-oss-20b" || use.Context != 131072 {
		t.Errorf("%+v", use)
	}
	// a context alone is for kingo-pod's model (part 8c); neither is
	// kingo-pod's model as it is
	s, err = Parse([]byte(strings.Replace(good, `openrouter = { for = ["agents", "langflow"] }`, `openrouter = { for = ["agents", "langflow"], context = 200000 }`, 1)))
	if err != nil {
		t.Fatal(err)
	}
	if m := s.Model(); m != (keys.Model{ID: "z-ai/glm-5.3-flash", Name: "GLM 5.3 Flash", Context: 200000}) {
		t.Errorf("%+v", m)
	}
	if s, _ = Parse([]byte(good)); s.Model() != (keys.Model{}) {
		t.Errorf("%+v", s.Model())
	}
}

func TestStarterIsGood(t *testing.T) {
	files := Starter("ai-mba-2027", 2026)
	s, err := Parse([]byte(files[SpecFile]))
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "ai-mba-2027" || s.Version != "1.0.0" || s.Keys["openrouter"].For[0] != "agents" {
		t.Errorf("%+v", s)
	}
	for name, text := range files {
		if strings.Contains(text, "NAME") {
			t.Errorf("%s still says NAME", name)
		}
		if top := strings.Split(name, "/")[0]; name != SpecFile && !contains(Folders, top) {
			t.Errorf("%s is not in a course folder", name)
		}
	}
	if !strings.Contains(files[SpecFile], "# port-offset = 2028\n") || !strings.Contains(files[SpecFile], "Langflow then answers on 7860 + 2028 = 9888") ||
		!strings.Contains(files[SpecFile], "# [apps]\n# on = [\"n8n\", \"langflow\"]\n# from = \"2.0.0\"\n") ||
		!strings.Contains(files[SpecFile], "# [reset]\n# parts = [\"n8n\", \"langflow\", \"course-data\"]\n") ||
		!strings.Contains(files[SpecFile], "# [commands]\n# check = { run = \"commands/check.sh\", about = \"check your answers\" }\n") {
		t.Errorf("kingo-pod-course.toml does not say what comes later")
	}
	// [programs] without its #, as a teacher takes it
	_, text, _ := strings.Cut(files[SpecFile], "# [programs]\n")
	if s, err := Parse([]byte(strings.Split(files[SpecFile], "# [programs]\n")[0] + "[programs]\n" + strings.ReplaceAll(text, "# ", ""))); err != nil || len(s.Programs) != 2 {
		t.Errorf("the starter's [programs]: %+v %v", s.Programs, err)
	}
	// no year in the name: the year kingo course new runs in
	if text := Starter("om", 2030)[SpecFile]; !strings.Contains(text, "# port-offset = 2045\n") {
		t.Errorf("om in 2030: %s", text)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Each error names its line, so that a teacher finds it.
func TestParsePrograms(t *testing.T) {
	s, err := Parse([]byte("title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n[programs]\nffmpeg = { about = \"cut the videos\" }\n" +
		"pdftotext = { apt = \"poppler-utils\", brew = \"poppler\" }\n\"g++\" = { apt = \"build-essential\", brew = \"gcc@14\" }\nR = { apt = \"r-base\", brew = \"r\" }\n"))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string][2]string{"ffmpeg": {"ffmpeg", "ffmpeg"}, "pdftotext": {"poppler-utils", "poppler"}, "g++": {"build-essential", "gcc@14"}, "R": {"r-base", "r"}} {
		if p := s.Programs[name]; p.Package("linux", name) != want[0] || p.Package("darwin", name) != want[1] {
			t.Errorf("%s: %q and %q, not %q", name, p.Package("linux", name), p.Package("darwin", name), want)
		}
	}
	if got := s.ProgramNames(); !slices.Equal(got, []string{"R", "ffmpeg", "g++", "pdftotext"}) {
		t.Errorf("%q", got)
	}
}

// A teacher need not name what kp brings, and the build says so; a course
// that a student has stays readable when a later kp brings one more.
func TestProgramsBrought(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vid-2027")
	for name, text := range Starter("vid-2027", 2027) {
		if name == SpecFile {
			text += "\n[programs]\nuv = {}\n"
		}
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Load(dir); err != nil {
		t.Errorf("an installed course: %v", err)
	}
	if _, err := Collect(dir); err == nil || !strings.Contains(err.Error(), "names uv, which kingo-pod itself brings to the agents of every project. Take its line out") {
		t.Errorf("the build: %v", err)
	}
}

func TestParseErrors(t *testing.T) {
	head := "title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n"
	cases := []struct{ doc, want string }{
		{"title = \"ABP\"\nversion = \"1.0\"\nchanges = \"New.\"\n", `on line 2 of kingo-pod-course.toml, the version "1.0" is not a version`},
		{"title = \"ABP\"\nchanges = \"New.\"\n", "in kingo-pod-course.toml, the version is missing"},
		{"title = \"ABP\"\nversion = \"v1.0.0\"\nchanges = \"New.\"\n", `on line 2 of kingo-pod-course.toml, the version "v1.0.0"`},
		{"title = \"\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n", "on line 1 of kingo-pod-course.toml, the title is missing"},
		{"version = \"1.0.0\"\nchanges = \"New.\"\n", "in kingo-pod-course.toml, the title is missing"},
		{head + "titel = \"x\"\n", `on line 4 of kingo-pod-course.toml, kingo-pod does not know "titel". Check how it is spelled.`},
		// the course's commands (part 4i)
		{"title = \"ABP\" \nversion = \"1.0.0\"\nchanges = \"New.\"\n\n[commands]\nletters = \"x\"\n", `on line 6 of kingo-pod-course.toml, write [commands] letters like this: letters = { run = "commands/letters.sh", about = "what it does" }`},
		{head + "[commands]\nMail = { run = \"commands/m.sh\", about = \"x\" }\n", `on line 5 of kingo-pod-course.toml, "Mail" cannot be the name of a command`},
		{head + "[commands]\nletters- = { run = \"commands/m.sh\", about = \"x\" }\n", `on line 5 of kingo-pod-course.toml, "letters-" cannot be the name of a command`},
		{head + "[commands]\nup = { run = \"commands/up.sh\", about = \"x\" }\n", `on line 5 of kingo-pod-course.toml, "up" is a command of kingo-pod itself: kp up.`},
		{head + "[commands]\nletters = { about = \"x\" }\n", "on line 5 of kingo-pod-course.toml, say which file the command letters runs"},
		{head + "[commands]\nletters = { run = \"letters.sh\", about = \"x\" }\n", `on line 5 of kingo-pod-course.toml, the command letters runs "letters.sh", but run must name a file in commands/`},
		{head + "[commands]\nletters = { run = \"commands/../x.sh\", about = \"x\" }\n", "must name a file in commands/"},
		{head + "[commands]\nletters = { run = \"commands/.letters.sh\", about = \"x\" }\n", "must name a file in commands/"},
		{head + "[commands]\nletters = { run = \"commands\", about = \"x\" }\n", "must name a file in commands/"},
		{head + "[commands]\nletters = { run = \"commands/letters.sh\" }\n", "on line 5 of kingo-pod-course.toml, the about line of the command letters is missing. Write one line on what the command does"},
		{head + "[commands.letters]\nrun = \"commands/letters.sh\"\nabout = \"x\"\nshell = \"bash\"\n", `on line 7 of kingo-pod-course.toml, kingo-pod does not know "commands.letters.shell"`},
		// the course's programs; each name goes into a line that runs as root
		{"programs = [\"ffmpeg\"]\n" + head, "on line 1 of kingo-pod-course.toml, write [programs] on a line of its own, and below it a line for each program, such as ffmpeg = {}"},
		{head + "[programs]\nffmpeg = \"ffmpeg\"\n", "on line 5 of kingo-pod-course.toml, write [programs] on a line of its own"},
		{head + "[programs]\n\"-y\" = {}\n", `on line 5 of kingo-pod-course.toml, "-y" in [programs] cannot be the command of a program`},
		{head + "[programs]\n\"a b\" = {}\n", `"a b" in [programs] cannot be the command of a program`},
		{head + "[programs]\nR = { brew = \"r\" }\n", `on line 5 of kingo-pod-course.toml, Ubuntu's package cannot have the name R. Name the package that brings the program, such as R = { apt = "…" }`},
		{head + "[programs]\nx = { apt = \"ffmpeg-\" }\n", `on line 5 of kingo-pod-course.toml, apt names "ffmpeg-" for x, which kingo-pod does not take as the name of a package`},
		{head + "[programs]\nx = { apt = \"ffmpeg nano\" }\n", `apt names "ffmpeg nano" for x`},
		{head + "[programs]\nx = { apt = \"ffmpeg=1\" }\n", `apt names "ffmpeg=1" for x`},
		{head + "[programs]\nx = { apt = \"ff.*\" }\n", `apt names "ff.*" for x`},
		{head + "[programs]\nx = { apt = \"libstdc++\" }\n", `apt names "libstdc++" for x`},
		{head + "[programs]\nffmpeg = { brew = \"somebody/tap/ffmpeg\" }\n", `on line 5 of kingo-pod-course.toml, brew names "somebody/tap/ffmpeg" for ffmpeg, which kingo-pod does not take as the name of a package. It takes the name of one package in Homebrew's own list, of small letters`},
		{head + "[programs]\nffmpeg = { brew = \"ffmpeg.rb\" }\n", `brew names "ffmpeg.rb" for ffmpeg`},
		{head + "[programs]\nffmpeg = { winget = \"ffmpeg\" }\n", `on line 5 of kingo-pod-course.toml, kingo-pod does not know "programs.ffmpeg.winget"`},
		// the apps (plan of step 4)
		{head + "[apps]\non = [\"n8n\"]\n", "on line 4 of kingo-pod-course.toml, from is missing in [apps]"},
		{head + "[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n", "on line 4 of kingo-pod-course.toml, a course with apps needs a port-offset"},
		{head + "port-offset = 30000\n[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n", "on line 4 of kingo-pod-course.toml, a course with apps needs a port-offset from 1 to 23789"},
		{head + "port-offset = 2028\n[apps]\non = [\"postgres\"]\nfrom = \"2.0.0\"\n", "on line 6 of kingo-pod-course.toml, on in [apps] names \"postgres\", but PostgreSQL always comes along"},
		{head + "port-offset = 2028\n[apps]\non = [\"superset\"]\nfrom = \"2.0.0\"\n", `on line 6 of kingo-pod-course.toml, on in [apps] names the app "superset", but the app versions of kingo-pod 2.0.0 have no such app. They have "n8n", "langflow"`},
		{head + "port-offset = 2028\n[apps]\non = [\"n8n\", \"n8n\"]\nfrom = \"2.0.0\"\n", `on line 6 of kingo-pod-course.toml, on in [apps] names "n8n" twice`},
		{head + "port-offset = 2028\n[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\nvariants = { jupyter = \"ml\" }\n", `on line 8 of kingo-pod-course.toml, variants in [apps] chooses a variant of "jupyter", but on does not name that app`},
		{head + "port-offset = 2028\n[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\nvariants = { n8n = \"ml\" }\n", `on line 8 of kingo-pod-course.toml, variants in [apps] chooses the variant "ml" of "n8n", but the app versions of kingo-pod 2.0.0 have no variants of that app`},
		{head + "port-offset = 2028\n[apps]\non = [\"jupyter\"]\nfrom = \"2.0.0\"\nvariants = { jupyter = \"gpu\" }\n", `on line 8 of kingo-pod-course.toml, variants in [apps] chooses the variant "gpu" of "jupyter", but the app versions of kingo-pod 2.0.0 have only "project-packages"`},
		{head + "port-offset = 2028\n[apps]\non = [\"n8n\"]\nmore = [\"langflow\"]\nfrom = \"2.0.0\"\n", "on line 7 of kingo-pod-course.toml, [apps] more comes with a later kingo-pod"},
		{head + "port-offset = 2028\n[apps]\non = [\"n8n\"]\nfrom = \"2.0\"\n", `on line 7 of kingo-pod-course.toml, from in [apps] says "2.0", which is not a version of kingo-pod`},
		{head + "port-offset = 2028\n[apps]\non = [\"n8n\"]\nfrom = \"9.0.0\"\n", "on line 7 of kingo-pod-course.toml, from in [apps] names the app versions of kingo-pod 9.0.0, but this kingo-pod does not know them. It knows those of kingo-pod 2.0.0"},
		// a later set may bring an app this kingo does not know: newer kingo
		{head + "port-offset = 2028\n[apps]\non = [\"jupyter\"]\nfrom = \"9.0.0\"\n", "on line 7 of kingo-pod-course.toml, from in [apps] names the app versions of kingo-pod 9.0.0"},
		{head + "[apps]\nfrom = \"2.0.0\"\n", "on line 5 of kingo-pod-course.toml, [apps] has from, but it names no apps"},
		// what the beginning offers (part 4g)
		{head + "[reset]\nparts = []\n", "on line 4 of kingo-pod-course.toml, the course has [reset], but a course without apps has nothing to start anew"},
		{head + "port-offset = 2028\n[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n[reset]\nparts = [\"everything\"]\n", `on line 9 of kingo-pod-course.toml, parts in [reset] names "everything", but "everything" is always there`},
		{head + "port-offset = 2028\n[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n[reset]\nparts = [\"langflow\"]\n", `on line 9 of kingo-pod-course.toml, parts in [reset] names "langflow", which is not a part of this course. It may name "n8n", "course-data"`},
		{head + "port-offset = 2028\n[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n[reset]\nparts = [\"n8n\", \"n8n\"]\n", `on line 9 of kingo-pod-course.toml, parts in [reset] names "n8n" twice`},
		{"title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n[keys]\nopenrouter = { for = [\"agents\"], provider = \"x\" }\n", `on line 5 of kingo-pod-course.toml, kingo-pod does not know "keys.openrouter.provider"`},
		{"title = \"ABP\u202egnp.exe\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n", "on line 1 of kingo-pod-course.toml, the title holds a character that does not show"},
		{"title = \"ABP \\u001b[2J\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n", "on line 1 of kingo-pod-course.toml, the title holds a character that does not show"},
		{"title = \"" + strings.Repeat("a", 81) + "\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n", "on line 1 of kingo-pod-course.toml, the title is longer than 80 characters"},
		{"title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"\"\"\nNew.\nAnd more.\"\"\"\n", "on line 3 of kingo-pod-course.toml, the sentence in changes holds a character that does not show"},
		{"title = \"ABP\"\nversion = \"1.0.0\"\n", "in kingo-pod-course.toml, the sentence in changes is missing. Write one sentence"},
		{head + "\n[keys]\nopenrouter = { for = [\"agents\"] }\nnaver = { for = [\"agents\"] }\n", `on line 7 of kingo-pod-course.toml, kingo-pod knows no provider of the kind naver for the agents. It knows openrouter and anthropic. For another provider, name it and the address of each API it offers in the line of the key, such as name = "KT" and address.openai-chat = "https://api.example.com/v1"`},
		{head + "\n[keys]\nopenrouter = { for = [\"agents\", \"agents\"] }\n", `on line 6 of kingo-pod-course.toml, the key openrouter names "agents" twice`},
		{head + "\n[keys]\nopenrouter = { for = [\"chat\"] }\n", `on line 6 of kingo-pod-course.toml, the key openrouter is for "chat", which kingo-pod does not know. A key can be for one of these: "agents", "hermes", "langflow", "metabase", "n8n"`},
		{head + "\n[keys]\nopenrouter = {}\n", "on line 6 of kingo-pod-course.toml, say who uses the key openrouter"},
		// a key Hermes cannot take (forHermes, part V)
		{head + "\n[keys]\nnaver = { for = [\"n8n\", \"hermes\"] }\n", `on line 6 of kingo-pod-course.toml, Hermes takes a key of OpenRouter or Anthropic, or one at the address of OpenAI's Chat Completions API (address.openai-chat) whose line is for the agents too, as Hermes takes the model named there: for = ["agents", "hermes"]. The key naver is neither`},
		{head + "\n[keys]\nkt = { for = [\"hermes\"], name = \"KT\", address = { openai-chat = \"https://api.example.com/v1\" } }\n", `on line 6 of kingo-pod-course.toml, Hermes takes a key of OpenRouter or Anthropic, or one at the address of OpenAI's Chat Completions API (address.openai-chat) whose line is for the agents too, as Hermes takes the model named there: for = ["agents", "hermes"]. The key kt is neither`},
		// the model of the course's key (part 7q)
		{head + "\n[keys]\nopenrouter = { for = [\"agents\"], context = 8192 }\n", `on line 6 of kingo-pod-course.toml, the context of the model z-ai/glm-5.3-flash must be between 100000 and 10000000 tokens, not 8192`},
		{head + "\n[keys]\nnaver = { for = [\"n8n\"], model = \"openai/gpt-oss-20b\", context = 131072 }\n", "on line 6 of kingo-pod-course.toml, only the key openrouter, or a key whose line names the address of its provider, can name a model or a context for the agents, not the key naver"},
		{head + "\n[keys]\nnaver = { for = [\"n8n\"], context = 131072 }\n", "on line 6 of kingo-pod-course.toml, only the key openrouter, or a key whose line names the address of its provider, can name a model or a context for the agents, not the key naver"},
		// a provider the course names by its addresses (plan "Anbieter mit
		// Adresse", part B)
		{head + "\n[keys]\nopenrouter = { for = [\"agents\"], name = \"x\" }\n", "on line 6 of kingo-pod-course.toml, the key openrouter has a name, but no address. A name is for the provider whose address the line names"},
		{head + "\n[keys]\nopenrouter = { for = [\"agents\"], name = \"OR\", address = { openai-chat = \"https://or.example.com/v1\" } }\n", "on line 6 of kingo-pod-course.toml, the key openrouter names an address, but kingo-pod knows the address of OpenRouter itself"},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], address = { openai-chat = \"https://api.example.com/v1\" } }\n", `on line 6 of kingo-pod-course.toml, the key kt names the address of its provider, but not its name. Write it, such as name = "KT"`},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \"openrouter\", address = { openai-chat = \"https://api.example.com/v1\" } }\n", "the key kt takes the name openrouter, which is kingo-pod's name for a provider it knows"},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \"KT\", address = { openai-chat = \"https://a.example.com/v1\" } }\nkt2 = { for = [\"n8n\"], name = \"kt\", address = { openai-chat = \"https://b.example.com/v1\" } }\n", "on line 7 of kingo-pod-course.toml, the key kt2 takes the name kt, which another key of the course has"},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \"Z.ai\", address = { openai-chat = \"https://api.example.com/v1\" } }\n", `the name of the key kt: "Z.ai" has a sign that a name cannot have`},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \"KT\", address = { openai = \"https://api.example.com/v1\" } }\n", "on line 6 of kingo-pod-course.toml, the key kt: the address for openai: kingo-pod knows no API openai. It knows anthropic (Claude Code), openai-chat (OpenCode) and openai-responses (Codex)"},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \"KT\", address = { openai-chat = \"http://api.example.com/v1\" } }\n", `on line 6 of kingo-pod-course.toml, the key kt: the address for openai-chat: "http://api.example.com/v1" is not an address kingo-pod takes`},
		{head + "\n[keys.kt]\nfor = [\"n8n\"]\nname = \"KT\"\naddress.openai-chat = \"https://gpu.local/v1\"\n", "on line 8 of kingo-pod-course.toml, the key kt: the address for openai-chat: the server gpu.local is on this laptop or in the local network"},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \" KT\", address = { openai-chat = \"https://api.example.com/v1\" } }\n", `on line 6 of kingo-pod-course.toml, the name " KT" of the key kt has a space at its start or end, or two in a row`},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \"Token  Factory\", address = { openai-chat = \"https://api.example.com/v1\" } }\n", "has a space at its start or end, or two in a row"},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \"KT\", address = \"https://api.example.com/v1\" }\n", `on line 6 of kingo-pod-course.toml, write the address of the key kt for each API the provider offers, such as address.openai-chat = "https://api.example.com/v1"`},
		{head + "\n[keys.kt]\nfor = [\"n8n\"]\nname = \"KT\"\naddress = \"https://api.example.com/v1\"\n", "on line 8 of kingo-pod-course.toml, write the address of the key kt for each API"},
		{head + "\n[keys]\nkt = { for = [\"agents\"], name = \"KT\", address = { openai-chat = \"https://api.example.com/v1\" } }\n", "on line 6 of kingo-pod-course.toml, the key kt is for the agents, but its line does not name the model they take at KT"},
		// n8n has credentials for OpenAI's Chat Completions API and Anthropic's Messages API only (part E)
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \"KT\", address = { openai-responses = \"https://api.example.com/v1\" } }\n", "on line 6 of kingo-pod-course.toml, n8n takes the key kt only at the address of OpenAI's Chat Completions API (address.openai-chat) or of Anthropic's Messages API (address.anthropic), and its line names neither"},
		{head + "\n[keys]\nkt = { for = [\"agents\"], name = \"KT\", address = { openai-chat = \"https://api.example.com/v1\" }, model = \"glm-5\" }\n", "the key kt names the model glm-5, but not how many tokens it holds. Write it beside the model, such as context = 131072. kp cannot look it up at KT"},
		{head + "\n[keys]\nkt = { for = [\"agents\"], name = \"KT\", address = { openai-chat = \"https://api.example.com/v1\" }, model = \"glm 5\", context = 200000 }\n", `"glm 5" is not the ID of a model. Copy it from the list of models of KT`},
		{head + "\n[keys]\nkt = { for = [\"agents\"], name = \"KT\", address = { openai-chat = \"https://api.example.com/v1\" }, model = \"glm-5\", context = 8192 }\n", "the context of the model glm-5 must be between 100000 and 10000000 tokens, not 8192"},
		{head + "\n[keys]\nkt = { for = [\"n8n\"], name = \"KT\", address = { openai-chat = \"https://api.example.com/v1\" }, model = \"glm-5\", context = 200000 }\n", "the key kt names a model or a context for the agents, but it is not for the agents"},
		{head + "\n[keys]\nopenrouter = { for = [\"n8n\"], model = \"openai/gpt-oss-20b\", context = 131072 }\n", `on line 6 of kingo-pod-course.toml, the key openrouter names a model or a context for the agents, but it is not for the agents`},
		{head + "\n[keys]\nopenrouter = { for = [\"agents\"], model = \"gpt oss\", context = 131072 }\n", `on line 6 of kingo-pod-course.toml, "gpt oss" is not the ID of a model`},
		{head + "\n[keys]\nopenrouter = { for = [\"agents\"], model = \"openai/gpt-oss-20b\", context = 8192 }\n", "on line 6 of kingo-pod-course.toml, the context of the model openai/gpt-oss-20b must be between 100000 and 10000000 tokens, not 8192"},
		{head + "\n[keys]\nopenrouter = { for = [\"agents\"], model = \"openai/gpt-oss-20b\", context = 20000000 }\n", "must be between 100000 and 10000000 tokens, not 20000000"},
		{head + "\n[keys]\nopenrouter = { for = [\"agents\"], model = \"openai/gpt-oss-20b\" }\n", "on line 6 of kingo-pod-course.toml, the key openrouter names the model openai/gpt-oss-20b, but not how many tokens it holds. Write it beside the model, such as context = 131072"},
		{head + "\n[keys]\nOpenRouter = { for = [\"n8n\"] }\n", `on line 6 of kingo-pod-course.toml, "OpenRouter" cannot name a kind of key`},
		{head + "\n[keys.openrouter]\nfor = [\"chat\"]\n", `on line 6 of kingo-pod-course.toml, the key openrouter is for "chat"`},
		{head + "\n[gitignore]\nlines = [\"data/\", \"!.env\"]\n", `on line 6 of kingo-pod-course.toml, the line "!.env" in [gitignore] starts with !`},
		{head + "\n[gitignore]\nlines = [\"  !.env\"]\n", "starts with !"},
		{head + "\n[gitignore]\nlines = [\"\"]\n", "on line 6 of kingo-pod-course.toml, [gitignore] has an empty line"},
		{head + "\n[gitignore]\nlines = [\"# kingo-pod: end\"]\n", `on line 6 of kingo-pod-course.toml, the line "# kingo-pod: end" in [gitignore] starts like the lines that kingo-pod marks as its own`},
		{head + "\n[gitignore]\nlines = [\"a\\nb\"]\n", "on line 6 of kingo-pod-course.toml, the line \"a\\nb\" in [gitignore] holds a character that does not show"},
		{"title = \"ABP\nversion = \"1.0.0\"\n", "on line 1 of kingo-pod-course.toml, kingo-pod cannot read this line."},
		{"title = 3\nversion = \"1.0.0\"\nchanges = \"New.\"\n", "on line 1 of kingo-pod-course.toml, the value of title has the wrong kind."},
		{head + "title = \"again\"\n", "on line 4 of kingo-pod-course.toml, "},
	}
	for _, c := range cases {
		_, err := Parse([]byte(c.doc))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q:\n got %v\nwant …%s…", c.doc, err, c.want)
		}
	}
}

// A provider the course names: its name, and the address of each API it
// offers, as the agents take it.
func TestParseNamed(t *testing.T) {
	s, err := Parse([]byte(`title = "ABP"
version = "1.0.0"
changes = "New."

[keys]
openrouter = { for = ["agents"] }
naver = { for = ["langflow"] }

[keys.kt]
for = ["agents", "n8n"]
name = "KT"
model = "glm-5"
context = 200000
address.openai-chat = "https://api.kt.example.com/v1/chat/completions"
address.anthropic = "https://api.kt.example.com/anthropic/v1/"

[keys.deepseek]
for = ["n8n"]
name = "DeepSeek"
address = { openai-chat = "https://api.deepseek.com/v1" }
`))
	if err != nil {
		t.Fatal(err)
	}
	p, ok := s.Provider("kt")
	if !ok || p.Kind != "kt" || p.Name != "KT" || p.Address != "" || p.Speaks(provider.Responses) ||
		p.Base(provider.Chat) != "https://api.kt.example.com/v1" || p.Base(provider.Messages) != "https://api.kt.example.com/anthropic" {
		t.Errorf("kt: %+v %v", p, ok)
	}
	if p, ok := s.Provider("openrouter"); !ok || p.Base(provider.Messages) != provider.OpenRouter.Base(provider.Messages) {
		t.Errorf("openrouter: %+v %v", p, ok)
	}
	if _, ok := s.Provider("naver"); ok {
		t.Error("naver has a provider")
	}
	for kind, want := range map[string]string{"kt": "KT", "deepseek": "DeepSeek", "openrouter": "OpenRouter", "naver": "naver"} {
		if got := s.KindName(kind); got != want {
			t.Errorf("%s: %s, want %s", kind, got, want)
		}
	}
	if s.Model() != (keys.Model{}) {
		t.Errorf("the course's OpenRouter model: %+v", s.Model())
	}
}

// A field this kingo does not know is a LaterError, so that a student's
// kingo can say "needs a newer kingo".
func TestLaterError(t *testing.T) {
	_, err := Parse([]byte("title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"New.\"\nport-offset = 2028\n[apps]\non = [\"n8n\"]\nmore = [\"langflow\"]\nfrom = \"2.0.0\"\n"))
	var later *LaterError
	if !errors.As(err, &later) || !later.Known || later.Field != "[apps] more" || later.Line != 7 {
		t.Errorf("%#v", err)
	}
	_, err = Parse([]byte("title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"New.\"\nquiz = true\n"))
	if !errors.As(err, &later) || later.Known || later.Field != "quiz" {
		t.Errorf("%#v", err)
	}
}

func TestCheckName(t *testing.T) {
	for _, name := range []string{"ai-mba-2027", "ab", "x1", "om-2027-spring", strings.Repeat("a", 28)} {
		if err := CheckName(name); err != nil {
			t.Errorf("%q: %v", name, err)
		}
	}
	for _, name := range []string{"", "a", "ABP", "Abp", "-ab", "ab-", "1abc", "ab--c", "abp-preview", "a b", "a_b", "a.b",
		"ü-kurs", strings.Repeat("a", 29), "..", "a/b"} {
		if err := CheckName(name); err == nil || !strings.Contains(err.Error(), "An example is ai-mba-2027") {
			t.Errorf("%q: %v", name, err)
		}
	}
	// kingo ai-mba-2027 mail: no course is called like a command of kingo
	for _, name := range []string{"status", "kpc", "listen-check"} {
		if err := CheckName(name); err == nil || !strings.Contains(err.Error(), "kingo-pod has a command of that name") {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// A variant that an earlier kingo-pod had: the teacher's folder is refused,
// with the line to write, and a course that a student has gets the one in
// its place.
func TestGoneVariant(t *testing.T) {
	const spec = "title = \"T\"\nversion = \"1.0.0\"\nchanges = \"First version\"\nport-offset = 2028\n[apps]\non = [\"jupyter\"]\nfrom = \"2.0.0\"\nvariants = { jupyter = \"ml\" }\n"
	courses := t.TempDir()
	at := filepath.Join(courses, "ml-2027", "1.0.0")
	src := filepath.Join(t.TempDir(), "ml-2027")
	for _, dir := range []string{at, src} {
		os.MkdirAll(dir, 0o755)
		if err := os.WriteFile(filepath.Join(dir, SpecFile), []byte(spec), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if c, err := At(courses, "ml-2027", "1.0.0"); err != nil || c.Apps.Variants["jupyter"] != "project-packages" {
		t.Errorf("the installed course: %+v %v", c, err)
	}
	if _, err := Load(src); err == nil || !strings.Contains(err.Error(), `on line 8 of kingo-pod-course.toml, variants in [apps] chooses the variant "ml" of "jupyter", which kingo-pod no longer has. Write variants = { jupyter = "project-packages" }`) {
		t.Errorf("the teacher's folder: %v", err)
	}
}

func TestLoad(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "ai-mba-2027")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "has no kingo-pod-course.toml") {
		t.Errorf("no file: %v", err)
	}
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, SpecFile), []byte(good), 0o644)
	c, err := Load(dir)
	if err != nil || c.Name != "ai-mba-2027" || c.Dir != dir || c.Title != "Applied Business Projects" {
		t.Fatalf("%+v %v", c, err)
	}
	bad := filepath.Join(root, "ABP")
	os.MkdirAll(bad, 0o755)
	os.WriteFile(filepath.Join(bad, SpecFile), []byte(good), 0o644)
	if _, err := Load(bad); err == nil || !strings.Contains(err.Error(), "cannot be the name of a course") {
		t.Errorf("bad name: %v", err)
	}
	// a named provider's name goes into the course key's name, with a number
	long := strings.Repeat("a", 30)
	os.WriteFile(filepath.Join(dir, SpecFile), []byte(strings.Replace(good, "[gitignore]", "kt = { for = [\"n8n\"], name = \""+long+"\", address = { openai-chat = \"https://api.example.com/v1\" } }\n\n[gitignore]", 1)), 0o644)
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "the name "+long+" of the key kt is too long for this course. kingo-pod names the key \""+long+" ai-mba-2027 key\", with a number when that name is taken, so the name of a provider has at most 29 characters here") {
		t.Errorf("long name: %v", err)
	}
}

func TestNew(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "courses", "ai-mba-2027")
	if err := New(dir, 2026); err != nil {
		t.Fatal(err)
	}
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "ai-mba-2027" {
		t.Errorf("name %q", c.Name)
	}
	for name := range Starter(c.Name, 2026) {
		fi, err := os.Lstat(filepath.Join(dir, name))
		if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o644 {
			t.Errorf("%s: %v %v", name, fi, err)
		}
	}

	// never over a teacher's work
	os.WriteFile(filepath.Join(dir, SpecFile), []byte("mine"), 0o644)
	if err := New(dir, 2026); err == nil || !strings.Contains(err.Error(), "is not empty") {
		t.Errorf("again: %v", err)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, SpecFile)); string(data) != "mine" {
		t.Errorf("New wrote over the teacher's file: %q", data)
	}
	file := filepath.Join(root, "om-2027")
	os.WriteFile(file, []byte("x"), 0o644)
	if err := New(file, 2026); err == nil || !strings.Contains(err.Error(), "is a file") {
		t.Errorf("file: %v", err)
	}
	empty := filepath.Join(root, "om-2028")
	os.Mkdir(empty, 0o755)
	if err := New(empty, 2026); err != nil {
		t.Errorf("empty folder: %v", err)
	}
	if err := New(filepath.Join(root, "OM"), 2026); err == nil {
		t.Error("New took a bad name")
	}
	if _, err := os.Stat(filepath.Join(root, "OM")); err == nil {
		t.Error("New made a folder with a bad name")
	}
}

// A course has at most MaxCommands commands.
func TestTooManyCommands(t *testing.T) {
	doc := "title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n[commands]\n"
	for i := 0; i <= MaxCommands; i++ {
		doc += fmt.Sprintf("c%d = { run = \"commands/c%d.sh\", about = \"x\" }\n", i, i)
	}
	if _, err := Parse([]byte(doc)); err == nil || !strings.Contains(err.Error(), "on line 4 of kingo-pod-course.toml, [commands] names more than 20 commands") {
		t.Errorf("%v", err)
	}
}

// [agents] permissions-in-apps: "limited" or "full", for a course with
// apps (Frank, 19 Dec 2026).
func TestPermissionsInApps(t *testing.T) {
	head := "title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"New.\"\n"
	apps := "port-offset = 30\n[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\n"
	if s, err := Parse([]byte(head + apps + "\n[agents]\npermissions-in-apps = \"full\"\n")); err != nil || s.Agents.PermissionsInApps != "full" {
		t.Errorf("full: %v %+v", err, s.Agents)
	}
	if _, err := Parse([]byte(head + apps + "\n[agents]\npermissions-in-apps = \"all\"\n")); err == nil || !strings.Contains(err.Error(), `permissions-in-apps is "limited" or "full", not "all"`) {
		t.Errorf("all: %v", err)
	}
	if _, err := Parse([]byte(head + "\n[agents]\npermissions-in-apps = \"full\"\n")); err == nil || !strings.Contains(err.Error(), "the course has none") {
		t.Errorf("without apps: %v", err)
	}
	// rc.32's name, rights-in-apps, and its "yours"
	for old, want := range map[string]string{"yours": "full", "limited": "limited"} {
		if s, err := Parse([]byte(head + apps + "\n[agents]\nrights-in-apps = \"" + old + "\"\n")); err != nil || s.Agents.PermissionsInApps != want {
			t.Errorf("rc.32's %s: %v %+v", old, err, s.Agents)
		}
	}
	if _, err := Parse([]byte(head + apps + "\n[agents]\nrights-in-apps = \"all\"\n")); err == nil || !strings.Contains(err.Error(), `rights-in-apps is "limited" or "full", not "all"`) {
		t.Errorf("rc.32's name with all: %v", err)
	}
}

// [apps] metabase-ai turns Metabase's AI on; a key for "metabase" needs
// it, and is OpenRouter's or Anthropic's (Frank, 19 Dec 2026).
func TestMetabaseAI(t *testing.T) {
	head := "title = \"ABP\"\nversion = \"1.0.0\"\nchanges = \"New.\"\nport-offset = 30\n"
	if s, err := Parse([]byte(head + "[keys]\nopenrouter = { for = [\"agents\", \"metabase\"] }\n[apps]\non = [\"metabase\"]\nfrom = \"2.0.0\"\nmetabase-ai = true\n")); err != nil || !s.Apps.MetabaseAI {
		t.Errorf("on: %v %+v", err, s.Apps)
	}
	for text, want := range map[string]string{
		"[apps]\non = [\"n8n\"]\nfrom = \"2.0.0\"\nmetabase-ai = true\n":                                                                                                                             `metabase-ai in [apps] turns on Metabase's AI, but on does not name "metabase"`,
		"[keys]\nopenrouter = { for = [\"metabase\"] }\n[apps]\non = [\"metabase\"]\nfrom = \"2.0.0\"\n":                                                                                             "the key openrouter is for Metabase, whose AI is off",
		"[keys]\nkt = { for = [\"agents\", \"metabase\"], name = \"KT\", address.openai-chat = \"https://api.kt.example/v1\" }\n[apps]\non = [\"metabase\"]\nfrom = \"2.0.0\"\nmetabase-ai = true\n": "Metabase takes a key of OpenRouter or Anthropic for its AI, and the key kt is neither",
	} {
		if _, err := Parse([]byte(head + text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", text, err)
		}
	}
}
