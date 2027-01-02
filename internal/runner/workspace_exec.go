package runner

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/olinone/pendulum"
	"github.com/olinone/pendulum/internal/history"
	"github.com/olinone/pendulum/internal/plugins"
	"github.com/olinone/pendulum/internal/resolver"
	"github.com/olinone/pendulum/internal/settings"
	"github.com/olinone/pendulum/internal/vault"
)

// ExecOptions configures a single-shot request execution against a workspace snapshot.
type ExecOptions struct {
	ActiveEnv           string
	Preset              string
	CLIOverrides        map[string]string
	TimeoutMs           int
	ResponseOnly        bool
	Source              string // "ui" | "cli"
	RedactOutput        bool
	RecordHistory       bool
	HistoryRetentionCap int
	KeyStore            *vault.KeyStore
	Proxy               settings.ProxySettings
	PluginManager       *plugins.Manager
}

// CodeUnresolvedVar is returned when a request contains unresolved template tokens.
const CodeUnresolvedVar = "UNRESOLVED_VARIABLE"

// CodePluginError is returned when an external plugin helper fails during resolution.
const CodePluginError = "PLUGIN_ERROR"

// ExecError wraps a transport/request failure with a classified IPC error code
// and secret-redacted message.
type ExecError struct {
	Code    string
	Message string
}

func (e *ExecError) Error() string {
	return e.Message
}

// ExecuteWorkspaceRequest resolves a request against globals, env, collection, preset, and CLI overrides,
// executes it once, optionally records redacted history, and applies redaction / responseOnly rules.
func ExecuteWorkspaceRequest(
	ctx context.Context,
	snap *vault.WorkspaceSnapshot,
	req vault.Request,
	opts ExecOptions,
) (*Response, error) {
	var activePreset *vault.Preset
	presetRef := opts.Preset
	if presetRef != "" && presetRef != "none" {
		for i := range snap.Presets {
			if snap.Presets[i].ID == presetRef || snap.Presets[i].Name == presetRef {
				activePreset = &snap.Presets[i]
				break
			}
		}
	}

	effectiveEnvRef := opts.ActiveEnv
	if activePreset != nil && activePreset.Env != "" {
		effectiveEnvRef = activePreset.Env
	}

	var activeEnv *vault.Environment
	if effectiveEnvRef != "" {
		for i := range snap.Environments {
			if snap.Environments[i].ID == effectiveEnvRef || snap.Environments[i].Name == effectiveEnvRef {
				activeEnv = &snap.Environments[i]
				break
			}
		}
	}

	var activeCollection *vault.Collection
	if req.CollectionID != "" {
		for i := range snap.Collections {
			if snap.Collections[i].ID == req.CollectionID {
				activeCollection = &snap.Collections[i]
				break
			}
		}
	}

	layers := resolver.Layers{
		Global: toResolverMap(snap.Globals),
	}
	if activeEnv != nil {
		layers.Env = toResolverMap(activeEnv.Variables)
	}
	if activeCollection != nil {
		layers.Collection = toResolverMap(activeCollection.Variables)
	}
	if activePreset != nil {
		layers.Preset = toResolverMap(activePreset.Variables)
	}
	if len(opts.CLIOverrides) > 0 {
		cliMap := make(map[string]resolver.Value, len(opts.CLIOverrides))
		for k, v := range opts.CLIOverrides {
			cliMap[k] = resolver.Value{Raw: v}
		}
		layers.CLI = cliMap
	}

	var secrets []string
	// Collect all secret-tagged values from active layers so even echoed secrets are scrubbed.
	for _, layer := range []map[string]resolver.Value{layers.Global, layers.Env, layers.Collection, layers.Preset} {
		for _, v := range layer {
			if v.Secret && v.Raw != "" {
				secrets = append(secrets, v.Raw)
			}
		}
	}

	var resolveOpts resolver.Options
	if opts.PluginManager != nil {
		resolveOpts.ExternalHelper = opts.PluginManager.EvalHelper
	}
	resolveField := func(input string) resolver.Result {
		return resolver.ResolveWithOptions(ctx, input, layers, resolveOpts)
	}

	var unresolved []string
	var seenUnresolved map[string]struct{}
	var pluginErrors []string
	var seenPluginErrors map[string]struct{}
	recordUnresolved := func(res resolver.Result) {
		for _, tok := range res.Unresolved {
			if seenUnresolved == nil {
				seenUnresolved = make(map[string]struct{})
			}
			if _, exists := seenUnresolved[tok]; exists {
				continue
			}
			seenUnresolved[tok] = struct{}{}
			unresolved = append(unresolved, tok)
		}
		for _, msg := range res.Errors {
			if seenPluginErrors == nil {
				seenPluginErrors = make(map[string]struct{})
			}
			if _, exists := seenPluginErrors[msg]; exists {
				continue
			}
			seenPluginErrors[msg] = struct{}{}
			pluginErrors = append(pluginErrors, msg)
		}
	}

	resolvedURL := resolveField(req.URL)
	recordUnresolved(resolvedURL)
	secrets = append(secrets, resolvedURL.Secrets...)

	finalURL := strings.TrimSpace(resolvedURL.Output)
	if len(req.PathParams) > 0 {
		referencedPathParams := make(map[string]struct{})
		for _, name := range ExtractPathParamNames(req.URL) {
			referencedPathParams[name] = struct{}{}
		}
		for _, name := range ExtractPathParamNames(resolvedURL.Output) {
			referencedPathParams[name] = struct{}{}
		}
		resolvedPathParams := make(map[string]string, len(req.PathParams))
		for _, pp := range req.PathParams {
			if !pp.Enabled || pp.Key == "" {
				continue
			}
			if _, used := referencedPathParams[pp.Key]; !used {
				continue
			}
			rv := resolveField(pp.Value)
			recordUnresolved(rv)
			secrets = append(secrets, rv.Secrets...)
			if pp.Secret && rv.Output != "" {
				secrets = append(secrets, rv.Output)
			}
			if rv.Output != "" {
				resolvedPathParams[pp.Key] = rv.Output
			}
		}
		finalURL = ApplyPathParams(finalURL, resolvedPathParams)
	}
	type resolvedParam struct {
		key string
		val string
	}
	var resolvedParams []resolvedParam
	for _, p := range req.Params {
		if !p.Enabled || strings.TrimSpace(p.Key) == "" {
			continue
		}
		rk := resolveField(p.Key)
		rv := resolveField(p.Value)
		recordUnresolved(rk)
		recordUnresolved(rv)
		secrets = append(secrets, rk.Secrets...)
		secrets = append(secrets, rv.Secrets...)
		if p.Secret && rv.Output != "" {
			secrets = append(secrets, rv.Output)
		}
		resolvedParams = append(resolvedParams, resolvedParam{key: rk.Output, val: rv.Output})
	}
	if len(resolvedParams) > 0 {
		if parsed, err := url.Parse(finalURL); err == nil {
			q := parsed.Query()
			for _, p := range resolvedParams {
				q.Add(p.key, p.val)
			}
			parsed.RawQuery = q.Encode()
			finalURL = parsed.String()
		}
	}

	headers := make(map[string]string, len(req.Headers))
	headerKeys := make(map[string]string) // lowercase -> canonical inserted key
	applyHeader := func(rk, rv resolver.Result, secret bool) {
		secrets = append(secrets, rk.Secrets...)
		secrets = append(secrets, rv.Secrets...)
		if secret && rv.Output != "" {
			secrets = append(secrets, rv.Output)
		}
		k := strings.TrimSpace(rk.Output)
		if k == "" {
			return
		}
		lk := strings.ToLower(k)
		if prevKey, exists := headerKeys[lk]; exists && prevKey != k {
			delete(headers, prevKey)
		}
		headerKeys[lk] = k
		headers[k] = rv.Output
	}

	type resolvedHeaderEntry struct {
		rk     resolver.Result
		rv     resolver.Result
		secret bool
	}
	var reqHeaders []resolvedHeaderEntry
	reqHeaderKeys := make(map[string]struct{}, len(req.Headers)*2)
	for _, h := range req.Headers {
		rawKey := strings.TrimSpace(h.Key)
		if !h.Enabled || rawKey == "" {
			continue
		}
		rk := resolveField(h.Key)
		rv := resolveField(h.Value)
		recordUnresolved(rk)
		recordUnresolved(rv)
		reqHeaderKeys[strings.ToLower(rawKey)] = struct{}{}
		if resolvedKey := strings.TrimSpace(rk.Output); resolvedKey != "" {
			reqHeaderKeys[strings.ToLower(resolvedKey)] = struct{}{}
		}
		reqHeaders = append(reqHeaders, resolvedHeaderEntry{rk: rk, rv: rv, secret: h.Secret})
	}

	if activeCollection != nil && !req.InheritOptOut.Headers {
		for _, h := range activeCollection.Headers {
			rawKey := strings.TrimSpace(h.Key)
			if !h.Enabled || rawKey == "" {
				continue
			}
			if _, overridden := reqHeaderKeys[strings.ToLower(rawKey)]; overridden {
				continue
			}
			rk := resolveField(h.Key)
			if resolvedKey := strings.TrimSpace(rk.Output); resolvedKey != "" {
				if _, overridden := reqHeaderKeys[strings.ToLower(resolvedKey)]; overridden {
					continue
				}
			}
			rv := resolveField(h.Value)
			recordUnresolved(rk)
			recordUnresolved(rv)
			applyHeader(rk, rv, h.Secret)
		}
	}
	for _, rh := range reqHeaders {
		applyHeader(rh.rk, rh.rv, rh.secret)
	}

	effectiveAuth := req.Auth
	if activeCollection != nil && !req.InheritOptOut.Auth {
		effectiveAuth = activeCollection.Auth
	}
	switch effectiveAuth.Type {
	case "bearer":
		if effectiveAuth.BearerToken != "" {
			resTok := resolveField(effectiveAuth.BearerToken)
			recordUnresolved(resTok)
			if prevKey, exists := headerKeys["authorization"]; exists && prevKey != "Authorization" {
				delete(headers, prevKey)
			}
			headerKeys["authorization"] = "Authorization"
			headers["Authorization"] = "Bearer " + resTok.Output
			secrets = append(secrets, resTok.Secrets...)
			if resTok.Output != "" {
				secrets = append(secrets, resTok.Output)
			}
		}
	case "basic":
		if effectiveAuth.BasicUsername != "" || effectiveAuth.BasicPassword != "" {
			resUser := resolveField(effectiveAuth.BasicUsername)
			resPass := resolveField(effectiveAuth.BasicPassword)
			recordUnresolved(resUser)
			recordUnresolved(resPass)
			encoded := base64.StdEncoding.EncodeToString([]byte(resUser.Output + ":" + resPass.Output))
			if prevKey, exists := headerKeys["authorization"]; exists && prevKey != "Authorization" {
				delete(headers, prevKey)
			}
			headerKeys["authorization"] = "Authorization"
			headers["Authorization"] = "Basic " + encoded
			secrets = append(secrets, resUser.Secrets...)
			secrets = append(secrets, resPass.Secrets...)
			if resPass.Output != "" {
				secrets = append(secrets, resPass.Output)
			}
			secrets = append(secrets, encoded)
		}
	}

	var body []byte
	if req.Body.Mode != "" && req.Body.Mode != "none" && req.Body.Text != "" {
		resBody := resolveField(req.Body.Text)
		recordUnresolved(resBody)
		body = []byte(resBody.Output)
		secrets = append(secrets, resBody.Secrets...)
	}

	if len(pluginErrors) > 0 {
		return nil, &ExecError{
			Code:    CodePluginError,
			Message: strings.Join(pluginErrors, "; "),
		}
	}
	if len(unresolved) > 0 {
		return nil, &ExecError{
			Code:    CodeUnresolvedVar,
			Message: fmt.Sprintf("unresolved variables: %s", strings.Join(unresolved, ", ")),
		}
	}

	// Standard REST client defaults (only applied when not explicitly set by collection or request).
	if _, ok := headerKeys["user-agent"]; !ok {
		headerKeys["user-agent"] = "User-Agent"
		headers["User-Agent"] = pendulum.UserAgent()
	}
	if _, ok := headerKeys["accept"]; !ok {
		headerKeys["accept"] = "Accept"
		headers["Accept"] = "*/*"
	}
	if req.Body.Mode == "json" && len(body) > 0 {
		if _, ok := headerKeys["content-type"]; !ok {
			headerKeys["content-type"] = "Content-Type"
			headers["Content-Type"] = "application/json"
		}
	}

	timeout := DefaultTimeout
	if activeCollection != nil && !req.InheritOptOut.Options && activeCollection.TimeoutMs > 0 {
		timeout = time.Duration(activeCollection.TimeoutMs) * time.Millisecond
	}
	if req.TimeoutMs > 0 {
		timeout = time.Duration(req.TimeoutMs) * time.Millisecond
	}
	if opts.TimeoutMs > 0 {
		timeout = time.Duration(opts.TimeoutMs) * time.Millisecond
	}

	effectiveTLS := req.TLS
	if activeCollection != nil && !req.InheritOptOut.Options {
		if !effectiveTLS.InsecureSkipVerify && activeCollection.TLS.InsecureSkipVerify {
			effectiveTLS.InsecureSkipVerify = true
		}
		if effectiveTLS.CustomCAPath == "" && activeCollection.TLS.CustomCAPath != "" {
			effectiveTLS.CustomCAPath = activeCollection.TLS.CustomCAPath
		}
	}

	if _, proxySecrets, err := BuildProxyFunc(opts.Proxy); err == nil && len(proxySecrets) > 0 {
		secrets = append(secrets, proxySecrets...)
	}
	secrets = appendURLEncodedSecrets(secrets)

	start := time.Now()
	resp, err := Execute(ctx, RequestSpec{
		Method:             req.Method,
		URL:                finalURL,
		Headers:            headers,
		Body:               body,
		Timeout:            timeout,
		InsecureSkipVerify: effectiveTLS.InsecureSkipVerify,
		CustomCAPath:       effectiveTLS.CustomCAPath,
		Secrets:            secrets,
		SkipRedactSent:     !opts.RedactOutput,
		Proxy:              opts.Proxy,
	})
	if err != nil {
		errMsg := err.Error()
		if opts.RedactOutput {
			errMsg, _ = RedactText(errMsg, secrets)
		}
		if opts.RecordHistory && snap.Manifest.WorkspaceID != "" {
			recordHistoryFailure(
				snap.Manifest.WorkspaceID,
				opts.HistoryRetentionCap,
				opts.KeyStore,
				opts.RedactOutput || opts.KeyStore == nil,
				req,
				opts.Source,
				finalURL,
				headers,
				string(body),
				time.Since(start).Milliseconds(),
				errMsg,
				secrets,
			)
		}
		return nil, &ExecError{
			Code:    classifyErrorCode(err),
			Message: errMsg,
		}
	}

	if opts.RecordHistory && snap.Manifest.WorkspaceID != "" {
		recordHistory(
			snap.Manifest.WorkspaceID,
			opts.HistoryRetentionCap,
			opts.KeyStore,
			opts.RedactOutput || opts.KeyStore == nil,
			req,
			opts.Source,
			resp,
			secrets,
		)
	}

	if opts.RedactOutput {
		RedactResponse(resp, secrets)
	}
	if opts.ResponseOnly {
		resp.SentRequest = nil
	}

	return resp, nil
}

func recordHistory(
	workspaceID string,
	retentionCap int,
	ks *vault.KeyStore,
	redact bool,
	req vault.Request,
	source string,
	resp *Response,
	secrets []string,
) {
	if retentionCap <= 0 {
		retentionCap = history.DefaultRetentionCap
	}
	store, err := history.Open(workspaceID, retentionCap, ks)
	if err != nil {
		return
	}
	hdrCopy := make(map[string]string, len(resp.Headers))
	for k, v := range resp.Headers {
		hdrCopy[k] = v
	}
	copyResp := &Response{
		Status:     resp.Status,
		StatusText: resp.StatusText,
		DurationMs: resp.DurationMs,
		SizeBytes:  resp.SizeBytes,
		Headers:    hdrCopy,
		Body:       resp.Body,
	}
	if resp.SentRequest != nil {
		sentHdrs := make(map[string]string, len(resp.SentRequest.Headers))
		for k, v := range resp.SentRequest.Headers {
			if redact {
				lk := strings.ToLower(k)
				if lk == "authorization" || lk == "proxy-authorization" || lk == "cookie" {
					sentHdrs[k] = "<REDACTED>"
					continue
				}
				rv, _ := RedactText(v, secrets)
				sentHdrs[k] = rv
			} else {
				sentHdrs[k] = v
			}
		}
		sentURL := resp.SentRequest.URL
		sentBody := resp.SentRequest.Body
		if redact {
			sentURL, _ = RedactText(sentURL, secrets)
			sentBody, _ = RedactText(sentBody, secrets)
		}
		copyResp.SentRequest = &SentRequestInfo{
			Method:  resp.SentRequest.Method,
			URL:     sentURL,
			Headers: sentHdrs,
			Body:    sentBody,
		}
	}
	if redact {
		RedactResponse(copyResp, secrets)
	}

	entryURL := req.URL
	var sentHeaders map[string]string
	var sentBody string
	if copyResp.SentRequest != nil {
		if copyResp.SentRequest.URL != "" {
			entryURL = copyResp.SentRequest.URL
		}
		sentHeaders = copyResp.SentRequest.Headers
		sentBody = copyResp.SentRequest.Body
	}
	if redact {
		entryURL, _ = RedactText(entryURL, secrets)
	}

	_ = store.Append(history.Entry{
		ID:          newHistoryID(),
		Timestamp:   time.Now().UTC(),
		RequestID:   req.ID,
		RequestName: req.Name,
		Source:      source,
		Method:      req.Method,
		URL:         entryURL,
		Status:      copyResp.Status,
		StatusText:  copyResp.StatusText,
		DurationMs:  copyResp.DurationMs,
		SizeBytes:   copyResp.SizeBytes,
		Headers:     copyResp.Headers,
		Body:        copyResp.Body,
		SentHeaders: sentHeaders,
		SentBody:    sentBody,
		Redacted:    copyResp.Redacted,
	})
}

func recordHistoryFailure(
	workspaceID string,
	retentionCap int,
	ks *vault.KeyStore,
	redact bool,
	req vault.Request,
	source string,
	finalURL string,
	headers map[string]string,
	body string,
	durationMs int64,
	errMsg string,
	secrets []string,
) {
	if retentionCap <= 0 {
		retentionCap = history.DefaultRetentionCap
	}
	store, err := history.Open(workspaceID, retentionCap, ks)
	if err != nil {
		return
	}
	entryURL := finalURL
	entryBody := body
	entryErr := errMsg
	bodyRedacted := false
	errRedacted := false
	if redact {
		entryURL, _ = RedactText(finalURL, secrets)
		entryBody, bodyRedacted = RedactText(body, secrets)
		entryErr, errRedacted = RedactText(errMsg, secrets)
	}
	entryHeaders := make(map[string]string, len(headers))
	hdrRedacted := false
	for k, v := range headers {
		if !redact {
			entryHeaders[k] = v
			continue
		}
		lk := strings.ToLower(k)
		if lk == "authorization" || lk == "proxy-authorization" || lk == "cookie" || lk == "set-cookie" {
			entryHeaders[k] = "<REDACTED>"
			hdrRedacted = true
			continue
		}
		rv, r := RedactText(v, secrets)
		entryHeaders[k] = rv
		if r {
			hdrRedacted = true
		}
	}
	_ = store.Append(history.Entry{
		ID:          newHistoryID(),
		Timestamp:   time.Now().UTC(),
		RequestID:   req.ID,
		RequestName: req.Name,
		Source:      source,
		Method:      req.Method,
		URL:         entryURL,
		Status:      0,
		StatusText:  "Error",
		DurationMs:  durationMs,
		SentHeaders: entryHeaders,
		SentBody:    entryBody,
		Error:       entryErr,
		Redacted:    bodyRedacted || hdrRedacted || errRedacted,
	})
}

// appendURLEncodedSecrets appends query-escaped and path-escaped forms of
// secrets so percent-encoded tokens in URLs and error messages are redacted.
func appendURLEncodedSecrets(secrets []string) []string {
	if len(secrets) == 0 {
		return secrets
	}
	seen := make(map[string]struct{}, len(secrets)*2)
	out := make([]string, 0, len(secrets)*2)
	add := func(s string) {
		if s == "" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	for _, s := range secrets {
		add(s)
		add(url.QueryEscape(s))
		add(url.PathEscape(s))
	}
	return out
}

func classifyErrorCode(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "TIMEOUT"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "TIMEOUT"
	}
	var certErr x509.CertificateInvalidError
	var hostErr x509.HostnameError
	var unknownAuthErr x509.UnknownAuthorityError
	if errors.As(err, &certErr) || errors.As(err, &hostErr) || errors.As(err, &unknownAuthErr) ||
		strings.Contains(strings.ToLower(err.Error()), "tls:") ||
		strings.Contains(strings.ToLower(err.Error()), "x509:") {
		return "TLS_ERROR"
	}
	return "HTTP_ERROR"
}

func toResolverMap(vars []vault.Variable) map[string]resolver.Value {
	m := make(map[string]resolver.Value, len(vars))
	for _, v := range vars {
		if v.Key == "" {
			continue
		}
		m[v.Key] = resolver.Value{Raw: v.Value, Secret: v.Secret}
	}
	return m
}

func newHistoryID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("hist-%x", b)
}
