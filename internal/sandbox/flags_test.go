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
		"--profileX=1":                           {"--profileX=1"}, // only kp's own names
	} {
		got, err := OwnFlags(line)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: %q %v", line, got, err)
		}
	}
	for line, want := range map[string]string{
		"":                           "needs flags of nono's",
		"   ":                        "needs flags of nono's",
		"--read /opt/data":           `"/opt/data" in --nono is not a flag`,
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
		`--read="/opt/data`:          "does not end",
		`--read=/opt/data\`:          "does not end",
		`--read='/opt/data" --x='y'`: "does not end",
	} {
		if _, err := OwnFlags(line); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", line, err, want)
		}
	}
}
