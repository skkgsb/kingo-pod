package sandbox

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// kpsOwn are nono's flags that kp sets itself, or that break its start:
// --detached would leave nono in the background, and kp would commit
// before the session ends. A second --profile or --allow-cwd nono refuses
// anyway; kp says why first.
var kpsOwn = []string{
	"--profile", "--allow-cwd", "--workdir", "--silent", "--dry-run",
	"--config", "--no-diagnostics", "--detached", "--detach",
}

// OwnFlags are the flags of nono's that the student gives with
// kp claude --nono '<flags>' (part Q; Frank, 15 Dec 2026:
// "Expertenschalter"): line split as a shell splits words, with ' and "
// and \. kp does not check what they open; with them its locks may not
// hold (docs/sandbox.md). It refuses three things only: kp's own flags
// (kpsOwn), a bare --, and a word that is not a flag. nono takes the
// first word without dashes for the program it starts, with all after it,
// so such a word would start that program in place of the agent (under
// Linux without kp's lock on Unix sockets). A flag's value therefore goes
// after "=": --read=/opt/data.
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
		}
	}
	return words, nil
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
