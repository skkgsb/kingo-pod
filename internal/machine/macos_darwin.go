package machine

import (
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// MacOS is the number of this macOS, such as 27 for 27.2.1; 0: unknown.
func MacOS() int {
	v, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		return 0
	}
	major, _, _ := strings.Cut(v, ".")
	n, _ := strconv.Atoi(major)
	return n
}
