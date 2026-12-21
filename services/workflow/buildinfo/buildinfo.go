// Package buildinfo carries the release version and commit, set at link time:
//
//	go build -ldflags "-X github.com/texauhq/texau-v3-workflows/services/workflow/buildinfo.Version=0.2.0"
package buildinfo

// Version is the release version without a leading "v". A build with no version set reports "dev".
var Version = "dev"

// Commit is the git commit the binary was built from. Empty when unknown.
var Commit = ""
