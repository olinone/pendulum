package openapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/olinone/pendulum/internal/vault"
)

const sampleOAS3V1 = `openapi: 3.0.3
info:
  title: Billing API
  version: "1.0.0"
servers:
  - url: https://api.example.com/v1
paths:
  /invoices/{id}:
    get:
      operationId: getInvoice
      summary: Get Invoice
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
            example: inv_123
        - name: expand
          in: query
          schema:
            type: string
      responses:
        "200":
          description: ok
  /invoices:
    post:
      operationId: createInvoice
      summary: Create Invoice
      requestBody:
        required: true
        content:
          application/json:
            schema:
              type: object
              properties:
                customerId:
                  type: string
                  example: cust_1
                amount:
                  type: integer
                  example: 4200
      responses:
        "201":
          description: created
`

const sampleOAS3V2 = `openapi: 3.0.3
info:
  title: Billing API
  version: "2.0.0"
servers:
  - url: https://api.example.com/v1
paths:
  /invoices/{id}:
    get:
      operationId: getInvoice
      summary: Get Invoice
      parameters:
        - name: id
          in: path
          required: true
          schema:
            type: string
        - name: includeTax
          in: query
          schema:
            type: boolean
      responses:
        "200":
          description: ok
  /refunds:
    post:
      operationId: createRefund
      summary: Create Refund
      responses:
        "201":
          description: ok
`

const sampleSwagger2 = `{
  "swagger": "2.0",
  "info": { "title": "Legacy API", "version": "1.0" },
  "host": "legacy.example.com",
  "basePath": "/api",
  "schemes": ["https"],
  "paths": {
    "/items/{itemId}": {
      "get": {
        "operationId": "getItem",
        "parameters": [
          { "name": "itemId", "in": "path", "required": true, "type": "string" }
        ],
        "responses": { "200": { "description": "ok" } }
      }
    }
  }
}`

func TestParseV3AndV2AndNonDestructiveSync(t *testing.T) {
	p1, err := ParseSpec([]byte(sampleOAS3V1))
	if err != nil {
		t.Fatalf("ParseSpec v3: %v", err)
	}
	if p1.Title != "Billing API" || p1.BaseURL != "https://api.example.com/v1" || len(p1.Operations) != 2 {
		t.Fatalf("unexpected v3 spec: %+v", p1)
	}

	p2, err := ParseSpec([]byte(sampleSwagger2))
	if err != nil {
		t.Fatalf("ParseSpec v2: %v", err)
	}
	if p2.BaseURL != "https://legacy.example.com/api" || len(p2.Operations) != 1 {
		t.Fatalf("unexpected v2 spec: %+v", p2)
	}

	dir := t.TempDir()
	ks := vault.NewKeyStore(5 * time.Minute)
	defer ks.Lock()
	snap, err := vault.InitWorkspace(dir, "WS", "pw", ks)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	loaded1 := &LoadedSpec{Kind: "file", Location: "/spec/billing.yaml", SpecHash: "h1", LastFetchedAt: "2026-01-01T00:00:00Z"}
	res1, err := PlanSync(snap, loaded1, p1, "", false)
	if err != nil {
		t.Fatalf("PlanSync initial: %v", err)
	}
	if len(res1.Diff.Added) != 2 || res1.Diff.HasBreaking() {
		t.Fatalf("unexpected initial diff: %+v", res1.Diff)
	}
	if err := ApplyImportResult(dir, res1, ks); err != nil {
		t.Fatalf("ApplyImportResult: %v", err)
	}

	// Add local overrides on getInvoice (bearer auth, custom header, {{var}} on expand param).
	snap, err = vault.LoadWorkspace(dir, ks)
	if err != nil {
		t.Fatalf("LoadWorkspace: %v", err)
	}
	for i := range snap.Requests {
		if snap.Requests[i].OperationID == "getInvoice" {
			snap.Requests[i].Auth = vault.AuthConfig{Type: "bearer", BearerToken: "{{apiToken}}"}
			snap.Requests[i].Headers = append(snap.Requests[i].Headers, vault.KeyValue{Key: "X-Custom", Value: "keep-me", Enabled: true})
			for j := range snap.Requests[i].Params {
				if snap.Requests[i].Params[j].Key == "expand" {
					snap.Requests[i].Params[j].Value = "{{expandVal}}"
					snap.Requests[i].Params[j].Enabled = true
				}
			}
			if err := vault.SaveRequest(dir, snap.Requests[i], ks); err != nil {
				t.Fatalf("SaveRequest override: %v", err)
			}
		}
	}

	snap, _ = vault.LoadWorkspace(dir, ks)
	parsedV2, err := ParseSpec([]byte(sampleOAS3V2))
	if err != nil {
		t.Fatalf("ParseSpec v2 update: %v", err)
	}
	loaded2 := &LoadedSpec{Kind: "file", Location: "/spec/billing.yaml", SpecHash: "h2", LastFetchedAt: "2026-01-02T00:00:00Z"}
	res2, err := PlanSync(snap, loaded2, parsedV2, "", true)
	if err != nil {
		t.Fatalf("PlanSync sync: %v", err)
	}
	if len(res2.Diff.Added) != 1 || res2.Diff.Added[0].OperationID != "createRefund" {
		t.Fatalf("expected 1 added op createRefund, got: %+v", res2.Diff.Added)
	}
	if !res2.Diff.HasBreaking() || len(res2.Diff.LossyOrOrphaned) < 2 {
		t.Fatalf("expected breaking/orphaned items, got: %+v", res2.Diff.LossyOrOrphaned)
	}

	var getInv, createInv *vault.Request
	for i := range res2.Requests {
		switch res2.Requests[i].OperationID {
		case "getInvoice":
			getInv = &res2.Requests[i]
		case "createInvoice":
			createInv = &res2.Requests[i]
		}
	}
	if createInv == nil || !createInv.Orphaned {
		t.Fatalf("expected createInvoice preserved and flagged Orphaned, got: %+v", createInv)
	}
	if getInv == nil || getInv.Auth.BearerToken != "{{apiToken}}" {
		t.Fatalf("expected local auth preserved on getInvoice, got: %+v", getInv)
	}
	foundCustom := false
	for _, h := range getInv.Headers {
		if h.Key == "X-Custom" && h.Value == "keep-me" {
			foundCustom = true
		}
	}
	if !foundCustom {
		t.Fatalf("expected custom header preserved on getInvoice, got: %+v", getInv.Headers)
	}
}

func TestLoadSourceETagNotModified(t *testing.T) {
	var seenAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenAuth = r.Header.Get("Authorization")
		if r.Header.Get("If-None-Match") == `"etag-1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"etag-1"`)
		_, _ = w.Write([]byte(sampleSwagger2))
	}))
	defer ts.Close()

	first, err := LoadSource(context.Background(), ts.URL, FetchOptions{
		Headers: map[string]string{"Authorization": "Bearer spec-tok"},
	})
	if err != nil {
		t.Fatalf("LoadSource first: %v", err)
	}
	if seenAuth != "Bearer spec-tok" {
		t.Fatalf("expected auth header forwarded, got %q", seenAuth)
	}
	if first.NotModified || first.ETag != `"etag-1"` {
		t.Fatalf("unexpected first load: %+v", first)
	}

	second, err := LoadSource(context.Background(), ts.URL, FetchOptions{ETag: first.ETag})
	if err != nil {
		t.Fatalf("LoadSource second: %v", err)
	}
	if !second.NotModified {
		t.Fatalf("expected NotModified=true on matching ETag")
	}
}

func TestLoadRaw(t *testing.T) {
	if _, err := LoadRaw([]byte("   \n\t  ")); err == nil {
		t.Fatalf("expected error for empty pasted spec")
	}
	loaded, err := LoadRaw([]byte(sampleSwagger2))
	if err != nil {
		t.Fatalf("LoadRaw: %v", err)
	}
	if loaded.Kind != "inline" || loaded.Location != "" || loaded.SpecHash == "" || len(loaded.Raw) == 0 {
		t.Fatalf("unexpected LoadRaw result: %+v", loaded)
	}
	parsed, err := ParseSpec(loaded.Raw)
	if err != nil {
		t.Fatalf("ParseSpec after LoadRaw: %v", err)
	}
	if parsed.Title != "Legacy API" {
		t.Fatalf("expected Legacy API, got %q", parsed.Title)
	}
}

func TestMergeKVListRedactsSecretParamReason(t *testing.T) {
	existing := []vault.KeyValue{
		{Key: "api_key", Value: "super-secret-value", Enabled: true, Secret: true},
		{Key: "templated", Value: "{{apiKey}}", Enabled: true, Secret: true},
	}
	_, _, lossy := mergeKVList("query param", existing, nil, nil, nil)
	if len(lossy) != 2 {
		t.Fatalf("expected 2 lossy notes, got %v", lossy)
	}
	if strings.Contains(lossy[0], "super-secret-value") || !strings.Contains(lossy[0], "<REDACTED>") {
		t.Fatalf("expected secret value to be redacted in lossy reason, got %q", lossy[0])
	}
	if !strings.Contains(lossy[1], "{{apiKey}}") {
		t.Fatalf("expected templated secret reference to be preserved, got %q", lossy[1])
	}
}
