package machine

import (
	"context"
	"os"
	"runtime"
	"testing"
)

// On a Mac the Finder's room comes from macOS; elsewhere there is none.
func TestFinderFree(t *testing.T) {
	if _, err := os.Stat("/usr/bin/osascript"); runtime.GOOS == "darwin" && err != nil {
		t.Skip("no osascript")
	}
	n, ok := FinderFree(context.Background(), t.TempDir())
	if ok != (runtime.GOOS == "darwin") || ok && n == 0 {
		t.Errorf("%d %v", n, ok)
	}
	if _, ok := FinderFree(context.Background(), "/no/such/folder"); ok {
		t.Error("a folder that is not there")
	}
}
