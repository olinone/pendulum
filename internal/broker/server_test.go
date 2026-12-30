package broker

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/olinone/pendulum/internal/vault"
)

func TestBrokerRequestRunAndSecurityRules(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("HOME", cfgDir)
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	t.Setenv("AppData", cfgDir)

	// Mock HTTP server that echoes query param + Authorization header (to test redaction).
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Set-Cookie", "session=top-secret-cookie; HttpOnly")
		auth := r.Header.Get("Authorization")
		cust := r.URL.Query().Get("customerId")
		_, _ = w.Write([]byte(`{"customer":"` + cust + `","echoAuth":"` + auth + `"}`))
	}))
	defer ts.Close()

	// Initialize a temporary workspace.
	wsDir := t.TempDir()
	ks := vault.NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	if _, err := vault.InitWorkspace(wsDir, "TestWS", "master-pw", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	if err := vault.SaveEnvironment(wsDir, vault.Environment{
		ID:   "dev",
		Name: "dev",
		Variables: []vault.Variable{
			{Key: "baseUrl", Value: ts.URL, Secret: false},
			{Key: "apiToken", Value: "super-secret-token-999", Secret: true},
		},
	}, ks); err != nil {
		t.Fatalf("SaveEnvironment: %v", err)
	}
	if err := vault.SavePreset(wsDir, vault.Preset{
		ID:   "neg",
		Name: "negative-balance",
		Env:  "dev",
		Variables: []vault.Variable{
			{Key: "customerId", Value: "cust_preset", Secret: false},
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
		Auth: vault.AuthConfig{
			Type:        "bearer",
			BearerToken: "{{apiToken}}",
		},
	}, ks); err != nil {
		t.Fatalf("SaveRequest: %v", err)
	}

	sockPath := testBrokerAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := NewServer(sockPath, ks)
	srv.SetActiveWorkspaceProvider(func() string { return wsDir })
	go func() { _ = srv.Start(ctx) }()

	// Wait briefly for listener to bind.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := Call(sockPath, Request{ID: "ping", Method: MethodBrokerStatus}); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	listResp, err := Call(sockPath, Request{ID: "list-1", Method: MethodRequestList})
	if err != nil {
		t.Fatalf("Call request.list: %v", err)
	}
	if !listResp.OK {
		t.Fatalf("expected OK list response, got error: %+v", listResp.Error)
	}
	rawList, _ := json.Marshal(listResp.Result)
	listStr := string(rawList)
	if !strings.Contains(listStr, `"get-invoice"`) || !strings.Contains(listStr, `"Get Invoice"`) {
		t.Fatalf("expected request in list output, got: %s", listStr)
	}
	if strings.Contains(listStr, "super-secret-token-999") {
		t.Fatalf("secret leaked in request.list output: %s", listStr)
	}

	params, _ := json.Marshal(RequestRunParams{
		Workspace:    wsDir,
		Request:      "get-invoice",
		Preset:       "negative-balance",
		Overrides:    map[string]string{"customerId": "cust_cli_override"},
		ResponseOnly: true,
	})
	resp, err := Call(sockPath, Request{ID: "run-1", Method: MethodRequestRun, Params: params})
	if err != nil {
		t.Fatalf("Call request.run: %v", err)
	}
	if !resp.OK {
		t.Fatalf("expected OK response, got error: %+v", resp.Error)
	}

	unresolvedParams, _ := json.Marshal(RequestRunParams{
		Workspace: wsDir,
		Request:   "get-invoice",
		Env:       "dev",
	})
	unresolvedResp, err := Call(sockPath, Request{ID: "run-unresolved", Method: MethodRequestRun, Params: unresolvedParams})
	if err != nil {
		t.Fatalf("Call unresolved request.run: %v", err)
	}
	if unresolvedResp.OK || unresolvedResp.Error == nil || unresolvedResp.Error.Code != CodeUnresolvedVar {
		t.Fatalf("expected UNRESOLVED_VARIABLE, got: %+v", unresolvedResp)
	}
	if !strings.Contains(unresolvedResp.Error.Message, "{{customerId}}") {
		t.Fatalf("expected missing {{customerId}} in message, got: %q", unresolvedResp.Error.Message)
	}
	if ExitCodeForError(unresolvedResp.Error.Code) != 3 {
		t.Fatalf("expected exit code 3 for UNRESOLVED_VARIABLE")
	}

	rawResult, _ := json.Marshal(resp.Result)
	resultStr := string(rawResult)
	if !strings.Contains(resultStr, "cust_cli_override") {
		t.Fatalf("expected CLI override to win over preset, got: %s", resultStr)
	}
	if strings.Contains(resultStr, "super-secret-token-999") {
		t.Fatalf("secret leaked in IPC response body: %s", resultStr)
	}
	if strings.Contains(resultStr, "top-secret-cookie") {
		t.Fatalf("Set-Cookie header leaked in IPC response: %s", resultStr)
	}
	if strings.Contains(resultStr, "sentRequest") {
		t.Fatalf("expected sentRequest to be omitted when responseOnly=true, got: %s", resultStr)
	}

	ks.Lock()
	lockedResp, err := Call(sockPath, Request{ID: "run-2", Method: MethodRequestRun, Params: params})
	if err != nil {
		t.Fatalf("Call locked request.run: %v", err)
	}
	if lockedResp.OK || lockedResp.Error == nil || lockedResp.Error.Code != CodeVaultLocked {
		t.Fatalf("expected VAULT_LOCKED, got: %+v", lockedResp)
	}
	if ExitCodeForError(lockedResp.Error.Code) != 2 {
		t.Fatalf("expected exit code 2 for VAULT_LOCKED")
	}
}

func TestCollectionInheritanceAndOptOut(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("HOME", cfgDir)
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	t.Setenv("AppData", cfgDir)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"service":  r.Header.Get("X-Service"),
			"override": r.Header.Get("X-Override"),
			"auth":     r.Header.Get("Authorization"),
			"path":     r.URL.Path,
		})
	}))
	defer ts.Close()

	wsDir := t.TempDir()
	ks := vault.NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	if _, err := vault.InitWorkspace(wsDir, "ColWS", "pw", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	if err := vault.SaveEnvironment(wsDir, vault.Environment{
		ID:   "dev",
		Name: "dev",
		Variables: []vault.Variable{
			{Key: "baseUrl", Value: ts.URL},
			{Key: "segment", Value: "from-env"},
		},
	}, ks); err != nil {
		t.Fatalf("SaveEnvironment: %v", err)
	}
	if err := vault.SaveCollection(wsDir, vault.Collection{
		ID:   "billing",
		Name: "Billing",
		Variables: []vault.Variable{
			{Key: "segment", Value: "from-collection"},
		},
		Headers: []vault.KeyValue{
			{Key: "X-Service", Value: "billing-svc", Enabled: true},
			{Key: "X-Override", Value: "col-val", Enabled: true},
		},
		Auth: vault.AuthConfig{
			Type:        "bearer",
			BearerToken: "col-token",
		},
	}, ks); err != nil {
		t.Fatalf("SaveCollection: %v", err)
	}

	// Request 1: inherits headers & auth, overrides X-Override case-insensitively.
	if err := vault.SaveRequest(wsDir, vault.Request{
		ID:           "req-inherit",
		CollectionID: "billing",
		Name:         "Inherited",
		Method:       "GET",
		URL:          "{{baseUrl}}/{{segment}}",
		Headers: []vault.KeyValue{
			{Key: "x-override", Value: "req-val", Enabled: true},
		},
	}, ks); err != nil {
		t.Fatalf("SaveRequest req-inherit: %v", err)
	}

	// Request 2: opts out of collection headers and auth.
	if err := vault.SaveRequest(wsDir, vault.Request{
		ID:           "req-optout",
		CollectionID: "billing",
		Name:         "OptOut",
		Method:       "GET",
		URL:          "{{baseUrl}}/{{segment}}",
		InheritOptOut: vault.InheritOptOut{
			Headers: true,
			Auth:    true,
		},
	}, ks); err != nil {
		t.Fatalf("SaveRequest req-optout: %v", err)
	}

	sockPath := testBrokerAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	srv := NewServer(sockPath, ks)
	srv.SetActiveWorkspaceProvider(func() string { return wsDir })
	go func() { _ = srv.Start(ctx) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := Call(sockPath, Request{ID: "ping", Method: MethodBrokerStatus}); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Verify req-inherit: collection var beats env, X-Service inherited, X-Override overridden, auth inherited (and redacted).
	p1, _ := json.Marshal(RequestRunParams{Request: "req-inherit", Env: "dev"})
	r1, err := Call(sockPath, Request{ID: "c1", Method: MethodRequestRun, Params: p1})
	if err != nil || !r1.OK {
		t.Fatalf("req-inherit failed: err=%v resp=%+v", err, r1)
	}
	b1, _ := json.Marshal(r1.Result)
	s1 := string(b1)
	if !strings.Contains(s1, `\"path\":\"/from-collection\"`) {
		t.Fatalf("expected collection var to override env var, got: %s", s1)
	}
	if !strings.Contains(s1, `\"service\":\"billing-svc\"`) {
		t.Fatalf("expected X-Service inherited from collection, got: %s", s1)
	}
	if !strings.Contains(s1, `\"override\":\"req-val\"`) {
		t.Fatalf("expected X-Override overridden by request, got: %s", s1)
	}
	if !strings.Contains(s1, `\"auth\":\"Bearer \u003cREDACTED\u003e\"`) {
		t.Fatalf("expected inherited Bearer auth (redacted), got: %s", s1)
	}

	// Verify req-optout: X-Service and Authorization are NOT sent.
	p2, _ := json.Marshal(RequestRunParams{Request: "req-optout", Env: "dev"})
	r2, err := Call(sockPath, Request{ID: "c2", Method: MethodRequestRun, Params: p2})
	if err != nil || !r2.OK {
		t.Fatalf("req-optout failed: err=%v resp=%+v", err, r2)
	}
	b2, _ := json.Marshal(r2.Result)
	s2 := string(b2)
	if !strings.Contains(s2, `\"service\":\"\"`) || !strings.Contains(s2, `\"auth\":\"\"`) {
		t.Fatalf("expected opt-out request to omit collection headers & auth, got: %s", s2)
	}

	// Verify bundle.export: raw without includeSecrets fails, placeholders succeeds and scrubs secrets.
	badExp, _ := json.Marshal(BundleExportParams{Target: "workspace", Mode: "raw", IncludeSecrets: false})
	badResp, err := Call(sockPath, Request{ID: "e1", Method: MethodBundleExport, Params: badExp})
	if err != nil || badResp.OK || badResp.Error == nil || badResp.Error.Code != CodeInvalidArgs {
		t.Fatalf("expected INVALID_ARGS for raw export without includeSecrets, got err=%v resp=%+v", err, badResp)
	}

	okExp, _ := json.Marshal(BundleExportParams{Target: "billing", Mode: "placeholders"})
	okResp, err := Call(sockPath, Request{ID: "e2", Method: MethodBundleExport, Params: okExp})
	if err != nil || !okResp.OK {
		t.Fatalf("expected OK placeholders export, got err=%v resp=%+v", err, okResp)
	}
	expBytes, _ := json.Marshal(okResp.Result)
	if strings.Contains(string(expBytes), "col-token") {
		t.Fatalf("secret leaked in placeholders bundle export: %s", string(expBytes))
	}

	// Verify openapi.import: fresh import, then sync with removed op + failOnBreaking (exit code 4).
	spec1Path := filepath.Join(t.TempDir(), "api.yaml")
	spec1 := `openapi: 3.0.3
info:
  title: Sync API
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
	if err := os.WriteFile(spec1Path, []byte(spec1), 0o600); err != nil {
		t.Fatalf("write spec1: %v", err)
	}
	impParams, _ := json.Marshal(OpenAPIImportParams{Workspace: wsDir, Source: spec1Path})
	impResp, err := Call(sockPath, Request{ID: "i1", Method: MethodOpenAPIImport, Params: impParams})
	if err != nil || !impResp.OK {
		t.Fatalf("openapi.import initial failed: err=%v resp=%+v", err, impResp)
	}

	spec2 := `openapi: 3.0.3
info:
  title: Sync API
  version: "2.0"
servers:
  - url: https://api.example.com
paths:
  /a:
    get:
      operationId: getA
      responses: { "200": { description: ok } }
`
	if err := os.WriteFile(spec1Path, []byte(spec2), 0o600); err != nil {
		t.Fatalf("write spec2: %v", err)
	}
	syncParams, _ := json.Marshal(OpenAPIImportParams{
		Workspace:      wsDir,
		Source:         spec1Path,
		Sync:           true,
		DryRun:         true,
		FailOnBreaking: true,
	})
	syncResp, err := Call(sockPath, Request{ID: "i2", Method: MethodOpenAPIImport, Params: syncParams})
	if err != nil || syncResp.OK || syncResp.Error == nil || syncResp.Error.Code != CodeSyncBreaking {
		t.Fatalf("expected SYNC_BREAKING on removed op, got err=%v resp=%+v", err, syncResp)
	}
	if ExitCodeForError(syncResp.Error.Code) != 4 {
		t.Fatalf("expected exit code 4 for SYNC_BREAKING")
	}
}
