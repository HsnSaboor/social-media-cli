// Package version carries the build identity reported by the CLI and service.
package version

var (
	// Version is the semantic version of the build.
	Version = "0.1.0"
	// Commit is the git commit the binary was built from.
	Commit = "dev"
)
