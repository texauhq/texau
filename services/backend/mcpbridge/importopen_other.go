//go:build !unix

package mcpbridge

import "os"

// openNoFollow opens path read-only. This platform has no O_NOFOLLOW; resolveImportPathRoot has
// already resolved every link, and openImportFile checks the handle against the path again.
func openNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}

// multiplyLinked cannot be read from os.FileInfo here; texau-mcp does not check hard links on
// this platform (documented).
func multiplyLinked(os.FileInfo) bool {
	return false
}
