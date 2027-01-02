package runner

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/olinone/pendulum/internal/settings"
)

func TestBuildProxyFuncCustomRoutingAndBypass(t *testing.T) {
	var proxyHits atomic.Int32
	var gotProxyAuth string
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		gotProxyAuth = r.Header.Get("Proxy-Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"via":"proxy"}`))
	}))
	defer proxySrv.Close()

	var directHits atomic.Int32
	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		directHits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"via":"direct"}`))
	}))
	defer directSrv.Close()

	// Route external host through proxy with credentials (and redact password).
	cfg := settings.ProxySettings{
		Mode:     "custom",
		URL:      proxySrv.URL,
		Username: "alice",
		Password: "proxy-secret-password",
		Bypass:   "localhost, .internal, *.corp.local, 10.0.0.0/8",
	}
	fn, secrets, err := BuildProxyFunc(cfg)
	if err != nil {
		t.Fatalf("BuildProxyFunc: %v", err)
	}
	if len(secrets) != 2 || secrets[0] != "proxy-secret-password" || secrets[1] != "YWxpY2U6cHJveHktc2VjcmV0LXBhc3N3b3Jk" {
		t.Fatalf("expected proxy password and base64 creds in secrets, got %v", secrets)
	}

	resp, err := Execute(context.Background(), RequestSpec{
		Method: "GET",
		URL:    "http://api.example.test/hello",
		Proxy:  cfg,
	})
	if err != nil {
		t.Fatalf("Execute via proxy: %v", err)
	}
	if proxyHits.Load() != 1 || !strings.Contains(resp.Body, `"proxy"`) {
		t.Fatalf("expected request routed through proxy, hits=%d body=%s", proxyHits.Load(), resp.Body)
	}
	if !strings.HasPrefix(gotProxyAuth, "Basic ") {
		t.Fatalf("expected Proxy-Authorization header, got %q", gotProxyAuth)
	}

	// Verify bypass rules against synthetic URLs.
	bypassCases := []struct {
		url    string
		bypass bool
	}{
		{"http://localhost:3000/test", true},
		{"http://api.internal/v1", true},
		{"http://internal/v1", true},
		{"http://svc.corp.local/v1", true},
		{"http://10.1.2.3:8080/v1", true},
		{"http://example.com/v1", false},
	}
	for _, tc := range bypassCases {
		req, _ := http.NewRequest(http.MethodGet, tc.url, nil)
		got, err := fn(req)
		if err != nil {
			t.Fatalf("fn(%s): %v", tc.url, err)
		}
		if tc.bypass && got != nil {
			t.Fatalf("expected %s to bypass proxy, got %v", tc.url, got)
		}
		if !tc.bypass && got == nil {
			t.Fatalf("expected %s to use proxy", tc.url)
		}
	}

	// Direct bypass via CIDR matching httptest directSrv (127.0.0.1).
	cfgBypassLocal := cfg
	cfgBypassLocal.Bypass = "127.0.0.0/8"
	respDirect, err := Execute(context.Background(), RequestSpec{
		Method: "GET",
		URL:    directSrv.URL,
		Proxy:  cfgBypassLocal,
	})
	if err != nil {
		t.Fatalf("Execute direct bypass: %v", err)
	}
	if directHits.Load() != 1 || proxyHits.Load() != 1 || !strings.Contains(respDirect.Body, `"direct"`) {
		t.Fatalf("expected direct bypass, direct=%d proxy=%d body=%s", directHits.Load(), proxyHits.Load(), respDirect.Body)
	}
}

func TestBuildProxyFuncModesAndValidation(t *testing.T) {
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:9999")
	t.Setenv("NO_PROXY", "")

	// Direct mode returns nil func (ignores HTTP_PROXY).
	if fn, _, err := BuildProxyFunc(settings.ProxySettings{Mode: "none"}); err != nil || fn != nil {
		t.Fatalf("expected nil proxy func for mode=none, got nilFn=%v err=%v", fn == nil, err)
	}

	// System mode delegates to http.ProxyFromEnvironment.
	sysFn, _, err := BuildProxyFunc(settings.ProxySettings{Mode: "system"})
	if err != nil || sysFn == nil {
		t.Fatalf("expected system proxy func, got nilFn=%v err=%v", sysFn == nil, err)
	}
	if reflect.ValueOf(sysFn).Pointer() != reflect.ValueOf(http.ProxyFromEnvironment).Pointer() {
		t.Fatal("expected system mode to delegate to http.ProxyFromEnvironment")
	}

	// Embedded URL password and base64-encoded user:pass are extracted for redaction.
	_, secrets, err := BuildProxyFunc(settings.ProxySettings{
		Mode: "custom",
		URL:  "socks5://bob:embedded-secret@127.0.0.1:1080",
	})
	if err != nil || len(secrets) != 2 || secrets[0] != "embedded-secret" || secrets[1] != "Ym9iOmVtYmVkZGVkLXNlY3JldA==" {
		t.Fatalf("expected embedded proxy password and base64 creds redacted, got secrets=%v err=%v", secrets, err)
	}

	// Validation errors.
	for _, bad := range []settings.ProxySettings{
		{Mode: "custom", URL: ""},
		{Mode: "custom", URL: "ftp://127.0.0.1:21"},
		{Mode: "custom", URL: "http://"},
	} {
		if _, _, err := BuildProxyFunc(bad); err == nil {
			t.Fatalf("expected validation error for %+v", bad)
		}
	}
}
