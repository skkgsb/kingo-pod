package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
	"github.com/skkgsb/kingo-pod/v2/internal/version"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// Where a command shows up in the help (Skizze, "Befehle"): students see
// their few commands in "kingo help"; "kingo help all" adds the rest.
const (
	levelKey = "kingo-level"
	Student  = "student" // kingo help
	More     = "more"    // kingo help all
	Teacher  = "teacher" // kingo help all, own part
)

func level(c *cobra.Command) string {
	if l := c.Annotations[levelKey]; l != "" {
		return l
	}
	return More
}

// writeHelp prints kingo's own help page. It lists only commands that
// exist, so a student never reads about something that is not there.
func (a *App) writeHelp(w io.Writer, root *cobra.Command, all bool) {
	fmt.Fprintf(w, "kingo-pod %s · %s\n\n", version.Version, root.Short)

	var student, more, teacher []*cobra.Command
	for _, c := range root.Commands() {
		if c.Hidden || !c.IsAvailableCommand() && c.Name() != "help" {
			continue
		}
		switch level(c) {
		case Student:
			student = append(student, c)
		case Teacher:
			teacher = append(teacher, c)
		default:
			more = append(more, c)
		}
	}
	if kc, _, err := root.Find([]string{"kpc"}); err == nil && kc != root {
		// the agents in a section of their own, each line on its own, for
		// "the same" is lost when a line wraps (Frank, 4 Dec 2026: "hilfe
		// und menu verständlich halten (kann kurz sein wenn klar)", "'the
		// same' ist ganz grosser mist (text verschiebt oft im terminal)",
		// "als eigener abschnitt"; for --yolo: "sag auch ('yolo')"); kpc as
		// last time, the switches after the long name (part O)
		fmt.Fprintln(w, "Start an agent in your project:")
		var short, long []string
		for _, s := range shortcut.All {
			fmt.Fprintf(w, "  %-7s start %s as last time in this project\n", s.Name, versions.Label(s.Agent))
			short, long = append(short, s.Name), append(long, "kp "+s.Agent)
		}
		fmt.Fprintf(w, "  %s: start with the switches you type\n", strings.Join(long, ", "))
		fmt.Fprintln(w, "  --yolo: the agent acts without asking (kp claude --yolo)")
		fmt.Fprintln(w, "  --continue: the agent goes on with your last session")
		fmt.Fprintln(w, "  --nono '<flags>': your own flags for nono, unchecked (docs/sandbox.md)")
		fmt.Fprintf(w, "  %s take --yolo, --continue and --nono of the last start\n", strings.Join(short, ", "))
		fmt.Fprintln(w, "  --read <folder>: the agent may also read this folder, this time")
		fmt.Fprintln(w, "  --write <folder>: the agent may also change this folder, this time")
		fmt.Fprintln(w, "  --login: your Claude login, here and next time (kp claude --login)")
		fmt.Fprintln(w, "  --key <name>: this key, here and next time (kp claude --key ollama)")
		fmt.Fprintln(w, "\nCommands:")
	}
	for _, c := range student {
		line(w, "kp "+c.Name(), c.Short)
	}
	if !all {
		fmt.Fprintln(w, "\nMore: kp help all")
		return
	}
	if len(more) > 0 {
		fmt.Fprintln(w, "\nMore:")
		for _, c := range more {
			line(w, "kp "+c.Name(), c.Short)
		}
	}
	a.writeCourseCommands(w)
	if len(teacher) > 0 {
		fmt.Fprintln(w, "\nFor teachers:")
		for _, c := range teacher {
			line(w, "kp "+c.Name(), c.Short)
		}
	}
	fmt.Fprintln(w)
	line(w, "kp --version", "kingo-pod's version, in one line")
}

func line(w io.Writer, name, what string) {
	fmt.Fprintf(w, "  %-18s %s\n", name, what)
}
