package resolver

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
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
	case "ulid":
		return newULID(), true
	case "nanoid":
		return newNanoID(), true
	case "randomHex":
		return newRandomHex(16), true
	case "randomInt":
		return newRandomInt(1_000_000), true
	case "randomBool":
		return newRandomBool(), true
	case "randomEmail":
		return "test-" + newRandomHex(4) + "@example.com", true
	case "timestamp":
		return strconv.FormatInt(time.Now().Unix(), 10), true
	case "timestampMs":
		return strconv.FormatInt(time.Now().UnixMilli(), 10), true
	case "isoTimestamp":
		return time.Now().UTC().Format(time.RFC3339), true
	case "date":
		return time.Now().UTC().Format("2006-01-02"), true
	case "tomorrow":
		return time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02"), true
	case "yesterday":
		return time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02"), true
	case "time":
		return time.Now().UTC().Format("15:04:05"), true
	case "httpDate":
		return time.Now().UTC().Format(http.TimeFormat), true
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

const crockfordBase32 = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func newULID() string {
	ms := uint64(time.Now().UTC().UnixMilli())
	var out [26]byte
	for i := 9; i >= 0; i-- {
		out[i] = crockfordBase32[ms&31]
		ms >>= 5
	}
	var rnd [10]byte
	_, _ = rand.Read(rnd[:])
	// Encode 80 random bits into 16 Crockford Base32 chars (10 bytes = 2 groups of 5 bytes -> 8 chars).
	for g := 0; g < 2; g++ {
		src := rnd[g*5 : g*5+5]
		dst := out[10+g*8 : 10+g*8+8]
		dst[0] = crockfordBase32[(src[0]&0xf8)>>3]
		dst[1] = crockfordBase32[((src[0]&0x07)<<2)|((src[1]&0xc0)>>6)]
		dst[2] = crockfordBase32[(src[1]&0x3e)>>1]
		dst[3] = crockfordBase32[((src[1]&0x01)<<4)|((src[2]&0xf0)>>4)]
		dst[4] = crockfordBase32[((src[2]&0x0f)<<1)|((src[3]&0x80)>>7)]
		dst[5] = crockfordBase32[(src[3]&0x7c)>>2]
		dst[6] = crockfordBase32[((src[3]&0x03)<<3)|((src[4]&0xe0)>>5)]
		dst[7] = crockfordBase32[src[4]&0x1f]
	}
	return string(out[:])
}

const nanoidAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ_abcdefghijklmnopqrstuvwxyz-"

func newNanoID() string {
	var b [21]byte
	_, _ = rand.Read(b[:])
	for i := range b {
		b[i] = nanoidAlphabet[b[i]&63]
	}
	return string(b[:])
}

func newRandomHex(numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newRandomInt(max int64) string {
	n, err := rand.Int(rand.Reader, big.NewInt(max))
	if err != nil {
		return "0"
	}
	return n.String()
}

func newRandomBool() string {
	var b [1]byte
	_, _ = rand.Read(b[:])
	if b[0]&1 == 1 {
		return "true"
	}
	return "false"
}
