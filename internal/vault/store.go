package vault

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	verifierPlaintext = "pendulum-vault-verifier-v1"
	encPrefix         = "enc:v1:"
)

// WorkspaceSnapshot is the decrypted in-memory view of a hybrid Git workspace.
type WorkspaceSnapshot struct {
	Path         string        `json:"path"`
	Manifest     Manifest      `json:"manifest"`
	Globals      []Variable    `json:"globals"`
	Environments []Environment `json:"environments"`
	Presets      []Preset      `json:"presets"`
	Collections  []Collection  `json:"collections"`
	Requests     []Request     `json:"requests"`
}

// DefaultWorkspaceDir returns the default workspace directory under the user config dir.
func DefaultWorkspaceDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "pendulum", "workspaces", "default"), nil
}

// NewWorkspaceDir returns a unique directory path for a newly created workspace.
func NewWorkspaceDir(name string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	slug := sanitizeID(name)
	return filepath.Join(base, "pendulum", "workspaces", fmt.Sprintf("%s-%s", slug, newRandomID("w")[2:])), nil
}

// SuggestWorkspaceDir returns a default directory path for a workspace name,
// appending a random suffix only if a workspace already exists at that path.
func SuggestWorkspaceDir(name string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	slug := "default"
	if strings.TrimSpace(name) != "" {
		slug = sanitizeID(name)
	}
	candidate := filepath.Join(base, "pendulum", "workspaces", slug)
	if WorkspaceExists(candidate) {
		return filepath.Join(base, "pendulum", "workspaces", fmt.Sprintf("%s-%s", slug, newRandomID("w")[2:])), nil
	}
	return candidate, nil
}

// ExpandWorkspacePath trims raw, expands a leading ~ using the user's home
// directory, and returns a cleaned absolute path.
func ExpandWorkspacePath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("workspace path cannot be empty")
	}
	if trimmed == "~" || strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home dir: %w", err)
		}
		if trimmed == "~" {
			trimmed = home
		} else {
			trimmed = filepath.Join(home, trimmed[2:])
		}
	}
	return filepath.Abs(filepath.Clean(trimmed))
}

// WorkspaceCounts summarizes entity counts inside a workspace without decrypting files.
type WorkspaceCounts struct {
	Requests     int `json:"requests"`
	Collections  int `json:"collections"`
	Environments int `json:"environments"`
	Presets      int `json:"presets"`
}

func countJSONFiles(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			count++
		}
	}
	return count
}

// CountWorkspaceEntities counts non-directory JSON files in each workspace subdirectory.
func CountWorkspaceEntities(dir string) WorkspaceCounts {
	return WorkspaceCounts{
		Requests:     countJSONFiles(filepath.Join(dir, "requests")),
		Collections:  countJSONFiles(filepath.Join(dir, "collections")),
		Environments: countJSONFiles(filepath.Join(dir, "envs")),
		Presets:      countJSONFiles(filepath.Join(dir, "presets")),
	}
}

// WorkspaceFingerprint computes a deterministic SHA-256 hex digest over
// manifest.json, globals.json, and all JSON files under collections, requests,
// presets, and envs. It does not touch any KeyStore state.
func WorkspaceFingerprint(dir string) (string, error) {
	h := sha256.New()
	var files []string
	for _, top := range []string{"manifest.json", "globals.json"} {
		full := filepath.Join(dir, top)
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			files = append(files, top)
		}
	}
	for _, sub := range []string{"collections", "requests", "presets", "envs"} {
		listed, err := listJSONFiles(filepath.Join(dir, sub))
		if err != nil {
			return "", err
		}
		for _, full := range listed {
			rel, err := filepath.Rel(dir, full)
			if err != nil {
				continue
			}
			files = append(files, filepath.ToSlash(rel))
		}
	}
	sort.Strings(files)

	for _, rel := range files {
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", err
		}
		fmt.Fprintf(h, "%s\x00%d\x00", rel, len(data))
		h.Write(data)
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// RemoveWorkspaceFiles deletes only Pendulum-managed files and subdirectories
// from dir. The directory itself is removed only if empty afterward so
// unrelated files (e.g. a Git repository) are preserved.
func RemoveWorkspaceFiles(dir string) error {
	for _, name := range []string{"manifest.json", ".pendulum", "globals.json", "collections", "requests", "presets", "envs"} {
		target := filepath.Join(dir, name)
		if err := os.RemoveAll(target); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	_ = os.Remove(dir)
	return nil
}

// WorkspaceExists reports whether manifest.json exists in dir.
func WorkspaceExists(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "manifest.json"))
	return err == nil
}

// InitWorkspace creates a new workspace encrypted with masterPassword and unlocks ks.
func InitWorkspace(dir, name, masterPassword string, ks *KeyStore) (*WorkspaceSnapshot, error) {
	if masterPassword == "" {
		return nil, errors.New("master password cannot be empty")
	}
	if name == "" {
		name = filepath.Base(dir)
	}

	for _, sub := range []string{"collections", "requests", "presets", "envs"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return nil, fmt.Errorf("create dir %s: %w", sub, err)
		}
	}

	salt, err := GenerateSalt()
	if err != nil {
		return nil, err
	}
	params := DefaultKDFParams()
	key := DeriveKey(masterPassword, salt, params)
	defer ZeroBytes(key)

	verifier, err := Encrypt(key, []byte(verifierPlaintext), []byte("manifest.json"))
	if err != nil {
		return nil, err
	}

	manifest := Manifest{
		SchemaVersion: CurrentSchemaVersion,
		WorkspaceID:   newRandomID("ws"),
		Name:          name,
		Salt:          base64.StdEncoding.EncodeToString(salt),
		KDF:           params,
		Verifier:      verifier,
	}

	if err := writeJSON(filepath.Join(dir, "manifest.json"), manifest); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, ".pendulum"), []byte("version=1\n"), 0o644); err != nil {
		return nil, err
	}

	ks.Unlock(key)

	if err := SaveGlobals(dir, []Variable{}, ks); err != nil {
		return nil, err
	}

	return LoadWorkspace(dir, ks)
}

// UnlockWorkspace verifies masterPassword against manifest.json and stores the derived key in ks.
func UnlockWorkspace(dir, masterPassword string, ks *KeyStore) (*WorkspaceSnapshot, error) {
	var manifest Manifest
	if err := readJSON(filepath.Join(dir, "manifest.json"), &manifest); err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	if err := ValidateKDFParams(manifest.KDF); err != nil {
		return nil, fmt.Errorf("validate manifest KDF: %w", err)
	}
	salt, err := base64.StdEncoding.DecodeString(manifest.Salt)
	if err != nil {
		return nil, fmt.Errorf("decode salt: %w", err)
	}
	key := DeriveKey(masterPassword, salt, manifest.KDF)
	defer ZeroBytes(key)

	plain, err := Decrypt(key, manifest.Verifier, []byte("manifest.json"))
	if err != nil || string(plain) != verifierPlaintext {
		return nil, ErrInvalidPassword
	}

	ks.Unlock(key)
	return LoadWorkspace(dir, ks)
}

// ChangeMasterPassword verifies currentPassword, derives a new key with a fresh salt,
// updates manifest.json, and re-encrypts all secret payloads in the workspace.
func ChangeMasterPassword(dir, currentPassword, newPassword string, ks *KeyStore) error {
	if strings.TrimSpace(newPassword) == "" {
		return errors.New("new master password cannot be empty")
	}
	snap, err := UnlockWorkspace(dir, currentPassword, ks)
	if err != nil {
		return err
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return fmt.Errorf("generate salt: %w", err)
	}
	kdf := DefaultKDFParams()
	newKey := DeriveKey(newPassword, salt, kdf)
	defer ZeroBytes(newKey)

	verifier, err := Encrypt(newKey, []byte(verifierPlaintext), []byte("manifest.json"))
	if err != nil {
		return fmt.Errorf("encrypt verifier: %w", err)
	}

	snap.Manifest.Salt = base64.StdEncoding.EncodeToString(salt)
	snap.Manifest.KDF = kdf
	snap.Manifest.Verifier = verifier
	if err := writeJSON(filepath.Join(dir, "manifest.json"), snap.Manifest); err != nil {
		return fmt.Errorf("write manifest: %w", err)
	}

	ks.Unlock(newKey)

	if err := SaveGlobals(dir, snap.Globals, ks); err != nil {
		return err
	}
	for _, env := range snap.Environments {
		if err := SaveEnvironment(dir, env, ks); err != nil {
			return err
		}
	}
	for _, p := range snap.Presets {
		if err := SavePreset(dir, p, ks); err != nil {
			return err
		}
	}
	for _, col := range snap.Collections {
		if err := SaveCollection(dir, col, ks); err != nil {
			return err
		}
	}
	for _, req := range snap.Requests {
		if err := SaveRequest(dir, req, ks); err != nil {
			return err
		}
	}
	return nil
}

// RenameWorkspace updates the workspace display name in manifest.json.
func RenameWorkspace(dir, name string, ks *KeyStore) (Manifest, error) {
	if !ks.IsUnlocked() {
		return Manifest{}, ErrVaultLocked
	}
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return Manifest{}, errors.New("workspace name cannot be empty")
	}
	var m Manifest
	manifestPath := filepath.Join(dir, "manifest.json")
	if err := readJSON(manifestPath, &m); err != nil {
		return Manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	m.Name = trimmed
	if err := writeJSON(manifestPath, m); err != nil {
		return Manifest{}, fmt.Errorf("write manifest: %w", err)
	}
	return m, nil
}

// UpdateWorkspaceSettings updates manifest.json settings and immediately
// rewrites presets so preset descriptions match EncryptPresetDescriptions.
func UpdateWorkspaceSettings(dir string, wsSettings WorkspaceSettings, ks *KeyStore) (Manifest, error) {
	key, err := ks.KeyCopy()
	if err != nil {
		return Manifest{}, err
	}
	defer ZeroBytes(key)
	ks.Touch()

	var m Manifest
	manifestPath := filepath.Join(dir, "manifest.json")
	if err := readJSON(manifestPath, &m); err != nil {
		return Manifest{}, fmt.Errorf("read manifest: %w", err)
	}
	m.Settings = wsSettings
	if err := writeJSON(manifestPath, m); err != nil {
		return Manifest{}, fmt.Errorf("write manifest: %w", err)
	}

	presets, err := loadPresets(dir, key)
	if err != nil {
		return Manifest{}, err
	}
	for _, p := range presets {
		if err := SavePreset(dir, p, ks); err != nil {
			return Manifest{}, err
		}
	}
	return m, nil
}

// LoadWorkspace reads and decrypts all workspace entities from dir.
func LoadWorkspace(dir string, ks *KeyStore) (*WorkspaceSnapshot, error) {
	key, err := ks.KeyCopy()
	if err != nil {
		return nil, err
	}
	defer ZeroBytes(key)
	ks.Touch()

	var manifest Manifest
	if err := readJSON(filepath.Join(dir, "manifest.json"), &manifest); err != nil {
		return nil, err
	}

	globals, err := loadGlobals(dir, key)
	if err != nil {
		return nil, err
	}
	envs, err := loadEnvironments(dir, key)
	if err != nil {
		return nil, err
	}
	presets, err := loadPresets(dir, key)
	if err != nil {
		return nil, err
	}
	collections, err := loadCollections(dir, key)
	if err != nil {
		return nil, err
	}
	requests, err := loadRequests(dir, key)
	if err != nil {
		return nil, err
	}

	return &WorkspaceSnapshot{
		Path:         dir,
		Manifest:     manifest,
		Globals:      globals,
		Environments: envs,
		Presets:      presets,
		Collections:  collections,
		Requests:     requests,
	}, nil
}

// SaveGlobals writes globals.json, encrypting secret-tagged values with AAD "globals.json".
func SaveGlobals(dir string, vars []Variable, ks *KeyStore) error {
	key, err := ks.KeyCopy()
	if err != nil {
		return err
	}
	defer ZeroBytes(key)
	ks.Touch()

	path := filepath.Join(dir, "globals.json")
	var existing []Variable
	_ = readJSON(path, &existing)

	encVars, err := encryptVars(key, "globals.json", vars, existing)
	if err != nil {
		return err
	}
	return writeJSON(path, encVars)
}

// entityFilePath validates an entity ID and returns dir/<subdir>/<id>.json,
// guaranteeing the path cannot escape dir/<subdir>.
func entityFilePath(dir, subdir, id string) (string, error) {
	if id == "" || id == "." || id == ".." ||
		strings.ContainsAny(id, `/\`) ||
		strings.Contains(id, "..") ||
		strings.ContainsRune(id, '\x00') ||
		filepath.Base(id) != id {
		return "", fmt.Errorf("%w: %q", ErrInvalidEntityID, id)
	}
	targetDir := filepath.Clean(filepath.Join(dir, subdir))
	fullPath := filepath.Clean(filepath.Join(targetDir, id+".json"))
	if filepath.Dir(fullPath) != targetDir {
		return "", fmt.Errorf("%w: %q", ErrInvalidEntityID, id)
	}
	return fullPath, nil
}

// SaveEnvironment writes envs/<id>.json, encrypting secret-tagged values with AAD "envs/<id>.json".
func SaveEnvironment(dir string, env Environment, ks *KeyStore) error {
	key, err := ks.KeyCopy()
	if err != nil {
		return err
	}
	defer ZeroBytes(key)
	ks.Touch()

	if env.ID == "" {
		env.ID = sanitizeID(env.Name)
	}
	path, err := entityFilePath(dir, "envs", env.ID)
	if err != nil {
		return err
	}
	var existing Environment
	_ = readJSON(path, &existing)

	rel := filepath.ToSlash(filepath.Join("envs", env.ID+".json"))
	encVars, err := encryptVars(key, rel, env.Variables, existing.Variables)
	if err != nil {
		return err
	}
	env.Variables = encVars
	return writeJSON(path, env)
}

// DeleteEnvironment removes envs/<id>.json.
func DeleteEnvironment(dir, id string, ks *KeyStore) error {
	if !ks.IsUnlocked() {
		return ErrVaultLocked
	}
	ks.Touch()
	path, err := entityFilePath(dir, "envs", id)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// SavePreset writes presets/<id>.json, encrypting secret-tagged values with AAD "presets/<id>.json"
// and encrypting Description when manifest.settings.encryptPresetDescriptions is enabled.
func SavePreset(dir string, p Preset, ks *KeyStore) error {
	key, err := ks.KeyCopy()
	if err != nil {
		return err
	}
	defer ZeroBytes(key)
	ks.Touch()

	if p.ID == "" {
		p.ID = sanitizeID(p.Name)
	}
	path, err := entityFilePath(dir, "presets", p.ID)
	if err != nil {
		return err
	}
	var existing Preset
	_ = readJSON(path, &existing)

	var m Manifest
	_ = readJSON(filepath.Join(dir, "manifest.json"), &m)

	rel := filepath.ToSlash(filepath.Join("presets", p.ID+".json"))
	encVars, err := encryptVars(key, rel, p.Variables, existing.Variables)
	if err != nil {
		return err
	}
	p.Variables = encVars
	if m.Settings.EncryptPresetDescriptions && p.Description != "" {
		encDesc, err := encryptOptionalField(key, rel+":description", p.Description, existing.Description)
		if err != nil {
			return err
		}
		p.Description = encDesc
	}
	return writeJSON(path, p)
}

// DeletePreset removes presets/<id>.json.
func DeletePreset(dir, id string, ks *KeyStore) error {
	if !ks.IsUnlocked() {
		return ErrVaultLocked
	}
	ks.Touch()
	path, err := entityFilePath(dir, "presets", id)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// SaveCollection writes collections/<id>.json, encrypting secret variables and raw bearer tokens.
func SaveCollection(dir string, col Collection, ks *KeyStore) error {
	key, err := ks.KeyCopy()
	if err != nil {
		return err
	}
	defer ZeroBytes(key)
	ks.Touch()

	if col.ID == "" {
		col.ID = sanitizeID(col.Name)
	}
	path, err := entityFilePath(dir, "collections", col.ID)
	if err != nil {
		return err
	}
	var existing Collection
	_ = readJSON(path, &existing)

	rel := filepath.ToSlash(filepath.Join("collections", col.ID+".json"))
	encVars, err := encryptVars(key, rel, col.Variables, existing.Variables)
	if err != nil {
		return err
	}
	col.Variables = encVars

	encHeaders, err := encryptKeyValues(key, rel, "headers", col.Headers, existing.Headers)
	if err != nil {
		return err
	}
	col.Headers = encHeaders

	encAuth, err := encryptAuthConfig(key, rel, col.Auth, existing.Auth)
	if err != nil {
		return err
	}
	col.Auth = encAuth
	return writeJSON(path, col)
}

// DeleteCollection removes collections/<id>.json and ungroups any requests
// that belonged to it so requests are never silently lost.
func DeleteCollection(dir, id string, ks *KeyStore) error {
	if !ks.IsUnlocked() {
		return ErrVaultLocked
	}
	ks.Touch()
	path, err := entityFilePath(dir, "collections", id)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	snap, err := LoadWorkspace(dir, ks)
	if err != nil {
		return nil
	}
	for _, req := range snap.Requests {
		if req.CollectionID == id {
			req.CollectionID = ""
			_ = SaveRequest(dir, req, ks)
		}
	}
	return nil
}

// SaveRequest writes requests/<id>.json, encrypting secret-tagged headers/params/variables and raw bearer tokens.
func SaveRequest(dir string, req Request, ks *KeyStore) error {
	key, err := ks.KeyCopy()
	if err != nil {
		return err
	}
	defer ZeroBytes(key)
	ks.Touch()

	if req.ID == "" {
		req.ID = sanitizeID(req.Name)
	}
	path, err := entityFilePath(dir, "requests", req.ID)
	if err != nil {
		return err
	}
	var existing Request
	_ = readJSON(path, &existing)

	rel := filepath.ToSlash(filepath.Join("requests", req.ID+".json"))

	encHeaders, err := encryptKeyValues(key, rel, "headers", req.Headers, existing.Headers)
	if err != nil {
		return err
	}
	req.Headers = encHeaders

	encParams, err := encryptKeyValues(key, rel, "params", req.Params, existing.Params)
	if err != nil {
		return err
	}
	req.Params = encParams

	encPathParams, err := encryptKeyValues(key, rel, "pathParams", req.PathParams, existing.PathParams)
	if err != nil {
		return err
	}
	req.PathParams = encPathParams

	// Encrypt raw auth secrets that are not {{var}} template references.
	encAuth, err := encryptAuthConfig(key, rel, req.Auth, existing.Auth)
	if err != nil {
		return err
	}
	req.Auth = encAuth
	return writeJSON(path, req)
}

// DeleteRequest removes requests/<id>.json.
func DeleteRequest(dir, id string, ks *KeyStore) error {
	if !ks.IsUnlocked() {
		return ErrVaultLocked
	}
	ks.Touch()
	path, err := entityFilePath(dir, "requests", id)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func loadGlobals(dir string, key []byte) ([]Variable, error) {
	path := filepath.Join(dir, "globals.json")
	var vars []Variable
	if err := readJSON(path, &vars); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Variable{}, nil
		}
		return nil, err
	}
	return decryptVars(key, "globals.json", vars)
}

func loadEnvironments(dir string, key []byte) ([]Environment, error) {
	files, err := listJSONFiles(filepath.Join(dir, "envs"))
	if err != nil {
		return nil, err
	}
	out := make([]Environment, 0, len(files))
	for _, f := range files {
		var env Environment
		if err := readJSON(f, &env); err != nil {
			return nil, err
		}
		rel := filepath.ToSlash(filepath.Join("envs", filepath.Base(f)))
		decVars, err := decryptVars(key, rel, env.Variables)
		if err != nil {
			return nil, err
		}
		env.Variables = decVars
		out = append(out, env)
	}
	return out, nil
}

func loadPresets(dir string, key []byte) ([]Preset, error) {
	files, err := listJSONFiles(filepath.Join(dir, "presets"))
	if err != nil {
		return nil, err
	}
	out := make([]Preset, 0, len(files))
	for _, f := range files {
		var p Preset
		if err := readJSON(f, &p); err != nil {
			return nil, err
		}
		rel := filepath.ToSlash(filepath.Join("presets", filepath.Base(f)))
		decVars, err := decryptVars(key, rel, p.Variables)
		if err != nil {
			return nil, err
		}
		p.Variables = decVars
		decDesc, err := decryptOptionalField(key, rel+":description", p.Description)
		if err != nil {
			return nil, err
		}
		p.Description = decDesc
		out = append(out, p)
	}
	return out, nil
}

func loadCollections(dir string, key []byte) ([]Collection, error) {
	files, err := listJSONFiles(filepath.Join(dir, "collections"))
	if err != nil {
		return nil, err
	}
	out := make([]Collection, 0, len(files))
	for _, f := range files {
		var col Collection
		if err := readJSON(f, &col); err != nil {
			return nil, err
		}
		rel := filepath.ToSlash(filepath.Join("collections", filepath.Base(f)))
		decVars, err := decryptVars(key, rel, col.Variables)
		if err != nil {
			return nil, err
		}
		col.Variables = decVars
		decHeaders, err := decryptKeyValues(key, rel, "headers", col.Headers)
		if err != nil {
			return nil, err
		}
		col.Headers = decHeaders
		decAuth, err := decryptAuthConfig(key, rel, col.Auth)
		if err != nil {
			return nil, err
		}
		col.Auth = decAuth
		out = append(out, col)
	}
	return out, nil
}

func loadRequests(dir string, key []byte) ([]Request, error) {
	files, err := listJSONFiles(filepath.Join(dir, "requests"))
	if err != nil {
		return nil, err
	}
	out := make([]Request, 0, len(files))
	for _, f := range files {
		var req Request
		if err := readJSON(f, &req); err != nil {
			return nil, err
		}
		rel := filepath.ToSlash(filepath.Join("requests", filepath.Base(f)))
		decHeaders, err := decryptKeyValues(key, rel, "headers", req.Headers)
		if err != nil {
			return nil, err
		}
		req.Headers = decHeaders
		decParams, err := decryptKeyValues(key, rel, "params", req.Params)
		if err != nil {
			return nil, err
		}
		req.Params = decParams
		decPathParams, err := decryptKeyValues(key, rel, "pathParams", req.PathParams)
		if err != nil {
			return nil, err
		}
		req.PathParams = decPathParams
		decAuth, err := decryptAuthConfig(key, rel, req.Auth)
		if err != nil {
			return nil, err
		}
		req.Auth = decAuth
		out = append(out, req)
	}
	return out, nil
}

type cachedSecret struct {
	plain string
	enc   string
}

func encryptOptionalField(key []byte, aad, plain, existing string) (string, error) {
	if plain == "" {
		return "", nil
	}
	if strings.HasPrefix(existing, encPrefix) {
		ct := strings.TrimPrefix(existing, encPrefix)
		if dec, err := Decrypt(key, ct, []byte(aad)); err == nil && string(dec) == plain {
			return existing, nil
		}
	}
	ct, err := Encrypt(key, []byte(plain), []byte(aad))
	if err != nil {
		return "", err
	}
	return encPrefix + ct, nil
}

func decryptOptionalField(key []byte, aad, stored string) (string, error) {
	if !strings.HasPrefix(stored, encPrefix) {
		return stored, nil
	}
	ct := strings.TrimPrefix(stored, encPrefix)
	dec, err := Decrypt(key, ct, []byte(aad))
	if err != nil {
		return "", err
	}
	return string(dec), nil
}

func takeCachedSecret(cache map[string][]cachedSecret, name, plain string) (string, bool) {
	entries := cache[name]
	for i, e := range entries {
		if subtle.ConstantTimeCompare([]byte(e.plain), []byte(plain)) == 1 {
			cache[name] = append(entries[:i], entries[i+1:]...)
			return e.enc, true
		}
	}
	return "", false
}

func encryptVars(key []byte, relPath string, vars []Variable, existing []Variable) ([]Variable, error) {
	prev := make(map[string][]cachedSecret)
	for _, ev := range existing {
		if ev.Secret && strings.HasPrefix(ev.Value, encPrefix) {
			ct := strings.TrimPrefix(ev.Value, encPrefix)
			plain, err := Decrypt(key, ct, []byte(relPath+":"+ev.Key))
			if err == nil {
				prev[ev.Key] = append(prev[ev.Key], cachedSecret{plain: string(plain), enc: ev.Value})
			}
		}
	}

	out := make([]Variable, len(vars))
	for i, v := range vars {
		out[i] = v
		if v.Secret && v.Value != "" {
			if enc, ok := takeCachedSecret(prev, v.Key, v.Value); ok {
				out[i].Value = enc
				continue
			}
			ct, err := Encrypt(key, []byte(v.Value), []byte(relPath+":"+v.Key))
			if err != nil {
				return nil, err
			}
			out[i].Value = encPrefix + ct
		}
	}
	return out, nil
}

func decryptVars(key []byte, relPath string, vars []Variable) ([]Variable, error) {
	out := make([]Variable, len(vars))
	for i, v := range vars {
		out[i] = v
		if v.Secret && strings.HasPrefix(v.Value, encPrefix) {
			ct := strings.TrimPrefix(v.Value, encPrefix)
			plain, err := Decrypt(key, ct, []byte(relPath+":"+v.Key))
			if err != nil {
				return nil, err
			}
			out[i].Value = string(plain)
		}
	}
	return out, nil
}

func encryptKeyValues(key []byte, relPath, section string, kvs []KeyValue, existing []KeyValue) ([]KeyValue, error) {
	if kvs == nil {
		return nil, nil
	}
	prev := make(map[string][]cachedSecret)
	for _, ekv := range existing {
		if ekv.Secret && strings.HasPrefix(ekv.Value, encPrefix) {
			ct := strings.TrimPrefix(ekv.Value, encPrefix)
			plain, err := Decrypt(key, ct, []byte(relPath+":"+section+":"+ekv.Key))
			if err == nil {
				prev[ekv.Key] = append(prev[ekv.Key], cachedSecret{plain: string(plain), enc: ekv.Value})
			}
		}
	}

	out := make([]KeyValue, len(kvs))
	for i, kv := range kvs {
		out[i] = kv
		if kv.Secret && kv.Value != "" && !strings.Contains(kv.Value, "{{") {
			if enc, ok := takeCachedSecret(prev, kv.Key, kv.Value); ok {
				out[i].Value = enc
				continue
			}
			ct, err := Encrypt(key, []byte(kv.Value), []byte(relPath+":"+section+":"+kv.Key))
			if err != nil {
				return nil, err
			}
			out[i].Value = encPrefix + ct
		}
	}
	return out, nil
}

func encryptAuthSecret(key []byte, aad, val, existing string) (string, error) {
	if val == "" || strings.Contains(val, "{{") {
		return val, nil
	}
	if strings.HasPrefix(existing, encPrefix) {
		ct := strings.TrimPrefix(existing, encPrefix)
		plain, err := Decrypt(key, ct, []byte(aad))
		if err == nil && subtle.ConstantTimeCompare(plain, []byte(val)) == 1 {
			return existing, nil
		}
	}
	ct, err := Encrypt(key, []byte(val), []byte(aad))
	if err != nil {
		return "", err
	}
	return encPrefix + ct, nil
}

func decryptAuthSecret(key []byte, aad, stored string) (string, error) {
	if !strings.HasPrefix(stored, encPrefix) {
		return stored, nil
	}
	ct := strings.TrimPrefix(stored, encPrefix)
	plain, err := Decrypt(key, ct, []byte(aad))
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

func encryptAuthConfig(key []byte, relPath string, auth, existing AuthConfig) (AuthConfig, error) {
	var err error
	auth.BearerToken, err = encryptAuthSecret(key, relPath+":auth", auth.BearerToken, existing.BearerToken)
	if err != nil {
		return auth, err
	}
	auth.BasicPassword, err = encryptAuthSecret(key, relPath+":auth:basic:password", auth.BasicPassword, existing.BasicPassword)
	if err != nil {
		return auth, err
	}
	return auth, nil
}

func decryptAuthConfig(key []byte, relPath string, auth AuthConfig) (AuthConfig, error) {
	var err error
	auth.BearerToken, err = decryptAuthSecret(key, relPath+":auth", auth.BearerToken)
	if err != nil {
		return auth, err
	}
	auth.BasicPassword, err = decryptAuthSecret(key, relPath+":auth:basic:password", auth.BasicPassword)
	if err != nil {
		return auth, err
	}
	return auth, nil
}

func decryptKeyValues(key []byte, relPath, section string, kvs []KeyValue) ([]KeyValue, error) {
	if kvs == nil {
		return nil, nil
	}
	out := make([]KeyValue, len(kvs))
	for i, kv := range kvs {
		out[i] = kv
		if kv.Secret && strings.HasPrefix(kv.Value, encPrefix) {
			ct := strings.TrimPrefix(kv.Value, encPrefix)
			plain, err := Decrypt(key, ct, []byte(relPath+":"+section+":"+kv.Key))
			if err != nil {
				return nil, err
			}
			out[i].Value = string(plain)
		}
	}
	return out, nil
}

func listJSONFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			files = append(files, filepath.Join(dir, e.Name()))
		}
	}
	sort.Strings(files)
	return files, nil
}

func readJSON(path string, dst any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, dst)
}

func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if existing, err := os.ReadFile(path); err == nil && bytes.Equal(existing, data) {
		return nil
	}
	return os.WriteFile(path, data, 0o600)
}

func sanitizeID(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if r == ' ' {
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return newRandomID("item")
	}
	return b.String()
}

// SeedStarterWorkspace populates an unlocked workspace with a small starter
// environment, collection, and two sample requests so new users can send right away.
func SeedStarterWorkspace(dir string, ks *KeyStore) (*WorkspaceSnapshot, error) {
	if !ks.IsUnlocked() {
		return nil, ErrVaultLocked
	}
	if err := SaveEnvironment(dir, Environment{
		ID:    "env-dev",
		Name:  "dev",
		Color: "green",
		Variables: []Variable{
			{Key: "baseUrl", Value: "https://httpbin.org"},
		},
	}, ks); err != nil {
		return nil, err
	}
	if err := SaveCollection(dir, Collection{
		ID:   "col-getting-started",
		Name: "Getting Started",
		Headers: []KeyValue{
			{Key: "X-Client", Value: "pendulum-starter", Enabled: true},
		},
	}, ks); err != nil {
		return nil, err
	}
	if err := SaveRequest(dir, Request{
		ID:           "req-starter-get",
		CollectionID: "col-getting-started",
		Name:         "GET Example",
		Method:       "GET",
		URL:          "{{baseUrl}}/get",
		Params: []KeyValue{
			{Key: "hello", Value: "pendulum", Enabled: true},
		},
		Auth: AuthConfig{Type: "none"},
		Body: BodyConfig{Mode: "none"},
	}, ks); err != nil {
		return nil, err
	}
	if err := SaveRequest(dir, Request{
		ID:           "req-starter-post",
		CollectionID: "col-getting-started",
		Name:         "POST JSON Example",
		Method:       "POST",
		URL:          "{{baseUrl}}/post",
		Auth:         AuthConfig{Type: "none"},
		Body: BodyConfig{
			Mode: "json",
			Text: "{\n  \"workspace\": \"pendulum\"\n}",
		},
	}, ks); err != nil {
		return nil, err
	}
	return LoadWorkspace(dir, ks)
}

func newRandomID(prefix string) string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%x", prefix, b)
}
