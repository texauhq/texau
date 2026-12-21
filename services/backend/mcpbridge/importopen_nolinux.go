//go:build !linux

package mcpbridge

import "os"

// openedPath is not available here: openImportFile relies on resolving the path again and
// comparing the files. A variable, as on Linux, so tests can replace it.
var openedPath = func(*os.File) (string, bool) {
	return "", false
}
