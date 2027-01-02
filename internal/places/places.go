// Package places knows where kingo keeps its files. kingo uses the usual
// XDG places, on macOS too, so that it sits where other terminal tools sit
// (Skizze, "Orte"; Frank, 29 Nov 2026: usual places unless there is a reason).
package places

import (
	"errors"
	"os"
	"path/filepath"
)

// Places are kingo's own folders; the parents (~/.config, ~/.local/share …)
// are not. kingo 1.x uses two of them too (~/.config/kingo for its keys,
// ~/.local/share/kingo for nono and its browser), so kingo 2 touches only
// its own files in those two.
type Places struct {
	Home   string // the user's home folder
	Bin    string // ~/.local/bin: the program kingo
	Config string // ~/.config/kingo: settings.toml, keys.toml, course-keys/
	Share  string // ~/.local/share/kingo: fixed copies of the agents, projects.toml, data per course
	State  string // ~/.local/state/kingo: log, last project, locks
	Cache  string // ~/.cache/kingo: downloads; the agents' temp files and caches, per project
}

// From builds the places from a home folder and the environment. An XDG
// variable counts only when it holds an absolute path; the XDG Base
// Directory Specification says a relative path "should" be ignored.
func From(home string, getenv func(string) string) (Places, error) {
	if home == "" || !filepath.IsAbs(home) {
		return Places{}, errors.New("kingo-pod cannot find your home folder")
	}
	home = filepath.Clean(home)
	xdg := func(name string, fallback ...string) string {
		if v := getenv(name); v != "" && filepath.IsAbs(v) {
			return filepath.Clean(v)
		}
		return filepath.Join(append([]string{home}, fallback...)...)
	}
	return Places{
		Home:   home,
		Bin:    filepath.Join(home, ".local", "bin"),
		Config: filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "kingo-pod"),
		Share:  filepath.Join(xdg("XDG_DATA_HOME", ".local", "share"), "kingo-pod"),
		State:  filepath.Join(xdg("XDG_STATE_HOME", ".local", "state"), "kingo-pod"),
		Cache:  filepath.Join(xdg("XDG_CACHE_HOME", ".cache"), "kingo-pod"),
	}, nil
}

// Current returns the places of the user running kingo.
func Current() (Places, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Places{}, errors.New("kingo-pod cannot find your home folder")
	}
	return From(home, os.Getenv)
}

// Packages is the one folder of uv's cache, uv's Pythons and pnpm's store
// for the agents of every project (part T; Frank, 15 Dec 2026: "Alles
// geteilt, wie ohne kp").
func (p Places) Packages() string { return filepath.Join(p.Cache, "packages") }

// AgentPackages is the folder of packages of the project id's agents, for
// what saves no space when shared (part T: uv's tools, pnpm's state, npm's
// cache).
func (p Places) AgentPackages(id string) string {
	return filepath.Join(p.Cache, "agents", "packages", id)
}

// Courses is where kingo keeps the courses, unpacked: one folder per
// course, in it one per version (plan of step 3, "Wo was liegt").
func (p Places) Courses() string { return filepath.Join(p.Share, "courses") }

// Course holds the versions of the course name kingo keeps.
func (p Places) Course(name string) string { return filepath.Join(p.Courses(), name) }

// CourseLock lets one kingo at a time ask the server of the course name.
func (p Places) CourseLock(name string) string {
	return filepath.Join(p.State, "courses", name+".lock")
}

// CourseDownloads holds course files while kingo gets and checks them.
func (p Places) CourseDownloads() string { return filepath.Join(p.Cache, "courses") }

// CoursesFile lists the courses kingo installed, with their addresses,
// keys and passwords: beside the keys, readable by the student only (plan
// of step 3, "Wo was liegt").
func (p Places) CoursesFile() string { return filepath.Join(p.Config, "courses.toml") }

// CourseState is what kingo found when it last asked the server of the
// course name for a new file (plan of step 3, "Wo was liegt").
func (p Places) CourseState(name string) string {
	return filepath.Join(p.State, "courses", name+".toml")
}

// Written is the list of the files kingo wrote from a course into the
// project id, with their SHA-256: outside the project, so that no agent
// can make kingo delete the student's files.
func (p Places) Written(id string) string { return filepath.Join(p.WrittenLists(), id+".toml") }

// WrittenLists holds those lists, one per project.
func (p Places) WrittenLists() string { return filepath.Join(p.Share, "written") }

// Preview is the preview project of kingo course preview for the course
// name: in the home folder, where a teacher looks at it as a student would
// look at a course's project (Skizze, "Kurs machen").
func (p Places) Preview(name string) string { return filepath.Join(p.Home, "kingo-pod-preview", name) }

// Hermes is the folder of Hermes in the course name, outside every project,
// which no agent of kp's sandbox reaches (part V): ~/hermes/<course>.
func (p Places) Hermes(name string) string { return filepath.Join(p.Home, "hermes", name) }

// Program is the path of the kingo program itself.
func (p Places) Program() string { return filepath.Join(p.Bin, "kp") }

// ClaudeLogin is kp's file of the Claude login, which kp login store keeps
// for nono (part M, internal/login).
func (p Places) ClaudeLogin() string { return filepath.Join(p.State, "claude-login.json") }

// Programs holds the fixed copies of nono, Claude Code, OpenCode, Codex and
// pi, one folder per version. Not straight in Share: kingo 1.x keeps its own nono in
// ~/.local/share/kingo/nono/ and deletes every other version it finds there.
func (p Places) Programs() string { return filepath.Join(p.Share, "programs") }

// SettingsFile holds what `kingo setup` changes. It never holds keys.
func (p Places) SettingsFile() string { return filepath.Join(p.Config, "settings.toml") }

// KeysFile holds the keys, readable by the user only.
func (p Places) KeysFile() string { return filepath.Join(p.Config, "keys.toml") }

// ModelsFile holds the models the student chose for their keys (part 7q),
// beside the keys, where no agent reaches it.
func (p Places) ModelsFile() string { return filepath.Join(p.Config, "models.toml") }

// ModelsLock is held while kp changes ModelsFile.
func (p Places) ModelsLock() string { return filepath.Join(p.State, "models.lock") }

// ProjectsFile lists the projects kingo knows.
func (p Places) ProjectsFile() string { return filepath.Join(p.Share, "projects.toml") }

// ProjectsLock is held while kp writes ProjectsFile.
func (p Places) ProjectsLock() string { return filepath.Join(p.State, "projects.lock") }

// SessionLock is held, shared, by the agents' sessions in the project id,
// and alone by what deletes the project (cli, noAgentIn).
func (p Places) SessionLock(id string) string {
	return filepath.Join(p.State, "sessions", id+".lock")
}

// LogFile is kingo's log. It holds command names and results, never keys.
func (p Places) LogFile() string { return filepath.Join(p.State, "kingo-pod.log") }

// CourseKey holds a teacher's signing key for the course name, readable by
// the user only. Never in the course folder, which often sits in git; in a
// folder of its own, because kingo 1.x reads ~/.config/kingo/*.key (plan of
// step 3, "Wo was liegt").
func (p Places) CourseKey(name string) string {
	return filepath.Join(p.CourseKeys(), name+".key")
}

// CourseKeys holds the teachers' signing keys.
func (p Places) CourseKeys() string { return filepath.Join(p.Config, "course-keys") }

// AppsSecrets holds the passwords and keys of the apps of the course name,
// made on this laptop: beside the keys, where the sandbox grants nothing
// (plan of step 4, "Geheimnisse").
func (p Places) AppsSecrets(name string) string {
	return filepath.Join(p.AppsSecretsDir(), name+".toml")
}

// SearchSecret holds the secret that kingo-pod makes each project's token
// for the document search of: beside the keys, where the sandbox grants
// nothing.
func (p Places) SearchSecret() string { return filepath.Join(p.Config, "search-secret") }

// ServeFile lists who else may search which folder on this computer (kp
// search serve): beside the keys, where no agent reaches it.
func (p Places) ServeFile() string { return filepath.Join(p.Config, "search-serve.toml") }

// ServeAddress is the folder with what the address of that search needs (kp
// search serve on): Caddy's file, and the key for the domain's DNS. The
// container of the address reads it.
func (p Places) ServeAddress() string { return filepath.Join(p.Config, "search-address") }

// UserUnit is the file of the service name of the user's own systemd, which
// does not see the XDG_CONFIG_HOME of a shell.
func (p Places) UserUnit(name string) string {
	return filepath.Join(p.Home, ".config", "systemd", "user", name)
}

// SearchAccess is the folder with kingo-pod's list of who may search which
// folder (access.json): the document search's container reads it, and no
// project holds it.
func (p Places) SearchAccess() string { return filepath.Join(p.State, "search", "access") }

// SearchLine is the folder in which the document search listens for the web
// server of its address (apps.Manager.SearchLine).
func (p Places) SearchLine() string { return filepath.Join(p.State, "search", "line") }

// AppsSecretsDir holds the secrets of every course's apps.
func (p Places) AppsSecretsDir() string { return filepath.Join(p.Config, "apps") }

// Backups holds the backups of the course name: under backups/, not
// directly in Share as the Skizze had it, where a course could share its
// name with one of kingo's own folders (plan of step 4, gap 1). The
// sandbox grants nothing here.
func (p Places) Backups(name string) string { return filepath.Join(p.Share, "backups", name) }

// BackupsOfProjects holds the backups of the projects without a course
// (part 7o), each in a folder named by the project's ID, so that two such
// projects never share them: in backups/projects/, which no course can
// take, for "projects" is one of kingo-pod's commands (course.CheckName).
func (p Places) BackupsOfProjects() string { return p.Backups("projects") }

// ProjectBackups holds the backups of the project id, one without a
// course. kingo-pod reaches it only through App.ownBackups, which checks
// the ID (project.ValidID): "" would name the folder of them all.
func (p Places) ProjectBackups(id string) string { return filepath.Join(p.BackupsOfProjects(), id) }

// AppsLock lets one kingo at a time start or stop apps: one for all
// courses, because only one course's apps run at a time.
func (p Places) AppsLock() string { return filepath.Join(p.State, "apps", "lock") }

// AppsTemp holds the apps' environment for the moment Podman reads it.
func (p Places) AppsTemp() string { return filepath.Join(p.State, "apps", "tmp") }
