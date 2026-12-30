package openapi

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/olinone/pendulum/internal/vault"
	"github.com/pb33f/go-yaml"
	"github.com/pb33f/libopenapi/datamodel/high/base"
	v2high "github.com/pb33f/libopenapi/datamodel/high/v2"
	v3high "github.com/pb33f/libopenapi/datamodel/high/v3"
	"github.com/pb33f/libopenapi/orderedmap"
)

// SpecOperation is a normalized HTTP operation extracted from Swagger 2.0 or OpenAPI 3.x.
type SpecOperation struct {
	OperationID string
	Method      string
	Path        string
	Name        string
	PathParams  []vault.KeyValue
	QueryParams []vault.KeyValue
	Headers     []vault.KeyValue
	Body        vault.BodyConfig
}

// ParsedSpec summarizes a parsed Swagger 2.0 or OpenAPI 3.0/3.1/3.2 specification.
type ParsedSpec struct {
	Title       string
	SpecVersion string
	BaseURL     string
	Operations  []SpecOperation
}

// ParseSpec parses raw JSON/YAML bytes into a normalized ParsedSpec.
func ParseSpec(raw []byte) (*ParsedSpec, error) {
	doc, err := ParseDocument(raw)
	if err != nil {
		return nil, err
	}
	version := doc.GetVersion()
	if strings.HasPrefix(version, "2.") {
		return parseV2Doc(raw)
	}
	return parseV3Doc(raw)
}

func findJSONMediaType(content *orderedmap.Map[string, *v3high.MediaType]) (*v3high.MediaType, bool) {
	if content == nil {
		return nil, false
	}
	if mt, ok := content.Get("application/json"); ok {
		return mt, true
	}
	for pair := content.First(); pair != nil; pair = pair.Next() {
		if strings.Contains(strings.ToLower(pair.Key()), "json") {
			return pair.Value(), true
		}
	}
	return nil, false
}
func parseV3Doc(raw []byte) (*ParsedSpec, error) {
	doc, err := ParseDocument(raw)
	if err != nil {
		return nil, err
	}
	version := doc.GetVersion()
	m, err := doc.BuildV3Model()
	if err != nil {
		return nil, fmt.Errorf("build openapi v3 model: %w", err)
	}

	out := &ParsedSpec{
		SpecVersion: version,
	}
	if m.Model.Info != nil {
		out.Title = strings.TrimSpace(m.Model.Info.Title)
	}
	if len(m.Model.Servers) > 0 && m.Model.Servers[0] != nil {
		out.BaseURL = strings.TrimRight(strings.TrimSpace(m.Model.Servers[0].URL), "/")
	}
	if m.Model.Paths == nil || m.Model.Paths.PathItems == nil {
		return out, nil
	}

	for pair := m.Model.Paths.PathItems.First(); pair != nil; pair = pair.Next() {
		path := pair.Key()
		item := pair.Value()
		if item == nil {
			continue
		}
		ops := item.GetOperations()
		if ops == nil {
			continue
		}
		for opPair := ops.First(); opPair != nil; opPair = opPair.Next() {
			method := strings.ToUpper(opPair.Key())
			if !isSupportedMethod(method) {
				continue
			}
			op := opPair.Value()
			if op == nil {
				continue
			}
			specOp := SpecOperation{
				OperationID: strings.TrimSpace(op.OperationId),
				Method:      method,
				Path:        path,
				Name:        operationDisplayName(op.Summary, op.OperationId, method, path),
				Body:        vault.BodyConfig{Mode: "none"},
			}
			mergedParams := mergeV3Params(item.Parameters, op.Parameters)
			for _, p := range mergedParams {
				if p == nil || p.Name == "" {
					continue
				}
				val := extractV3ParamValue(p)
				req := p.Required != nil && *p.Required
				kv := vault.KeyValue{Key: p.Name, Value: val, Enabled: req}
				switch strings.ToLower(p.In) {
				case "path":
					kv.Enabled = true
					specOp.PathParams = append(specOp.PathParams, kv)
				case "query":
					specOp.QueryParams = append(specOp.QueryParams, kv)
				case "header":
					specOp.Headers = append(specOp.Headers, kv)
				}
			}

			if op.RequestBody != nil && op.RequestBody.Content != nil {
				if mt, ok := findJSONMediaType(op.RequestBody.Content); ok && mt != nil {
					if bodyText := buildV3MediaBody(mt); bodyText != "" {
						specOp.Body = vault.BodyConfig{Mode: "json", Text: bodyText}
					}
				}
			}
			out.Operations = append(out.Operations, specOp)
		}
	}
	return out, nil
}

func parseV2Doc(raw []byte) (*ParsedSpec, error) {
	doc, err := ParseDocument(raw)
	if err != nil {
		return nil, err
	}
	version := doc.GetVersion()
	m, err := doc.BuildV2Model()
	if err != nil {
		return nil, fmt.Errorf("build swagger v2 model: %w", err)
	}

	out := &ParsedSpec{
		SpecVersion: version,
	}
	if m.Model.Info != nil {
		out.Title = strings.TrimSpace(m.Model.Info.Title)
	}
	if m.Model.Host != "" {
		scheme := "https"
		if len(m.Model.Schemes) > 0 && m.Model.Schemes[0] != "" {
			scheme = m.Model.Schemes[0]
		}
		basePath := strings.TrimRight(m.Model.BasePath, "/")
		out.BaseURL = fmt.Sprintf("%s://%s%s", scheme, m.Model.Host, basePath)
	}
	if m.Model.Paths == nil || m.Model.Paths.PathItems == nil {
		return out, nil
	}

	for pair := m.Model.Paths.PathItems.First(); pair != nil; pair = pair.Next() {
		path := pair.Key()
		item := pair.Value()
		if item == nil {
			continue
		}
		ops := item.GetOperations()
		if ops == nil {
			continue
		}
		for opPair := ops.First(); opPair != nil; opPair = opPair.Next() {
			method := strings.ToUpper(opPair.Key())
			if !isSupportedMethod(method) {
				continue
			}
			op := opPair.Value()
			if op == nil {
				continue
			}
			specOp := SpecOperation{
				OperationID: strings.TrimSpace(op.OperationId),
				Method:      method,
				Path:        path,
				Name:        operationDisplayName(op.Summary, op.OperationId, method, path),
				Body:        vault.BodyConfig{Mode: "none"},
			}
			mergedParams := mergeV2Params(item.Parameters, op.Parameters)
			for _, p := range mergedParams {
				if p == nil || p.Name == "" {
					continue
				}
				val := nodeToString(p.Default)
				req := p.Required != nil && *p.Required
				kv := vault.KeyValue{Key: p.Name, Value: val, Enabled: req}
				switch strings.ToLower(p.In) {
				case "path":
					kv.Enabled = true
					specOp.PathParams = append(specOp.PathParams, kv)
				case "query":
					specOp.QueryParams = append(specOp.QueryParams, kv)
				case "header":
					specOp.Headers = append(specOp.Headers, kv)
				case "body":
					if p.Schema != nil {
						if sample := buildSchemaSample(p.Schema, 0); sample != nil {
							if b, err := json.MarshalIndent(sample, "", "  "); err == nil {
								specOp.Body = vault.BodyConfig{Mode: "json", Text: string(b)}
							}
						}
					}
				}
			}
			out.Operations = append(out.Operations, specOp)
		}
	}
	return out, nil
}

func isSupportedMethod(method string) bool {
	switch method {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS":
		return true
	default:
		return false
	}
}

func operationDisplayName(summary, opID, method, path string) string {
	if s := strings.TrimSpace(summary); s != "" {
		return s
	}
	if id := strings.TrimSpace(opID); id != "" {
		return id
	}
	return fmt.Sprintf("%s %s", method, path)
}

func mergeV3Params(pathParams, opParams []*v3high.Parameter) []*v3high.Parameter {
	seen := make(map[string]int)
	var out []*v3high.Parameter
	add := func(list []*v3high.Parameter) {
		for _, p := range list {
			if p == nil || p.Name == "" {
				continue
			}
			key := strings.ToLower(p.In) + ":" + p.Name
			if idx, exists := seen[key]; exists {
				out[idx] = p
			} else {
				seen[key] = len(out)
				out = append(out, p)
			}
		}
	}
	add(pathParams)
	add(opParams)
	return out
}

func mergeV2Params(pathParams, opParams []*v2high.Parameter) []*v2high.Parameter {
	seen := make(map[string]int)
	var out []*v2high.Parameter
	add := func(list []*v2high.Parameter) {
		for _, p := range list {
			if p == nil || p.Name == "" {
				continue
			}
			key := strings.ToLower(p.In) + ":" + p.Name
			if idx, exists := seen[key]; exists {
				out[idx] = p
			} else {
				seen[key] = len(out)
				out = append(out, p)
			}
		}
	}
	add(pathParams)
	add(opParams)
	return out
}

func extractV3ParamValue(p *v3high.Parameter) string {
	if s := nodeToString(p.Example); s != "" {
		return s
	}
	if p.Schema != nil {
		if sch := p.Schema.Schema(); sch != nil {
			if s := nodeToString(sch.Example); s != "" {
				return s
			}
			if s := nodeToString(sch.Default); s != "" {
				return s
			}
		}
	}
	return ""
}

func nodeToString(n *yaml.Node) string {
	if n == nil {
		return ""
	}
	var v any
	if err := n.Decode(&v); err != nil || v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}

func nodeToAny(n *yaml.Node) (any, bool) {
	if n == nil {
		return nil, false
	}
	var v any
	if err := n.Decode(&v); err != nil {
		return nil, false
	}
	return v, true
}

func buildV3MediaBody(mt *v3high.MediaType) string {
	if mt.Example != nil {
		if v, ok := nodeToAny(mt.Example); ok && v != nil {
			if b, err := json.MarshalIndent(v, "", "  "); err == nil {
				return string(b)
			}
		}
	}
	if mt.Schema != nil {
		if sample := buildSchemaSample(mt.Schema, 0); sample != nil {
			if b, err := json.MarshalIndent(sample, "", "  "); err == nil {
				return string(b)
			}
		}
	}
	return ""
}

func buildSchemaSample(proxy *base.SchemaProxy, depth int) any {
	if proxy == nil || depth > 4 {
		return nil
	}
	s := proxy.Schema()
	if s == nil {
		return nil
	}
	if s.Example != nil {
		if v, ok := nodeToAny(s.Example); ok && v != nil {
			return v
		}
	}
	if s.Default != nil {
		if v, ok := nodeToAny(s.Default); ok && v != nil {
			return v
		}
	}
	if len(s.Enum) > 0 {
		if v, ok := nodeToAny(s.Enum[0]); ok && v != nil {
			return v
		}
	}

	schemaType := ""
	if len(s.Type) > 0 {
		schemaType = s.Type[0]
	}
	if schemaType == "" && s.Properties != nil && s.Properties.Len() > 0 {
		schemaType = "object"
	}

	switch schemaType {
	case "object":
		obj := make(map[string]any)
		if s.Properties != nil {
			for pair := s.Properties.First(); pair != nil; pair = pair.Next() {
				obj[pair.Key()] = buildSchemaSample(pair.Value(), depth+1)
			}
		}
		return obj
	case "array":
		if s.Items != nil && s.Items.IsA() {
			if item := buildSchemaSample(s.Items.A, depth+1); item != nil {
				return []any{item}
			}
		}
		return []any{}
	case "integer":
		return 0
	case "number":
		return 0.0
	case "boolean":
		return false
	case "string":
		if s.Format == "date-time" {
			return "2026-01-01T00:00:00Z"
		}
		return ""
	default:
		if s.Properties != nil {
			obj := make(map[string]any)
			for pair := s.Properties.First(); pair != nil; pair = pair.Next() {
				obj[pair.Key()] = buildSchemaSample(pair.Value(), depth+1)
			}
			return obj
		}
		return nil
	}
}
