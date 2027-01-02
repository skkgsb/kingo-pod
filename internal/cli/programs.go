package cli

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/programs"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// A course's programs ([programs], course/programs.go): a teacher who names
// one counts on it (Frank, 2 Jan 2027: "deshalb sollten wir nicht zu leicht
// darüber hinweg gehen"). So kp asks to install what is missing right at
// the course's installation, and again at each start of an agent in its
// project until it is there. It stops neither: most of a course does
// without the program of one exercise.

// lackedPrograms are the programs of the course that this laptop lacks.
func (a *App) lackedPrograms(spec *course.Spec) []string {
	if spec == nil {
		return nil
	}
	return slices.DeleteFunc(spec.ProgramNames(), func(name string) bool { return a.HasProgram(a.GOOS, name) })
}

// programPackages are the packages that bring the programs names, each once.
func (a *App) programPackages(spec *course.Spec, names []string) []string {
	var pkgs []string
	for _, n := range names {
		if pkg := spec.Programs[n].Package(a.GOOS, n); !slices.Contains(pkgs, pkg) {
			pkgs = append(pkgs, pkg)
		}
	}
	return pkgs
}

// programsText names the programs names, with what the course needs each
// for: "ffmpeg (cut the videos of week 5) and pandoc".
func programsText(list map[string]course.Program, names []string) string {
	var out []string
	for _, n := range names {
		if about := list[n].About; about != "" {
			n += " (" + about + ")"
		}
		out = append(out, n)
	}
	return andList(out)
}

// offerPrograms asks to install the programs of the course c that this
// laptop lacks. When it may not ask (ask), cannot install, or after a no, it
// says in w what will not work and names the line.
func (a *App) offerPrograms(w io.Writer, c string, spec *course.Spec, ask bool) {
	lacks := a.lackedPrograms(spec)
	if len(lacks) == 0 {
		return
	}
	them := func() string {
		if len(lacks) > 1 {
			return "them"
		}
		return "it"
	}
	how := "kingo-pod runs sudo apt-get, which asks for your Linux password."
	can := a.HasApt
	if a.GOOS == "darwin" {
		how = "kingo-pod runs: " + programs.InstallLine(a.GOOS, a.programPackages(spec, lacks))
		can = func() bool { return a.Brew() != "" }
	}
	if ask && !a.DryRun() && can() {
		yes, err := a.confirmAsked(fmt.Sprintf("The course %s needs %s, which this laptop does not have. Install %s now?", c, programsText(spec.Programs, lacks), them()), how)
		if err == nil && yes {
			wanted := lacks
			lacks = a.installPrograms(spec, lacks)
			if len(lacks) == 0 {
				fmt.Fprintf(w, "✓ %s: on this laptop now, for you and for the agents.\n", strings.Join(wanted, ", "))
				return
			}
			fmt.Fprintf(w, "! kingo-pod could not install %s. What needs %s does not work yet. Show the lines above to your teacher, or try it yourself: %s\n",
				andList(lacks), them(), a.installProgramsLine(spec, lacks))
			return
		}
	}
	fmt.Fprintf(w, "! The course %s needs %s, which this laptop does not have. What needs %s does not work until then. Install %s in your own terminal: %s\n",
		c, programsText(spec.Programs, lacks), them(), them(), a.installProgramsLine(spec, lacks))
}

// installPrograms installs the packages of names in the student's terminal
// and returns those that are missing after that.
func (a *App) installPrograms(spec *course.Spec, names []string) []string {
	pkgs := a.programPackages(spec, names)
	command := []string{"sudo", "apt-get", "install", "-y"}
	if a.GOOS == "darwin" {
		command = []string{a.Brew(), "install"}
	} else {
		need := func() []string { return a.programPackages(spec, a.lackedPrograms(spec)) }
		a.aptInstall(pkgs, need)
		if left := need(); len(pkgs) > 1 {
			pkgs = left
		} else {
			pkgs = nil // it failed by itself already
		}
	}
	// each by itself: a name that apt-get or Homebrew does not know must
	// not keep the other programs away
	for _, pkg := range pkgs {
		a.Terminal(command[0], append(command[1:len(command):len(command)], pkg)...)
	}
	return a.lackedPrograms(spec)
}

// installProgramsLine is the line that installs names, and what a Mac
// without Homebrew needs first.
func (a *App) installProgramsLine(spec *course.Spec, names []string) string {
	line := programs.InstallLine(a.GOOS, a.programPackages(spec, names))
	if a.GOOS == "darwin" && a.Brew() == "" {
		line += ". This needs Homebrew first: https://brew.sh"
	}
	return line
}

// programsFinding is what kp status says of the programs of p's course.
func (a *App) programsFinding(p *project.Project) finding {
	if p == nil || p.Course == "" {
		return finding{}
	}
	in, err := course.Installed(a.Places.Courses(), p.Course)
	if err != nil || in == nil {
		return finding{}
	}
	lacks := a.lackedPrograms(&in.Spec)
	if len(lacks) == 0 {
		return finding{}
	}
	return finding{warn, fmt.Sprintf("The course %s needs %s, which this laptop does not have. kpc offers to install what is missing when it starts in %s. Or type: %s",
		p.Course, programsText(in.Spec.Programs, lacks), p.Name, a.installProgramsLine(&in.Spec, lacks))}
}

// agentsPrograms are the course's programs as AGENTS.md names them.
func agentsPrograms(spec *course.Spec) []string {
	var out []string
	for _, n := range spec.ProgramNames() {
		line := "`" + n + "`"
		if about := spec.Programs[n].About; about != "" {
			line += ": " + about
		}
		out = append(out, line)
	}
	return out
}
