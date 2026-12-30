package openapi

import (
	"fmt"

	"github.com/pb33f/libopenapi"
)

// ChangeKind classifies an operation delta in a pre-sync OpenAPI shape diff.
type ChangeKind string

const (
	ChangeAdded           ChangeKind = "added"
	ChangeUpdated         ChangeKind = "updated"
	ChangeLossyOrOrphaned ChangeKind = "lossy_or_orphaned"
)

// DiffItem describes a single operation change in an OpenAPI sync preview.
type DiffItem struct {
	OperationID string     `json:"operationId,omitempty"`
	Method      string     `json:"method"`
	Path        string     `json:"path"`
	Kind        ChangeKind `json:"kind"`
	Reason      string     `json:"reason,omitempty"`
}

// ShapeDiff summarizes non-destructive changes before applying an OpenAPI sync.
type ShapeDiff struct {
	SpecVersion     string     `json:"specVersion"`
	Added           []DiffItem `json:"added"`
	Updated         []DiffItem `json:"updated"`
	LossyOrOrphaned []DiffItem `json:"lossyOrOrphaned"`
}

// HasBreaking reports whether any items would be lost or orphaned.
func (d ShapeDiff) HasBreaking() bool {
	return len(d.LossyOrOrphaned) > 0
}

// ParseDocument parses a Swagger 2.0 or OpenAPI 3.0/3.1/3.2 document from raw bytes.
func ParseDocument(raw []byte) (libopenapi.Document, error) {
	doc, err := libopenapi.NewDocument(raw)
	if err != nil {
		return nil, fmt.Errorf("parse openapi document: %w", err)
	}
	return doc, nil
}
