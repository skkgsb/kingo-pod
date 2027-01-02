// Package cli is kingo's command line: the commands, the help and the
// way errors reach the student.
package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/spf13/cobra"

	"github.com/skkgsb/kingo-pod/v2/internal/apps"
	"github.com/skkgsb/kingo-pod/v2/internal/browser"
	"github.com/skkgsb/kingo-pod/v2/internal/fetch"
	"github.com/skkgsb/kingo-pod/v2/internal/keys"
	"github.com/skkgsb/kingo-pod/v2/internal/libreoffice"
	"github.com/skkgsb/kingo-pod/v2/internal/login"
	"github.com/skkgsb/kingo-pod/v2/internal/logx"
	"github.com/skkgsb/kingo-pod/v2/internal/machine"
	"github.com/skkgsb/kingo-pod/v2/internal/places"
	"github.com/skkgsb/kingo-pod/v2/internal/programs"
	"github.com/skkgsb/kingo-pod/v2/internal/serve"
	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
	"github.com/skkgsb/kingo-pod/v2/internal/version"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// App is one run of kingo. Tests build one with their own streams, places
// and environment.
type App struct {
	In io.Reader
	// inLines reads In from a pipe, line by line (lines)
	inLines *bufio.Reader
	Out     io.Writer
	Err     io.Writer
	Getenv  func(string) string
	Places  places.Places
	Log     *slog.Logger

	HTTP          *http.Client
	OpenRouterURL string
	// ModelsURL is OpenRouter's list of models (keys.LookUpModel), ZDRURL
	// its list of endpoints without data retention (keys.KeepsNothing)
	ModelsURL    string
	ZDRURL       string
	AnthropicURL string
	Now          func() time.Time
	// DiskEncrypted says whether the disk is encrypted: FileVault on a Mac,
	// BitLocker under WSL (diskCheck); ask it through disk, once per run.
	DiskEncrypted func(context.Context) diskState

	// ClaudeTokenURL is where kp's store of the Claude login renews it
	// (login.TokenURL); tests: their own.
	ClaudeTokenURL string

	GOOS    string                 // runtime.GOOS; tests set another
	WSL     bool                   // Linux inside Windows
	Cwd     func() (string, error) // where kingo was started
	Environ func() []string        // the environment kingo got
	// Spawn runs a program in dir and waits for it: nono, after which kingo
	// commits, and sh for a course's command.
	Spawn  func(dir, path string, argv, env []string) (int, error)
	Open   func(dir string) error // shows a folder in the Finder or the Explorer
	Browse func(url string) error // shows a page in the student's browser
	// Command runs a helper of the system and waits: open -a Terminal, pbs.
	Command func(name string, args ...string) error
	// Output runs a helper of the system and returns what it wrote to
	// stdout: Windows' programs under WSL (windows.go), wslpath, fdesetup;
	// nil: none.
	Output func(ctx context.Context, name string, args ...string) ([]byte, error)
	Root   func() bool // kingo runs as root (sudo)
	// Restart runs another kingo in place of this one (after kingo update).
	Restart func(path string, argv []string) error
	// Terminal runs a program in the student's terminal and waits: sudo
	// apt-get, which asks for the password.
	Terminal func(name string, args ...string) error
	// BrowserNeeds are the packages of the system the browser at path
	// lacks (Linux; browser.Missing).
	BrowserNeeds func(ctx context.Context, path string) []string
	// LibreOfficeNeeds are what the agents lack beside LibreOffice on this
	// laptop (libreoffice.Missing; part P).
	LibreOfficeNeeds func(ctx context.Context, goos string) []string
	// Program is where a program of the system is for the agents, by its
	// command and its package, or "" (programs.Find), and Brew is Homebrew's
	// (programs.Brew).
	Program func(goos, name, pkg string) string
	Brew    func() string
	// Homebrew is the download of Homebrew's package for this Mac, for a
	// Mac without it, or an error where Homebrew takes no new Mac.
	Homebrew func() (fetch.Item, error)
	// HasApt reports whether kp can install packages under Linux
	// (browser.CanInstall: apt-get and sudo).
	HasApt func() bool
	Laptop func(context.Context) machine.Info // what kingo status says about the laptop
	// FinderFree is the room the Finder shows on a Mac (machine.FinderFree);
	// nil: none
	FinderFree func(context.Context) (uint64, bool)
	// Podman runs Podman for the apps; nil: the podman FindPodman finds.
	Podman     apps.Runner
	FindPodman func() (string, error)
	// AppsSettle is how long kp up gives an app without an address to stop
	// right after its start (apps.Manager.Settle); tests: 0.
	AppsSettle time.Duration
	// AppsMailSync is how long kp up waits for the first sync of a
	// mailbox (apps.Manager.MailSync); tests: 0.
	AppsMailSync time.Duration
	// ServeEvery is how long kp search serve keep waits between two looks
	// at the document search; tests: less.
	ServeEvery time.Duration
	serveSaid  sync.Once // the list of kp search serve cannot be read (App.serving)
	// AskAddress asks the search at its address for other computers
	// (serve.Ask); LookUp is where a name leads in the DNS; PortStart is the
	// file of the kernel with the first port that programs without root may
	// open, "" for none; PortFile is where the student's line for it is kept.
	// Tests: their own.
	AskAddress func(ctx context.Context, name string) (serve.Certificate, error)
	LookUp     func(ctx context.Context, name string) ([]netip.Addr, error)
	PortStart  string
	PortFile   string
	// Form shows a menu or a question in the terminal; nil: huh. Tests
	// answer in the student's place (student, in ask_test.go).
	Form func(*huh.Form) error
	// Enclave locks and opens the keys with Touch ID (part 7d); nil: this
	// Mac's Secure Enclave, through age-plugin-se (App.enclave).
	Enclave keys.Enclave
	// KeyPeer says which process may ask the session of a start for the
	// key; nil: kp itself, started by the nono this kp started
	// (keys.NonoChild). The tests ask from their own process.
	KeyPeer func(pid int) error
	// KeySockets is the folder of the sessions' sockets; "": kp's state
	// folder (keySockets). The tests' homes are too deep for a socket.
	KeySockets string

	openerOnce sync.Once
	keyOpener  *keys.Opener // opens the keys, one Touch ID per kp

	// WinDir is C:\Windows as Ubuntu sees it, under WSL; "": found at its
	// first use (winDir).
	WinDir string
	// ProcNet is the folder of the kernel's tables of sockets under Linux,
	// /proc/net (listens, which only WSL needs); "": none. Tests set their
	// own.
	ProcNet string

	winDirOnce   sync.Once
	winOnce      sync.Once
	winDownloads string   // Windows' Downloads, under WSL (windowsDownloads)
	diskOnce     diskOnce // App.DiskEncrypted's answer (disk)
}

// Main runs kingo with the real streams and returns the exit code.
func Main() int {
	p, err := places.Current()
	if err != nil {
		fmt.Fprintln(os.Stderr, "kp:", err)
		return 1
	}
	// No log for kp login store: nono starts it for each request it has
	// no answer to, each minute or so of each session, and without the
	// environment. Its lines would push what matters out of the log
	// (logx keeps 1 MiB), and with the student's XDG_STATE_HOME gone,
	// they would go to a folder kp does not use.
	log, closeLog := slog.New(slog.DiscardHandler), func() error { return nil }
	if !isLoginStore(os.Args[1:]) {
		log, closeLog = logx.Open(p.LogFile())
	}
	defer closeLog()
	a := &App{
		In: os.Stdin, Out: os.Stdout, Err: os.Stderr, Getenv: os.Getenv, Places: p, Log: log,
		HTTP:          &http.Client{},
		OpenRouterURL: testURL(os.Getenv, "KINGO_OPENROUTER_URL", keys.OpenRouterURL),
		ModelsURL:     keys.OpenRouterModelsURL,
		ZDRURL:        keys.ZDREndpointsURL,
		AnthropicURL:  testURL(os.Getenv, "KINGO_ANTHROPIC_URL", keys.AnthropicURL),
		Now:           time.Now,
		GOOS:          runtime.GOOS,
		WSL:           isWSL(),
		ProcNet:       "/proc/net",
		Cwd:           os.Getwd,
		Environ:       os.Environ,
		Spawn:         spawn,
		Command:       command,
		Output:        output,
		Root:          func() bool { return os.Geteuid() == 0 },
		Restart:       func(path string, argv []string) error { return syscall.Exec(path, argv, os.Environ()) },
		AppsSettle:    3 * time.Second,
		AppsMailSync:  20 * time.Second,
		ServeEvery:    time.Minute,
		PortStart:     "/proc/sys/net/ipv4/ip_unprivileged_port_start",
		PortFile:      "/etc/sysctl.d/90-kingo-pod.conf",

		// nono starts kp login store without the environment: no test URL
		ClaudeTokenURL: login.TokenURL,
	}
	a.AskAddress = func(ctx context.Context, name string) (serve.Certificate, error) {
		return serve.Ask(ctx, name, fmt.Sprintf("127.0.0.1:%d", apps.Address.Port), nil)
	}
	a.LookUp = func(ctx context.Context, name string) ([]netip.Addr, error) {
		return net.DefaultResolver.LookupNetIP(ctx, "ip", name)
	}
	a.Open = a.openFolder
	a.Browse = a.openURL
	a.DiskEncrypted = a.diskCheck()
	a.Terminal = func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stderr, os.Stderr
		return cmd.Run()
	}
	a.BrowserNeeds = browser.Missing
	a.LibreOfficeNeeds = libreoffice.Missing
	if a.GOOS == "darwin" {
		programs.BrewOnPath()
	}
	a.Program, a.Brew, a.HasApt = programs.Find, programs.Brew, browser.CanInstall
	a.Homebrew = func() (fetch.Item, error) { return versions.Item("homebrew", versions.Platform()) }
	a.Laptop = func(ctx context.Context) machine.Info {
		return machine.Read(ctx, a.GOOS, a.WSL, a.Places.Home, a.windowsDrive(ctx))
	}
	a.FinderFree = func(ctx context.Context) (uint64, bool) { return machine.FinderFree(ctx, a.Places.Home) }
	a.FindPodman = func() (string, error) { return apps.FindPodman(os.Getenv("PATH")) }
	return a.Run(os.Args[1:])
}

// testURL is the provider's address real, unless a test points kingo to a
// fake server on this laptop (KINGO_OPENROUTER_URL=http://127.0.0.1:…).
// Other addresses are ignored, so the variable cannot send a key elsewhere.
func testURL(getenv func(string) string, name, real string) string {
	if v := getenv(name); onThisLaptop(v, false) {
		return v
	}
	return real
}

// onThisLaptop reports whether v is an address on this laptop, the only
// kind a test may put in place of a real server: http://127.0.0.1:<port>/…,
// and with file also file:///…. It reads v as the HTTP client does, so
// http://127.0.0.1:1@example.com/ (host: example.com) is not one.
func onThisLaptop(v string, file bool) bool {
	u, err := url.Parse(v)
	if err != nil || u.User != nil || u.Opaque != "" {
		return false
	}
	switch u.Scheme {
	case "http":
		return u.Host == "127.0.0.1:"+u.Port() && u.Port() != ""
	case "file":
		return file && u.Host == "" && strings.HasPrefix(u.Path, "/")
	}
	return false
}

// DryRun reports whether kingo only prints what it would do
// (KINGO_DRY_RUN=1, as kingo 1.4's KINGO_CLAUDE_DRY_RUN).
func (a *App) DryRun() bool { return a.Getenv("KINGO_DRY_RUN") == "1" }

// Run runs one command line and returns the exit code: 0 done, 1 failed,
// 2 kingo did not understand the command line.
func (a *App) Run(args []string, extra ...*cobra.Command) int {
	root := a.root(extra...)
	path, err := a.execute(root, args)
	if err == nil {
		a.Log.Info("done", "command", path)
		return 0
	}
	var code exitCode
	if errors.As(err, &code) {
		return int(code) // the program said what went wrong
	}
	err = friendly(err)
	fmt.Fprintf(a.Err, "kp: %s\n", err)
	var u usageError
	if errors.As(err, &u) {
		// The text may hold what was typed, even a key by mistake: log only that it happened.
		a.Log.Info("usage error", "command", path)
		return 2
	}
	a.Log.Info("failed", "command", path, "error", err.Error())
	return 1
}

// execute runs args: a command of kingo, else a command of a course
// (findCall). path names it for the log.
func (a *App) execute(root *cobra.Command, args []string) (path string, err error) {
	call, err := a.findCall(root, args)
	switch {
	case err != nil:
		return "kp " + args[0], err
	case call != nil:
		return "kp " + call.name, a.runCall(call)
	}
	root.SetArgs(args)
	cmd, err := root.ExecuteC()
	return cmd.CommandPath(), err
}

func init() {
	// the help lists the commands in the order of commands(), not A to Z
	cobra.EnableCommandSorting = false
}

// commands are kingo's commands, in the order the help lists them.
// Each part of the build adds its own here.
func (a *App) commands() []*cobra.Command {
	return slices.Concat(a.agentCmds(),
		[]*cobra.Command{a.statusCmd(), a.projectsCmd(), a.searchCmd(), a.keysCmd(), a.undoCmd(), a.updateCmd(), a.doctorCmd(), a.installCmd()},
		a.setupCmds(),
		a.appsCmds(),
		[]*cobra.Command{a.loginCmd(), a.mailCmd(), a.courseCmd(), a.backupCmd()})
}

// isLoginStore reports whether args are kp login store, the command that
// nono starts for kp's store of the Claude login (part M).
func isLoginStore(args []string) bool {
	return len(args) >= 2 && args[0] == "login" && args[1] == "store"
}

// isWSL reports whether this Linux runs inside Windows (WSL sets
// WSL_DISTRO_NAME; the kernel names Microsoft).
func isWSL() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	data, err := os.ReadFile("/proc/sys/kernel/osrelease")
	return err == nil && strings.Contains(strings.ToLower(string(data)), "microsoft")
}

func (a *App) root(extra ...*cobra.Command) *cobra.Command {
	root := &cobra.Command{
		Use:               "kp",
		Short:             "your coding agent, and your course, on this laptop",
		Version:           version.Version,
		SilenceUsage:      true,
		SilenceErrors:     true,
		CompletionOptions: cobra.CompletionOptions{HiddenDefaultCmd: true},
		RunE: func(c *cobra.Command, _ []string) error {
			a.writeHelp(c.OutOrStdout(), c)
			return nil
		},
		ValidArgsFunction: a.completeCourseCommands, // Tab: the course's commands too
		PersistentPreRun: func(c *cobra.Command, _ []string) {
			a.Log.Info("run", "command", c.CommandPath())
		},
	}
	root.SetIn(a.In)
	root.SetOut(a.Out)
	root.SetErr(a.Err)
	root.SetVersionTemplate("kingo-pod {{.Version}}\n")
	// cobra's last line of a help, shorter, so that it fits 80 columns
	// also as "kp course signing-keys [command] --help"
	root.SetUsageTemplate(strings.Replace(root.UsageTemplate(), "for more information about a command.", "for more about a command.", 1))
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return usageError{fmt.Sprintf("%s. See: kp help", err)}
	})
	root.AddCommand(append(a.commands(), extra...)...)

	defaultHelp := root.HelpFunc()
	root.SetHelpFunc(func(c *cobra.Command, args []string) {
		if c == root {
			a.writeHelp(c.OutOrStdout(), root)
			return
		}
		defaultHelp(c, args)
	})
	// Added as a real subcommand too: cobra wires its help command only
	// into a root that already has subcommands.
	help := &cobra.Command{
		Use:         "help [all | <command>]",
		Short:       "what kingo-pod can do: every command",
		Annotations: map[string]string{levelKey: Student},
		RunE: func(c *cobra.Command, args []string) error {
			switch {
			case len(args) == 0, len(args) == 1 && args[0] == "all": // all: the old name
				a.writeHelp(c.OutOrStdout(), root)
				return nil
			}
			target, _, err := root.Find(args)
			if err != nil || target == root {
				if call, _ := a.findCall(root, args); call != nil {
					a.writeCallHelp(c.OutOrStdout(), call)
					return nil
				}
				if err := formerShortcut(args[0]); err != nil {
					return err
				}
				return usageError{fmt.Sprintf("kingo-pod has no command %q. See: kp help", strings.Join(args, " "))}
			}
			return target.Help()
		},
	}
	root.AddCommand(help)
	root.SetHelpCommand(help)
	return root
}

// exitCode passes on the exit code of a program kingo ran and waited for.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit code %d", int(e)) }

// usageError means kingo did not understand the command line (exit 2).
type usageError struct{ msg string }

func (u usageError) Error() string { return u.msg }

// formerShortcut says what to type in place of name, a shortcut with
// letters of kp 2.0.0-rc.25 and before (parts N and O), and nil for any
// other name.
func formerShortcut(name string) error {
	long, now, ok := shortcut.Former(name)
	if !ok {
		return nil
	}
	return usageError{fmt.Sprintf("kingo-pod has no %s any more. Type %s once in your project: then %s starts %s that way there", name, long, now.Name, versions.Label(now.Agent))}
}

// friendly turns cobra's messages into the student's words.
func friendly(err error) error {
	msg := err.Error()
	if rest, ok := strings.CutPrefix(msg, "unknown command "); ok {
		name := rest
		if i := strings.Index(rest, " for "); i >= 0 {
			name = rest[:i]
		}
		if err := formerShortcut(strings.Trim(name, `"`)); err != nil {
			return err
		}
		return usageError{fmt.Sprintf("%s is not a kingo-pod command. See: kp help", name)}
	}
	if strings.HasPrefix(msg, "accepts ") || strings.HasPrefix(msg, "requires ") {
		return usageError{fmt.Sprintf("%s. See: kp help", msg)}
	}
	return err
}
