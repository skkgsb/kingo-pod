// Package settings reads and writes ~/.config/kingo/settings.toml: what
// `kingo setup` changes. The file never holds keys.
package settings

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
)

// Settings are the choices `kingo setup` changes (Skizze, Runden 29–34).
type Settings struct {
	TabCompletion bool     `toml:"tab-completion" comment:"Tab completes kingo-pod's commands in the terminal."`
	Commits       bool     `toml:"commits" comment:"kingo-pod commits your files before and after each session."`
	NonoList      bool     `toml:"nono-list" comment:"After a session, the sandbox lists what it blocked."`
	RightClick    []string `toml:"right-click" comment:"Entries in the right-click menu of a folder (Mac)."`
}

// Defaults are the settings on a fresh install (decided 30 Nov 2026).
func Defaults() Settings {
	return Settings{
		TabCompletion: true,
		Commits:       true,
		NonoList:      false,
		RightClick:    shortcut.Names(), // kpc, kpo, kpx (part O)
	}
}

// Load reads the settings. A missing file gives the defaults. A setting
// kingo does not know is an error, so that a typo does not silently do
// nothing.
func Load(path string) (Settings, error) {
	s := Defaults()
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return Defaults(), err
	}
	dec := toml.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		var missing *toml.StrictMissingError
		var bad *toml.DecodeError
		switch {
		case errors.As(err, &missing):
			return Defaults(), fmt.Errorf("kingo-pod does not know this setting in %s:\n%s", path, missing.String())
		case errors.As(err, &bad):
			row, _ := bad.Position()
			return Defaults(), fmt.Errorf("there is a mistake in line %d of %s: %s", row, path, bad.Error())
		default:
			return Defaults(), fmt.Errorf("%s: %w", path, err)
		}
	}
	if slices.Equal(s.RightClick, []string{"kpc", "kpcyl", "kpoy"}) {
		// the defaults of kp 2.0.0-rc.21 to rc.25, kept by kp setup: today's
		s.RightClick = Defaults().RightClick
	}
	entries := shortcut.Names() // every shortcut has one (Frank, 12 Dec 2026)
	menu := s.RightClick[:0:0]  // an empty list stays one: no entries
	for _, e := range s.RightClick {
		// an entry with letters of kp 2.0.0-rc.25 and before (kpcyl, the
		// default then) is its agent's now, which starts as last time
		// (parts N and O)
		if was, ok := shortcut.Former(e); ok {
			e = shortcut.Plain(was.Agent)
		}
		if !slices.Contains(entries, e) {
			return Defaults(), fmt.Errorf("%s names the right-click entry %q, which kingo-pod does not have. It has these entries: %s", path, e, strings.Join(entries, " "))
		}
		if !slices.Contains(menu, e) {
			menu = append(menu, e)
		}
	}
	s.RightClick = menu
	return s, nil
}

const header = "# kingo-pod's settings. Change them with: kp setup\n\n"

// Save writes the settings in one step.
func Save(path string, s Settings) error {
	body, err := toml.Marshal(s)
	if err != nil {
		return err
	}
	return fsx.WriteFile(path, append([]byte(header), body...), 0o644, 0o700)
}
