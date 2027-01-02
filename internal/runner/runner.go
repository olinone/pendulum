package runner

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/olinone/pendulum/internal/settings"
)

const DefaultTimeout = 90 * time.Second

// RequestSpec is a fully resolved single-shot HTTP request ready for execution.
type RequestSpec struct {
	Method             string
	URL                string
	Headers            map[string]string
	Body               []byte
	Timeout            time.Duration
	InsecureSkipVerify bool
	CustomCAPath       string
	Secrets            []string
	SkipRedactSent     bool
	Proxy              settings.ProxySettings
}

// SentRequestInfo captures the resolved HTTP request that was actually sent
// (with sensitive headers and secret-tagged values redacted).
type SentRequestInfo struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body,omitempty"`
}

// Response captures the result of a single-shot HTTP execution.
type Response struct {
	Status      int               `json:"status"`
	StatusText  string            `json:"statusText"`
	DurationMs  int64             `json:"durationMs"`
	SizeBytes   int               `json:"sizeBytes"`
	Headers     map[string]string `json:"headers"`
	Body        string            `json:"body"`
	Redacted    bool              `json:"redacted"`
	SentRequest *SentRequestInfo  `json:"sentRequest,omitempty"`
}

// Execute performs a single-shot HTTP request (no retries) with optional TLS overrides.
func Execute(ctx context.Context, spec RequestSpec) (*Response, error) {
	timeout := spec.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}

	tlsCfg := &tls.Config{
		MinVersion:         tls.VersionTLS12,
		InsecureSkipVerify: spec.InsecureSkipVerify,
	}

	if spec.CustomCAPath != "" {
		pemBytes, err := os.ReadFile(spec.CustomCAPath)
		if err != nil {
			return nil, fmt.Errorf("read custom CA: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pemBytes) {
			return nil, fmt.Errorf("parse custom CA PEM: %s", spec.CustomCAPath)
		}
		tlsCfg.RootCAs = pool
	}

	proxyFunc, proxySecrets, err := BuildProxyFunc(spec.Proxy)
	if err != nil {
		return nil, err
	}
	secrets := spec.Secrets
	if len(proxySecrets) > 0 {
		secrets = append(append([]string(nil), spec.Secrets...), proxySecrets...)
	}

	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: tlsCfg,
			Proxy:           proxyFunc,
		},
	}

	var bodyReader io.Reader
	if len(spec.Body) > 0 {
		bodyReader = bytes.NewReader(spec.Body)
	}

	var (
		wireMu      sync.Mutex
		wireHeaders = make(map[string][]string)
	)
	trace := &httptrace.ClientTrace{
		WroteHeaderField: func(key string, value []string) {
			if strings.HasPrefix(key, ":") {
				return
			}
			wireMu.Lock()
			cp := make([]string, len(value))
			copy(cp, value)
			wireHeaders[key] = cp
			wireMu.Unlock()
		},
	}

	req, err := http.NewRequestWithContext(
		httptrace.WithClientTrace(ctx, trace),
		spec.Method,
		strings.TrimSpace(spec.URL),
		bodyReader,
	)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	for k, v := range spec.Headers {
		req.Header.Set(k, v)
	}

	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response body: %w", err)
	}
	duration := time.Since(start)

	headers := make(map[string]string, len(resp.Header))
	for k, vals := range resp.Header {
		headers[strings.ToLower(k)] = strings.Join(vals, ", ")
	}

	// Merge actual wire headers captured via httptrace (Host, Accept-Encoding,
	// Content-Length, User-Agent, etc.) with req.Header so nothing is sent invisibly.
	wireMu.Lock()
	mergedSent := make(map[string][]string, len(wireHeaders)+len(req.Header)+1)
	for k, vals := range req.Header {
		mergedSent[k] = vals
	}
	for k, vals := range wireHeaders {
		mergedSent[k] = vals
	}
	wireMu.Unlock()

	if _, hasHost := mergedSent["Host"]; !hasHost && req.URL.Host != "" {
		mergedSent["Host"] = []string{req.URL.Host}
	}

	sentHeaders := make(map[string]string, len(mergedSent))
	for k, vals := range mergedSent {
		joined := strings.Join(vals, ", ")
		if spec.SkipRedactSent {
			sentHeaders[k] = joined
			continue
		}
		lk := strings.ToLower(k)
		if lk == "authorization" || lk == "proxy-authorization" || lk == "cookie" {
			sentHeaders[k] = "<REDACTED>"
			continue
		}
		redactedVal, _ := RedactText(joined, secrets)
		sentHeaders[k] = redactedVal
	}
	reqURLOut := req.URL.String()
	reqBodyOut := string(spec.Body)
	if !spec.SkipRedactSent {
		reqURLOut, _ = RedactText(reqURLOut, secrets)
		reqBodyOut, _ = RedactText(reqBodyOut, secrets)
	}

	return &Response{
		Status:     resp.StatusCode,
		StatusText: resp.Status,
		DurationMs: duration.Milliseconds(),
		SizeBytes:  len(respBytes),
		Headers:    headers,
		Body:       string(respBytes),
		SentRequest: &SentRequestInfo{
			Method:  req.Method,
			URL:     reqURLOut,
			Headers: sentHeaders,
			Body:    reqBodyOut,
		},
	}, nil
}

// RedactResponse scrubs secret values and sensitive headers (Authorization, Cookie, Set-Cookie)
// from a response before returning over IPC or writing to history.
func RedactResponse(resp *Response, secrets []string) {
	if resp == nil {
		return
	}
	for k, v := range resp.Headers {
		lk := strings.ToLower(k)
		if lk == "authorization" || lk == "cookie" || lk == "set-cookie" {
			resp.Headers[k] = "<REDACTED>"
			resp.Redacted = true
			continue
		}
		redactedVal, changed := RedactText(v, secrets)
		if changed {
			resp.Headers[k] = redactedVal
			resp.Redacted = true
		}
	}
	redactedBody, changed := RedactText(resp.Body, secrets)
	if changed {
		resp.Body = redactedBody
		resp.Redacted = true
	}
}

// RedactText replaces any occurrence of known secret strings with <REDACTED>.
func RedactText(text string, secrets []string) (string, bool) {
	changed := false
	out := text
	for _, s := range secrets {
		if s == "" {
			continue
		}
		if strings.Contains(out, s) {
			out = strings.ReplaceAll(out, s, "<REDACTED>")
			changed = true
		}
	}
	return out, changed
}
