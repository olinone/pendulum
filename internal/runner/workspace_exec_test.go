package runner

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/olinone/pendulum/internal/vault"
)

func TestExecuteWorkspaceRequestBlocksUnresolvedTokens(t *testing.T) {
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer ts.Close()

	snap := &vault.WorkspaceSnapshot{
		Environments: []vault.Environment{
			{
				ID:   "dev",
				Name: "dev",
				Variables: []vault.Variable{
					{Key: "baseUrl", Value: ts.URL},
					{Key: "emptyOk", Value: ""},
				},
			},
		},
		Collections: []vault.Collection{
			{
				ID:   "col-1",
				Name: "API",
				Headers: []vault.KeyValue{
					{Key: "X-Col", Value: "{{missingColHeader}}", Enabled: true},
				},
				Auth: vault.AuthConfig{Type: "bearer", BearerToken: "{{missingColAuth}}"},
			},
		},
	}

	blockedCases := []struct {
		name string
		req  vault.Request
		want []string
	}{
		{
			name: "url variable",
			req:  vault.Request{Method: "GET", URL: "{{missingUrl}}/items"},
			want: []string{"{{missingUrl}}"},
		},
		{
			name: "unknown helper",
			req:  vault.Request{Method: "GET", URL: "{{baseUrl}}/{[typoHelper]}"},
			want: []string{"{[typoHelper]}"},
		},
		{
			name: "active path param",
			req: vault.Request{
				Method:     "GET",
				URL:        "{{baseUrl}}/items/:id",
				PathParams: []vault.KeyValue{{Key: "id", Value: "{{missingId}}", Enabled: true}},
			},
			want: []string{"{{missingId}}"},
		},
		{
			name: "enabled query param",
			req: vault.Request{
				Method: "GET",
				URL:    "{{baseUrl}}/items",
				Params: []vault.KeyValue{{Key: "{{missingKey}}", Value: "{{missingVal}}", Enabled: true}},
			},
			want: []string{"{{missingKey}}", "{{missingVal}}"},
		},
		{
			name: "enabled request header",
			req: vault.Request{
				Method:  "GET",
				URL:     "{{baseUrl}}/items",
				Headers: []vault.KeyValue{{Key: "X-Test", Value: "{{missingHdr}}", Enabled: true}},
			},
			want: []string{"{{missingHdr}}"},
		},
		{
			name: "inherited collection header and auth",
			req: vault.Request{
				Method:       "GET",
				CollectionID: "col-1",
				URL:          "{{baseUrl}}/items",
			},
			want: []string{"{{missingColHeader}}", "{{missingColAuth}}"},
		},
		{
			name: "bearer auth",
			req: vault.Request{
				Method: "GET",
				URL:    "{{baseUrl}}/items",
				Auth:   vault.AuthConfig{Type: "bearer", BearerToken: "{{missingToken}}"},
			},
			want: []string{"{{missingToken}}"},
		},
		{
			name: "basic auth",
			req: vault.Request{
				Method: "GET",
				URL:    "{{baseUrl}}/items",
				Auth:   vault.AuthConfig{Type: "basic", BasicUsername: "{{missingUser}}", BasicPassword: "{{missingPass}}"},
			},
			want: []string{"{{missingUser}}", "{{missingPass}}"},
		},
		{
			name: "enabled body",
			req: vault.Request{
				Method: "POST",
				URL:    "{{baseUrl}}/items",
				Body:   vault.BodyConfig{Mode: "json", Text: `{"id":"{{missingBody}}"}`},
			},
			want: []string{"{{missingBody}}"},
		},
	}

	for _, tc := range blockedCases {
		t.Run(tc.name, func(t *testing.T) {
			before := hits.Load()
			_, err := ExecuteWorkspaceRequest(context.Background(), snap, tc.req, ExecOptions{ActiveEnv: "dev"})
			if err == nil {
				t.Fatalf("expected error for unresolved tokens %v, got nil", tc.want)
			}
			var execErr *ExecError
			if !errors.As(err, &execErr) || execErr.Code != CodeUnresolvedVar {
				t.Fatalf("expected ExecError %q, got %v", CodeUnresolvedVar, err)
			}
			for _, tok := range tc.want {
				if !strings.Contains(execErr.Message, tok) {
					t.Fatalf("expected error message %q to contain %q", execErr.Message, tok)
				}
			}
			if hits.Load() != before {
				t.Fatalf("expected HTTP server not to be hit for blocked case %q", tc.name)
			}
		})
	}

	allowedCases := []struct {
		name string
		req  vault.Request
		opts ExecOptions
	}{
		{
			name: "defined empty string and empty path placeholder",
			req: vault.Request{
				Method: "GET",
				URL:    "{{baseUrl}}{{emptyOk}}/items/:id",
			},
			opts: ExecOptions{ActiveEnv: "dev"},
		},
		{
			name: "disabled rows, auth none, body none, stale path param",
			req: vault.Request{
				Method:     "GET",
				URL:        "{{baseUrl}}/items",
				PathParams: []vault.KeyValue{{Key: "stale", Value: "{{missingStale}}", Enabled: true}},
				Params:     []vault.KeyValue{{Key: "q", Value: "{{missingDisabled}}", Enabled: false}},
				Headers:    []vault.KeyValue{{Key: "X-Off", Value: "{{missingDisabled}}", Enabled: false}},
				Auth:       vault.AuthConfig{Type: "none", BearerToken: "{{missingAuth}}"},
				Body:       vault.BodyConfig{Mode: "none", Text: `{"x":"{{missingBody}}"}`},
			},
			opts: ExecOptions{ActiveEnv: "dev"},
		},
		{
			name: "overridden collection header and opted-out collection auth",
			req: vault.Request{
				Method:        "GET",
				CollectionID:  "col-1",
				URL:           "{{baseUrl}}/items",
				Headers:       []vault.KeyValue{{Key: "x-col", Value: "local-override", Enabled: true}},
				InheritOptOut: vault.InheritOptOut{Auth: true},
			},
			opts: ExecOptions{ActiveEnv: "dev"},
		},
		{
			name: "CLI override satisfies missing variable",
			req: vault.Request{
				Method: "GET",
				URL:    "{{baseUrl}}/{{cliSeg}}",
			},
			opts: ExecOptions{
				ActiveEnv:    "dev",
				CLIOverrides: map[string]string{"cliSeg": "ok"},
			},
		},
	}

	for _, tc := range allowedCases {
		t.Run(tc.name, func(t *testing.T) {
			before := hits.Load()
			if _, err := ExecuteWorkspaceRequest(context.Background(), snap, tc.req, tc.opts); err != nil {
				t.Fatalf("expected allowed request to succeed, got: %v", err)
			}
			if hits.Load() != before+1 {
				t.Fatalf("expected HTTP server hit once for %q", tc.name)
			}
		})
	}
}

func TestExecuteWorkspaceRequestRedactsURLEncodedSecretsAndProxyAuth(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()

	snap := &vault.WorkspaceSnapshot{
		Environments: []vault.Environment{
			{
				ID:   "dev",
				Name: "dev",
				Variables: []vault.Variable{
					{Key: "baseUrl", Value: srv.URL},
				},
			},
		},
	}

	rawQuerySecret := "tok+with/slash=1"
	rawPathSecret := "path:secret@1"
	req := vault.Request{
		ID:     "req-encoded",
		Name:   "Encoded Secret",
		Method: "GET",
		URL:    "{{baseUrl}}/items/:token",
		PathParams: []vault.KeyValue{
			{Key: "token", Value: rawPathSecret, Enabled: true, Secret: true},
		},
		Params: []vault.KeyValue{
			{Key: "key", Value: rawQuerySecret, Enabled: true, Secret: true},
		},
		Headers: []vault.KeyValue{
			{Key: "Proxy-Authorization", Value: "Basic dXNlcjpwYXNz", Enabled: true},
		},
	}

	resp, err := ExecuteWorkspaceRequest(context.Background(), snap, req, ExecOptions{
		ActiveEnv:    "dev",
		RedactOutput: true,
	})
	if err != nil {
		t.Fatalf("ExecuteWorkspaceRequest: %v", err)
	}
	if resp.SentRequest == nil {
		t.Fatal("expected SentRequest to be present")
	}
	if strings.Contains(resp.SentRequest.URL, "tok%2Bwith%2Fslash%3D1") || strings.Contains(resp.SentRequest.URL, rawQuerySecret) {
		t.Fatalf("URL-encoded query secret leaked in SentRequest.URL: %q", resp.SentRequest.URL)
	}
	if strings.Contains(resp.SentRequest.URL, "path%3Asecret%401") || strings.Contains(resp.SentRequest.URL, rawPathSecret) {
		t.Fatalf("URL-encoded path secret leaked in SentRequest.URL: %q", resp.SentRequest.URL)
	}
	if got := resp.SentRequest.Headers["Proxy-Authorization"]; got != "<REDACTED>" {
		t.Fatalf("expected Proxy-Authorization to be <REDACTED>, got %q", got)
	}
}
