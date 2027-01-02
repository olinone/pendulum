package bundle

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/olinone/pendulum/internal/vault"
)

// Mode controls how secret values are handled when exporting a workspace or collection.
type Mode string

const (
	ModePlaceholders Mode = "placeholders"
	ModeRaw          Mode = "raw"
	ModeEncrypted    Mode = "encrypted"
)

var (
	ErrInvalidMode        = errors.New("invalid export mode")
	ErrCollectionNotFound = errors.New("collection not found")
	ErrDecryptFailed      = errors.New("failed to decrypt bundle: invalid passphrase or corrupted payload")
	ErrInvalidBundle      = errors.New("invalid pendulum bundle file")
)

// InspectResult summarizes a bundle file before importing it as a workspace.
type InspectResult struct {
	Encrypted     bool   `json:"encrypted"`
	Scope         string `json:"scope,omitempty"`
	Mode          Mode   `json:"mode,omitempty"`
	WorkspaceName string `json:"workspaceName,omitempty"`
	Requests      int    `json:"requests"`
	Collections   int    `json:"collections"`
	Environments  int    `json:"environments"`
	Presets       int    `json:"presets"`
	Globals       int    `json:"globals"`
}

// Payload is the portable JSON document exported for a workspace or collection.
type Payload struct {
	Version       int                 `json:"version"`
	ExportedAt    string              `json:"exportedAt"`
	Scope         string              `json:"scope"` // "workspace" | "collection"
	Mode          Mode                `json:"mode"`
	WorkspaceName string              `json:"workspaceName"`
	Globals       []vault.Variable    `json:"globals,omitempty"`
	Environments  []vault.Environment `json:"environments,omitempty"`
	Presets       []vault.Preset      `json:"presets,omitempty"`
	Collections   []vault.Collection  `json:"collections,omitempty"`
	Requests      []vault.Request     `json:"requests,omitempty"`
}

// ExportOptions configures a workspace or collection export.
type ExportOptions struct {
	CollectionID string // empty = entire workspace; ID or name = single collection
	Mode         Mode
	Passphrase   string // optional for ModeEncrypted; auto-generated if empty
}

// ExportResult holds the serialized export JSON and optional one-time passphrase.
type ExportResult struct {
	Filename            string `json:"filename"`
	Mode                Mode   `json:"mode"`
	Content             string `json:"content"`
	Passphrase          string `json:"passphrase,omitempty"`
	GeneratedPassphrase bool   `json:"generatedPassphrase,omitempty"`
}

// EncryptedBundle wraps a one-time Argon2id + AES-256-GCM encrypted payload.
type EncryptedBundle struct {
	Version    int             `json:"version"`
	Salt       string          `json:"salt"`
	KDF        vault.KDFParams `json:"kdf"`
	Ciphertext string          `json:"ciphertext"`
}

// GeneratePassphrase returns a high-entropy one-time passphrase for encrypted exports.
func GeneratePassphrase() (string, error) {
	buf := make([]byte, 24)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("generate passphrase: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// EncryptPayload encrypts a serialized bundle with Argon2id + AES-256-GCM.
func EncryptPayload(payload []byte, passphrase string) (*EncryptedBundle, error) {
	salt, err := vault.GenerateSalt()
	if err != nil {
		return nil, err
	}
	params := vault.DefaultKDFParams()
	key := vault.DeriveKey(passphrase, salt, params)
	defer vault.ZeroBytes(key)

	ct, err := vault.Encrypt(key, payload, []byte("pendulum:bundle:v1"))
	if err != nil {
		return nil, err
	}
	return &EncryptedBundle{
		Version:    1,
		Salt:       base64.StdEncoding.EncodeToString(salt),
		KDF:        params,
		Ciphertext: ct,
	}, nil
}

// DecryptPayload decrypts an EncryptedBundle using passphrase and unmarshals the Payload.
func DecryptPayload(enc *EncryptedBundle, passphrase string) (*Payload, error) {
	if enc == nil {
		return nil, ErrDecryptFailed
	}
	if err := vault.ValidateKDFParams(enc.KDF); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecryptFailed, err)
	}
	salt, err := base64.StdEncoding.DecodeString(enc.Salt)
	if err != nil {
		return nil, ErrDecryptFailed
	}
	key := vault.DeriveKey(passphrase, salt, enc.KDF)
	defer vault.ZeroBytes(key)

	plain, err := vault.Decrypt(key, enc.Ciphertext, []byte("pendulum:bundle:v1"))
	if err != nil {
		return nil, ErrDecryptFailed
	}
	var p Payload
	if err := json.Unmarshal(plain, &p); err != nil {
		return nil, fmt.Errorf("unmarshal bundle payload: %w", err)
	}
	return &p, nil
}

func isEncryptedBundleRaw(raw []byte) (*EncryptedBundle, bool) {
	var enc EncryptedBundle
	if err := json.Unmarshal(raw, &enc); err != nil {
		return nil, false
	}
	if enc.Version > 0 && enc.Salt != "" && enc.Ciphertext != "" {
		return &enc, true
	}
	return nil, false
}

func validatePayload(p *Payload) error {
	if p == nil || p.Version <= 0 || (p.Scope != "workspace" && p.Scope != "collection") {
		return ErrInvalidBundle
	}
	return nil
}

// Inspect detects whether raw contains an encrypted or plaintext Pendulum bundle
// and returns summary counts without decrypting encrypted payloads.
func Inspect(raw []byte) (*InspectResult, error) {
	if _, ok := isEncryptedBundleRaw(raw); ok {
		return &InspectResult{Encrypted: true}, nil
	}
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, ErrInvalidBundle
	}
	if err := validatePayload(&p); err != nil {
		return nil, err
	}
	return &InspectResult{
		Encrypted:     false,
		Scope:         p.Scope,
		Mode:          p.Mode,
		WorkspaceName: p.WorkspaceName,
		Requests:      len(p.Requests),
		Collections:   len(p.Collections),
		Environments:  len(p.Environments),
		Presets:       len(p.Presets),
		Globals:       len(p.Globals),
	}, nil
}

// Parse parses a plaintext or encrypted Pendulum bundle into a Payload.
func Parse(raw []byte, passphrase string) (*Payload, error) {
	if enc, ok := isEncryptedBundleRaw(raw); ok {
		if strings.TrimSpace(passphrase) == "" {
			return nil, ErrDecryptFailed
		}
		p, err := DecryptPayload(enc, passphrase)
		if err != nil {
			return nil, err
		}
		if err := validatePayload(p); err != nil {
			return nil, err
		}
		return p, nil
	}
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, ErrInvalidBundle
	}
	if err := validatePayload(&p); err != nil {
		return nil, err
	}
	return &p, nil
}

// ImportAsNewWorkspace initializes a workspace at dir with masterPassword and writes
// all entities from payload encrypted under the new workspace key.
func ImportAsNewWorkspace(
	dir string,
	name string,
	masterPassword string,
	payload *Payload,
	ks *vault.KeyStore,
) (*vault.WorkspaceSnapshot, error) {
	if err := validatePayload(payload); err != nil {
		return nil, err
	}
	wsName := strings.TrimSpace(name)
	if wsName == "" {
		wsName = strings.TrimSpace(payload.WorkspaceName)
	}
	if wsName == "" {
		wsName = "Imported Workspace"
	}
	if _, err := vault.InitWorkspace(dir, wsName, masterPassword, ks); err != nil {
		return nil, err
	}
	if len(payload.Globals) > 0 {
		if err := vault.SaveGlobals(dir, payload.Globals, ks); err != nil {
			return nil, err
		}
	}
	for _, env := range payload.Environments {
		if err := vault.SaveEnvironment(dir, env, ks); err != nil {
			return nil, err
		}
	}
	for _, p := range payload.Presets {
		if err := vault.SavePreset(dir, p, ks); err != nil {
			return nil, err
		}
	}
	for _, col := range payload.Collections {
		if err := vault.SaveCollection(dir, col, ks); err != nil {
			return nil, err
		}
	}
	for _, req := range payload.Requests {
		if err := vault.SaveRequest(dir, req, ks); err != nil {
			return nil, err
		}
	}
	return vault.LoadWorkspace(dir, ks)
}

// Export builds a portable JSON bundle for the full workspace or a single collection.
func Export(snap *vault.WorkspaceSnapshot, opts ExportOptions) (*ExportResult, error) {
	mode := opts.Mode
	if mode == "" {
		mode = ModePlaceholders
	}
	if mode != ModePlaceholders && mode != ModeRaw && mode != ModeEncrypted {
		return nil, fmt.Errorf("%w: %q", ErrInvalidMode, mode)
	}

	payload := Payload{
		Version:       1,
		ExportedAt:    time.Now().UTC().Format(time.RFC3339),
		Scope:         "workspace",
		Mode:          mode,
		WorkspaceName: snap.Manifest.Name,
	}

	baseName := sanitizeFilename(snap.Manifest.Name)
	if baseName == "" {
		baseName = "pendulum-workspace"
	}

	if strings.TrimSpace(opts.CollectionID) != "" {
		var target *vault.Collection
		for i := range snap.Collections {
			if snap.Collections[i].ID == opts.CollectionID ||
				strings.EqualFold(snap.Collections[i].Name, opts.CollectionID) {
				target = &snap.Collections[i]
				break
			}
		}
		if target == nil {
			return nil, fmt.Errorf("%w: %q", ErrCollectionNotFound, opts.CollectionID)
		}
		payload.Scope = "collection"
		payload.Collections = []vault.Collection{*target}
		for _, r := range snap.Requests {
			if r.CollectionID == target.ID {
				payload.Requests = append(payload.Requests, r)
			}
		}
		baseName = sanitizeFilename(target.Name)
		if baseName == "" {
			baseName = target.ID
		}
	} else {
		payload.Globals = append([]vault.Variable(nil), snap.Globals...)
		payload.Environments = append([]vault.Environment(nil), snap.Environments...)
		payload.Presets = append([]vault.Preset(nil), snap.Presets...)
		payload.Collections = append([]vault.Collection(nil), snap.Collections...)
		payload.Requests = append([]vault.Request(nil), snap.Requests...)
	}

	if mode == ModePlaceholders {
		scrubPayload(&payload, snap.Manifest.Settings.EncryptPresetDescriptions)
	}

	rawJSON, err := marshalPrettyJSON(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal bundle: %w", err)
	}

	if mode == ModeEncrypted {
		passphrase := opts.Passphrase
		generated := false
		if passphrase == "" {
			passphrase, err = GeneratePassphrase()
			if err != nil {
				return nil, err
			}
			generated = true
		}
		enc, err := EncryptPayload(rawJSON, passphrase)
		if err != nil {
			return nil, err
		}
		encJSON, err := json.MarshalIndent(enc, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("marshal encrypted bundle: %w", err)
		}
		return &ExportResult{
			Filename:            baseName + ".pendulum.enc.json",
			Mode:                mode,
			Content:             string(encJSON),
			Passphrase:          passphrase,
			GeneratedPassphrase: generated,
		}, nil
	}

	return &ExportResult{
		Filename: baseName + ".pendulum.json",
		Mode:     mode,
		Content:  string(rawJSON),
	}, nil
}

func scrubPayload(p *Payload, redactPresetDescriptions bool) {
	p.Globals = scrubVars(p.Globals)
	for i := range p.Environments {
		p.Environments[i].Variables = scrubVars(p.Environments[i].Variables)
	}
	for i := range p.Presets {
		p.Presets[i].Variables = scrubVars(p.Presets[i].Variables)
		if redactPresetDescriptions && p.Presets[i].Description != "" {
			p.Presets[i].Description = "<REDACTED>"
		}
	}
	for i := range p.Collections {
		p.Collections[i].Variables = scrubVars(p.Collections[i].Variables)
		p.Collections[i].Headers = scrubHeaders(p.Collections[i].Headers)
		p.Collections[i].Auth = scrubAuth(p.Collections[i].Auth)
	}
	for i := range p.Requests {
		p.Requests[i].Headers = scrubHeaders(p.Requests[i].Headers)
		p.Requests[i].Params = scrubParams(p.Requests[i].Params)
		p.Requests[i].PathParams = scrubParams(p.Requests[i].PathParams)
		p.Requests[i].Auth = scrubAuth(p.Requests[i].Auth)
	}
}

func scrubVars(vars []vault.Variable) []vault.Variable {
	if len(vars) == 0 {
		return vars
	}
	out := make([]vault.Variable, len(vars))
	for i, v := range vars {
		out[i] = v
		if v.Secret {
			if v.Key != "" {
				out[i].Value = "{{" + v.Key + "}}"
			} else {
				out[i].Value = "<REDACTED>"
			}
		}
	}
	return out
}

func scrubHeaders(hdrs []vault.KeyValue) []vault.KeyValue {
	if len(hdrs) == 0 {
		return hdrs
	}
	out := make([]vault.KeyValue, len(hdrs))
	for i, h := range hdrs {
		out[i] = h
		lk := strings.ToLower(strings.TrimSpace(h.Key))
		if (lk == "authorization" || lk == "cookie" || h.Secret) && !strings.Contains(h.Value, "{{") {
			out[i].Value = "<REDACTED>"
		}
	}
	return out
}

func scrubParams(params []vault.KeyValue) []vault.KeyValue {
	if len(params) == 0 {
		return params
	}
	out := make([]vault.KeyValue, len(params))
	for i, p := range params {
		out[i] = p
		if p.Secret && !strings.Contains(p.Value, "{{") {
			out[i].Value = "<REDACTED>"
		}
	}
	return out
}

func scrubAuth(auth vault.AuthConfig) vault.AuthConfig {
	if auth.BearerToken != "" && !strings.Contains(auth.BearerToken, "{{") {
		auth.BearerToken = "<REDACTED>"
	}
	if auth.BasicPassword != "" && !strings.Contains(auth.BasicPassword, "{{") {
		auth.BasicPassword = "<REDACTED>"
	}
	return auth
}

func sanitizeFilename(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func marshalPrettyJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
