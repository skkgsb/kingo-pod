package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/fetch"
	"github.com/skkgsb/kingo-pod/v2/internal/programs"
)

// Homebrew installs a course's programs on a Mac, and what the agents need
// beside LibreOffice. A Mac without it gets it
// from kp, with the same yes (Frank, 2 Jan 2027: "kp sollte homebrew
// installieren"): the package of Homebrew's own release, a fixed version
// with its SHA-256 (versions.toml). Not the script of brew.sh: that one
// first installs Apple's Command Line Tools, several GB, which the package
// and Homebrew's ready-built programs do without on a Mac with Apple's chip
// (docs.brew.sh/Installation).

// noHomebrew says why this Mac cannot get Homebrew, or "" when it can. It
// takes no new Mac with an Intel chip (its script and its package refuse
// one); on a macOS before 15 the package's installer says so itself.
func (a *App) noHomebrew() string {
	if _, err := a.Homebrew(); err != nil {
		return "which can no longer be installed on a Mac with an Intel chip. Ask your teacher for another way"
	}
	return ""
}

// getHomebrew installs Homebrew in the student's terminal: macOS's
// installer asks for the password once. The package puts brew on the PATH
// of new terminals (/etc/paths.d/homebrew).
func (a *App) getHomebrew(ctx context.Context) error {
	it, err := a.Homebrew()
	if err != nil {
		return err
	}
	fmt.Fprintf(a.Err, "kingo-pod is downloading Homebrew %s …\n", it.Version)
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	file, err := fetch.Download(ctx, a.HTTP, it, a.Places.Cache)
	if err != nil {
		return err
	}
	pkg := file + ".pkg" // installer goes by the ending
	defer func() { os.Remove(file); os.Remove(pkg) }()
	if err := os.Rename(file, pkg); err != nil {
		return err
	}
	if err := a.Terminal("sudo", "/usr/sbin/installer", "-pkg", pkg, "-target", "/"); err != nil {
		return fmt.Errorf("its installer stopped: %w", err)
	}
	if a.Brew() == "" {
		return errors.New("its installer ended, but brew is not there")
	}
	programs.BrewOnPath()
	fmt.Fprintln(a.Err, "✓ kingo-pod installed Homebrew. In a new terminal window you can type brew yourself.")
	return nil
}

// brewHow is what the question for pkgs says of what kp runs then.
func (a *App) brewHow(pkgs []string) string {
	line := "this line: " + programs.InstallLine("darwin", pkgs)
	if a.Brew() != "" {
		return "kingo-pod runs " + line
	}
	return "This needs Homebrew, which your Mac does not have yet. kingo-pod downloads Homebrew (170 MB) and runs its installer, which asks for your Mac password. Then it runs " + line
}

// brewInstall installs pkgs in the student's terminal, each by itself: a name
// that Homebrew does not know must not keep the others away.
func (a *App) brewInstall(pkgs []string) {
	if a.Brew() == "" {
		if err := a.getHomebrew(context.Background()); err != nil {
			fmt.Fprintf(a.Err, "! kingo-pod could not install Homebrew: %v.\n", err)
			return
		}
	}
	for _, pkg := range pkgs {
		a.Terminal(a.Brew(), "install", pkg)
	}
}
