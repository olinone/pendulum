package runner

import (
	"net/url"
	"regexp"
	"strings"
)

var (
	// Matches scheme://authority (e.g. https://example.com:8080) so ports are never treated as path params.
	urlAuthorityRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://[^/]*`)
	// Alternation skips {{var}} and {[helper]} tokens while capturing single-brace {param} or /:param.
	pathTokenRe = regexp.MustCompile(`\{\{[^}]*\}\}|\{\[[^\]]*\]\}|/(:[a-zA-Z_][a-zA-Z0-9_-]*)|\{([a-zA-Z_][a-zA-Z0-9_-]*)\}`)
)

// ExtractPathParamNames returns unique :paramName and single-brace {paramName}
// placeholders found in the path portion of rawURL, in order of appearance.
// Query strings, scheme/authority ports, {{var}}, and {[helper]} tokens are ignored.
func ExtractPathParamNames(rawURL string) []string {
	if rawURL == "" {
		return nil
	}
	base, _, _ := strings.Cut(rawURL, "?")
	path := base
	if loc := urlAuthorityRe.FindStringIndex(base); loc != nil {
		path = base[loc[1]:]
	}

	seen := make(map[string]struct{})
	var out []string
	for _, match := range pathTokenRe.FindAllString(path, -1) {
		if strings.HasPrefix(match, "{{") || strings.HasPrefix(match, "{[") {
			continue
		}
		var name string
		if strings.HasPrefix(match, "/:") {
			name = match[2:]
		} else if strings.HasPrefix(match, "{") && strings.HasSuffix(match, "}") {
			name = match[1 : len(match)-1]
		}
		if name == "" {
			continue
		}
		if _, exists := seen[name]; exists {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

// ApplyPathParams replaces :paramName and single-brace {paramName} placeholders
// in the path portion of rawURL with URL-path-escaped values from values.
// Query strings, scheme/authority ports, {{var}}, and {[helper]} tokens are left untouched.
func ApplyPathParams(rawURL string, values map[string]string) string {
	if len(values) == 0 || rawURL == "" {
		return rawURL
	}

	// Preserve query string untouched.
	base, query, hasQuery := strings.Cut(rawURL, "?")

	// Separate scheme://authority from path so ports like :8080 are ignored.
	authority := ""
	path := base
	if loc := urlAuthorityRe.FindStringIndex(base); loc != nil {
		authority = base[:loc[1]]
		path = base[loc[1]:]
	}

	replaced := pathTokenRe.ReplaceAllStringFunc(path, func(match string) string {
		// Skip {{var}} and {[helper]} tokens.
		if strings.HasPrefix(match, "{{") || strings.HasPrefix(match, "{[") {
			return match
		}
		if strings.HasPrefix(match, "/:") {
			name := match[2:]
			if val, ok := values[name]; ok && val != "" {
				return "/" + url.PathEscape(val)
			}
			return match
		}
		if strings.HasPrefix(match, "{") && strings.HasSuffix(match, "}") {
			name := match[1 : len(match)-1]
			if val, ok := values[name]; ok && val != "" {
				return url.PathEscape(val)
			}
			return match
		}
		return match
	})

	if hasQuery {
		return authority + replaced + "?" + query
	}
	return authority + replaced
}
