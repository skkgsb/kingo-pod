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

// A command's level (Skizze, "Befehle"). kp help shows every command, by
// topic (Frank, 20 Dec 2026: "entferne help all; alles in help").
const (
	levelKey = "kingo-level"
	Student  = "student"
	More     = "more"
	Teacher  = "teacher" // own part
)

func level(c *cobra.Command) string {
	if l := c.Annotations[levelKey]; l != "" {
		return l
	}
	return More
}

// writeHelp prints kingo's own help page. It lists only commands that
// exist, so a student never reads about something that is not there.
func (a *App) writeHelp(w io.Writer, root *cobra.Command) {
	fmt.Fprintf(w, "kingo-pod %s · %s\n\n", version.Version, root.Short)

	byName := map[string]*cobra.Command{}
	for _, c := range root.Commands() {
		if c.Hidden || !c.IsAvailableCommand() && c.Name() != "help" {
			continue
		}
		byName[c.Name()] = c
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
	}
	// by topic, in the order a student needs them (Frank, 20 Dec 2026:
	// "alles schön sortiert listen")
	shown := map[string]bool{}
	for _, g := range helpGroups {
		var cs []*cobra.Command
		for _, n := range g.names {
			if c := byName[n]; c != nil {
				cs = append(cs, c)
			}
			shown[n] = true
		}
		if len(cs) == 0 {
			continue
		}
		fmt.Fprintf(w, "\n%s:\n", g.title)
		for _, c := range cs {
			line(w, "kp "+c.Name(), c.Short)
		}
	}
	var rest []*cobra.Command // a command no group names yet
	for _, c := range root.Commands() {
		if byName[c.Name()] == c && !shown[c.Name()] {
			rest = append(rest, c)
		}
	}
	if len(rest) > 0 {
		fmt.Fprintln(w, "\nOther commands:")
		for _, c := range rest {
			line(w, "kp "+c.Name(), c.Short)
		}
	}
	a.writeCourseCommands(w)
	fmt.Fprintln(w)
	line(w, "kp --version", "kingo-pod's version, in one line")
}

// helpGroups sorts the commands of kp help by topic.
var helpGroups = []struct {
	title string
	names []string
}{
	{"Your projects and keys", []string{"status", "projects", "search", "keys", "undo", "login"}},
	{"Apps and courses", []string{"apps", "up", "down", "logs", "mailbox", "hermes", "install"}},
	{"kingo-pod on this laptop", []string{"update", "setup", "doctor", "uninstall", "help"}},
	{"For teachers", []string{"course"}},
}

func line(w io.Writer, name, what string) {
	fmt.Fprintf(w, "  %-18s %s\n", name, what)
}
