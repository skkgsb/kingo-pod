// Package docs holds the guides of kingo-pod. The website shows them, and
// kp gives the agents the guide for students (internal/project).
package docs

import _ "embed"

// StudentGuide is the guide for students, STUDENT-GUIDE.md.
//
//go:embed STUDENT-GUIDE.md
var StudentGuide string
