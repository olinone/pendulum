package runner

import (
	"testing"
)

func TestParseCurlMultilineAndAuth(t *testing.T) {
	cmd := `curl -X POST 'https://api.example.com/v1/invoices?limit=10&status=open' \
  -H 'Content-Type: application/json' \
  -H 'X-Request-Source: cli-test' \
  -H 'Authorization: Bearer tok_secret_123' \
  -k -m 12.5 \
  --data-raw '{"customer":"cust_1","amount":4200}'`

	req, err := ParseCurl(cmd)
	if err != nil {
		t.Fatalf("ParseCurl: %v", err)
	}
	if req.Method != "POST" {
		t.Fatalf("expected POST, got %q", req.Method)
	}
	if req.URL != "https://api.example.com/v1/invoices" {
		t.Fatalf("unexpected URL: %q", req.URL)
	}
	if len(req.Params) != 2 || req.Params[0].Key != "limit" || req.Params[0].Value != "10" {
		t.Fatalf("unexpected params: %+v", req.Params)
	}
	if req.Auth.Type != "bearer" || req.Auth.BearerToken != "tok_secret_123" {
		t.Fatalf("unexpected auth: %+v", req.Auth)
	}
	if len(req.Headers) != 2 {
		t.Fatalf("expected 2 non-bearer headers, got %+v", req.Headers)
	}
	if req.Body.Mode != "json" || req.Body.Text != `{"customer":"cust_1","amount":4200}` {
		t.Fatalf("unexpected body: %+v", req.Body)
	}
	if !req.TLS.InsecureSkipVerify {
		t.Fatalf("expected InsecureSkipVerify=true")
	}
	if req.TimeoutMs != 12500 {
		t.Fatalf("expected TimeoutMs=12500, got %d", req.TimeoutMs)
	}
}

func TestParseCurlImpliedPostAndRawBody(t *testing.T) {
	req, err := ParseCurl(`curl https://httpbin.org/post -d "a=1&b=2"`)
	if err != nil {
		t.Fatalf("ParseCurl: %v", err)
	}
	if req.Method != "POST" || req.Body.Mode != "raw" || req.Body.Text != "a=1&b=2" {
		t.Fatalf("unexpected parsed request: %+v", req)
	}
}

func TestParseCurlErrors(t *testing.T) {
	if _, err := ParseCurl(""); err == nil {
		t.Fatal("expected error for empty input")
	}
	if _, err := ParseCurl("curl -H 'X-Test: 1'"); err == nil {
		t.Fatal("expected error when URL missing")
	}
	if _, err := ParseCurl("curl 'https://unterminated"); err == nil {
		t.Fatal("expected error for unterminated quote")
	}
}

func TestParseCurlBasicAuth(t *testing.T) {
	r1, err := ParseCurl(`curl -u alice:s3cr3t https://api.example.com/me`)
	if err != nil {
		t.Fatalf("ParseCurl -u: %v", err)
	}
	if r1.Auth.Type != "basic" || r1.Auth.BasicUsername != "alice" || r1.Auth.BasicPassword != "s3cr3t" {
		t.Fatalf("unexpected basic auth from -u: %+v", r1.Auth)
	}

	r2, err := ParseCurl(`curl --user=bob:p@ss:word https://api.example.com/me`)
	if err != nil {
		t.Fatalf("ParseCurl --user=: %v", err)
	}
	if r2.Auth.Type != "basic" || r2.Auth.BasicUsername != "bob" || r2.Auth.BasicPassword != "p@ss:word" {
		t.Fatalf("unexpected basic auth from --user=: %+v", r2.Auth)
	}

	r3, err := ParseCurl(`curl -H 'Authorization: Basic YWxpY2U6c2VjcmV0' https://api.example.com/me`)
	if err != nil {
		t.Fatalf("ParseCurl Authorization Basic: %v", err)
	}
	if r3.Auth.Type != "basic" || r3.Auth.BasicUsername != "alice" || r3.Auth.BasicPassword != "secret" {
		t.Fatalf("unexpected basic auth from header: %+v", r3.Auth)
	}
}
