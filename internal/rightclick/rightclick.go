// Package rightclick makes kingo's entries in the right-click menu of a
// folder in the Finder: Quick Actions in ~/Library/Services/, which need no
// admin and no Apple account, and show up flat under "Quick Actions"
// (Skizze, Runde 2; a submenu would need a signed Finder extension). Each
// entry runs `kingo right-click <shortcut> <folder>`, and kingo opens
// Terminal with the shortcut in that folder.
//
// The files follow what Automator 2.10 writes for a Quick Action (macOS
// 27.2). Up to 2.0.0-rc.28 they followed Apple's own services in
// /System/Library/Services, and the Finder showed them only under
// "Services" in its path bar, not on a folder (Frank's hand test, 17 Dec
// 2026). A Quick Action needs two things, tried on Frank's Mac: the
// workflow's metadata of one (presentationMode 15, an icon, the input type
// twice), and an entry in the preferences of pbs (Status), which Automator
// writes when it saves one and System Settings when you tick it. The
// action's nib lives in Base.lproj since macOS 27: en.lproj is empty there.
package rightclick

import (
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/skkgsb/kingo-pod/v2/internal/fsx"
	"github.com/skkgsb/kingo-pod/v2/internal/shell"
	"github.com/skkgsb/kingo-pod/v2/internal/shortcut"
	"github.com/skkgsb/kingo-pod/v2/internal/versions"
)

// Entry is one entry of the menu.
type Entry struct{ Name, Title string }

// Entries are the entries of step 2, one per shortcut in the order of the
// menu (Skizze, Runde 29; all of them since 12 Dec 2026). Each starts its
// agent as last time in the folder's project (part O). The title names the
// agent ("kingo-pod: Claude Code"): the files on the laptops carry the
// titles (Bundle), so they stay as they are.
var Entries = func() []Entry {
	var out []Entry
	for _, s := range shortcut.All {
		out = append(out, Entry{s.Name, "kingo-pod: " + versions.Label(s.Agent)})
	}
	return out
}()

// Title is the entry's text in the menu.
func Title(name string) string {
	for _, e := range Entries {
		if e.Name == name {
			return e.Title
		}
	}
	return ""
}

// Dir is where a Mac looks for the user's Quick Actions.
func Dir(home string) string { return filepath.Join(home, "Library", "Services") }

// idPrefix marks kingo's own bundles; kingo removes no other.
const idPrefix = "io.huettner.kp."

// StatusKey is the entry's name in NSServicesStatus, the preferences of
// pbs ("defaults read pbs NSServicesStatus"): bundle, menu item, message.
func StatusKey(e Entry) string {
	return idPrefix + e.Name + " - " + e.Title + " - runWorkflowAsService"
}

// Status shows the entry in the Finder's menu of a folder under Quick
// Actions, in its preview pane, the Touch Bar and the Services menu, as
// Automator writes it for a Quick Action. kingo writes it only where the
// key is missing, so that what someone changed in System Settings stays.
const Status = "{ presentation_modes = { ContextMenu = 1; FinderPreview = 1; ServicesMenu = 1; TouchBar = 1; }; }"

// Bundle is the entry's file in Dir: the title, without the colon (the
// Finder shows a colon in a name as a slash).
func Bundle(e Entry) string {
	return "kingo-pod - " + strings.TrimPrefix(e.Title, "kingo-pod: ") + ".workflow"
}

// Write makes the entries named in want and takes kingo's other entries
// out. It returns the titles it made and the bundles it took out.
func Write(home, kingo string, want []string) (made, removed []string, err error) {
	dir := Dir(home)
	keep := map[string]bool{}
	for _, e := range Entries {
		if !slices.Contains(want, e.Name) {
			continue
		}
		path := filepath.Join(dir, Bundle(e))
		keep[path] = true
		changed, err := writeBundle(path, e, kingo)
		if err != nil {
			return made, removed, fmt.Errorf("kingo-pod could not make the right-click entry %q: %w", e.Title, err)
		}
		if changed {
			made = append(made, e.Title)
		}
	}
	mine, err := Mine(home)
	if err != nil {
		return made, removed, err
	}
	for _, path := range mine {
		if keep[path] {
			continue
		}
		if err := os.RemoveAll(path); err != nil {
			return made, removed, err
		}
		removed = append(removed, filepath.Base(path))
	}
	return made, removed, nil
}

// Unlisted is the preferences of pbs as defaults export writes them (an
// XML property list), without kingo's lines, those whose key starts with
// kingo's ID: in NSServicesStatus (StatusKey), also of older titles, and
// wherever else pbs keeps kingo's entries, which go with them; n is how
// many went. The
// rest stays as it was, byte for byte: the lines of other Quick Actions,
// and every value's type, which defaults read would not keep.
func Unlisted(prefs []byte) (out []byte, n int, err error) {
	d := xml.NewDecoder(bytes.NewReader(prefs))
	var cuts [][2]int64
	for {
		start := d.InputOffset()
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, 0, err
		}
		key, ok := t.(xml.StartElement)
		if !ok || key.Name.Local != "key" {
			continue
		}
		var name string
		if err := d.DecodeElement(&name, &key); err != nil {
			return nil, 0, err
		}
		if !strings.HasPrefix(name, idPrefix) {
			continue
		}
		if err := skipValue(d); err != nil {
			return nil, 0, err
		}
		for start > 0 && strings.ContainsRune(" \t\r\n", rune(prefs[start-1])) {
			start-- // the line's end before the key goes too
		}
		cuts = append(cuts, [2]int64{start, d.InputOffset()})
	}
	if len(cuts) == 0 {
		return prefs, 0, nil
	}
	var b bytes.Buffer
	from := int64(0)
	for _, c := range cuts {
		b.Write(prefs[from:c[0]])
		from = c[1]
	}
	b.Write(prefs[from:])
	return b.Bytes(), len(cuts), nil
}

// skipValue reads the element after a key, the key's value.
func skipValue(d *xml.Decoder) error {
	for {
		t, err := d.Token()
		if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			return d.Skip()
		case xml.CharData:
			if len(bytes.TrimSpace(t)) > 0 {
				return fmt.Errorf("text where a value should be: %q", t)
			}
		case xml.EndElement:
			return fmt.Errorf("a key without a value")
		}
	}
}

// Mine are kingo's bundles in Dir, also those of older names.
func Mine(home string) ([]string, error) {
	entries, err := os.ReadDir(Dir(home))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".workflow") {
			continue
		}
		path := filepath.Join(Dir(home), e.Name())
		data, err := os.ReadFile(filepath.Join(path, "Contents", "Info.plist"))
		if err == nil && strings.Contains(string(data), "<string>"+idPrefix) {
			out = append(out, path)
		}
	}
	return out, nil
}

// writeBundle writes the bundle in one step: a new folder next to it,
// then renamed into place.
func writeBundle(path string, e Entry, kingo string) (bool, error) {
	files := map[string]string{
		"Info.plist":     infoPlist(e),
		"document.wflow": document(e, kingo),
	}
	same := true
	for name, text := range files {
		old, err := os.ReadFile(filepath.Join(path, "Contents", name))
		same = same && err == nil && string(old) == text
	}
	if same {
		return false, nil
	}
	return true, fsx.ReplaceDir(path, func(tmp string) error {
		if err := os.Mkdir(filepath.Join(tmp, "Contents"), 0o755); err != nil {
			return err
		}
		for name, text := range files {
			if err := os.WriteFile(filepath.Join(tmp, "Contents", name), []byte(text), 0o644); err != nil {
				return err
			}
		}
		return nil
	})
}

// esc makes s text of a plist: only &, < and > need it, as in Apple's own
// files (Show Map has its quotes as they are).
func esc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// Script is what the entry runs, with the folders the Finder hands over as
// its arguments.
func Script(e Entry, kingo string) string {
	return "exec " + shell.Quote(kingo) + " right-click " + e.Name + ` "$@"`
}

func infoPlist(e Entry) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleDevelopmentRegion</key>
	<string>en_US</string>
	<key>CFBundleIdentifier</key>
	<string>` + idPrefix + e.Name + `</string>
	<key>CFBundleName</key>
	<string>` + esc(e.Title) + `</string>
	<key>CFBundleShortVersionString</key>
	<string>1.0</string>
	<key>NSServices</key>
	<array>
		<dict>
			<key>NSBackgroundColorName</key>
			<string>background</string>
			<key>NSIconName</key>
			<string>NSActionTemplate</string>
			<key>NSMenuItem</key>
			<dict>
				<key>default</key>
				<string>` + esc(e.Title) + `</string>
			</dict>
			<key>NSMessage</key>
			<string>runWorkflowAsService</string>
			<key>NSRequiredContext</key>
			<dict>
				<key>NSApplicationIdentifier</key>
				<string>com.apple.finder</string>
			</dict>
			<key>NSSendFileTypes</key>
			<array>
				<string>public.folder</string>
			</array>
		</dict>
	</array>
</dict>
</plist>
`
}

// uuid is a fixed id per entry and part, so that writing again changes nothing.
func uuid(name, part string) string {
	h := sha256.Sum256([]byte("kp right-click " + name + " " + part))
	return strings.ToUpper(fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16]))
}

func document(e Entry, kingo string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>AMApplicationBuild</key>
	<string>533</string>
	<key>AMApplicationVersion</key>
	<string>2.10</string>
	<key>AMDocumentVersion</key>
	<string>2</string>
	<key>actions</key>
	<array>
		<dict>
			<key>action</key>
			<dict>
				<key>AMAccepts</key>
				<dict>
					<key>Container</key>
					<string>List</string>
					<key>Optional</key>
					<true/>
					<key>Types</key>
					<array>
						<string>com.apple.cocoa.string</string>
					</array>
				</dict>
				<key>AMActionVersion</key>
				<string>2.0.3</string>
				<key>AMApplication</key>
				<array>
					<string>Automator</string>
				</array>
				<key>AMParameterProperties</key>
				<dict>
					<key>COMMAND_STRING</key>
					<dict/>
					<key>CheckedForUserDefaultShell</key>
					<dict/>
					<key>inputMethod</key>
					<dict/>
					<key>shell</key>
					<dict/>
					<key>source</key>
					<dict/>
				</dict>
				<key>AMProvides</key>
				<dict>
					<key>Container</key>
					<string>List</string>
					<key>Types</key>
					<array>
						<string>com.apple.cocoa.string</string>
					</array>
				</dict>
				<key>ActionBundlePath</key>
				<string>/System/Library/Automator/Run Shell Script.action</string>
				<key>ActionName</key>
				<string>Run Shell Script</string>
				<key>ActionParameters</key>
				<dict>
					<key>COMMAND_STRING</key>
					<string>` + esc(Script(e, kingo)) + `</string>
					<key>CheckedForUserDefaultShell</key>
					<true/>
					<key>inputMethod</key>
					<integer>1</integer>
					<key>shell</key>
					<string>/bin/bash</string>
					<key>source</key>
					<string></string>
				</dict>
				<key>BundleIdentifier</key>
				<string>com.apple.RunShellScript</string>
				<key>CFBundleVersion</key>
				<string>2.0.3</string>
				<key>CanShowSelectedItemsWhenRun</key>
				<false/>
				<key>CanShowWhenRun</key>
				<true/>
				<key>Category</key>
				<array>
					<string>AMCategoryUtilities</string>
				</array>
				<key>Class Name</key>
				<string>RunShellScriptAction</string>
				<key>InputUUID</key>
				<string>` + uuid(e.Name, "input") + `</string>
				<key>Keywords</key>
				<array>
					<string>Shell</string>
					<string>Script</string>
					<string>Command</string>
					<string>Run</string>
					<string>Unix</string>
				</array>
				<key>OutputUUID</key>
				<string>` + uuid(e.Name, "output") + `</string>
				<key>UUID</key>
				<string>` + uuid(e.Name, "action") + `</string>
				<key>UnlocalizedApplications</key>
				<array>
					<string>Automator</string>
				</array>
				<key>arguments</key>
				<dict>
					<key>0</key>
					<dict>
						<key>default value</key>
						<integer>0</integer>
						<key>name</key>
						<string>inputMethod</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>0</string>
					</dict>
					<key>1</key>
					<dict>
						<key>default value</key>
						<string></string>
						<key>name</key>
						<string>source</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>1</string>
					</dict>
					<key>2</key>
					<dict>
						<key>default value</key>
						<false/>
						<key>name</key>
						<string>CheckedForUserDefaultShell</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>2</string>
					</dict>
					<key>3</key>
					<dict>
						<key>default value</key>
						<string></string>
						<key>name</key>
						<string>COMMAND_STRING</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>3</string>
					</dict>
					<key>4</key>
					<dict>
						<key>default value</key>
						<string>/bin/sh</string>
						<key>name</key>
						<string>shell</string>
						<key>required</key>
						<string>0</string>
						<key>type</key>
						<string>0</string>
						<key>uuid</key>
						<string>4</string>
					</dict>
				</dict>
				<key>isViewVisible</key>
				<true/>
				<key>location</key>
				<string>309.500000:631.000000</string>
				<key>nibPath</key>
				<string>/System/Library/Automator/Run Shell Script.action/Contents/Resources/Base.lproj/main.nib</string>
			</dict>
			<key>isViewVisible</key>
			<true/>
		</dict>
	</array>
	<key>connectors</key>
	<dict/>
	<key>workflowMetaData</key>
	<dict>
		<key>applicationBundleID</key>
		<string>com.apple.finder</string>
		<key>applicationBundleIDsByPath</key>
		<dict>
			<key>/System/Library/CoreServices/Finder.app</key>
			<string>com.apple.finder</string>
		</dict>
		<key>applicationPath</key>
		<string>/System/Library/CoreServices/Finder.app</string>
		<key>applicationPaths</key>
		<array>
			<string>/System/Library/CoreServices/Finder.app</string>
		</array>
		<key>inputTypeIdentifier</key>
		<string>com.apple.Automator.fileSystemObject.folder</string>
		<key>outputTypeIdentifier</key>
		<string>com.apple.Automator.nothing</string>
		<key>presentationMode</key>
		<integer>15</integer>
		<key>processesInput</key>
		<false/>
		<key>serviceApplicationBundleID</key>
		<string>com.apple.finder</string>
		<key>serviceApplicationPath</key>
		<string>/System/Library/CoreServices/Finder.app</string>
		<key>serviceInputTypeIdentifier</key>
		<string>com.apple.Automator.fileSystemObject.folder</string>
		<key>serviceOutputTypeIdentifier</key>
		<string>com.apple.Automator.nothing</string>
		<key>serviceProcessesInput</key>
		<false/>
		<key>systemImageName</key>
		<string>NSActionTemplate</string>
		<key>useAutomaticInputType</key>
		<false/>
		<key>workflowTypeIdentifier</key>
		<string>com.apple.Automator.servicesMenu</string>
	</dict>
</dict>
</plist>
`
}

// Command is the file Terminal opens: it removes itself, goes to the
// folder and starts the shortcut there. A .command file opens in Terminal
// without the permission to control Terminal that a script would need
// (plan, gap 8; to be checked on a Mac).
func Command(name, folder, kingo string) string {
	return "#!/bin/sh\n" +
		"# kingo-pod's right-click: " + name + " in the folder below. This file removes itself.\n" +
		"rm -f -- \"$0\"\n" +
		"cd -- " + shell.Quote(folder) + " || exit 1\n" +
		"exec " + shell.Quote(kingo) + " " + name + " " + shell.Quote(folder) + "\n"
}
