// Package appver exposes the build version shared by the GUI, CLI and MCP
// surface. It lives outside MyGo so both main packages and the internal
// packages can read it without importing the UI layer.
package appver

import "strings"

// Version is the shipped release version. Local dev test builds append a
// -a/-b/-c prerelease suffix to stay distinct from CI release packages.
const Version = "0.3.0"

// IsPrerelease reports whether Version carries a prerelease suffix after
// "-"; such builds must not register login items or other machine-wide
// integrations.
func IsPrerelease() bool {
	return strings.Contains(Version, "-")
}
