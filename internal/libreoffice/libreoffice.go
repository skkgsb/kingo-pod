// Package libreoffice knows what a project's LibreOffice needs (part P;
// Frank, 15 Dec 2026: "Projekt-Schalter + Kurszeile", named "libreoffice"):
// under Linux three folders of the system, which the sandbox then reads,
// and a few packages; on a Mac two programs from Homebrew.
//
// A colleague found it on 14 Dec 2026: in kp claude under Linux, Claude
// Code's pptx skill could neither start LibreOffice nor build its helper,
// so the agent saw no slide.
package libreoffice

import (
	"context"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// Folders are the folders of the system the sandbox reads for LibreOffice
// under Linux; nono's default profile reads them on a Mac already.
//   - /etc/libreoffice: its settings (main.xcd). Ubuntu keeps them there,
//     and the file in /usr/lib/libreoffice is a link to it.
//   - /usr/libexec: gcc's own compiler, cc1 (Ubuntu 24.04).
//   - /usr/include: the C headers.
//
// gcc builds the helper of the pptx skill (scripts/office/soffice.py),
// which LibreOffice needs because kp's lock refuses new Unix sockets
// (sandbox.LockUnixSockets): it takes socketpair(AF_UNIX, SOCK_STREAM),
// which the lock lets through. nono skips a folder that is not there.
var Folders = []string{"/etc/libreoffice", "/usr/libexec", "/usr/include"}

// packages are what the agents need from Ubuntu, each with the command
// that shows it without dpkg: Impress (soffice opens .pptx), gcc for the
// skill's helper, poppler's pdftoppm for pictures of the pages, and
// python3-venv, so that an agent can put the Python packages of a skill
// into a .venv of the project (soffice.py needs defusedxml): Ubuntu's
// python3 comes without pip, and the sandbox cannot write ~/.local. A
// package without a command counts only where dpkg can tell.
var packages = []struct{ name, command string }{
	{"libreoffice-impress", "soffice"},
	{"gcc", "gcc"},
	{"poppler-utils", "pdftoppm"},
	{"python3-venv", ""},
}

// brews are the same on a Mac, from Homebrew: LibreOffice as a cask, which
// puts soffice on the PATH, and poppler.
var brews = []struct{ name, command string }{
	{"libreoffice", "soffice"},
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
		installed = func(name string) bool {
			out, err := exec.CommandContext(ctx, "dpkg-query", "-W", "-f=${db:Status-Abbrev}", name).Output()
			return err == nil && strings.HasPrefix(string(out), "ii")
		}
	}
	return missing(goos, installed, onPath)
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

// Lacks says what LibreOffice for the agents lacks on this laptop, with
// the line that installs it.
func Lacks(goos string, pkgs []string) string {
	if goos != "darwin" {
		return "LibreOffice for the agents needs a few packages of your Linux. Install them once: sudo apt-get install -y " + strings.Join(pkgs, " ")
	}
	var line []string
	if slices.Contains(pkgs, "libreoffice") {
		line = append(line, "brew install --cask libreoffice")
	}
	if slices.Contains(pkgs, "poppler") {
		line = append(line, "brew install poppler")
	}
	msg := "LibreOffice for the agents needs programs that this Mac lacks. Install them once: " + strings.Join(line, " && ")
	if _, err := exec.LookPath("brew"); err != nil && !isFile("/opt/homebrew/bin/brew") && !isFile("/usr/local/bin/brew") {
		msg += ". This needs Homebrew first: https://brew.sh"
	}
	return msg
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}
