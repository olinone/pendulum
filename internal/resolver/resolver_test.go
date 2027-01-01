package resolver

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestResolvePrecedenceAndHelpers(t *testing.T) {
	layers := Layers{
		Global: map[string]Value{
			"baseUrl": {Raw: "https://global.example.com"},
			"service": {Raw: "global-svc"},
			"token":   {Raw: "global-secret", Secret: true},
		},
		Env: map[string]Value{
			"baseUrl": {Raw: "https://dev.example.com"},
			"service": {Raw: "env-svc"},
		},
		Collection: map[string]Value{
			"service":    {Raw: "collection-svc"},
			"customerId": {Raw: "cust_collection"},
		},
		Preset: map[string]Value{
			"customerId": {Raw: "cust_preset"},
		},
		CLI: map[string]Value{
			"customerId": {Raw: "cust_cli"},
		},
	}

	res := Resolve("{{baseUrl}}/{{service}}/customers/{{customerId}}?req={[uuid]}&t={{token}}", layers)
	if !strings.HasPrefix(res.Output, "https://dev.example.com/collection-svc/customers/cust_cli?req=") {
		t.Fatalf("unexpected resolved output: %s", res.Output)
	}
	if !strings.HasSuffix(res.Output, "&t=global-secret") {
		t.Fatalf("expected secret token resolved, got: %s", res.Output)
	}
	if len(res.Secrets) != 1 || res.Secrets[0] != "global-secret" {
		t.Fatalf("expected secret tracked for redaction, got: %v", res.Secrets)
	}
	if len(res.Unresolved) != 0 {
		t.Fatalf("expected no unresolved tokens, got: %v", res.Unresolved)
	}
}

func TestResolveUnresolvedTokens(t *testing.T) {
	layers := Layers{
		Env: map[string]Value{
			"apiPrefix": {Raw: ""},
		},
	}

	resolvedEmpty := Resolve("https://example.com{{apiPrefix}}/v1", layers)
	if resolvedEmpty.Output != "https://example.com/v1" {
		t.Fatalf("expected empty defined var resolved, got: %q", resolvedEmpty.Output)
	}
	if len(resolvedEmpty.Unresolved) != 0 {
		t.Fatalf("expected defined empty string to be resolved, got unresolved: %v", resolvedEmpty.Unresolved)
	}

	res := Resolve("{{missing}}/{[bogus]}/{{missing}}/{{other}}/{[bogus]}", layers)
	want := []string{"{[bogus]}", "{{missing}}", "{{other}}"}
	if len(res.Unresolved) != len(want) {
		t.Fatalf("Unresolved = %v, want %v", res.Unresolved, want)
	}
	for i := range want {
		if res.Unresolved[i] != want[i] {
			t.Fatalf("Unresolved[%d] = %q, want %q (all=%v)", i, res.Unresolved[i], want[i], res.Unresolved)
		}
	}
}

func TestResolveAllRuntimeHelpers(t *testing.T) {
	cases := []struct {
		name  string
		check func(val string) bool
	}{
		{"uuid", regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString},
		{"ulid", regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`).MatchString},
		{"nanoid", regexp.MustCompile(`^[0-9A-Za-z_-]{21}$`).MatchString},
		{"randomHex", regexp.MustCompile(`^[0-9a-f]{32}$`).MatchString},
		{"randomInt", func(v string) bool { n, err := strconv.Atoi(v); return err == nil && n >= 0 && n < 1_000_000 }},
		{"randomBool", func(v string) bool { return v == "true" || v == "false" }},
		{"randomEmail", regexp.MustCompile(`^test-[0-9a-f]{8}@example\.com$`).MatchString},
		{"timestamp", func(v string) bool { n, err := strconv.ParseInt(v, 10, 64); return err == nil && n > 0 }},
		{"timestampMs", func(v string) bool { n, err := strconv.ParseInt(v, 10, 64); return err == nil && n > 1_000_000_000_000 }},
		{"isoTimestamp", func(v string) bool { _, err := time.Parse(time.RFC3339, v); return err == nil }},
		{"date", regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString},
		{"tomorrow", regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString},
		{"yesterday", regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString},
		{"time", regexp.MustCompile(`^\d{2}:\d{2}:\d{2}$`).MatchString},
		{"httpDate", func(v string) bool { _, err := time.Parse(http.TimeFormat, v); return err == nil }},
	}

	for _, tc := range cases {
		res := Resolve("{["+tc.name+"]}", Layers{})
		if len(res.Unresolved) != 0 {
			t.Fatalf("helper %s reported unresolved: %v", tc.name, res.Unresolved)
		}
		if len(res.Tokens) != 1 || res.Tokens[0].Scope != ScopeHelper {
			t.Fatalf("helper %s unexpected tokens: %+v", tc.name, res.Tokens)
		}
		if !tc.check(res.Output) {
			t.Fatalf("helper %s produced invalid output %q", tc.name, res.Output)
		}
	}
}

func TestResolveParameterizedHelpers(t *testing.T) {
	// Numeric & ID helpers with arguments
	for i := 0; i < 20; i++ {
		res := Resolve("{[randomInt:10:20]}", Layers{})
		if len(res.Unresolved) != 0 {
			t.Fatalf("unexpected unresolved: %v", res.Unresolved)
		}
		n, err := strconv.Atoi(res.Output)
		if err != nil || n < 10 || n > 20 {
			t.Fatalf("randomInt:10:20 out of range: %q", res.Output)
		}
	}

	if res := Resolve("{[randomInt:5:5]}", Layers{}); res.Output != "5" {
		t.Fatalf("randomInt:5:5 = %q, want 5", res.Output)
	}
	if res := Resolve("{[randomHex:4]}", Layers{}); !regexp.MustCompile(`^[0-9a-f]{8}$`).MatchString(res.Output) {
		t.Fatalf("randomHex:4 = %q", res.Output)
	}
	if res := Resolve("{[nanoid:12]}", Layers{}); !regexp.MustCompile(`^[0-9A-Za-z_-]{12}$`).MatchString(res.Output) {
		t.Fatalf("nanoid:12 = %q", res.Output)
	}
	if res := Resolve("{[randomString:10]}", Layers{}); !regexp.MustCompile(`^[0-9A-Za-z]{10}$`).MatchString(res.Output) {
		t.Fatalf("randomString:10 = %q", res.Output)
	}
	if res := Resolve("{[randomChoice:red,green,blue]}", Layers{}); res.Output != "red" && res.Output != "green" && res.Output != "blue" {
		t.Fatalf("randomChoice = %q", res.Output)
	}

	// Date & time offsets
	wantPlus7 := time.Now().UTC().Add(7 * 24 * time.Hour).Format("2006-01-02")
	if res := Resolve("{[date:+7d]}", Layers{}); res.Output != wantPlus7 {
		t.Fatalf("date:+7d = %q, want %q", res.Output, wantPlus7)
	}
	wantMinus1 := time.Now().UTC().Add(-24 * time.Hour).Format("2006-01-02")
	if res := Resolve("{[date:-1d]}", Layers{}); res.Output != wantMinus1 {
		t.Fatalf("date:-1d = %q, want %q", res.Output, wantMinus1)
	}
	if res := Resolve("{[timestamp:+1h]}", Layers{}); len(res.Unresolved) != 0 {
		t.Fatalf("timestamp:+1h unresolved: %v", res.Unresolved)
	}

	// Encoding & hashing
	if res := Resolve("{[base64:hello:world]}", Layers{}); res.Output != "aGVsbG86d29ybGQ=" {
		t.Fatalf("base64:hello:world = %q", res.Output)
	}
	if res := Resolve("{[base64Url:hello?world/]}", Layers{}); res.Output != "aGVsbG8_d29ybGQv" {
		t.Fatalf("base64Url = %q", res.Output)
	}
	if res := Resolve("{[urlEncode:hello world&a=1]}", Layers{}); res.Output != "hello+world%26a%3D1" {
		t.Fatalf("urlEncode = %q", res.Output)
	}
	if res := Resolve("{[sha256:hello]}", Layers{}); res.Output != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Fatalf("sha256:hello = %q", res.Output)
	}
	if res := Resolve("{[hmacSha256:secret:hello:world]}", Layers{}); res.Output != "987d8017f6a7a5546cb5b72261f1941cbb1a8627e75f62e705bd55427373e76b" {
		t.Fatalf("hmacSha256 = %q", res.Output)
	}
	if res := Resolve("{[lower:AbC]}", Layers{}); res.Output != "abc" {
		t.Fatalf("lower:AbC = %q", res.Output)
	}
	if res := Resolve("{[upper:AbC]}", Layers{}); res.Output != "ABC" {
		t.Fatalf("upper:AbC = %q", res.Output)
	}
}

func TestResolveHelperWithVariableArgsAndSecretTaint(t *testing.T) {
	layers := Layers{
		Env: map[string]Value{
			"user": {Raw: "alice"},
			"pass": {Raw: "s3cr3t", Secret: true},
		},
	}

	res := Resolve("Basic {[base64:{{user}}:{{pass}}]}", layers)
	if len(res.Unresolved) != 0 {
		t.Fatalf("unexpected unresolved: %v", res.Unresolved)
	}
	wantEncoded := "YWxpY2U6czNjcjN0"
	if res.Output != "Basic "+wantEncoded {
		t.Fatalf("Output = %q, want %q", res.Output, "Basic "+wantEncoded)
	}
	if len(res.Tokens) != 1 || !res.Tokens[0].Secret {
		t.Fatalf("expected secret taint on helper token, got: %+v", res.Tokens)
	}
	foundEncoded := false
	for _, s := range res.Secrets {
		if s == wantEncoded {
			foundEncoded = true
		}
	}
	if !foundEncoded {
		t.Fatalf("expected encoded output %q in Secrets, got: %v", wantEncoded, res.Secrets)
	}
}

func TestResolveInvalidHelperArgsAreUnresolved(t *testing.T) {
	invalid := []string{
		"{[uuid:extra]}",
		"{[randomInt:abc]}",
		"{[randomInt:20:10]}",
		"{[randomInt:1:2:3]}",
		"{[randomHex:0]}",
		"{[randomHex:999]}",
		"{[nanoid:0]}",
		"{[randomChoice]}",
		"{[randomChoice:,,]}",
		"{[date:bad]}",
		"{[base64]}",
		"{[hmacSha256:onlykey]}",
	}
	for _, tok := range invalid {
		res := Resolve(tok, Layers{})
		if res.Output != tok || len(res.Unresolved) != 1 || res.Unresolved[0] != tok {
			t.Fatalf("expected %q to be unresolved, got output=%q unresolved=%v", tok, res.Output, res.Unresolved)
		}
	}
}

func TestResolveExternalHelperSuccessAndError(t *testing.T) {
	res := ResolveWithOptions(context.Background(), "Bearer {[op:Eng/Stripe/key]}", Layers{}, Options{
		ExternalHelper: func(_ context.Context, name, rawArgs string) (string, bool, bool, error) {
			if name == "op" && rawArgs == "Eng/Stripe/key" {
				return "sk_live_secret", true, true, nil
			}
			return "", false, false, nil
		},
	})
	if res.Output != "Bearer sk_live_secret" {
		t.Fatalf("Output = %q", res.Output)
	}
	if len(res.Unresolved) != 0 || len(res.Errors) != 0 {
		t.Fatalf("unexpected unresolved=%v errors=%v", res.Unresolved, res.Errors)
	}
	if len(res.Tokens) != 1 || res.Tokens[0].Scope != ScopeExternal || !res.Tokens[0].Secret {
		t.Fatalf("unexpected token: %+v", res.Tokens)
	}
	if len(res.Secrets) != 1 || res.Secrets[0] != "sk_live_secret" {
		t.Fatalf("expected secret tracked, got %v", res.Secrets)
	}

	errRes := ResolveWithOptions(context.Background(), "Bearer {[op:Eng/Stripe/key]}", Layers{}, Options{
		ExternalHelper: func(_ context.Context, name, _ string) (string, bool, bool, error) {
			if name == "op" {
				return "", false, true, errors.New("enable 1Password plugin")
			}
			return "", false, false, nil
		},
	})
	if len(errRes.Errors) != 1 || errRes.Errors[0] != "enable 1Password plugin" {
		t.Fatalf("expected plugin error, got %v", errRes.Errors)
	}
	if len(errRes.Unresolved) != 0 {
		t.Fatalf("did not expect unresolved when handled with error, got %v", errRes.Unresolved)
	}
}
