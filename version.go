package pendulum

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var rawVersion string

// Version returns the semantic version from the root VERSION file (e.g. "0.9.0").
func Version() string {
	return strings.TrimSpace(rawVersion)
}

// UserAgent returns the default HTTP User-Agent header value (e.g. "Pendulum/0.9.0").
func UserAgent() string {
	return "Pendulum/" + Version()
}
