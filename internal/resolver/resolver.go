package resolver

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Scope identifies which variable scope won during template resolution.
type Scope string

const (
	ScopeCLI        Scope = "cli"
	ScopePreset     Scope = "preset"
	ScopeCollection Scope = "collection"
	ScopeEnv        Scope = "env"
	ScopeGlobal     Scope = "global"
	ScopeHelper     Scope = "helper"
)

// Value represents a variable value and whether it is tagged as secret.
type Value struct {
	Raw    string
	Secret bool
}

// Layers holds variables ordered from lowest to highest precedence:
// CLI > Preset > Collection > Env > Global.
type Layers struct {
	Global     map[string]Value
	Env        map[string]Value
	Collection map[string]Value
	Preset     map[string]Value
	CLI        map[string]Value
}

// TokenResolution captures provenance for UI hover preview and redaction.
type TokenResolution struct {
	Token    string `json:"token"`
	Resolved string `json:"resolved"`
	Scope    Scope  `json:"scope"`
	Secret   bool   `json:"secret"`
}

// Result holds the resolved string and metadata about every resolved token.
type Result struct {
	Output     string
	Tokens     []TokenResolution
	Secrets    []string
	Unresolved []string
}

var (
	helperPattern = regexp.MustCompile(`\{\[([a-zA-Z0-9_.-]+)\]\}`)
	varPattern    = regexp.MustCompile(`\{\{([a-zA-Z0-9_.-]+)\}\}`)
)

// Resolve performs two-pass template resolution:
// Pass 1: {[helper]} evaluated at runtime.
// Pass 2: {{var}} evaluated using precedence CLI > preset > collection > env > global.
func Resolve(input string, layers Layers) Result {
	var tokens []TokenResolution
	var secrets []string
	var unresolved []string
	var seenUnresolved map[string]struct{}
	addUnresolved := func(tok string) {
		if seenUnresolved == nil {
			seenUnresolved = make(map[string]struct{})
		}
		if _, exists := seenUnresolved[tok]; exists {
			return
		}
		seenUnresolved[tok] = struct{}{}
		unresolved = append(unresolved, tok)
	}

	// Pass 1: {[helper]}
	afterHelpers := helperPattern.ReplaceAllStringFunc(input, func(match string) string {
		sub := helperPattern.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		name := strings.TrimSpace(sub[1])
		val, ok := evalHelper(name)
		if !ok {
			addUnresolved(match)
			return match
		}
		tokens = append(tokens, TokenResolution{
			Token:    match,
			Resolved: val,
			Scope:    ScopeHelper,
		})
		return val
	})

	// Pass 2: {{var}}
	output := varPattern.ReplaceAllStringFunc(afterHelpers, func(match string) string {
		sub := varPattern.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		key := strings.TrimSpace(sub[1])
		val, scope, ok := lookup(key, layers)
		if !ok {
			addUnresolved(match)
			return match
		}
		tokens = append(tokens, TokenResolution{
			Token:    match,
			Resolved: val.Raw,
			Scope:    scope,
			Secret:   val.Secret,
		})
		if val.Secret && val.Raw != "" {
			secrets = append(secrets, val.Raw)
		}
		return val.Raw
	})

	return Result{
		Output:     output,
		Tokens:     tokens,
		Secrets:    secrets,
		Unresolved: unresolved,
	}
}

func lookup(key string, l Layers) (Value, Scope, bool) {
	ordered := []struct {
		scope Scope
		m     map[string]Value
	}{
		{ScopeCLI, l.CLI},
		{ScopePreset, l.Preset},
		{ScopeCollection, l.Collection},
		{ScopeEnv, l.Env},
		{ScopeGlobal, l.Global},
	}
	for _, layer := range ordered {
		if layer.m == nil {
			continue
		}
		if v, ok := layer.m[key]; ok {
			return v, layer.scope, true
		}
	}
	return Value{}, "", false
}

func evalHelper(name string) (string, bool) {
	switch name {
	case "uuid":
		return newUUIDv4(), true
	case "timestamp":
		return strconv.FormatInt(time.Now().Unix(), 10), true
	case "timestampMs":
		return strconv.FormatInt(time.Now().UnixMilli(), 10), true
	case "isoTimestamp":
		return time.Now().UTC().Format(time.RFC3339), true
	default:
		return "", false
	}
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
