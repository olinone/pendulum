package plugins

import "context"

// HelperResult holds the value returned by a plugin helper and whether it must
// be treated as a secret for redaction and masking.
type HelperResult struct {
	Value  string
	Secret bool
}

// Plugin is the runtime contract implemented by both built-in plugins and
// future Git-installed subprocess plugins.
type Plugin interface {
	Manifest() Manifest
	Status(ctx context.Context, cfg map[string]any) Status
	EvalHelper(ctx context.Context, helperName, rawArgs string, cfg map[string]any) (HelperResult, error)
}
