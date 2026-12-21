//go:build unix

package mcpbridge

import (
	"os"
	"syscall"
)

// openNoFollow opens path read-only without following a link in its last part, and without
// blocking on a pipe or device.
func openNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
}

// multiplyLinked reports whether the file has more than one hard link: one of them may be
// outside the import folder, so texau-mcp does not read it.
func multiplyLinked(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink > 1
}
