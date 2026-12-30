package broker

import (
	"encoding/json"

	"github.com/olinone/pendulum/internal/openapi"
)

const ProtocolVersion = 1

// IPC methods defined by the Pendulum broker contract.
const (
	MethodBrokerStatus  = "broker.status"
	MethodRequestRun    = "request.run"
	MethodRequestList   = "request.list"
	MethodOpenAPIImport = "openapi.import"
	MethodWorkspaceList = "workspace.list"
	MethodBundleExport  = "bundle.export"
)

// IPC error codes mapped to CLI exit codes.
const (
	CodeHTTPError    = "HTTP_ERROR"
	CodeTimeout      = "TIMEOUT"
	CodeTLSError     = "TLS_ERROR"
	CodeVaultLocked  = "VAULT_LOCKED"
	CodeInvalidArgs   = "INVALID_ARGS"
	CodeNotFound      = "NOT_FOUND"
	CodeSyncBreaking  = "SYNC_BREAKING"
	CodeUnresolvedVar = "UNRESOLVED_VARIABLE"
)

// ExitCodeForError maps an IPC error.code to the companion CLI exit code.
func ExitCodeForError(code string) int {
	switch code {
	case "":
		return 0
	case CodeHTTPError, CodeTimeout, CodeTLSError:
		return 1
	case CodeVaultLocked:
		return 2
	case CodeInvalidArgs, CodeNotFound, CodeUnresolvedVar:
		return 3
	case CodeSyncBreaking:
		return 4
	default:
		return 1
	}
}

// Request is an NDJSON IPC request envelope.
type Request struct {
	ProtocolVersion int             `json:"protocolVersion"`
	ID              string          `json:"id"`
	Method          string          `json:"method"`
	Params          json.RawMessage `json:"params,omitempty"`
}

// ErrorPayload is returned when ok is false.
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Response is an NDJSON IPC response envelope.
type Response struct {
	ProtocolVersion int           `json:"protocolVersion"`
	ID              string        `json:"id"`
	OK              bool          `json:"ok"`
	Result          any           `json:"result,omitempty"`
	Error           *ErrorPayload `json:"error,omitempty"`
}

// StatusResult is returned by broker.status.
type StatusResult struct {
	Unlocked      bool `json:"unlocked"`
	AutoLockInSec int  `json:"autoLockInSec"`
}

// RequestRunParams is the payload for request.run.
type RequestRunParams struct {
	Workspace    string            `json:"workspace,omitempty"`
	Cwd          string            `json:"cwd,omitempty"`
	Request      string            `json:"request"`
	Preset       string            `json:"preset,omitempty"`
	Env          string            `json:"env,omitempty"`
	Overrides    map[string]string `json:"overrides,omitempty"`
	TimeoutMs    int               `json:"timeoutMs,omitempty"`
	ResponseOnly bool              `json:"responseOnly,omitempty"`
}

// RequestListParams is the payload for request.list.
type RequestListParams struct {
	Workspace string `json:"workspace,omitempty"`
	Cwd       string `json:"cwd,omitempty"`
}

// RequestSummary is a non-secret summary of a request for CLI listing.
type RequestSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Method       string `json:"method"`
	URL          string `json:"url"`
	CollectionID string `json:"collectionId,omitempty"`
	Collection   string `json:"collection,omitempty"`
}

// NamedSummary is an ID/Name pair for environments or presets.
type NamedSummary struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RequestListResult is returned by request.list.
type RequestListResult struct {
	WorkspaceID   string           `json:"workspaceId"`
	WorkspaceName string           `json:"workspaceName"`
	WorkspacePath string           `json:"workspacePath"`
	Requests      []RequestSummary `json:"requests"`
	Environments  []NamedSummary   `json:"environments"`
	Presets       []NamedSummary   `json:"presets"`
}

// BundleExportParams is the payload for bundle.export.
type BundleExportParams struct {
	Workspace      string `json:"workspace,omitempty"`
	Cwd            string `json:"cwd,omitempty"`
	Target         string `json:"target,omitempty"` // "workspace" or collection ID/name
	Mode           string `json:"mode,omitempty"`   // "placeholders" | "raw" | "encrypted"
	IncludeSecrets bool   `json:"includeSecrets,omitempty"`
	Passphrase     string `json:"passphrase,omitempty"`
}

// OpenAPIImportParams is the payload for openapi.import.
type OpenAPIImportParams struct {
	Workspace      string            `json:"workspace,omitempty"`
	Cwd            string            `json:"cwd,omitempty"`
	Source         string            `json:"source"`
	CollectionID   string            `json:"collectionId,omitempty"`
	Sync           bool              `json:"sync,omitempty"`
	DryRun         bool              `json:"dryRun,omitempty"`
	FailOnBreaking bool              `json:"failOnBreaking,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	TimeoutMs      int               `json:"timeoutMs,omitempty"`
}

// OpenAPIImportResult is returned by openapi.import.
type OpenAPIImportResult struct {
	CollectionID   string            `json:"collectionId"`
	CollectionName string            `json:"collectionName"`
	SpecVersion    string            `json:"specVersion"`
	NotModified    bool              `json:"notModified,omitempty"`
	Applied        bool              `json:"applied"`
	Diff           openapi.ShapeDiff `json:"diff"`
}
