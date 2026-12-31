package resolver

import (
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
