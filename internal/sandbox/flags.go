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

// runFlags are the flags of nono 0.83's run, by their long names, with
// the number of values each takes (crates/nono-cli/src/cli.rs: Cli's
// global flags, SandboxArgs, RunArgs and RecordingArgs; 0 for a switch,
// such as a bool or --verbose's count, and 2 for num_args = 2). kp starts
// that one version of nono (internal/versions), so kp knows them: a flag
// that is not here, or without the value it needs, nono would refuse, and
// kp says so first, before it keeps the line for kpc. Before a new nono:
// compare this list with its cli.rs (versions_test.go says so).
var runFlags = map[string]int{
	// Cli
	"--silent": 0, "--theme": 1, "--log-file": 1,
	// SandboxArgs: files
	"--allow": 1, "--read": 1, "--write": 1, "--allow-file": 1, "--read-file": 1, "--write-file": 1,
	"--allow-unix-socket": 1, "--allow-unix-socket-bind": 1, "--allow-unix-socket-dir": 1,
	"--allow-unix-socket-dir-bind": 1, "--allow-unix-socket-subtree": 1,
	"--allow-unix-socket-subtree-bind": 1, "--bypass-protection": 1,
	"--suppress-save-prompt": 1, "--allow-cwd": 0, "--workdir": 1,
	// network
	"--block-net": 0, "--allow-net": 0, "--network-profile": 1, "--allow-domain": 1,
	"--deny-domain": 1, "--listen-port": 1, "--open-port": 1, "--allow-connect-port": 1,
	"--upstream-proxy": 1, "--upstream-bypass": 1, "--proxy-port": 1, "--trust-proxy-ca": 0,
	"--proxy-ca-validity": 1, "--credential": 1, "--allow-endpoint": 1, "--env-credential": 1,
	"--env-credential-map": 2, "--allow-http2": 0,
	// commands and options
	"--allow-command": 1, "--block-command": 1, "--profile": 1, "--allow-launch-services": 0,
	"--allow-gpu": 0, "--strict-broker-path": 0, "--sandbox-policy": 1, "--isolate": 1,
	"--extends": 1, "--config": 1, "--verbose": 0, "--memory": 1, "--max-processes": 1, "--dry-run": 0,
	// RunArgs
	"--detached": 0, "--detach": 0, "--no-approval-view": 0, "--detach-timeout": 1,
	"--rollback": 0, "--no-rollback-prompt": 0, "--no-rollback": 0, "--rollback-exclude": 1,
	"--rollback-include": 1, "--rollback-all": 0, "--skip-dir": 1, "--rollback-dest": 1,
	"--no-diagnostics": 0, "--diagnostics-json": 0, "--startup-timeout": 1,
	"--network-denial-audit-rate": 1, "--network-denial-audit-burst": 1, "--no-audit": 0,
	"--no-audit-integrity": 0, "--audit-integrity": 0, "--audit-sign-key": 1,
	"--trust-override": 0, "--name": 1, "--capability-elevation": 0, "--help": 0,
	// RecordingArgs
	"--record": 0, "--record-required": 0, "--record-file": 1,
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
	_, nonos := runFlags[name]
	return nonos && !slices.Contains(alsoTheAgents, name)
}

// OwnFlags are the flags of nono's that the student gives with
// kp claude --nono '<flags>' (part Q; Frank, 15 Dec 2026:
// "Expertenschalter"): line split as a shell splits words, with ' and "
// and \. kp does not check what they open; with them its locks may not
// hold (docs/sandbox.md). It refuses kp's own flags (kpsOwn), a flag nono
// does not know (runFlags) or one without the value it needs, a bare --,
// and a word that is not a flag.
// nono takes the first word without dashes for the program it starts,
// with all after it, so such a word would start that program in place of
// the agent (under Linux without kp's lock on Unix sockets). A flag's
// value therefore goes after "=": --read=/opt/data. A flag with two values
// (--env-credential-map) cannot go through.
func OwnFlags(line string) ([]string, error) {
	words, err := splitWords(line)
	if err != nil {
		return nil, err
	}
	if len(words) == 0 {
		return nil, errors.New("--nono needs flags of nono's, for example: kp claude --nono '--read=/opt/data'")
	}
	for _, w := range words {
		name, value, eq := strings.Cut(w, "=")
		values, nonos := runFlags[name]
		switch {
		case w == "--":
			return nil, errors.New("--nono takes no bare --: kingo-pod names the program that nono starts")
		case !strings.HasPrefix(w, "--"):
			return nil, fmt.Errorf("%q in --nono is not a flag. Each flag begins with --, and a value goes after =, for example --read=/opt/data", w)
		case slices.Contains(kpsOwn, name):
			return nil, fmt.Errorf("kingo-pod sets %s itself, so --nono cannot take it", name)
		case !nonos:
			return nil, fmt.Errorf("nono has no flag %s: see nono run --help", name)
		case values == 0 && eq:
			return nil, fmt.Errorf("%s in --nono takes no value", name)
		case values == 1 && value == "":
			return nil, fmt.Errorf("%s in --nono needs a value after =, in the same word, as in --read=/opt/data", name)
		case values == 2:
			return nil, fmt.Errorf("%s takes two values, and in --nono a flag takes one at most", name)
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

// NamesHosts reports whether flags name the hosts that the agent may
// reach, so that nono closes all others.
func NamesHosts(flags []string) bool {
	return slices.ContainsFunc(Names(flags), func(f string) bool { return f == "--allow-domain" || f == "--network-profile" })
}

// LineNames are the names of the flags in a line for --nono, without
// their values: what kp shows of a kept line (kp projects, and kp status
// --all, which a student sends to the teacher).
func LineNames(line string) []string {
	words, _ := splitWords(line)
	return Names(words)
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
