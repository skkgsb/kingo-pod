package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/fetch"
	"github.com/skkgsb/kingo-pod/v2/internal/programs"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// Homebrew installs a course's programs on a Mac, and what the agents need
// beside LibreOffice. A Mac without it gets it
// from kp, with the same yes (Frank, 2 Jan 2027: "kp sollte homebrew
// installieren"): the package of Homebrew's own release, a fixed version
// with its SHA-256 (versions.toml). Not the script of brew.sh: that one
// first installs Apple's Command Line Tools, several GB, which the package
// and Homebrew's ready-built programs do without on a Mac with Apple's chip
// (docs.brew.sh/Installation).

// homebrewFor is the download of Homebrew's package for this platform and
// macOS (machine.MacOS), or an error that says what "Homebrew, which" cannot
// do there: its script and its package refuse a Mac with an Intel chip, and
// the package a macOS before 15.
func homebrewFor(platform string, macOS int) (fetch.Item, error) {
	it, err := versions.Item("homebrew", platform)
	switch {
	case err != nil:
		return it, errors.New("no longer installs on a Mac with an Intel chip. Ask your teacher for another way")
	case macOS < 15:
		return it, errors.New("needs macOS 15 or newer. Update macOS first")
	}
	return it, nil
}

// brewLine is the line that installs pkgs with Homebrew, for the student to
// type, and what a Mac without it needs first.
func (a *App) brewLine(pkgs []string) string {
	line := programs.InstallLine("darwin", pkgs)
	if a.Brew() != "" {
		return line
	}
	if _, err := a.Homebrew(); err != nil {
		return line + ". This needs Homebrew, which " + err.Error() + "."
	}
	return line + ". This needs Homebrew first: https://brew.sh"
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
	// installer goes by the ending; always the same name, so that one at most
	// stays when the student stops kp at the password (Ctrl+C)
	pkg := filepath.Join(a.Places.Cache, "Homebrew.pkg")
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
func (a *App) brewInstall(ctx context.Context, pkgs []string) {
	if a.Brew() == "" {
		if err := a.getHomebrew(ctx); err != nil {
			fmt.Fprintf(a.Err, "! kingo-pod could not install Homebrew: %v.\n", err)
			return
		}
	}
	for _, pkg := range pkgs {
		a.Terminal(a.Brew(), "install", pkg)
	}
}
