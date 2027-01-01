package resolver

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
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
	ScopeExternal   Scope = "external"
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

// ExternalHelperFunc evaluates a helper provided by an external plugin.
// Returning handled=false indicates the helper name is not owned by any plugin.
type ExternalHelperFunc func(ctx context.Context, name, rawArgs string) (val string, secret bool, handled bool, err error)

// Options configures optional runtime hooks for ResolveWithOptions.
type Options struct {
	ExternalHelper ExternalHelperFunc
}

// Result holds the resolved string and metadata about every resolved token.
type Result struct {
	Output     string
	Tokens     []TokenResolution
	Secrets    []string
	Unresolved []string
	Errors     []string
}

var (
	helperPattern = regexp.MustCompile(`\{\[([a-zA-Z0-9_.-]+)(?::([^\]]*))?\]\}`)
	varPattern    = regexp.MustCompile(`\{\{([a-zA-Z0-9_.-]+)\}\}`)
	offsetPattern = regexp.MustCompile(`^([+-]?)(\d+)([smhdw])$`)
)

// Resolve performs two-pass template resolution:
// Pass 1: {[helper]} evaluated at runtime.
// Pass 2: {{var}} evaluated using precedence CLI > preset > collection > env > global.
func Resolve(input string, layers Layers) Result {
	return ResolveWithOptions(context.Background(), input, layers, Options{})
}

// ResolveWithOptions performs template resolution with optional external plugin helpers.
func ResolveWithOptions(ctx context.Context, input string, layers Layers, opts Options) Result {
	var tokens []TokenResolution
	var secrets []string
	var unresolved []string
	var errs []string
	var seenUnresolved map[string]struct{}
	var seenErrors map[string]struct{}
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
	addError := func(msg string) {
		if seenErrors == nil {
			seenErrors = make(map[string]struct{})
		}
		if _, exists := seenErrors[msg]; exists {
			return
		}
		seenErrors[msg] = struct{}{}
		errs = append(errs, msg)
	}

	// Pass 1: {[helper]} and {[helper:args]}
	afterHelpers := helperPattern.ReplaceAllStringFunc(input, func(match string) string {
		inner := match[2 : len(match)-2]
		name, rawArgs, hasArgs := strings.Cut(inner, ":")
		name = strings.TrimSpace(name)

		argSecret := false
		argUnresolved := false
		evalArgs := rawArgs
		if hasArgs && strings.Contains(rawArgs, "{{") {
			evalArgs = varPattern.ReplaceAllStringFunc(rawArgs, func(vm string) string {
				sub := varPattern.FindStringSubmatch(vm)
				if len(sub) < 2 {
					return vm
				}
				key := strings.TrimSpace(sub[1])
				v, _, ok := lookup(key, layers)
				if !ok {
					addUnresolved(vm)
					argUnresolved = true
					return vm
				}
				if v.Secret {
					argSecret = true
					if v.Raw != "" {
						secrets = append(secrets, v.Raw)
					}
				}
				return v.Raw
			})
		}
		if argUnresolved {
			return match
		}

		val, ok := evalHelper(name, evalArgs, hasArgs)
		scope := ScopeHelper
		isSecret := argSecret
		if !ok && opts.ExternalHelper != nil {
			extVal, extSecret, handled, extErr := opts.ExternalHelper(ctx, name, evalArgs)
			if handled {
				if extErr != nil {
					addError(extErr.Error())
					return match
				}
				val = extVal
				ok = true
				scope = ScopeExternal
				isSecret = isSecret || extSecret
			}
		}
		if !ok {
			addUnresolved(match)
			return match
		}
		tokens = append(tokens, TokenResolution{
			Token:    match,
			Resolved: val,
			Scope:    scope,
			Secret:   isSecret,
		})
		if isSecret && val != "" {
			secrets = append(secrets, val)
		}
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
		Errors:     errs,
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

func evalHelper(name, rawArgs string, hasArgs bool) (string, bool) {
	switch name {
	case "uuid":
		if hasArgs {
			return "", false
		}
		return newUUIDv4(), true
	case "ulid":
		if hasArgs {
			return "", false
		}
		return newULID(), true
	case "nanoid":
		length := 21
		if hasArgs {
			n, err := strconv.Atoi(strings.TrimSpace(rawArgs))
			if err != nil || n < 1 || n > 128 {
				return "", false
			}
			length = n
		}
		return newNanoID(length), true
	case "randomHex":
		numBytes := 16
		if hasArgs {
			n, err := strconv.Atoi(strings.TrimSpace(rawArgs))
			if err != nil || n < 1 || n > 256 {
				return "", false
			}
			numBytes = n
		}
		return newRandomHex(numBytes), true
	case "randomInt":
		if !hasArgs {
			return newRandomIntRange(0, 999_999), true
		}
		parts := strings.Split(rawArgs, ":")
		if len(parts) == 1 {
			maxVal, err := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
			if err != nil || maxVal < 0 {
				return "", false
			}
			return newRandomIntRange(0, maxVal), true
		}
		if len(parts) == 2 {
			minVal, err1 := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
			maxVal, err2 := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
			if err1 != nil || err2 != nil || minVal > maxVal {
				return "", false
			}
			return newRandomIntRange(minVal, maxVal), true
		}
		return "", false
	case "randomBool":
		if hasArgs {
			return "", false
		}
		return newRandomBool(), true
	case "randomEmail":
		if hasArgs {
			return "", false
		}
		return "test-" + newRandomHex(4) + "@example.com", true
	case "randomString":
		length := 16
		if hasArgs {
			n, err := strconv.Atoi(strings.TrimSpace(rawArgs))
			if err != nil || n < 1 || n > 256 {
				return "", false
			}
			length = n
		}
		return newRandomString(length), true
	case "randomChoice":
		if !hasArgs {
			return "", false
		}
		items := strings.Split(rawArgs, ",")
		choices := make([]string, 0, len(items))
		for _, item := range items {
			trimmed := strings.TrimSpace(item)
			if trimmed != "" {
				choices = append(choices, trimmed)
			}
		}
		if len(choices) == 0 {
			return "", false
		}
		return newRandomChoice(choices), true
	case "timestamp":
		t, ok := timeWithOffset(rawArgs, hasArgs)
		if !ok {
			return "", false
		}
		return strconv.FormatInt(t.Unix(), 10), true
	case "timestampMs":
		t, ok := timeWithOffset(rawArgs, hasArgs)
		if !ok {
			return "", false
		}
		return strconv.FormatInt(t.UnixMilli(), 10), true
	case "isoTimestamp":
		t, ok := timeWithOffset(rawArgs, hasArgs)
		if !ok {
			return "", false
		}
		return t.Format(time.RFC3339), true
	case "date":
		t, ok := timeWithOffset(rawArgs, hasArgs)
		if !ok {
			return "", false
		}
		return t.Format("2006-01-02"), true
	case "tomorrow":
		if hasArgs {
			return "", false
		}
		return time.Now().UTC().AddDate(0, 0, 1).Format("2006-01-02"), true
	case "yesterday":
		if hasArgs {
			return "", false
		}
		return time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02"), true
	case "time":
		t, ok := timeWithOffset(rawArgs, hasArgs)
		if !ok {
			return "", false
		}
		return t.Format("15:04:05"), true
	case "httpDate":
		t, ok := timeWithOffset(rawArgs, hasArgs)
		if !ok {
			return "", false
		}
		return t.Format(http.TimeFormat), true
	case "base64":
		if !hasArgs {
			return "", false
		}
		return base64.StdEncoding.EncodeToString([]byte(rawArgs)), true
	case "base64Url":
		if !hasArgs {
			return "", false
		}
		return base64.RawURLEncoding.EncodeToString([]byte(rawArgs)), true
	case "urlEncode":
		if !hasArgs {
			return "", false
		}
		return url.QueryEscape(rawArgs), true
	case "sha256":
		if !hasArgs {
			return "", false
		}
		sum := sha256.Sum256([]byte(rawArgs))
		return hex.EncodeToString(sum[:]), true
	case "hmacSha256":
		if !hasArgs {
			return "", false
		}
		secret, msg, ok := strings.Cut(rawArgs, ":")
		if !ok {
			return "", false
		}
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(msg))
		return hex.EncodeToString(mac.Sum(nil)), true
	case "lower":
		if !hasArgs {
			return "", false
		}
		return strings.ToLower(rawArgs), true
	case "upper":
		if !hasArgs {
			return "", false
		}
		return strings.ToUpper(rawArgs), true
	default:
		return "", false
	}
}

func timeWithOffset(rawArgs string, hasArgs bool) (time.Time, bool) {
	now := time.Now().UTC()
	if !hasArgs {
		return now, true
	}
	d, ok := parseOffset(strings.TrimSpace(rawArgs))
	if !ok {
		return time.Time{}, false
	}
	return now.Add(d), true
}

func parseOffset(s string) (time.Duration, bool) {
	m := offsetPattern.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil {
		return 0, false
	}
	var unit time.Duration
	switch m[3] {
	case "s":
		unit = time.Second
	case "m":
		unit = time.Minute
	case "h":
		unit = time.Hour
	case "d":
		unit = 24 * time.Hour
	case "w":
		unit = 7 * 24 * time.Hour
	default:
		return 0, false
	}
	d := time.Duration(n) * unit
	if m[1] == "-" {
		d = -d
	}
	return d, true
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

const (
	nanoidAlphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ_abcdefghijklmnopqrstuvwxyz-"
	alnumAlphabet  = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

func newNanoID(length int) string {
	b := make([]byte, length)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = nanoidAlphabet[b[i]&63]
	}
	return string(b)
}

func newRandomString(length int) string {
	out := make([]byte, length)
	max := big.NewInt(int64(len(alnumAlphabet)))
	for i := range out {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			out[i] = alnumAlphabet[0]
			continue
		}
		out[i] = alnumAlphabet[n.Int64()]
	}
	return string(out)
}

func newRandomChoice(choices []string) string {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(choices))))
	if err != nil {
		return choices[0]
	}
	return choices[n.Int64()]
}

func newRandomHex(numBytes int) string {
	b := make([]byte, numBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func newRandomIntRange(minVal, maxVal int64) string {
	if minVal == maxVal {
		return strconv.FormatInt(minVal, 10)
	}
	span := new(big.Int).Sub(big.NewInt(maxVal), big.NewInt(minVal))
	span.Add(span, big.NewInt(1))
	n, err := rand.Int(rand.Reader, span)
	if err != nil {
		return strconv.FormatInt(minVal, 10)
	}
	return new(big.Int).Add(n, big.NewInt(minVal)).String()
}

func newRandomBool() string {
	var b [1]byte
	_, _ = rand.Read(b[:])
	if b[0]&1 == 1 {
		return "true"
	}
	return "false"
}
