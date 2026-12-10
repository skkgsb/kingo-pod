package machine

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// finderScript asks macOS for the room on the disk of a path as the Finder
// shows it ("available for important usage"): it counts what macOS frees
// only when it is needed (local Time Machine snapshots, iCloud files),
// which statfs leaves out.
// JXA's Ref() takes the value, as its documentation has it.
const finderScript = `ObjC.import("Foundation"); function run(argv) { const v = Ref(); ` +
	`$.NSURL.fileURLWithPath(argv[0]).getResourceValueForKeyError(v, $.NSURLVolumeAvailableCapacityForImportantUsageKey, null); ` +
	`return String(ObjC.unwrap(v[0])) }`

// FinderFree is the room the Finder shows on the disk of path, in bytes;
// ok is false when macOS does not say.
func FinderFree(ctx context.Context, path string) (uint64, bool) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/usr/bin/osascript", "-l", "JavaScript", "-e", finderScript, path).Output()
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	return n, err == nil && n > 0
}
