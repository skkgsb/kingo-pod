// Package docs holds the guides of kingo-pod. The website shows them, and
// kp gives the agents the guide for students (internal/project).
package docs

import (
	_ "embed"
	"regexp"
)

//go:embed STUDENT-GUIDE.md
var studentGuide string

// figure is a paragraph that shows a figure, ![what it shows](img/<name>.svg),
// with the blank line after it (site/README.md, "Figures").
var figure = regexp.MustCompile(`(?m)^!\[[^\]]*\]\(img/[\w-]+\.svg\)\n\n`)

// StudentGuide is the guide for students, STUDENT-GUIDE.md, without its
// figures: the agents' copy of it has no img/ folder next to it, and the
// text around each figure says what it shows.
var StudentGuide = figure.ReplaceAllString(studentGuide, "")
