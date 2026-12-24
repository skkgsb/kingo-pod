package cli

import (
	"errors"

	"github.com/skkgsb/kingo-pod/v2/internal/course"
	"github.com/skkgsb/kingo-pod/v2/internal/project"
)

// The apps of a project without a course (Frank, 21 Dec 2026: "Apps auch
// für eigene Projekte erlauben klingt sinnvoll", 24 Dec: "los mit Plan
// 2"). A course names its apps in kingo-pod-course.toml; for a project of
// their own, the student chooses them, and kingo-pod keeps the choice in
// its list of projects (project.OwnApps). Everything else asks here where
// a project's apps come from, and takes both the same way.

// appsFrom is where the apps of the project p come from: its course's
// spec, as on this laptop, and the course's folder, else what the student
// chose for p, as such a spec, and no folder. The error says why p has
// none.
func (a *App) appsFrom(p *project.Project) (*course.Spec, string, error) {
	if p.Course == "" {
		if s := ownSpec(p); s != nil {
			return s, "", nil
		}
		return nil, "", errors.New(noApps(p))
	}
	cur, err := course.Installed(a.Places.Courses(), p.Course)
	switch {
	case err != nil:
		return nil, "", err
	case cur == nil:
		return nil, "", notOnLaptop(p)
	case !cur.Spec.HasApps():
		return nil, "", errors.New(noApps(p))
	}
	return &cur.Spec, cur.Dir, nil
}

// ownSpec are p's own apps as a course's spec has its apps; nil for a
// project with a course, and for one without apps.
func ownSpec(p *project.Project) *course.Spec {
	if p.Course != "" || p.AppsName() == "" || p.Apps == nil || len(p.Apps.On) == 0 {
		return nil
	}
	return &course.Spec{PortOffset: p.Apps.Offset, Apps: course.Apps{On: p.Apps.On, From: p.Apps.From}}
}

// hasApps reports whether p has apps that kingo-pod can start: its
// course's, on this laptop, or its own.
func (a *App) hasApps(p *project.Project) bool {
	_, _, err := a.appsFrom(p)
	return err == nil
}

// whose says whose apps p's are: "the course ai-mba-2027", or "the project
// thesis" (apps.Course.Whose, for a project whose apps may not be read).
func whose(p *project.Project) string {
	if p.Course != "" {
		return "the course " + p.Course
	}
	return "the project " + p.Name
}

// briefApps are p's apps as AGENTS.md tells the agent of them, with spec
// (appsFrom, or projectCourse's); nil without apps.
func briefApps(p *project.Project, spec *course.Spec) *project.Apps {
	if spec == nil || !spec.HasApps() {
		return nil
	}
	return &project.Apps{On: spec.Apps.On, Course: p.Course != "", Rights: rightsIn(p, spec), MetabaseAI: metabaseAIIn(p.MetabaseAI, spec)}
}

// appsShown is what the student reads for the name of apps
// (project.AppsName): a course's name as it is, and for a project's own
// apps the project's name; the name itself once the project is gone.
func (a *App) appsShown(name string) string {
	if l, err := a.loadProjects(); err == nil {
		if p := l.ByApps(name); p != nil && p.Course == "" {
			return p.Name
		}
	}
	return name
}

// appsShownAll is appsShown for each of names.
func (a *App) appsShownAll(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		out[i] = a.appsShown(name)
	}
	return out
}
