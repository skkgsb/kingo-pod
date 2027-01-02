package cli

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/programs"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
	"github.com/skkgsb/kingo-pod/v2/internal/shell"
)

// A course's programs ([programs], course/programs.go): a teacher who names
// one counts on it (Frank, 2 Jan 2027: "deshalb sollten wir nicht zu leicht
// darüber hinweg gehen"). So kp asks to install what is missing right at
// the course's installation, and again at each start of an agent in its
// project until it is there. It stops neither: most of a course does
// without the program of one exercise.

// programAt is where the program name of the course is for the agents, or "".
func (a *App) programAt(spec *course.Spec, name string) string {
	return a.Program(a.GOOS, name, spec.Programs[name].Package(a.GOOS, name))
}

// lackedPrograms are the programs of the course that this laptop lacks.
func (a *App) lackedPrograms(spec *course.Spec) []string {
	if spec == nil {
		return nil
	}
	return slices.DeleteFunc(spec.ProgramNames(), func(name string) bool { return a.programAt(spec, name) != "" })
}

// courseShims are the course's programs that the student's PATH does not
// find, such as Homebrew's java, or only behind another one of that name,
// which the sandbox may close: kp's folder on the agent's PATH then starts
// them (tools.Paths). Only these, so that the folder is the same one for
// nearly every project: kp keeps two of them (tools.Write).
func (a *App) courseShims(spec *course.Spec) map[string]string {
	if spec == nil {
		return nil
	}
	out := map[string]string{}
	for name := range spec.Programs {
		if at := a.programAt(spec, name); at != "" && !sameFile(at, shell.LookPath(name, shell.Getenv(a.Environ(), "PATH"))) {
			out[name] = at
		}
	}
	return out
}

func sameFile(a, b string) bool {
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(fa, fb)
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

// canInstallPrograms reports whether kp can offer to install programs: with
// apt-get and sudo, or with Homebrew, which it gets first where a Mac lacks
// it, and not in a dry run.
func (a *App) canInstallPrograms() bool {
	if a.GOOS == "darwin" {
		return !a.DryRun() && (a.Brew() != "" || a.noHomebrew() == "")
	}
	return !a.DryRun() && a.HasApt()
}

// aptInstall is how kp installs a course's packages: never by removing
// another one, which -y would take as agreed.
var aptInstall = []string{"sudo", "apt-get", "install", "-y", "--no-remove"}

// offerPrograms asks to install the programs of the course c that this
// laptop lacks, and shows the line that it runs: under Linux it runs as
// root, and the package's name is the teacher's. When it may not ask (ask),
// cannot install, or after a no, it says in w what will not work and names
// the line.
func (a *App) offerPrograms(w io.Writer, c string, spec *course.Spec, ask bool) {
	lacks := a.lackedPrograms(spec)
	if len(lacks) == 0 {
		return
	}
	what, them := programsText(spec.Programs, lacks), pronoun(lacks)
	if ask && a.canInstallPrograms() {
		pkgs := a.programPackages(spec, lacks)
		how := "kingo-pod runs this line, which asks for your Linux password: " + strings.Join(append(slices.Clone(aptInstall), pkgs...), " ")
		if a.GOOS == "darwin" {
			how = a.brewHow(pkgs)
		}
		yes, err := a.confirmAsked(fmt.Sprintf("The course %s needs %s, which this laptop does not have. Install %s now?", c, what, them), how)
		if err == nil && yes {
			left := a.installPrograms(spec, lacks)
			if len(left) == 0 {
				fmt.Fprintf(w, "✓ kingo-pod installed %s.\n", andList(lacks))
				return
			}
			fmt.Fprintf(w, "! kingo-pod could not install %s. What needs %s does not work yet. Show the lines above to your teacher, or try it yourself: %s\n",
				andList(left), pronoun(left), a.installProgramsLine(spec, left))
			return
		}
	}
	fmt.Fprintf(w, "! The course %s needs %s, which this laptop does not have. What needs %s does not work until then. Install %s in your own terminal: %s\n",
		c, what, them, them, a.installProgramsLine(spec, lacks))
}

func pronoun(names []string) string {
	if len(names) > 1 {
		return "them"
	}
	return "it"
}

// installPrograms installs the packages of names in the student's terminal
// and returns the programs that are missing after that.
func (a *App) installPrograms(spec *course.Spec, names []string) []string {
	pkgs := a.programPackages(spec, names)
	if a.GOOS == "darwin" {
		a.brewInstall(pkgs)
		return a.lackedPrograms(spec)
	}
	install := func(pkgs ...string) error {
		return a.Terminal(aptInstall[0], append(slices.Clone(aptInstall[1:]), pkgs...)...)
	}
	// all at once; a fresh Ubuntu may lack the lists of packages. When sudo
	// lets nobody in, update fails too: no more questions for the password
	// then. After that each by itself: a name that apt-get does not know must
	// not keep the others away
	if install(pkgs...) != nil && a.Terminal("sudo", "apt-get", "update") == nil {
		for _, pkg := range pkgs {
			install(pkg)
		}
	}
	return a.lackedPrograms(spec)
}

// installProgramsLine is the line that installs names, and what a Mac
// without Homebrew needs first.
func (a *App) installProgramsLine(spec *course.Spec, names []string) string {
	line := programs.InstallLine(a.GOOS, a.programPackages(spec, names))
	if a.GOOS == "darwin" && a.Brew() == "" {
		line += ". This needs Homebrew first"
		if why := a.noHomebrew(); why != "" {
			return line + ", " + why + "."
		}
		line += ": https://brew.sh"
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
	offer := ""
	if a.canInstallPrograms() {
		offer = fmt.Sprintf(" kpc offers to install what is missing when it starts in %s.", p.Name)
	}
	return finding{warn, fmt.Sprintf("The course %s needs %s, which this laptop does not have.%s To install %s yourself, type: %s",
		p.Course, programsText(in.Spec.Programs, lacks), offer, pronoun(lacks), a.installProgramsLine(&in.Spec, lacks))}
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
