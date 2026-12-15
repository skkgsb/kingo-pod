package sandbox

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// kpsOwn are nono's flags that kp sets itself, or that break its start:
// --detached would leave nono in the background, and kp would commit
// before the session ends; --help would print nono's help, and kp would
// commit after a session that never ran. A second --profile or
// --allow-cwd nono refuses anyway; kp says why first.
var kpsOwn = []string{
	"--profile", "--allow-cwd", "--workdir", "--silent", "--dry-run",
	"--config", "--no-diagnostics", "--detached", "--detach", "--help",
}

// runFlags are the flags of nono 0.83's run, by their long names
// (crates/nono-cli/src/cli.rs: Cli's global flags, SandboxArgs, RunArgs
// and RecordingArgs). kp starts that one version of nono
// (internal/versions), so kp knows them: a flag that is not here nono
// would refuse, and kp says so first. Before a new nono: compare this
// list with its cli.rs (versions_test.go says so).
var runFlags = []string{
	// Cli
	"--silent", "--theme", "--log-file",
	// SandboxArgs: files
	"--allow", "--read", "--write", "--allow-file", "--read-file", "--write-file",
	"--allow-unix-socket", "--allow-unix-socket-bind", "--allow-unix-socket-dir",
	"--allow-unix-socket-dir-bind", "--allow-unix-socket-subtree",
	"--allow-unix-socket-subtree-bind", "--bypass-protection",
	"--suppress-save-prompt", "--allow-cwd", "--workdir",
	// network
	"--block-net", "--allow-net", "--network-profile", "--allow-domain",
	"--deny-domain", "--listen-port", "--open-port", "--allow-connect-port",
	"--upstream-proxy", "--upstream-bypass", "--proxy-port", "--trust-proxy-ca",
	"--proxy-ca-validity", "--credential", "--allow-endpoint", "--env-credential",
	"--env-credential-map", "--allow-http2",
	// commands and options
	"--allow-command", "--block-command", "--profile", "--allow-launch-services",
	"--allow-gpu", "--strict-broker-path", "--sandbox-policy", "--isolate",
	"--extends", "--config", "--verbose", "--memory", "--max-processes", "--dry-run",
	// RunArgs
	"--detached", "--detach", "--no-approval-view", "--detach-timeout",
	"--rollback", "--no-rollback-prompt", "--no-rollback", "--rollback-exclude",
	"--rollback-include", "--rollback-all", "--skip-dir", "--rollback-dest",
	"--no-diagnostics", "--diagnostics-json", "--startup-timeout",
	"--network-denial-audit-rate", "--network-denial-audit-burst", "--no-audit",
	"--no-audit-integrity", "--audit-integrity", "--audit-sign-key",
	"--trust-override", "--name", "--capability-elevation", "--help",
	// RecordingArgs
	"--record", "--record-required", "--record-file",
}

// alsoTheAgents are flags of nono's run that an agent has too (Codex's
// --profile and --config, Claude Code's --verbose), or that any program
// may have (--help, --name, --dry-run).
var alsoTheAgents = []string{"--profile", "--config", "--verbose", "--name", "--help", "--dry-run"}

// OnlyNonos says whether word is a flag of nono's run, as --name or
// --name=value, that no agent has: in a start line after --nono's word, it
// is a flag the student meant for nono and left out of the quotes.
func OnlyNonos(word string) bool {
	name, _, _ := strings.Cut(word, "=")
	return slices.Contains(runFlags, name) && !slices.Contains(alsoTheAgents, name)
}

// OwnFlags are the flags of nono's that the student gives with
// kp claude --nono '<flags>' (part Q; Frank, 15 Dec 2026:
// "Expertenschalter"): line split as a shell splits words, with ' and "
// and \. kp does not check what they open; with them its locks may not
// hold (docs/sandbox.md). It refuses kp's own flags (kpsOwn), a flag nono
// does not know (runFlags), a bare --, and a word that is not a flag.
// nono takes the first word without dashes for the program it starts,
// with all after it, so such a word would start that program in place of
// the agent (under Linux without kp's lock on Unix sockets). A flag's
// value therefore goes after "=": --read=/opt/data.
func OwnFlags(line string) ([]string, error) {
	words, err := splitWords(line)
	if err != nil {
		return nil, err
	}
	if len(words) == 0 {
		return nil, errors.New("--nono needs flags of nono's, for example: kp claude --nono '--read=/opt/data'")
	}
	for _, w := range words {
		name, _, _ := strings.Cut(w, "=")
		switch {
		case w == "--":
			return nil, errors.New("--nono takes no bare --: kingo-pod names the program that nono starts")
		case !strings.HasPrefix(w, "--"):
			return nil, fmt.Errorf("%q in --nono is not a flag. Each flag begins with --, and a value goes after =, for example --read=/opt/data", w)
		case slices.Contains(kpsOwn, name):
			return nil, fmt.Errorf("kingo-pod sets %s itself, so --nono cannot take it", name)
		case !slices.Contains(runFlags, name):
			return nil, fmt.Errorf("nono has no flag %s: see nono run --help", name)
		}
	}
	return words, nil
}

// Names are flags without their values, for kp's log, which never holds
// a key: a value may hold one (--upstream-proxy=user:password@host).
func Names(flags []string) []string {
	out := make([]string, len(flags))
	for i, f := range flags {
		out[i], _, _ = strings.Cut(f, "=")
	}
	return out
}

// splitWords splits line into words as a shell does with quotes and
// backslashes, and nothing more: no variables, no ~, no globs.
func splitWords(line string) ([]string, error) {
	var words []string
	var w strings.Builder
	in, quote := false, rune(0) // in a word; the quote it is in
	escaped := false
	for _, r := range line {
		switch {
		case escaped:
			// in "…" a \ escapes only these, as in a shell
			if quote == '"' && !strings.ContainsRune("\"\\$`", r) {
				w.WriteRune('\\')
			}
			w.WriteRune(r)
			escaped = false
		case quote == '\'':
			if r == '\'' {
				quote = 0
			} else {
				w.WriteRune(r)
			}
		case quote == '"':
			switch r {
			case '"':
				quote = 0
			case '\\':
				escaped = true
			default:
				w.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote, in = r, true
		case r == '\\':
			escaped, in = true, true
		case r == ' ' || r == '\t' || r == '\n':
			if in {
				words, in = append(words, w.String()), false
				w.Reset()
			}
		default:
			w.WriteRune(r)
			in = true
		}
	}
	if quote != 0 || escaped {
		return nil, errors.New("--nono has a quote or a \\ that does not end")
	}
	if in {
		words = append(words, w.String())
	}
	return words, nil
}
