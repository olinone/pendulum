package resolver

import (
	"strings"
	"testing"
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
