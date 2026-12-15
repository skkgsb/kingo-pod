package sandbox

import (
	"slices"
	"strings"
	"testing"
)

// kp claude --nono '<flags>': split as a shell does, each a flag, none of
// kp's own (part Q).
func TestOwnFlags(t *testing.T) {
	for line, want := range map[string][]string{
		"--read=/opt/data":                       {"--read=/opt/data"},
		"  --read=/opt/data \t--open-port=8080 ": {"--read=/opt/data", "--open-port=8080"},
		`--read="/Volumes/My Data" --allow-gpu`:  {"--read=/Volumes/My Data", "--allow-gpu"},
		`--read='/opt/it''s'`:                    {"--read=/opt/its"},
		`--read=/opt/a\ b`:                       {"--read=/opt/a b"},
		`--read="/opt/\"q\" \x"`:                 {`--read=/opt/"q" \x`},
		`--read='$HOME' --read=~`:                {"--read=$HOME", "--read=~"},
		"--allow-launch-services --isolate=net":  {"--allow-launch-services", "--isolate=net"},
		"--verbose --verbose --allow-http2":      {"--verbose", "--verbose", "--allow-http2"},
	} {
		got, err := OwnFlags(line)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %q %v", line, got, err)
		}
	}
	for line, want := range map[string]string{
		"":                           "needs flags of nono's",
		"   ":                        "needs flags of nono's",
		"--read /opt/data":           "--read in --nono needs a value after =",
		"--allow-gpu bash":           `"bash" in --nono is not a flag`,
		"-r=/opt/data":               `"-r=/opt/data" in --nono is not a flag`,
		"--allow-gpu --":             "no bare --",
		"--profile=/tmp/p.json":      "kingo-pod sets --profile itself",
		"--allow-cwd":                "kingo-pod sets --allow-cwd itself",
		"--workdir=/":                "kingo-pod sets --workdir itself",
		"--silent":                   "kingo-pod sets --silent itself",
		"--dry-run":                  "kingo-pod sets --dry-run itself",
		"--config=x":                 "kingo-pod sets --config itself",
		"--no-diagnostics":           "kingo-pod sets --no-diagnostics itself",
		"--read=/a --detached":       "kingo-pod sets --detached itself",
		"--detach":                   "kingo-pod sets --detach itself",
		"--profileX=1":               "nono has no flag --profileX",
		"--reed=/opt/data":           "nono has no flag --reed",
		"--help":                     "kingo-pod sets --help itself",
		`--read="/opt/data`:          "does not end",
		`--read=/opt/data\`:          "does not end",
		`--read='/opt/data" --x='y'`: "does not end",
		// the values each flag takes
		"--read":                    "--read in --nono needs a value after =",
		"--allow-gpu --open-port=":  "--open-port in --nono needs a value after =",
		"--allow-gpu=1":             "--allow-gpu in --nono takes no value",
		"--env-credential-map=op:x": "--env-credential-map takes two values",
	} {
		if _, err := OwnFlags(line); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", line, err, want)
		}
	}
}

// A flag of nono's that no agent has, left out of --nono's quotes.
func TestOnlyNonos(t *testing.T) {
	for word, want := range map[string]bool{
		"--open-port=8080": true, "--read": true, "--allow-unix-socket=/x": true,
		"--profile=x": false, "--verbose": false, "--model": false, "-p": false, "hi": false,
	} {
		if OnlyNonos(word) != want {
			t.Errorf("%s: %v", word, !want)
		}
	}
	if got := Names([]string{"--upstream-proxy=user:secret@proxy:8080", "--allow-gpu"}); !slices.Equal(got, []string{"--upstream-proxy", "--allow-gpu"}) {
		t.Errorf("names %q", got)
	}
	if got := LineNames(`--upstream-proxy='user:se cret@proxy:8080' --allow-gpu`); !slices.Equal(got, []string{"--upstream-proxy", "--allow-gpu"}) {
		t.Errorf("line names %q", got)
	}
}
