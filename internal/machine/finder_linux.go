package machine

import "context"

// FinderFree is a Mac's: Linux has no room that it frees only when needed.
func FinderFree(context.Context, string) (uint64, bool) { return 0, false }
