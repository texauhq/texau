//go:build linux

package mcpbridge

import (
	"os"
	"strconv"
)

// openedPath returns the path the kernel has for the open file; tests replace it.
var openedPath = procOpenedPath

// procOpenedPath reads /proc/self/fd/N, when /proc is there to ask.
func procOpenedPath(f *os.File) (string, bool) {
	p, err := os.Readlink("/proc/self/fd/" + strconv.Itoa(int(f.Fd())))
	if err != nil {
		return "", false
	}
	return p, true
}
