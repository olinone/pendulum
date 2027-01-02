package runner

import (
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/olinone/pendulum/internal/settings"
)

type bypassRule struct {
	raw     string
	all     bool
	cidr    *net.IPNet
	ip      net.IP
	host    string
	port    string
	isSufix bool
}

// BuildProxyFunc resolves a settings.ProxySettings configuration into an
// http.Transport Proxy function plus any proxy passwords that must be redacted
// from logs, errors, and history.
func BuildProxyFunc(cfg settings.ProxySettings) (func(*http.Request) (*url.URL, error), []string, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Mode)) {
	case "none":
		return nil, nil, nil
	case "", "system":
		return http.ProxyFromEnvironment, nil, nil
	case "custom":
		rawURL := strings.TrimSpace(cfg.URL)
		if rawURL == "" {
			return nil, nil, fmt.Errorf("custom proxy URL is required")
		}
		parsed, err := url.Parse(rawURL)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid proxy URL: %w", err)
		}
		scheme := strings.ToLower(parsed.Scheme)
		switch scheme {
		case "http", "https", "socks5", "socks5h":
		default:
			return nil, nil, fmt.Errorf("unsupported proxy scheme %q (use http, https, socks5, or socks5h)", parsed.Scheme)
		}
		if parsed.Host == "" {
			return nil, nil, fmt.Errorf("proxy URL must include a host")
		}

		var secrets []string
		if parsed.User != nil {
			if pw, ok := parsed.User.Password(); ok && pw != "" {
				secrets = append(secrets, pw)
			}
		}
		if cfg.Username != "" || cfg.Password != "" {
			parsed.User = url.UserPassword(cfg.Username, cfg.Password)
			if cfg.Password != "" {
				secrets = append(secrets, cfg.Password)
			}
		}
		if parsed.User != nil {
			if pw, ok := parsed.User.Password(); ok && pw != "" {
				rawCreds := parsed.User.Username() + ":" + pw
				secrets = append(secrets, base64.StdEncoding.EncodeToString([]byte(rawCreds)))
			}
		}

		proxyCopy := *parsed
		rules := parseBypassRules(cfg.Bypass)
		fn := func(req *http.Request) (*url.URL, error) {
			if req != nil && req.URL != nil && shouldBypassProxy(req.URL, rules) {
				return nil, nil
			}
			u := proxyCopy
			return &u, nil
		}
		return fn, secrets, nil
	default:
		return http.ProxyFromEnvironment, nil, nil
	}
}

func parseBypassRules(raw string) []bypassRule {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	rules := make([]bypassRule, 0, len(parts))
	for _, part := range parts {
		entry := strings.TrimSpace(part)
		if entry == "" {
			continue
		}
		if entry == "*" {
			rules = append(rules, bypassRule{raw: entry, all: true})
			continue
		}
		if _, network, err := net.ParseCIDR(entry); err == nil {
			rules = append(rules, bypassRule{raw: entry, cidr: network})
			continue
		}
		host := entry
		port := ""
		if h, p, err := net.SplitHostPort(entry); err == nil {
			host = h
			port = p
		}
		host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
		lower := strings.ToLower(host)
		if ip := net.ParseIP(lower); ip != nil && port == "" {
			rules = append(rules, bypassRule{raw: entry, ip: ip})
			continue
		}
		if strings.HasPrefix(lower, "*.") {
			rules = append(rules, bypassRule{raw: entry, host: lower[1:], port: port, isSufix: true})
			continue
		}
		if strings.HasPrefix(lower, ".") {
			rules = append(rules, bypassRule{raw: entry, host: lower, port: port, isSufix: true})
			continue
		}
		rules = append(rules, bypassRule{raw: entry, host: lower, port: port})
	}
	return rules
}

func shouldBypassProxy(reqURL *url.URL, rules []bypassRule) bool {
	if len(rules) == 0 || reqURL == nil {
		return false
	}
	reqHost := strings.ToLower(reqURL.Hostname())
	reqPort := reqURL.Port()
	if reqPort == "" {
		if strings.EqualFold(reqURL.Scheme, "https") {
			reqPort = "443"
		} else if strings.EqualFold(reqURL.Scheme, "http") {
			reqPort = "80"
		}
	}
	reqIP := net.ParseIP(reqHost)

	for _, rule := range rules {
		if rule.all {
			return true
		}
		if rule.cidr != nil && reqIP != nil && rule.cidr.Contains(reqIP) {
			return true
		}
		if rule.ip != nil && reqIP != nil && rule.ip.Equal(reqIP) {
			return true
		}
		if rule.port != "" && rule.port != reqPort {
			continue
		}
		if rule.isSufix {
			bare := strings.TrimPrefix(rule.host, ".")
			if reqHost == bare || strings.HasSuffix(reqHost, rule.host) {
				return true
			}
			continue
		}
		if rule.host != "" && reqHost == rule.host {
			return true
		}
	}
	return false
}
