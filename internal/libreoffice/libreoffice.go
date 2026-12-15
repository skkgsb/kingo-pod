// Package libreoffice knows what the agents need beside LibreOffice (part
// P; Frank, 15 Dec 2026: "Projekt-Schalter + Kurszeile", named
// "libreoffice"). LibreOffice itself runs in a container of its own
// (apps.OfficeUp; Frank, 15 Dec 2026: "A: eigener Container"): it cannot
// start in the sandbox. What stays on the laptop are a few packages: under
// Linux from Ubuntu, on a Mac from Homebrew.
//
// A colleague found it on 14 Dec 2026: in kp claude under Linux, Claude
// Code's pptx skill could neither start LibreOffice nor build its helper,
// so the agent saw no slide.
package libreoffice

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/skkgsb/kingo-pod/v2/internal/browser"
)

// packages are what the agents need from Ubuntu, each with the command
// that shows it without dpkg: poppler's pdftoppm for pictures of the
// pages; python3-venv, so that an agent can put the Python packages of a
// skill into a .venv of the project (Ubuntu's python3 comes without pip,
// and the sandbox cannot write ~/.local); and gcc with libc6-dev for the
// scripts/office/soffice.py of Anthropic's office skills, which builds a
// helper with gcc when Unix sockets are locked, as kp's lock does under
// Linux, and stops without it (part S; Frank, 15 Dec 2026: "gcc
// anbieten"). The lock holds for a program built here too: the kernel
// keeps it. A package without a command counts only where dpkg can tell.
var packages = []struct{ name, command string }{
	{"poppler-utils", "pdftoppm"},
	{"python3-venv", ""},
	{"gcc", "gcc"},
	{"libc6-dev", ""},
}

// brews are the same on a Mac, from Homebrew: poppler. macOS's python3
// makes a .venv by itself, and the skills' soffice.py needs no helper
// there: nono locks the Unix sockets' connect, not the socket itself.
var brews = []struct{ name, command string }{
	{"poppler", "pdftoppm"},
}

// Missing are the packages this laptop lacks: under Linux those dpkg does
// not list as installed (without dpkg: whose command is not on the PATH),
// on a Mac those whose command is not on the PATH. None on another system.
func Missing(ctx context.Context, goos string) []string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	onPath := func(cmd string) bool { _, err := exec.LookPath(cmd); return err == nil }
	var installed func(string) bool
	if onPath("dpkg-query") {
		// one dpkg-query for all: it names each package it knows with its
		// state and leaves out, with exit status 1, one it does not know
		args := []string{"-W", "-f=${Package} ${db:Status-Abbrev}\n"}
		for _, p := range packages {
			args = append(args, p.name)
		}
		out, _ := exec.CommandContext(ctx, "dpkg-query", args...).Output()
		ok := installedIn(string(out))
		installed = func(name string) bool { return ok[name] }
	}
	return missing(goos, installed, onPath)
}

// installedIn are the packages that dpkg-query's lines ("<name> <state>")
// name as installed (ii), for one architecture or another.
func installedIn(out string) map[string]bool {
	ok := map[string]bool{}
	for line := range strings.Lines(out) {
		name, state, _ := strings.Cut(line, " ")
		ok[name] = ok[name] || strings.HasPrefix(state, "ii")
	}
	return ok
}

func missing(goos string, installed, onPath func(string) bool) []string {
	var need []string
	switch goos {
	case "linux":
		for _, p := range packages {
			if installed != nil && !installed(p.name) || installed == nil && p.command != "" && !onPath(p.command) {
				need = append(need, p.name)
			}
		}
	case "darwin":
		for _, b := range brews {
			if !onPath(b.command) {
				need = append(need, b.name)
			}
		}
	}
	return need
}

// Lacks says what the agents lack beside LibreOffice on this laptop, with
// the line that installs it.
func Lacks(goos string, pkgs []string) string {
	if goos != "darwin" {
		return "LibreOffice for the agents needs a few packages of your Linux beside it. Install them once: " + browser.InstallLine(pkgs)
	}
	msg := "LibreOffice for the agents needs a program that this Mac lacks. Install it once: brew install " + strings.Join(pkgs, " ")
	if _, err := exec.LookPath("brew"); err != nil && !isFile("/opt/homebrew/bin/brew") && !isFile("/usr/local/bin/brew") {
		msg += ". This needs Homebrew first: https://brew.sh"
	}
	return msg
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}
