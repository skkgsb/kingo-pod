package versions

import (
	"regexp"
	"strings"
	"testing"
)

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func TestEveryProgramOnEveryPlatform(t *testing.T) {
	for _, name := range Names {
		if Version(name) == "" {
			t.Errorf("%s: no version", name)
		}
		for _, platform := range []string{"darwin-arm64", "darwin-amd64", "linux-arm64", "linux-amd64"} {
			it, err := Item(name, platform)
			if err != nil {
				t.Errorf("%s %s: %v", name, platform, err)
				continue
			}
			if !strings.HasPrefix(it.URL, "https://") || !hex64.MatchString(it.SHA256) {
				t.Errorf("%s %s: %+v", name, platform, it)
			}
			if !strings.Contains(it.URL, it.Version) {
				t.Errorf("%s %s: the address does not name version %s: %s", name, platform, it.Version, it.URL)
			}
			if it.Tree != "" && (it.Main == "" || !strings.HasSuffix(it.URL, ".zip") && !strings.HasSuffix(it.URL, ".tgz") && !strings.HasSuffix(it.URL, ".tar.gz")) {
				t.Errorf("%s %s: a folder without its main file, or not an archive: %+v", name, platform, it)
			}
		}
	}
	if _, err := Item("nono", "windows-amd64"); err == nil {
		t.Error("windows accepted")
	}
	if _, err := Item("vim", "linux-amd64"); err == nil {
		t.Error("unknown program accepted")
	}
}

// age-plugin-se is for a Mac only: Touch ID for the keys (part 7d). The
// zip of 0.3.0 has the program for both kinds of Mac in one file.
func TestAgePluginOnMacsOnly(t *testing.T) {
	for _, platform := range []string{"darwin-arm64", "darwin-amd64"} {
		it, err := Item("age-plugin-se", platform)
		if err != nil || !hex64.MatchString(it.SHA256) || it.Member != "age-plugin-se" || !strings.Contains(it.URL, "/v"+it.Version+"/") {
			t.Errorf("%s: %+v %v", platform, it, err)
		}
	}
	if _, err := Item("age-plugin-se", "linux-amd64"); err == nil {
		t.Error("age-plugin-se for Linux")
	}
}

// Homebrew takes new Macs with Apple's chip only.
func TestHomebrewOnApplesChipOnly(t *testing.T) {
	it, err := Item("homebrew", "darwin-arm64")
	if err != nil || !hex64.MatchString(it.SHA256) || !strings.Contains(it.URL, "/"+it.Version+"/") || !strings.HasSuffix(it.URL, ".pkg") {
		t.Errorf("%+v %v", it, err)
	}
	for _, platform := range []string{"darwin-amd64", "linux-arm64", "linux-amd64"} {
		if _, err := Item("homebrew", platform); err == nil {
			t.Errorf("Homebrew for %s", platform)
		}
	}
}

// kp login logout edits nono's file of logins (internal/sandbox/loginstore.go),
// as nono 0.83.0 writes it (crates/nono-proxy/src/oauth_capture/persist.rs)
// and names who may use a token (crates/nono-cli/src/proxy_runtime.rs and,
// new in 0.83, proxy_runtime/oauth_store.rs: "oauth.<provider>",
// "proxy.<route>_<n>"). Read again for 0.83.0 on 5 Dec 2026: persist.rs,
// the file's place and the names are as in 0.82.0. Before a new nono: read both
// files of the new version, fix loginstore.go if they changed, then move
// this line. Since part M2 kp keeps the login itself (internal/login, the
// store protocol of nono 0.83: proxy_runtime/oauth_store.rs and
// oauth_capture/command_store.rs; read those too). kpc --login moves a login of
// kp 2.0.0-rc.25 and before from nono's file into kp's (part M3), and kp
// login logout reads nono's file for one that is still there.
func TestNonoOfTheLoginStore(t *testing.T) {
	if v := Version("nono"); v != "0.83.0" {
		t.Errorf("nono %s: check internal/sandbox/loginstore.go against its persist.rs and proxy_runtime.rs first, and the list of nono's flags in internal/sandbox/flags.go against its cli.rs", v)
	}
}
