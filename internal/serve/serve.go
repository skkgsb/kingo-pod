// Package serve is kingo-pod's list of who else may search which folder on
// this computer (kp search serve; Frank, 31 Dec 2026: the search on his
// office PC, for colleagues with agents of their own), and the service of
// systemd that keeps the search running for them: without an agent, after
// a logout and after a restart. The list lies beside the keys, where no
// project's agent reaches it, so that no agent lets anybody in.
package serve

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/pelletier/go-toml/v2"
	"golang.org/x/text/unicode/norm"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/search"
)

// Person is somebody who may search.
type Person struct {
	// ID is what the person's search key is made of (search.PersonToken):
	// new for each person added, so that a person who was removed and is
	// added again gets another key, and the old one opens nothing.
	ID   string `toml:"id"`
	Name string `toml:"name"`
	// Folders are the folders the person searches: full paths, links
	// resolved.
	Folders []string `toml:"folders"`
}

// List is the people, whether they may search now, and the address at which
// their computers reach this one, when it has one.
type List struct {
	On      bool     `toml:"on"`
	Address *Address `toml:"address,omitempty"`
	People  []Person `toml:"person"`
	// Broken: its file cannot be read, and nobody is on it.
	Broken bool `toml:"-"`
}

const header = "# Who else may search which folder on this computer. kingo-pod writes this file; change it with: kp search serve\n\n"

// Load reads the list; a missing file is an empty list. One with an address
// that is none, or a network, as after a change by hand, cannot be read:
// then nobody on it gets in, and every command says so.
func Load(file string) (*List, error) {
	l := &List{}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return l, nil
	}
	if err == nil {
		err = toml.Unmarshal(data, l)
	}
	if at := l.Address; err == nil && at != nil {
		if at.Name, err = CheckAddress(at.Name); err == nil {
			at.From, err = CheckNetworks(at.From)
		}
	}
	if err != nil {
		return nil, fmt.Errorf("kingo-pod cannot read %s: %w", file, err)
	}
	return l, nil
}

// Save writes the list in one step. The caller read it under the same
// lock.
func (l *List) Save(file string) error {
	body, err := toml.Marshal(l)
	if err != nil {
		return err
	}
	return fsx.WriteFile(file, append([]byte(header), body...), 0o600, 0o700)
}

// Now are the people who may search now: nobody while it is off.
func (l *List) Now() []Person {
	if !l.On {
		return nil
	}
	return l.People
}

// Serves reports whether the search runs for others now: for the people on
// the list, or at its address, for those who come on it.
func (l *List) Serves() bool { return l.On && (len(l.People) > 0 || l.Address != nil) }

// Outside is what the search's own list says of other computers: nil, for
// none of them, when this list has no address or is off, also while the web
// server is still about to end.
func (l *List) Outside() *search.Outside {
	if !l.On || l.Address == nil {
		return nil
	}
	return &search.Outside{Address: l.Address.Name, From: l.Address.From}
}

// Find is the person called name, as typed, or nil.
func (l *List) Find(name string) *Person {
	name = norm.NFC.String(name)
	for i := range l.People {
		if l.People[i].Name == name {
			return &l.People[i]
		}
	}
	return nil
}

// Called is the folder on the list whose last name is name, as typed; ""
// for none.
func (l *List) Called(name string) string {
	for _, p := range l.People {
		for _, dir := range p.Folders {
			if search.Names(name, filepath.Base(dir)) {
				return dir
			}
		}
	}
	return ""
}

// Clash is a folder of dirs and another one with its last name, on the list
// or in dirs too; "" for none. People elsewhere know a folder of this
// computer by that name, which must not lead to another folder one day.
func (l *List) Clash(dirs []string) (one, other string) {
	all := dirs
	for _, p := range l.People {
		all = append(slices.Clip(all), p.Folders...)
	}
	for _, one := range dirs {
		for _, other := range all {
			if one != other && norm.NFC.String(filepath.Base(one)) == norm.NFC.String(filepath.Base(other)) {
				return one, other
			}
		}
	}
	return "", ""
}

// CheckName is name as the list keeps it, or why it is no name for a
// person: letters of any script, digits, and - _ . between them, so that
// it is one word in a terminal and in a table.
func CheckName(name string) (string, error) {
	name = norm.NFC.String(name)
	runes := []rune(name)
	ok := len(runes) > 0 && len(runes) <= 40
	for i, r := range runes {
		word := unicode.IsLetter(r) || unicode.IsDigit(r) || i > 0 && unicode.IsMark(r)
		ok = ok && (word || i > 0 && i < len(runes)-1 && strings.ContainsRune("-_.", r))
	}
	if !ok {
		return "", fmt.Errorf("%q cannot be a person's name here. Take one word of letters and digits, for example: kim or min-ji", name)
	}
	return name, nil
}

// Service is the name of the systemd service that keeps the search running.
// It names kingo-pod alone: what else is to run without a login one day
// comes into the same service, and under another name, the old one would
// stay on the computers that have it.
const Service = "kingo-pod.service"

// Keep is the command of kingo-pod that the service runs.
var Keep = []string{"search", "serve", "keep"}

// Unit is the file of the service: the systemd of the user (not the
// system's) runs program with Keep from the start of the computer on.
// KillMode: a stop ends kp alone, not Podman's helpers of the container,
// which kp started and which the search needs. env are variables the
// service needs, "NAME=value": where this user's kingo-pod keeps its
// files, when that is not the usual place.
func Unit(program string, env []string) string {
	var b strings.Builder
	b.WriteString("# kingo-pod writes this file: kp search serve on. kp search serve off turns the service off, and kp uninstall deletes the file.\n" +
		"[Unit]\nDescription=kingo-pod's document search, for the people on the list of kp search serve\nStartLimitIntervalSec=0\n\n" +
		"[Service]\n")
	for _, e := range env {
		b.WriteString("Environment=" + quoted(e, false) + "\n")
	}
	b.WriteString("ExecStart=" + quoted(program, true) + " " + strings.Join(Keep, " ") + "\n" +
		"Restart=on-failure\nRestartSec=30\nKillMode=process\n\n" +
		"[Install]\nWantedBy=default.target\n")
	return b.String()
}

// quoted is s as one word of a unit file (systemd.syntax(7),
// systemd.service(5)): % begins a specifier everywhere, and $ a variable
// in a command.
func quoted(s string, command bool) string {
	s = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%", "\n", `\n`).Replace(s)
	if command {
		s = strings.ReplaceAll(s, "$", "$$")
	}
	return `"` + s + `"`
}
