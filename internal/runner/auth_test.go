package runner

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/olinone/pendulum/internal/vault"
)

func TestExecuteWorkspaceRequestAuthTypes(t *testing.T) {
	var lastAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lastAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"auth":  lastAuth,
			"plain": "ok",
		})
	}))
	defer srv.Close()

	snap := &vault.WorkspaceSnapshot{
		Manifest: vault.Manifest{WorkspaceID: "ws-auth", Name: "Auth"},
		Collections: []vault.Collection{
			{
				ID:   "col-basic",
				Name: "Basic",
				Auth: vault.AuthConfig{
					Type:          "basic",
					BasicUsername: "alice",
					BasicPassword: "secret-password",
				},
			},
		},
	}

	// Inherited Basic Auth sets header and redacts password + base64 credential.
	resBasic, err := ExecuteWorkspaceRequest(context.Background(), snap, vault.Request{
		ID:           "r-basic",
		CollectionID: "col-basic",
		Method:       "GET",
		URL:          srv.URL + "/test",
		Auth:         vault.AuthConfig{Type: "none"},
	}, ExecOptions{RedactOutput: true})
	if err != nil {
		t.Fatalf("basic ExecuteWorkspaceRequest: %v", err)
	}
	wantEncoded := base64.StdEncoding.EncodeToString([]byte("alice:secret-password"))
	if lastAuth != "Basic "+wantEncoded {
		t.Fatalf("expected Authorization Basic %q, got %q", wantEncoded, lastAuth)
	}
	if strings.Contains(resBasic.Body, wantEncoded) || strings.Contains(resBasic.Body, "secret-password") {
		t.Fatalf("expected basic credentials redacted from response body, got %s", resBasic.Body)
	}

	// While inheriting (InheritOptOut.Auth=false), collection auth wins even if req.Auth is set.
	if _, err := ExecuteWorkspaceRequest(context.Background(), snap, vault.Request{
		ID:           "r-inherit-wins",
		CollectionID: "col-basic",
		Method:       "GET",
		URL:          srv.URL + "/test",
		Auth:         vault.AuthConfig{Type: "bearer", BearerToken: "ignored-token"},
	}, ExecOptions{RedactOutput: true}); err != nil {
		t.Fatalf("inherit-wins ExecuteWorkspaceRequest: %v", err)
	}
	if lastAuth != "Basic "+wantEncoded {
		t.Fatalf("expected collection Basic auth while inheriting, got %q", lastAuth)
	}

	// When opted out (InheritOptOut.Auth=true), request auth overrides collection auth.
	if _, err := ExecuteWorkspaceRequest(context.Background(), snap, vault.Request{
		ID:            "r-opt-out",
		CollectionID:  "col-basic",
		Method:        "GET",
		URL:           srv.URL + "/test",
		Auth:          vault.AuthConfig{Type: "bearer", BearerToken: "override-token"},
		InheritOptOut: vault.InheritOptOut{Auth: true},
	}, ExecOptions{RedactOutput: true}); err != nil {
		t.Fatalf("opt-out ExecuteWorkspaceRequest: %v", err)
	}
	if lastAuth != "Bearer override-token" {
		t.Fatalf("expected request Bearer auth when opted out, got %q", lastAuth)
	}
}
