package course

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/skkgsb/kingo-pod/v2/internal/tools"
)

// A course's programs (Frank, 2 Jan 2027: "wenn ein dozent das in den kurs
// schreibt, dann wird er davon ausgehen, dass es da ist"). [programs] names
// programs of the system that the course's work needs, such as ffmpeg, each
// by its command, with the package it comes in where that has another name.
// kp install and each start of an agent offer to install what the laptop
// lacks. They come from Ubuntu's packages and from Homebrew only, so that a
// course cannot bring a program of its own onto the laptop this way.

// MaxPrograms is the most programs a course may name.
const MaxPrograms = 20

// Program is one of the course's programs.
type Program struct {
	About string `toml:"about"` // what the course needs it for, in a few words
	Apt   string `toml:"apt"`   // Ubuntu's package, "" for the command's name
	Brew  string `toml:"brew"`  // Homebrew's, "" for the command's name
}

// Package is the package with the program name for a system: Homebrew's
// on a Mac, else Ubuntu's.
func (p Program) Package(goos, name string) string {
	pkg := p.Apt
	if goos == "darwin" {
		pkg = p.Brew
	}
	if pkg == "" {
		return name
	}
	return pkg
}

// What kp puts into a command line that runs as root under Linux. apt-get
// takes name- for "remove it", name/release, name=version and name^ for
// more, and a name with a dot or a + that no package has for a pattern, which
// may fit many packages (apt-get(8)); brew takes owner/tap/name for a
// program from anybody, and a name with an ending for a file. So none of
// these get through, and with them some true names of Ubuntu's, such as
// docker.io.
var (
	commandName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]{0,39}$`)
	aptName     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,60}[a-z0-9]$`)
	brewName    = regexp.MustCompile(`^[a-z0-9][a-z0-9+_-]{0,60}(@[0-9]+(\.[0-9]+)*)?$`)
)

// checkPrograms checks [programs]: commands, packages, lines.
func checkPrograms(s Spec, lines lineMap) error {
	fail := lines.fail
	if len(s.Programs) > MaxPrograms {
		return fail(fmt.Sprintf("[programs] names more than %d programs. A course may have at most %d", MaxPrograms, MaxPrograms), "programs")
	}
	for _, name := range s.ProgramNames() {
		p := s.Programs[name]
		if !commandName.MatchString(name) {
			return fail(fmt.Sprintf("%q in [programs] cannot be the command of a program. Write it as one types it in a terminal, such as ffmpeg", name), "programs", name)
		}
		for _, of := range []struct {
			key, whose, own, name, takes string
			ok                           *regexp.Regexp
		}{
			{"apt", "Ubuntu's", p.Apt, p.Package("linux", name), "small letters, digits and -", aptName},
			{"brew", "Homebrew's", p.Brew, p.Package("darwin", name), "small letters, digits, -, _, + and a version such as @3.12", brewName},
		} {
			switch {
			case of.ok.MatchString(of.name):
			case of.own == "":
				return fail(fmt.Sprintf(`%s package cannot have the name %s. Name the package that brings the program, such as %s = { %s = "…" }`, of.whose, name, name, of.key), "programs", name)
			default:
				return fail(fmt.Sprintf(`%s names %q for %s, which kingo-pod does not take as the name of a package. It takes the name of one package in %s own list, of %s`, of.key, of.own, name, of.whose, of.takes), "programs", name, of.key)
			}
		}
		if p.About != "" {
			if err := CheckText(p.About, 80); err != nil {
				return fail(fmt.Sprintf("the about line of the program %s %v. Write in a few words what the course needs it for", name, err), "programs", name, "about")
			}
		}
	}
	return nil
}

// checkBrought refuses a program that this kp brings itself. At the build
// only, not in Parse: a course that a student has must stay readable for a
// later kp that brings one more.
func (s Spec) checkBrought() error {
	for _, name := range s.ProgramNames() {
		if tools.Brings(name) {
			return fmt.Errorf("[programs] in %s names %s, which kingo-pod itself brings to the agents of every project. Take its line out", SpecFile, name)
		}
	}
	return nil
}

// ProgramNames are the commands of the course's programs, sorted.
func (s Spec) ProgramNames() []string { return slices.Sorted(maps.Keys(s.Programs)) }
