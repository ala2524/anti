// Package version holds build-time version metadata for anti.
package version

import (
	"fmt"
	"strings"
)

// Build-time metadata variables, overridable via -ldflags -X.
var (
	Version   = "dev"
	Commit    = "none"
	BuildDate = "unknown"
)

// String returns the short version string.
func String() string {
	v := strings.TrimSpace(Version)
	if v == "" {
		return "dev"
	}
	return v
}

// Detailed returns the version string with commit and build date when available.
func Detailed() string {
	v := String()
	c := strings.TrimSpace(Commit)
	d := strings.TrimSpace(BuildDate)

	hasCommit := c != "" && c != "none"
	hasDate := d != "" && d != "unknown"

	switch {
	case hasCommit && hasDate:
		return fmt.Sprintf("%s (commit %s, built %s)", v, c, d)
	case hasCommit:
		return fmt.Sprintf("%s (commit %s)", v, c)
	case hasDate:
		return fmt.Sprintf("%s (built %s)", v, d)
	default:
		return v
	}
}
