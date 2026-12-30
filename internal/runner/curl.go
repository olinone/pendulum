package runner

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/olinone/pendulum/internal/vault"
)

var ErrInvalidCurl = errors.New("invalid cURL command")

// ParseCurl parses a pasted curl command into a vault.Request (URL, method,
// query params, headers, Bearer auth, JSON/raw body, timeout, and TLS skip).
func ParseCurl(input string) (vault.Request, error) {
	tokens, err := splitShellArgs(input)
	if err != nil {
		return vault.Request{}, fmt.Errorf("%w: %v", ErrInvalidCurl, err)
	}
	if len(tokens) == 0 {
		return vault.Request{}, fmt.Errorf("%w: empty input", ErrInvalidCurl)
	}

	idx := 0
	if strings.EqualFold(tokens[0], "curl") {
		idx = 1
	}

	var (
		method         string
		forceGet       bool
		rawURL         string
		headers        []vault.KeyValue
		auth           = vault.AuthConfig{Type: "none"}
		dataParts      []string
		isJSONFlag     bool
		hasJSONHeader  bool
		insecure       bool
		timeoutMs      int
	)

	nextArg := func() (string, error) {
		if idx+1 >= len(tokens) {
			return "", fmt.Errorf("%w: missing value for %s", ErrInvalidCurl, tokens[idx])
		}
		idx++
		return tokens[idx], nil
	}

	addHeader := func(raw string) {
		k, v, ok := strings.Cut(raw, ":")
		if !ok {
			return
		}
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if key == "" {
			return
		}
		if strings.EqualFold(key, "authorization") && strings.HasPrefix(strings.ToLower(val), "bearer ") {
			auth = vault.AuthConfig{
				Type:        "bearer",
				BearerToken: strings.TrimSpace(val[len("bearer "):]),
			}
			return
		}
		if strings.EqualFold(key, "authorization") && strings.HasPrefix(strings.ToLower(val), "basic ") {
			enc := strings.TrimSpace(val[len("basic "):])
			if decoded, err := base64.StdEncoding.DecodeString(enc); err == nil {
				u, p, _ := strings.Cut(string(decoded), ":")
				auth = vault.AuthConfig{
					Type:          "basic",
					BasicUsername: u,
					BasicPassword: p,
				}
				return
			}
		}
		if strings.EqualFold(key, "content-type") && strings.Contains(strings.ToLower(val), "json") {
			hasJSONHeader = true
		}
		headers = append(headers, vault.KeyValue{
			Key:     key,
			Value:   val,
			Enabled: true,
		})
	}

	for ; idx < len(tokens); idx++ {
		tok := tokens[idx]
		switch {
		case tok == "-X" || tok == "--request":
			val, err := nextArg()
			if err != nil {
				return vault.Request{}, err
			}
			method = strings.ToUpper(strings.TrimSpace(val))
		case strings.HasPrefix(tok, "-X") && len(tok) > 2:
			method = strings.ToUpper(strings.TrimSpace(tok[2:]))
		case strings.HasPrefix(tok, "--request="):
			method = strings.ToUpper(strings.TrimSpace(strings.TrimPrefix(tok, "--request=")))

		case tok == "-G" || tok == "--get":
			forceGet = true

		case tok == "-H" || tok == "--header":
			val, err := nextArg()
			if err != nil {
				return vault.Request{}, err
			}
			addHeader(val)
		case strings.HasPrefix(tok, "--header="):
			addHeader(strings.TrimPrefix(tok, "--header="))

		case tok == "-A" || tok == "--user-agent":
			val, err := nextArg()
			if err != nil {
				return vault.Request{}, err
			}
			headers = append(headers, vault.KeyValue{Key: "User-Agent", Value: val, Enabled: true})

		case tok == "-b" || tok == "--cookie":
			val, err := nextArg()
			if err != nil {
				return vault.Request{}, err
			}
			headers = append(headers, vault.KeyValue{Key: "Cookie", Value: val, Enabled: true})

		case tok == "-d" || tok == "--data" || tok == "--data-raw" || tok == "--data-binary" || tok == "--data-urlencode":
			val, err := nextArg()
			if err != nil {
				return vault.Request{}, err
			}
			dataParts = append(dataParts, val)
		case strings.HasPrefix(tok, "--data="):
			dataParts = append(dataParts, strings.TrimPrefix(tok, "--data="))
		case strings.HasPrefix(tok, "--data-raw="):
			dataParts = append(dataParts, strings.TrimPrefix(tok, "--data-raw="))
		case strings.HasPrefix(tok, "--data-binary="):
			dataParts = append(dataParts, strings.TrimPrefix(tok, "--data-binary="))

		case tok == "--json":
			val, err := nextArg()
			if err != nil {
				return vault.Request{}, err
			}
			isJSONFlag = true
			dataParts = append(dataParts, val)
		case strings.HasPrefix(tok, "--json="):
			isJSONFlag = true
			dataParts = append(dataParts, strings.TrimPrefix(tok, "--json="))

		case tok == "-k" || tok == "--insecure":
			insecure = true

		case tok == "-m" || tok == "--max-time":
			val, err := nextArg()
			if err != nil {
				return vault.Request{}, err
			}
			if sec, err := strconv.ParseFloat(val, 64); err == nil && sec > 0 {
				timeoutMs = int(sec * 1000)
			}

		case tok == "--url":
			val, err := nextArg()
			if err != nil {
				return vault.Request{}, err
			}
			rawURL = val
		case strings.HasPrefix(tok, "--url="):
			rawURL = strings.TrimPrefix(tok, "--url=")

		case tok == "-u" || tok == "--user":
			val, err := nextArg()
			if err != nil {
				return vault.Request{}, err
			}
			u, p, _ := strings.Cut(val, ":")
			auth = vault.AuthConfig{
				Type:          "basic",
				BasicUsername: u,
				BasicPassword: p,
			}
		case strings.HasPrefix(tok, "--user="):
			val := strings.TrimPrefix(tok, "--user=")
			u, p, _ := strings.Cut(val, ":")
			auth = vault.AuthConfig{
				Type:          "basic",
				BasicUsername: u,
				BasicPassword: p,
			}
		case strings.HasPrefix(tok, "-u") && len(tok) > 2:
			val := tok[2:]
			u, p, _ := strings.Cut(val, ":")
			auth = vault.AuthConfig{
				Type:          "basic",
				BasicUsername: u,
				BasicPassword: p,
			}

		case tok == "-o" || tok == "--output" || tok == "-e" || tok == "--referer" || tok == "--connect-timeout":
			// Consume value for unsupported flags so it is not mistaken for the URL.
			_, _ = nextArg()

		case strings.HasPrefix(tok, "-"):
			// Ignore other boolean flags (-s, -S, -L, -i, -v, --compressed, etc.).
			continue

		default:
			if rawURL == "" {
				rawURL = tok
			}
		}
	}

	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return vault.Request{}, fmt.Errorf("%w: no URL found", ErrInvalidCurl)
	}

	if method == "" {
		if len(dataParts) > 0 && !forceGet {
			method = "POST"
		} else {
			method = "GET"
		}
	}

	// Extract query params from URL while keeping base URL clean.
	var params []vault.KeyValue
	cleanURL := rawURL
	if base, rawQuery, hasQ := strings.Cut(rawURL, "?"); hasQ {
		cleanURL = base
		for _, pair := range strings.Split(rawQuery, "&") {
			if pair == "" {
				continue
			}
			k, v, _ := strings.Cut(pair, "=")
			dk, err1 := url.QueryUnescape(k)
			if err1 != nil {
				dk = k
			}
			dv, err2 := url.QueryUnescape(v)
			if err2 != nil {
				dv = v
			}
			params = append(params, vault.KeyValue{
				Key:     dk,
				Value:   dv,
				Enabled: true,
			})
		}
	}

	bodyCfg := vault.BodyConfig{Mode: "none"}
	if len(dataParts) > 0 {
		joined := strings.Join(dataParts, "&")
		if len(dataParts) == 1 {
			joined = dataParts[0]
		}
		mode := "raw"
		trimmed := strings.TrimSpace(joined)
		if isJSONFlag || hasJSONHeader || (len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid([]byte(trimmed))) {
			mode = "json"
		}
		bodyCfg = vault.BodyConfig{
			Mode: mode,
			Text: joined,
		}
	}

	name := defaultNameFromURL(method, cleanURL)

	return vault.Request{
		Name:      name,
		Method:    method,
		URL:       cleanURL,
		Params:    params,
		Headers:   headers,
		Auth:      auth,
		Body:      bodyCfg,
		TimeoutMs: timeoutMs,
		TLS: vault.TLSConfig{
			InsecureSkipVerify: insecure,
		},
	}, nil
}

func defaultNameFromURL(method, rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil {
		p := strings.TrimSpace(u.Path)
		if p != "" && p != "/" {
			return fmt.Sprintf("%s %s", method, p)
		}
		if u.Host != "" {
			return fmt.Sprintf("%s %s", method, u.Host)
		}
	}
	return fmt.Sprintf("%s %s", method, rawURL)
}

// splitShellArgs splits a shell command line into tokens, supporting single quotes,
// double quotes, backslash escapes, and backslash-newline line continuations.
func splitShellArgs(input string) ([]string, error) {
	// Collapse backslash-newline continuations first.
	cleaned := strings.ReplaceAll(input, "\\\r\n", " ")
	cleaned = strings.ReplaceAll(cleaned, "\\\n", " ")

	var (
		args      []string
		cur       strings.Builder
		inToken   bool
		inSingle  bool
		inDouble  bool
		escaped   bool
	)

	for i := 0; i < len(cleaned); i++ {
		ch := cleaned[i]
		if escaped {
			cur.WriteByte(ch)
			inToken = true
			escaped = false
			continue
		}
		if inSingle {
			if ch == '\'' {
				inSingle = false
			} else {
				cur.WriteByte(ch)
			}
			inToken = true
			continue
		}
		if inDouble {
			if ch == '\\' && i+1 < len(cleaned) {
				next := cleaned[i+1]
				if next == '"' || next == '\\' || next == '$' || next == '`' {
					escaped = true
					continue
				}
			}
			if ch == '"' {
				inDouble = false
			} else {
				cur.WriteByte(ch)
			}
			inToken = true
			continue
		}

		switch ch {
		case '\\':
			escaped = true
			inToken = true
		case '\'':
			inSingle = true
			inToken = true
		case '"':
			inDouble = true
			inToken = true
		case ' ', '\t', '\n', '\r':
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteByte(ch)
			inToken = true
		}
	}

	if inSingle || inDouble {
		return nil, errors.New("unterminated quote")
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
}
