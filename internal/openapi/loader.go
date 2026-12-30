package openapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/olinone/pendulum"
)

const DefaultFetchTimeout = 30 * time.Second

// FetchOptions configures loading an OpenAPI spec from a remote URL or local file.
type FetchOptions struct {
	Headers      map[string]string
	Timeout      time.Duration
	ETag         string
	LastModified string
	DisableProxy bool
	ProxyFunc    func(*http.Request) (*url.URL, error)
}

// LoadedSpec holds raw spec bytes and caching/provenance metadata.
type LoadedSpec struct {
	Kind          string
	Location      string
	Raw           []byte
	SpecHash      string
	LastFetchedAt string
	ETag          string
	LastModified  string
	NotModified   bool
}

// LoadRaw wraps an inline (pasted) OpenAPI specification as a LoadedSpec.
func LoadRaw(raw []byte) (*LoadedSpec, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("pasted openapi spec is empty")
	}
	now := time.Now().UTC().Format(time.RFC3339)
	sum := sha256.Sum256(raw)
	return &LoadedSpec{
		Kind:          "inline",
		Location:      "",
		Raw:           raw,
		SpecHash:      hex.EncodeToString(sum[:]),
		LastFetchedAt: now,
	}, nil
}

// LoadSource loads an OpenAPI specification from an HTTP(S) URL or a local file path.
func LoadSource(ctx context.Context, location string, opts FetchOptions) (*LoadedSpec, error) {
	loc := strings.TrimSpace(location)
	if loc == "" {
		return nil, fmt.Errorf("openapi source path or URL is required")
	}
	now := time.Now().UTC().Format(time.RFC3339)

	if strings.HasPrefix(loc, "http://") || strings.HasPrefix(loc, "https://") {
		timeout := opts.Timeout
		if timeout <= 0 {
			timeout = DefaultFetchTimeout
		}
		client := &http.Client{Timeout: timeout}
		if opts.DisableProxy {
			client.Transport = &http.Transport{Proxy: nil}
		} else if opts.ProxyFunc != nil {
			client.Transport = &http.Transport{Proxy: opts.ProxyFunc}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)
		if err != nil {
			return nil, fmt.Errorf("build openapi fetch request: %w", err)
		}
		req.Header.Set("User-Agent", pendulum.UserAgent())
		req.Header.Set("Accept", "application/json, application/yaml, text/yaml, */*")
		for k, v := range opts.Headers {
			if strings.TrimSpace(k) != "" {
				req.Header.Set(k, v)
			}
		}
		if opts.ETag != "" {
			req.Header.Set("If-None-Match", opts.ETag)
		}
		if opts.LastModified != "" {
			req.Header.Set("If-Modified-Since", opts.LastModified)
		}

		resp, err := client.Do(req)
		if err != nil {
			return nil, fmt.Errorf("fetch openapi spec: %w", err)
		}
		defer resp.Body.Close()

		if resp.StatusCode == http.StatusNotModified {
			return &LoadedSpec{
				Kind:          "url",
				Location:      loc,
				LastFetchedAt: now,
				ETag:          opts.ETag,
				LastModified:  opts.LastModified,
				NotModified:   true,
			}, nil
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("fetch openapi spec returned HTTP %d", resp.StatusCode)
		}
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("read openapi spec response: %w", err)
		}
		sum := sha256.Sum256(raw)
		return &LoadedSpec{
			Kind:          "url",
			Location:      loc,
			Raw:           raw,
			SpecHash:      hex.EncodeToString(sum[:]),
			LastFetchedAt: now,
			ETag:          resp.Header.Get("ETag"),
			LastModified:  resp.Header.Get("Last-Modified"),
		}, nil
	}

	raw, err := os.ReadFile(loc)
	if err != nil {
		return nil, fmt.Errorf("read openapi file: %w", err)
	}
	sum := sha256.Sum256(raw)
	return &LoadedSpec{
		Kind:          "file",
		Location:      loc,
		Raw:           raw,
		SpecHash:      hex.EncodeToString(sum[:]),
		LastFetchedAt: now,
	}, nil
}
