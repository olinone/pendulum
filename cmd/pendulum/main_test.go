package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/olinone/pendulum/internal/broker"
	"github.com/olinone/pendulum/internal/bundle"
	"github.com/olinone/pendulum/internal/registry"
	"github.com/olinone/pendulum/internal/vault"
)

func isolateConfigEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv(registry.EnvWorkspaceVar, "")
	return dir
}

func captureCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	origOut := os.Stdout
	origErr := os.Stderr

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = outR.Close()
		_ = outW.Close()
		t.Fatalf("stderr pipe: %v", err)
	}

	os.Stdout = outW
	os.Stderr = errW

	var outBuf, errBuf bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&outBuf, outR)
	}()
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&errBuf, errR)
	}()

	var code int
	func() {
		defer func() {
			os.Stdout = origOut
			os.Stderr = origErr
			_ = outW.Close()
			_ = errW.Close()
			wg.Wait()
			_ = outR.Close()
			_ = errR.Close()
		}()
		code = runCLI(args)
	}()

	return code, outBuf.String(), errBuf.String()
}

type cliFixture struct {
	wsDir string
	ks    *vault.KeyStore
	addr  string
}

func startTestBroker(t *testing.T) *cliFixture {
	t.Helper()
	isolateConfigEnv(t)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if delayStr := r.URL.Query().Get("delay"); delayStr != "" {
			if d, err := time.ParseDuration(delayStr); err == nil {
				time.Sleep(d)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"customer": r.URL.Query().Get("customerId"),
			"echoAuth": r.Header.Get("Authorization"),
		})
	}))
	t.Cleanup(ts.Close)

	wsDir := t.TempDir()
	ks := vault.NewKeyStore(5 * time.Minute)
	t.Cleanup(ks.Lock)

	snap, err := vault.InitWorkspace(wsDir, "CLIWS", "pw-secret", ks)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	if err := registry.Register(registry.WorkspaceEntry{
		ID:   snap.Manifest.WorkspaceID,
		Name: snap.Manifest.Name,
		Path: wsDir,
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := vault.SaveEnvironment(wsDir, vault.Environment{
		ID:   "dev",
		Name: "dev",
		Variables: []vault.Variable{
			{Key: "baseUrl", Value: ts.URL},
			{Key: "apiToken", Value: "cli-super-secret-token", Secret: true},
		},
	}, ks); err != nil {
		t.Fatalf("SaveEnvironment: %v", err)
	}
	if err := vault.SavePreset(wsDir, vault.Preset{
		ID:   "neg",
		Name: "negative-balance",
		Env:  "dev",
		Variables: []vault.Variable{
			{Key: "customerId", Value: "cust_preset"},
		},
	}, ks); err != nil {
		t.Fatalf("SavePreset: %v", err)
	}
	if err := vault.SaveRequest(wsDir, vault.Request{
		ID:     "get-invoice",
		Name:   "Get Invoice",
		Method: "GET",
		URL:    "{{baseUrl}}/invoices",
		Params: []vault.KeyValue{
			{Key: "customerId", Value: "{{customerId}}", Enabled: true},
		},
		Auth: vault.AuthConfig{Type: "bearer", BearerToken: "{{apiToken}}"},
	}, ks); err != nil {
		t.Fatalf("SaveRequest get-invoice: %v", err)
	}
	if err := vault.SaveRequest(wsDir, vault.Request{
		ID:     "slow-req",
		Name:   "Slow Request",
		Method: "GET",
		URL:    "{{baseUrl}}/slow?delay=200ms",
	}, ks); err != nil {
		t.Fatalf("SaveRequest slow-req: %v", err)
	}

	addr := testBrokerAddr(t)
	prevAddr := brokerAddr
	brokerAddr = addr
	t.Cleanup(func() { brokerAddr = prevAddr })

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	srv := broker.NewServer(addr, ks)
	srv.SetActiveWorkspaceProvider(func() string { return wsDir })
	go func() { _ = srv.Start(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := broker.Call(addr, broker.Request{ID: "ping", Method: broker.MethodBrokerStatus}); err == nil {
			return &cliFixture{wsDir: wsDir, ks: ks, addr: addr}
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatal("timed out waiting for test broker IPC server")
	return nil
}

func TestCLIHelpAndInvalidArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no args", nil, 3},
		{"unknown command", []string{"bogus"}, 3},
		{"help subcmd", []string{"help"}, 0},
		{"--help", []string{"--help"}, 0},
		{"-h", []string{"-h"}, 0},
		{"run --help", []string{"run", "--help"}, 0},
		{"run --unknown-flag", []string{"run", "--unknown-flag"}, 3},
		{"run missing request", []string{"run"}, 3},
		{"import missing source", []string{"import"}, 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := captureCLI(t, tc.args...)
			if code != tc.want {
				t.Fatalf("runCLI(%v) = %d, want %d", tc.args, code, tc.want)
			}
		})
	}
}

func TestCLIUnreachableAndLockedBroker(t *testing.T) {
	// Unreachable broker returns exit code 2.
	prevAddr := brokerAddr
	brokerAddr = filepath.Join(t.TempDir(), "nonexistent.sock")
	t.Cleanup(func() { brokerAddr = prevAddr })

	if code, _, _ := captureCLI(t, "status"); code != 2 {
		t.Fatalf("expected exit 2 for unreachable broker, got %d", code)
	}

	// Running broker with locked KeyStore returns exit code 2 across mutating/read commands.
	f := startTestBroker(t)
	f.ks.Lock()

	for _, args := range [][]string{
		{"run", "get-invoice"},
		{"list"},
		{"import", "spec.yaml"},
		{"export", "workspace"},
	} {
		code, _, stderr := captureCLI(t, args...)
		if code != 2 {
			t.Fatalf("locked runCLI(%v) = %d, want 2 (stderr=%q)", args, code, stderr)
		}
	}
}

func TestCLIStatusWorkspacesListRun(t *testing.T) {
	startTestBroker(t)

	// status --json
	code, stdout, stderr := captureCLI(t, "status", "--json")
	if code != 0 || !strings.Contains(stdout, `"unlocked": true`) {
		t.Fatalf("status failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// workspaces --json
	code, stdout, stderr = captureCLI(t, "workspaces", "--json")
	if code != 0 || !strings.Contains(stdout, `"CLIWS"`) {
		t.Fatalf("workspaces failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// list --envs --presets (tabular)
	code, stdout, stderr = captureCLI(t, "list", "--envs", "--presets")
	if code != 0 {
		t.Fatalf("list tabular failed: code=%d stderr=%q", code, stderr)
	}
	for _, want := range []string{"get-invoice", "Get Invoice", "dev", "negative-balance"} {
		if !strings.Contains(stdout, want) {
			t.Fatalf("expected %q in list output: %q", want, stdout)
		}
	}

	// list --json
	code, stdout, stderr = captureCLI(t, "list", "--json")
	if code != 0 {
		t.Fatalf("list --json failed: code=%d stderr=%q", code, stderr)
	}
	var listRes broker.RequestListResult
	if err := json.Unmarshal([]byte(stdout), &listRes); err != nil {
		t.Fatalf("invalid list JSON: %v (%s)", err, stdout)
	}

	// run with preset, override, response-only
	code, stdout, stderr = captureCLI(t, "run", "get-invoice", "-preset", "negative-balance", "-override", "customerId=cust_override", "--response-only", "--json")
	if code != 0 {
		t.Fatalf("run failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "cust_override") {
		t.Fatalf("expected CLI override in output: %s", stdout)
	}
	if strings.Contains(stdout, "cli-super-secret-token") || strings.Contains(stdout, "sentRequest") {
		t.Fatalf("unexpected secret or sentRequest leak in response-only output: %s", stdout)
	}

	// run nonexistent request -> 3
	if code, _, _ := captureCLI(t, "run", "nonexistent"); code != 3 {
		t.Fatalf("expected exit 3 for unknown request, got %d", code)
	}

	// run unknown preset -> 3
	if code, _, _ := captureCLI(t, "run", "get-invoice", "-preset", "nonexistent"); code != 3 {
		t.Fatalf("expected exit 3 for unknown preset, got %d", code)
	}

	// run with unresolved baseUrl (no -env) -> 3
	code, stdout, stderr = captureCLI(t, "run", "slow-req")
	if code != 3 || !strings.Contains(stderr, "UNRESOLVED_VARIABLE") || !strings.Contains(stderr, "{{baseUrl}}") {
		t.Fatalf("expected exit 3 with UNRESOLVED_VARIABLE for unresolved baseUrl, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// run with unresolved baseUrl (--json) -> 3 with JSON code
	code, stdout, stderr = captureCLI(t, "run", "slow-req", "--json")
	if code != 3 || !strings.Contains(stdout, `"UNRESOLVED_VARIABLE"`) {
		t.Fatalf("expected exit 3 with UNRESOLVED_VARIABLE JSON, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// run with unresolved customerId -> 3, then -override resolves it -> 0
	code, stdout, stderr = captureCLI(t, "run", "get-invoice", "-env", "dev")
	if code != 3 || !strings.Contains(stderr, "{{customerId}}") {
		t.Fatalf("expected exit 3 with {{customerId}}, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = captureCLI(t, "run", "get-invoice", "-env", "dev", "-override", "customerId=cli_ok")
	if code != 0 {
		t.Fatalf("expected exit 0 after override, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// run timeout -> 1
	if code, _, _ := captureCLI(t, "run", "slow-req", "-env", "dev", "--timeout", "20"); code != 1 {
		t.Fatalf("expected exit 1 for timeout, got %d", code)
	}
}

func TestCLIImportAndFailOnBreaking(t *testing.T) {
	f := startTestBroker(t)

	specPath := filepath.Join(t.TempDir(), "api.yaml")
	spec1 := `openapi: 3.0.3
info:
  title: CLI API
  version: "1.0"
servers:
  - url: https://api.example.com
paths:
  /a:
    get:
      operationId: getA
      responses: { "200": { description: ok } }
  /b:
    get:
      operationId: getB
      responses: { "200": { description: ok } }
`
	if err := os.WriteFile(specPath, []byte(spec1), 0o600); err != nil {
		t.Fatalf("write spec1: %v", err)
	}

	code, stdout, stderr := captureCLI(t, "import", specPath, "--workspace", f.wsDir)
	if code != 0 || !strings.Contains(stdout, "Added: 2") {
		t.Fatalf("import initial failed: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	spec2 := `openapi: 3.0.3
info:
  title: CLI API
  version: "2.0"
servers:
  - url: https://api.example.com
paths:
  /a:
    get:
      operationId: getA
      responses: { "200": { description: ok } }
`
	if err := os.WriteFile(specPath, []byte(spec2), 0o600); err != nil {
		t.Fatalf("write spec2: %v", err)
	}

	code, stdout, stderr = captureCLI(t, "import", specPath, "--workspace", f.wsDir, "--sync", "--dry-run", "--fail-on-breaking")
	if code != 4 {
		t.Fatalf("expected exit 4 for breaking sync, got %d (stdout=%q stderr=%q)", code, stdout, stderr)
	}

	code, stdout, stderr = captureCLI(t, "import", specPath, "--workspace", f.wsDir, "--sync", "--dry-run", "--fail-on-breaking", "--json")
	if code != 4 || !strings.Contains(stdout, `"SYNC_BREAKING"`) {
		t.Fatalf("expected exit 4 with SYNC_BREAKING JSON, got code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestCLIExportModes(t *testing.T) {
	startTestBroker(t)
	outDir := t.TempDir()

	// Raw without --include-secrets -> 3
	if code, _, _ := captureCLI(t, "export", "workspace", "--mode", "raw"); code != 3 {
		t.Fatalf("expected exit 3 for raw without --include-secrets, got %d", code)
	}

	// Placeholders mode scrubs secrets
	placeholderPath := filepath.Join(outDir, "placeholders.json")
	code, _, stderr := captureCLI(t, "export", "workspace", "--mode", "placeholders", "--output", placeholderPath)
	if code != 0 {
		t.Fatalf("export placeholders failed: code=%d stderr=%q", code, stderr)
	}
	raw, err := os.ReadFile(placeholderPath)
	if err != nil {
		t.Fatalf("read placeholders export: %v", err)
	}
	if strings.Contains(string(raw), "cli-super-secret-token") {
		t.Fatalf("secret leaked in placeholders export: %s", string(raw))
	}

	// Raw mode with --include-secrets includes real secret
	rawPath := filepath.Join(outDir, "raw.json")
	code, _, stderr = captureCLI(t, "export", "workspace", "--mode", "raw", "--include-secrets", "--output", rawPath)
	if code != 0 {
		t.Fatalf("export raw failed: code=%d stderr=%q", code, stderr)
	}
	raw, err = os.ReadFile(rawPath)
	if err != nil {
		t.Fatalf("read raw export: %v", err)
	}
	if !strings.Contains(string(raw), "cli-super-secret-token") {
		t.Fatalf("expected real secret in raw export: %s", string(raw))
	}

	// Encrypted mode prints one-time passphrase and round-trips via bundle.DecryptPayload
	encPath := filepath.Join(outDir, "encrypted.json")
	code, _, stderr = captureCLI(t, "export", "workspace", "--mode", "encrypted", "--output", encPath)
	if code != 0 {
		t.Fatalf("export encrypted failed: code=%d stderr=%q", code, stderr)
	}
	const prefix = "One-time decryption passphrase (shown once): "
	idx := strings.Index(stderr, prefix)
	if idx < 0 {
		t.Fatalf("expected one-time passphrase in stderr, got: %q", stderr)
	}
	passphrase := strings.TrimSpace(strings.Split(stderr[idx+len(prefix):], "\n")[0])

	encBytes, err := os.ReadFile(encPath)
	if err != nil {
		t.Fatalf("read encrypted export: %v", err)
	}
	if strings.Contains(string(encBytes), "cli-super-secret-token") {
		t.Fatalf("secret leaked in encrypted export: %s", string(encBytes))
	}
	var enc bundle.EncryptedBundle
	if err := json.Unmarshal(encBytes, &enc); err != nil {
		t.Fatalf("unmarshal EncryptedBundle: %v", err)
	}
	payload, err := bundle.DecryptPayload(&enc, passphrase)
	if err != nil {
		t.Fatalf("DecryptPayload: %v", err)
	}
	if payload.WorkspaceName != "CLIWS" {
		t.Fatalf("unexpected decrypted workspace name: %q", payload.WorkspaceName)
	}
}

func TestReorderArgsAndFlagMaps(t *testing.T) {
	got := reorderArgs([]string{"get-invoice", "-env", "dev", "--json", "--", "-literal"}, map[string]bool{"env": true})
	want := []string{"-env", "dev", "--json", "get-invoice", "-literal"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("reorderArgs got %v, want %v", got, want)
	}

	om := make(overrideMap)
	if err := om.Set("k=v=1"); err != nil || om["k"] != "v=1" {
		t.Fatalf("overrideMap.Set valid failed: err=%v map=%v", err, om)
	}
	if err := om.Set("missing-equals"); err == nil {
		t.Fatal("expected overrideMap.Set error on missing '='")
	}

	hm := make(headerMap)
	if err := hm.Set("X-Key: val:ue"); err != nil || hm["X-Key"] != "val:ue" {
		t.Fatalf("headerMap.Set valid failed: err=%v map=%v", err, hm)
	}
	if err := hm.Set("missing-colon"); err == nil {
		t.Fatal("expected headerMap.Set error on missing ':'")
	}
}

func TestCLIVersion(t *testing.T) {
	prev := Version
	Version = "v0.9.0-test"
	t.Cleanup(func() { Version = prev })

	for _, arg := range []string{"version", "--version", "-v"} {
		t.Run(arg, func(t *testing.T) {
			code, stdout, stderr := captureCLI(t, arg)
			if code != 0 {
				t.Fatalf("runCLI(%q) = %d, want 0 (stderr=%q)", arg, code, stderr)
			}
			want := "pendulum v0.9.0-test\n"
			if stdout != want {
				t.Fatalf("runCLI(%q) stdout = %q, want %q", arg, stdout, want)
			}
		})
	}
}
