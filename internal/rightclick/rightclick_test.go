package rightclick

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The titles, written out once: the files on the laptops carry them.
func TestEntries(t *testing.T) {
	want := []Entry{{"kpc", "kingo-pod: Claude Code"}, {"kpo", "kingo-pod: OpenCode"}, {"kpx", "kingo-pod: Codex"}, {"kpp", "kingo-pod: pi"}}
	if !slices.Equal(Entries, want) {
		t.Errorf("Entries:\n%v\nwant\n%v", Entries, want)
	}
}

func TestWrite(t *testing.T) {
	home := t.TempDir()
	kingo := "/Users/o'neil/.local/bin/kp"
	foreign := filepath.Join(Dir(home), "Mine.workflow", "Contents")
	os.MkdirAll(foreign, 0o755)
	os.WriteFile(filepath.Join(foreign, "Info.plist"), []byte("<string>com.example.mine</string>"), 0o644)
	// an entry of kp 2.0.0-rc.25 and before, which kp has no more (part O)
	old := Entry{"kpcy", "kingo-pod: Claude Code, no questions"}
	if _, err := writeBundle(filepath.Join(Dir(home), Bundle(old)), old, kingo); err != nil {
		t.Fatal(err)
	}

	made, removed, err := Write(home, kingo, []string{"kpc", "kpo"})
	if err != nil || !slices.Equal(removed, []string{Bundle(old)}) || !slices.Equal(made, []string{"kingo-pod: Claude Code", "kingo-pod: OpenCode"}) {
		t.Fatalf("%v %v %v", made, removed, err)
	}
	kc := filepath.Join(Dir(home), "kingo-pod - Claude Code.workflow", "Contents")
	doc, _ := os.ReadFile(filepath.Join(kc, "document.wflow"))
	if !strings.Contains(string(doc), `<string>exec '/Users/o'\''neil/.local/bin/kp' right-click kpc "$@"</string>`) {
		t.Errorf("script:\n%s", doc)
	}
	info, _ := os.ReadFile(filepath.Join(kc, "Info.plist"))
	for _, want := range []string{"<string>io.huettner.kp.kpc</string>", "<string>kingo-pod: Claude Code</string>", "<string>public.folder</string>", "<string>com.apple.finder</string>"} {
		if !strings.Contains(string(info), want) {
			t.Errorf("Info.plist lacks %s", want)
		}
	}
	if runtime.GOOS == "darwin" {
		for _, f := range []string{"Info.plist", "document.wflow"} {
			if out, err := exec.Command("plutil", "-lint", filepath.Join(kc, f)).CombinedOutput(); err != nil {
				t.Errorf("plutil %s: %v %s", f, err, out)
			}
		}
	}

	if made, removed, err := Write(home, kingo, []string{"kpc", "kpo"}); err != nil || len(made)+len(removed) != 0 {
		t.Errorf("again: %v %v %v", made, removed, err)
	}
	made, removed, err = Write(home, kingo, []string{"kpx"})
	if err != nil || !slices.Equal(made, []string{"kingo-pod: Codex"}) || len(removed) != 2 {
		t.Errorf("fewer: %v %v %v", made, removed, err)
	}
	if _, removed, _ := Write(home, kingo, nil); len(removed) != 1 {
		t.Errorf("none: %v", removed)
	}
	left, _ := os.ReadDir(Dir(home))
	if len(left) != 1 || left[0].Name() != "Mine.workflow" {
		t.Errorf("left: %v", left)
	}
}

func TestCommand(t *testing.T) {
	got := Command("kpo", "/Users/me/My Project's", "/Users/me/.local/bin/kp")
	for _, want := range []string{"rm -f -- \"$0\"\n", "cd -- '/Users/me/My Project'\\''s' || exit 1\n", "exec '/Users/me/.local/bin/kp' kpo '/Users/me/My Project'\\''s'\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("lacks %q:\n%s", want, got)
		}
	}
}

// TestAutomatorRunsIt runs the entry the way the Finder does, through
// Automator, with a kingo that notes what it got. Only in the CI on a Mac
// (KINGO_TEST_AUTOMATOR=1): a program in a sandbox may not use Automator.
func TestAutomatorRunsIt(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Getenv("KINGO_TEST_AUTOMATOR") != "1" {
		t.Skip("only in the CI on a Mac")
	}
	home := t.TempDir()
	got := filepath.Join(home, "got.txt")
	kingo := filepath.Join(home, "kingo")
	os.WriteFile(kingo, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > '"+got+"'\n"), 0o755)
	if _, _, err := Write(home, kingo, []string{"kpo"}); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(Dir(home), "kingo-pod - OpenCode.workflow")
	if out, err := exec.Command("/System/Library/CoreServices/pbs", "-read_bundle", bundle).CombinedOutput(); err != nil ||
		!strings.Contains(string(out), "kingo-pod: OpenCode") || !strings.Contains(string(out), "public.folder") {
		t.Errorf("pbs: %v\n%s", err, out)
	}
	folder := filepath.Join(home, "My Project's")
	os.Mkdir(folder, 0o755)
	if out, err := exec.Command("/usr/bin/automator", "-i", folder, bundle).CombinedOutput(); err != nil {
		t.Fatalf("automator: %v\n%s", err, out)
	}
	if data, _ := os.ReadFile(got); string(data) != "right-click\nkpo\n"+folder+"\n" {
		t.Errorf("kingo-pod got %q", data)
	}
}

// Unlisted takes kingo's lines out of the preferences of pbs, also one of
// an older title, and leaves the rest as it was, byte for byte.
func TestUnlisted(t *testing.T) {
	line := func(key string) string {
		return "\t\t<key>" + key + "</key>\n\t\t<dict>\n\t\t\t<key>presentation_modes</key>\n\t\t\t<dict>\n\t\t\t\t<key>ContextMenu</key>\n\t\t\t\t<true/>\n\t\t\t</dict>\n\t\t</dict>\n"
	}
	prefs := func(lines ...string) string {
		return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>FinderActive</key>
	<dict>
		<key>is.workflow.actions.image.convert.finder</key>
		<true/>
	</dict>
	<key>NSServicesStatus</key>
	<dict>
` + strings.Join(lines, "") + "\t</dict>\n</dict>\n</plist>\n"
	}
	other := line("(null) - New Markdown File - runWorkflowAsService")
	mine := []string{line(StatusKey(Entries[0])), line(StatusKey(Entries[3])), line("io.huettner.kp.kpcy - kingo-pod: Claude Code, no questions - runWorkflowAsService")}
	out, n, err := Unlisted([]byte(prefs(mine[0], other, mine[1], mine[2])))
	if err != nil || n != 3 || string(out) != prefs(other) {
		t.Errorf("%d %v:\n%s", n, err, out)
	}
	// none of kingo's: the same bytes
	if out, n, err := Unlisted([]byte(prefs(other))); err != nil || n != 0 || string(out) != prefs(other) {
		t.Errorf("%d %v:\n%s", n, err, out)
	}
	// broken: an error, nothing to import
	if _, _, err := Unlisted([]byte("<plist><dict><key>" + StatusKey(Entries[0]) + "</key></dict></plist>")); err == nil {
		t.Error("a key without a value: no error")
	}
}
