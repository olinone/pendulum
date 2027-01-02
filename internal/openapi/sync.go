package openapi

import (
	"crypto/rand"
	"fmt"
	"strings"

	"github.com/olinone/pendulum/internal/vault"
)

// ImportResult holds the computed collection, requests, and ShapeDiff for preview or apply.
type ImportResult struct {
	CollectionID   string           `json:"collectionId"`
	CollectionName string           `json:"collectionName"`
	SpecVersion    string           `json:"specVersion"`
	NotModified    bool             `json:"notModified,omitempty"`
	Applied        bool             `json:"applied"`
	Diff           ShapeDiff        `json:"diff"`
	Collection     vault.Collection `json:"collection"`
	Requests       []vault.Request  `json:"requests"`
}

// PlanSync computes a non-destructive import or sync plan for a parsed OpenAPI spec.
// When targetCollectionID is non-empty, it syncs into that collection (by ID or name).
// When targetCollectionID is empty and syncExisting is true, it matches a collection
// whose Source.Location equals loaded.Location.
func PlanSync(
	snap *vault.WorkspaceSnapshot,
	loaded *LoadedSpec,
	parsed *ParsedSpec,
	targetCollectionID string,
	syncExisting bool,
) (*ImportResult, error) {
	var existingCol *vault.Collection
	if targetCollectionID != "" {
		for i := range snap.Collections {
			if snap.Collections[i].ID == targetCollectionID ||
				strings.EqualFold(snap.Collections[i].Name, targetCollectionID) {
				existingCol = &snap.Collections[i]
				break
			}
		}
		if existingCol == nil {
			return nil, fmt.Errorf("collection %q not found", targetCollectionID)
		}
	} else if syncExisting {
		for i := range snap.Collections {
			if snap.Collections[i].Source != nil &&
				snap.Collections[i].Source.Location == loaded.Location {
				existingCol = &snap.Collections[i]
				break
			}
		}
	}

	var col vault.Collection
	var existingReqs []vault.Request
	if existingCol != nil {
		col = *existingCol
		col.Variables = append([]vault.Variable(nil), existingCol.Variables...)
		col.Headers = append([]vault.KeyValue(nil), existingCol.Headers...)
		for _, r := range snap.Requests {
			if r.CollectionID == col.ID {
				existingReqs = append(existingReqs, r)
			}
		}
	} else {
		name := parsed.Title
		if name == "" {
			name = "Imported API"
		}
		col = vault.Collection{
			ID:   newID("col"),
			Name: name,
		}
	}

	// Seed baseUrl collection variable if not already present (never overwrite user overrides).
	if parsed.BaseURL != "" {
		hasBase := false
		for _, v := range col.Variables {
			if v.Key == "baseUrl" {
				hasBase = true
				break
			}
		}
		if !hasBase {
			col.Variables = append(col.Variables, vault.Variable{
				Key:   "baseUrl",
				Value: parsed.BaseURL,
			})
		}
	}

	col.Source = &vault.OpenAPISource{
		Kind:          loaded.Kind,
		Location:      loaded.Location,
		LastFetchedAt: loaded.LastFetchedAt,
		SpecHash:      loaded.SpecHash,
		SpecVersion:   parsed.SpecVersion,
		ETag:          loaded.ETag,
		LastModified:  loaded.LastModified,
	}

	// Index existing requests by OperationID and by METHOD + normalized path.
	byOpID := make(map[string]int, len(existingReqs))
	bySig := make(map[string]int, len(existingReqs))
	for i, r := range existingReqs {
		if r.OperationID != "" {
			byOpID[r.OperationID] = i
		}
		bySig[r.Method+" "+normalizePath(r.URL)] = i
	}
	matched := make(map[int]bool, len(existingReqs))

	diff := ShapeDiff{
		SpecVersion:     parsed.SpecVersion,
		Added:           []DiffItem{},
		Updated:         []DiffItem{},
		LossyOrOrphaned: []DiffItem{},
	}

	var outReqs []vault.Request
	for _, op := range parsed.Operations {
		targetURL := op.Path
		if parsed.BaseURL != "" {
			if strings.HasPrefix(op.Path, "/") {
				targetURL = "{{baseUrl}}" + op.Path
			} else {
				targetURL = "{{baseUrl}}/" + op.Path
			}
		}

		idx := -1
		if op.OperationID != "" {
			if found, ok := byOpID[op.OperationID]; ok && !matched[found] {
				idx = found
			}
		}
		if idx < 0 {
			if found, ok := bySig[op.Method+" "+normalizePath(op.Path)]; ok && !matched[found] {
				idx = found
			}
		}

		if idx < 0 {
			newReq := vault.Request{
				ID:           newID("req"),
				CollectionID: col.ID,
				OperationID:  op.OperationID,
				Name:         op.Name,
				Method:       op.Method,
				URL:          targetURL,
				PathParams:   op.PathParams,
				Params:       op.QueryParams,
				Headers:      op.Headers,
				Auth:         vault.AuthConfig{Type: "none"},
				Body:         op.Body,
			}
			outReqs = append(outReqs, newReq)
			diff.Added = append(diff.Added, DiffItem{
				OperationID: op.OperationID,
				Method:      op.Method,
				Path:        op.Path,
				Kind:        ChangeAdded,
				Reason:      "New operation in OpenAPI spec",
			})
			continue
		}

		matched[idx] = true
		existing := existingReqs[idx]
		merged, updatedReasons, lossyReasons := mergeRequest(existing, op, targetURL)
		outReqs = append(outReqs, merged)

		for _, reason := range lossyReasons {
			diff.LossyOrOrphaned = append(diff.LossyOrOrphaned, DiffItem{
				OperationID: op.OperationID,
				Method:      op.Method,
				Path:        op.Path,
				Kind:        ChangeLossyOrOrphaned,
				Reason:      reason,
			})
		}
		for _, reason := range updatedReasons {
			diff.Updated = append(diff.Updated, DiffItem{
				OperationID: op.OperationID,
				Method:      op.Method,
				Path:        op.Path,
				Kind:        ChangeUpdated,
				Reason:      reason,
			})
		}
	}

	// Any unmatched existing request is flagged Orphaned (never silently deleted).
	for i, existing := range existingReqs {
		if matched[i] {
			continue
		}
		existing.Orphaned = true
		outReqs = append(outReqs, existing)
		diff.LossyOrOrphaned = append(diff.LossyOrOrphaned, DiffItem{
			OperationID: existing.OperationID,
			Method:      existing.Method,
			Path:        normalizePath(existing.URL),
			Kind:        ChangeLossyOrOrphaned,
			Reason:      "Operation removed from OpenAPI spec (marked orphaned)",
		})
	}

	return &ImportResult{
		CollectionID:   col.ID,
		CollectionName: col.Name,
		SpecVersion:    parsed.SpecVersion,
		Diff:           diff,
		Collection:     col,
		Requests:       outReqs,
	}, nil
}

// ApplyImportResult persists the collection and all merged/added/orphaned requests to disk.
func ApplyImportResult(wsDir string, res *ImportResult, ks *vault.KeyStore) error {
	if res == nil || res.NotModified {
		return nil
	}
	if err := vault.SaveCollection(wsDir, res.Collection, ks); err != nil {
		return err
	}
	for _, r := range res.Requests {
		if err := vault.SaveRequest(wsDir, r, ks); err != nil {
			return err
		}
	}
	return nil
}

func mergeRequest(
	existing vault.Request,
	op SpecOperation,
	targetURL string,
) (vault.Request, []string, []string) {
	merged := existing
	merged.Orphaned = false
	if op.OperationID != "" {
		merged.OperationID = op.OperationID
	}

	var updated, lossy []string

	// Check method/path changes.
	oldNorm := normalizePath(existing.URL)
	newNorm := normalizePath(op.Path)
	if existing.Method != op.Method {
		if hasLocalOverrides(existing) {
			lossy = append(lossy, fmt.Sprintf("Method changed %s → %s on request with local overrides", existing.Method, op.Method))
		} else {
			updated = append(updated, fmt.Sprintf("Method changed %s → %s", existing.Method, op.Method))
		}
		merged.Method = op.Method
	}
	if oldNorm != newNorm {
		if hasLocalOverrides(existing) {
			lossy = append(lossy, fmt.Sprintf("Path changed %s → %s on request with local overrides", oldNorm, newNorm))
		} else {
			updated = append(updated, fmt.Sprintf("Path changed %s → %s", oldNorm, newNorm))
		}
		merged.URL = targetURL
	}

	// Merge PathParams, QueryParams, Headers non-destructively.
	merged.PathParams, updated, lossy = mergeKVList("path param", existing.PathParams, op.PathParams, updated, lossy)
	merged.Params, updated, lossy = mergeKVList("query param", existing.Params, op.QueryParams, updated, lossy)
	merged.Headers, updated, lossy = mergeKVList("header", existing.Headers, op.Headers, updated, lossy)

	// Merge Body non-destructively.
	if op.Body.Mode != "" && op.Body.Mode != "none" {
		if existing.Body.Mode == "" || existing.Body.Mode == "none" || strings.TrimSpace(existing.Body.Text) == "" {
			merged.Body = op.Body
			updated = append(updated, "Added request body skeleton from spec")
		}
	} else if existing.Body.Mode != "" && existing.Body.Mode != "none" && strings.TrimSpace(existing.Body.Text) != "" {
		lossy = append(lossy, "Spec no longer defines a request body (local body preserved)")
	}

	return merged, updated, lossy
}

func mergeKVList(
	kind string,
	existing []vault.KeyValue,
	fromSpec []vault.KeyValue,
	updated []string,
	lossy []string,
) ([]vault.KeyValue, []string, []string) {
	specByKey := make(map[string]vault.KeyValue, len(fromSpec))
	for _, s := range fromSpec {
		specByKey[s.Key] = s
	}
	existingByKey := make(map[string]vault.KeyValue, len(existing))
	for _, e := range existing {
		existingByKey[e.Key] = e
	}

	var out []vault.KeyValue
	seen := make(map[string]bool)
	for _, s := range fromSpec {
		if e, ok := existingByKey[s.Key]; ok {
			out = append(out, e) // Preserve local value, enabled state, and {{var}} bindings.
		} else {
			out = append(out, s)
			updated = append(updated, fmt.Sprintf("Added %s %q", kind, s.Key))
		}
		seen[s.Key] = true
	}
	for _, e := range existing {
		if seen[e.Key] {
			continue
		}
		// Keep local custom headers / overridden params so nothing is silently lost.
		if kind == "header" {
			out = append(out, e)
			continue
		}
		if strings.TrimSpace(e.Value) != "" {
			displayVal := e.Value
			if e.Secret && !strings.Contains(e.Value, "{{") {
				displayVal = "<REDACTED>"
			}
			lossy = append(lossy, fmt.Sprintf("Removed %s %q that had local value %q (preserved)", kind, e.Key, displayVal))
		}
		out = append(out, e)
	}
	return out, updated, lossy
}

func hasLocalOverrides(r vault.Request) bool {
	if r.Auth.Type != "" && r.Auth.Type != "none" {
		return true
	}
	for _, p := range r.Params {
		if strings.Contains(p.Value, "{{") {
			return true
		}
	}
	for _, pp := range r.PathParams {
		if strings.Contains(pp.Value, "{{") {
			return true
		}
	}
	return false
}

func normalizePath(raw string) string {
	s := strings.TrimSpace(raw)
	if q, _, ok := strings.Cut(s, "?"); ok {
		s = q
	}
	if strings.HasPrefix(s, "{{baseUrl}}") {
		s = strings.TrimPrefix(s, "{{baseUrl}}")
	} else if i := strings.Index(s, "://"); i >= 0 {
		rest := s[i+3:]
		if slash := strings.Index(rest, "/"); slash >= 0 {
			s = rest[slash:]
		} else {
			s = "/"
		}
	}
	if s == "" {
		return "/"
	}
	if !strings.HasPrefix(s, "/") {
		return "/" + s
	}
	return s
}

func newID(prefix string) string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%x", prefix, b)
}
