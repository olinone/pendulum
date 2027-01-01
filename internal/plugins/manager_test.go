package plugins

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/olinone/pendulum/internal/settings"
)

func TestOnePasswordPluginEvalAndNormalization(t *testing.T) {
	var gotArgs [][]string
	op := &OnePasswordPlugin{
		lookPath: func(file string) (string, error) { return "/usr/local/bin/op", nil },
		runCmd: func(_ context.Context, name string, args ...string) (string, error) {
			if name != "/usr/local/bin/op" && name != "op" {
				t.Fatalf("unexpected binary %q", name)
			}
			gotArgs = append(gotArgs, args)
			if len(args) == 1 && args[0] == "--version" {
				return "2.30.0\n", nil
			}
			return "super-secret-value", nil
		},
	}

	st := op.Status(context.Background(), nil)
	if !st.Available || st.Version != "2.30.0" {
		t.Fatalf("unexpected status: %+v", st)
	}

	// Supports both Vault/Item/field and pasted op://Vault/Item/field
	res1, err := op.EvalHelper(context.Background(), "op", "Engineering/Stripe/api_key", map[string]any{
		"account": "acme.1password.com",
	})
	if err != nil {
		t.Fatalf("EvalHelper: %v", err)
	}
	if res1.Value != "super-secret-value" || !res1.Secret {
		t.Fatalf("unexpected result: %+v", res1)
	}
	last := gotArgs[len(gotArgs)-1]
	want := []string{"read", "--no-newline", "--account", "acme.1password.com", "op://Engineering/Stripe/api_key"}
	if strings.Join(last, "|") != strings.Join(want, "|") {
		t.Fatalf("op args = %v, want %v", last, want)
	}

	res2, err := op.EvalHelper(context.Background(), "op", "op://Engineering/Stripe/api_key", nil)
	if err != nil || res2.Value != "super-secret-value" {
		t.Fatalf("expected op:// prefix accepted, got %+v err=%v", res2, err)
	}

	if _, err := op.EvalHelper(context.Background(), "op", "OnlyVault/Item", nil); err == nil {
		t.Fatal("expected error for incomplete reference")
	}
	if _, err := op.EvalHelper(context.Background(), "op", "--flag-injection", nil); err == nil {
		t.Fatal("expected error for leading dash reference")
	}
}

func TestManagerCachingLockWipeAndDisabledError(t *testing.T) {
	calls := 0
	op := &OnePasswordPlugin{
		lookPath: func(file string) (string, error) { return "/usr/local/bin/op", nil },
		runCmd: func(_ context.Context, _ string, args ...string) (string, error) {
			if len(args) == 1 && args[0] == "--version" {
				return "2.30.0", nil
			}
			calls++
			return "secret-v1", nil
		},
	}

	mgr := NewManager()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	mgr.cache.now = func() time.Time { return now }
	mgr.Register(op)

	// Disabled by default -> returns actionable error
	_, _, handled, err := mgr.EvalHelper(context.Background(), "op", "Eng/Stripe/key")
	if !handled || err == nil || !strings.Contains(err.Error(), "Settings → Plugins") {
		t.Fatalf("expected disabled plugin error, got handled=%v err=%v", handled, err)
	}

	// Unknown helper -> handled=false
	_, _, handled, err = mgr.EvalHelper(context.Background(), "nonexistent", "x")
	if handled || err != nil {
		t.Fatalf("expected unhandled, got handled=%v err=%v", handled, err)
	}

	// Enable with 60s TTL -> second call hits cache
	mgr.ApplySettings(map[string]settings.PluginConfig{
		"1password": {Enabled: true, Config: map[string]any{"cacheTtlSeconds": 60}},
	})
	v1, sec, handled, err := mgr.EvalHelper(context.Background(), "op", "Eng/Stripe/key")
	if !handled || err != nil || v1 != "secret-v1" || !sec {
		t.Fatalf("unexpected first call: v=%q sec=%v handled=%v err=%v", v1, sec, handled, err)
	}
	v2, _, _, err := mgr.EvalHelper(context.Background(), "op", "Eng/Stripe/key")
	if err != nil || v2 != "secret-v1" || calls != 1 {
		t.Fatalf("expected cached hit (calls=1), got calls=%d v=%q err=%v", calls, v2, err)
	}

	// Advance past TTL -> refetches
	now = now.Add(61 * time.Second)
	_, _, _, err = mgr.EvalHelper(context.Background(), "op", "Eng/Stripe/key")
	if err != nil || calls != 2 {
		t.Fatalf("expected refetch after TTL (calls=2), got calls=%d err=%v", calls, err)
	}

	// ClearAllCaches (simulating vault lock) -> refetches
	mgr.ClearAllCaches()
	_, _, _, err = mgr.EvalHelper(context.Background(), "op", "Eng/Stripe/key")
	if err != nil || calls != 3 {
		t.Fatalf("expected refetch after ClearAllCaches (calls=3), got calls=%d err=%v", calls, err)
	}

	// Missing op binary reports unavailable status
	op.lookPath = func(string) (string, error) { return "", errors.New("not found") }
	st, err := mgr.CheckStatus(context.Background(), "1password")
	if err != nil || st.Available {
		t.Fatalf("expected unavailable status, got %+v err=%v", st, err)
	}
}
