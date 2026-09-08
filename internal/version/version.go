// Package version holds build information injected at link time.
package version

import "runtime"

// Set with -ldflags "-X github.com/hearthkey/hearthkey-cli/internal/version.Version=..." (see the root Makefile and .goreleaser.yaml).
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)

// GoVersion is the toolchain the binary was built with.
func GoVersion() string { return runtime.Version() }
