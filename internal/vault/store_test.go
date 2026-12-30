package vault

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHybridWorkspaceRoundTripAndEncryption(t *testing.T) {
	dir := t.TempDir()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	snap, err := InitWorkspace(dir, "Billing", "correct-horse-battery", ks)
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	if snap.Manifest.SchemaVersion != CurrentSchemaVersion {
		t.Fatalf("unexpected schemaVersion: %d", snap.Manifest.SchemaVersion)
	}
	if len(snap.Environments) != 0 || len(snap.Presets) != 0 || len(snap.Requests) != 0 {
		t.Fatalf("expected clean empty workspace on init")
	}

	// Save an environment with a secret variable.
	if err := SaveEnvironment(dir, Environment{
		ID:    "dev",
		Name:  "dev",
		Color: "green",
		Variables: []Variable{
			{Key: "apiToken", Value: "dev_tok_example", Secret: true},
		},
	}, ks); err != nil {
		t.Fatalf("SaveEnvironment: %v", err)
	}

	// Verify secret values are encrypted on disk, while keys remain readable in Git.
	rawDev, err := os.ReadFile(filepath.Join(dir, "envs", "dev.json"))
	if err != nil {
		t.Fatalf("read envs/dev.json: %v", err)
	}
	text := string(rawDev)
	if !strings.Contains(text, `"apiToken"`) {
		t.Fatalf("expected variable key to remain readable on disk: %s", text)
	}
	if strings.Contains(text, "dev_tok_example") {
		t.Fatalf("expected secret value to be encrypted on disk: %s", text)
	}
	if !strings.Contains(text, encPrefix) {
		t.Fatalf("expected encrypted payload prefix %q on disk", encPrefix)
	}

	// Lock and verify wrong password fails.
	ks.Lock()
	if _, err := UnlockWorkspace(dir, "wrong-password", ks); err == nil {
		t.Fatal("expected unlock to fail with wrong password")
	}

	// Unlock with right password and verify secret decrypted back.
	reloaded, err := UnlockWorkspace(dir, "correct-horse-battery", ks)
	if err != nil {
		t.Fatalf("UnlockWorkspace: %v", err)
	}
	var foundToken string
	for _, env := range reloaded.Environments {
		if env.ID == "dev" {
			for _, v := range env.Variables {
				if v.Key == "apiToken" {
					foundToken = v.Value
				}
			}
		}
	}
	if foundToken != "dev_tok_example" {
		t.Fatalf("expected decrypted apiToken, got %q", foundToken)
	}

	// Verify Collection secret variables and raw bearer token are encrypted on disk and decrypted on load.
	if err := SaveCollection(dir, Collection{
		ID:   "payments",
		Name: "Payments API",
		Variables: []Variable{
			{Key: "colSecret", Value: "col_secret_42", Secret: true},
		},
		Headers: []KeyValue{
			{Key: "X-Service", Value: "payments", Enabled: true},
		},
		Auth: AuthConfig{
			Type:        "bearer",
			BearerToken: "raw_col_bearer_99",
		},
		TimeoutMs: 12000,
	}, ks); err != nil {
		t.Fatalf("SaveCollection: %v", err)
	}

	rawCol, err := os.ReadFile(filepath.Join(dir, "collections", "payments.json"))
	if err != nil {
		t.Fatalf("read collections/payments.json: %v", err)
	}
	colText := string(rawCol)
	if strings.Contains(colText, "col_secret_42") || strings.Contains(colText, "raw_col_bearer_99") {
		t.Fatalf("expected collection secrets to be encrypted on disk: %s", colText)
	}

	reloaded2, err := LoadWorkspace(dir, ks)
	if err != nil {
		t.Fatalf("LoadWorkspace: %v", err)
	}
	if len(reloaded2.Collections) != 1 {
		t.Fatalf("expected 1 collection, got %d", len(reloaded2.Collections))
	}
	c := reloaded2.Collections[0]
	if c.Variables[0].Value != "col_secret_42" || c.Auth.BearerToken != "raw_col_bearer_99" || c.TimeoutMs != 12000 {
		t.Fatalf("unexpected decrypted collection: %+v", c)
	}

	if err := ChangeMasterPassword(dir, "wrong-pw", "new-password-123", ks); err == nil {
		t.Fatal("expected ChangeMasterPassword with wrong current password to fail")
	}
	if err := ChangeMasterPassword(dir, "correct-horse-battery", "new-password-123", ks); err != nil {
		t.Fatalf("ChangeMasterPassword: %v", err)
	}
	ks.Lock()
	if _, err := UnlockWorkspace(dir, "correct-horse-battery", ks); err == nil {
		t.Fatal("expected old password to fail after ChangeMasterPassword")
	}
	rotated, err := UnlockWorkspace(dir, "new-password-123", ks)
	if err != nil {
		t.Fatalf("UnlockWorkspace with new password: %v", err)
	}
	if len(rotated.Collections) != 1 || rotated.Collections[0].Variables[0].Value != "col_secret_42" || rotated.Collections[0].Auth.BearerToken != "raw_col_bearer_99" {
		t.Fatalf("expected rotated collection secrets intact, got: %+v", rotated.Collections)
	}
}

func TestKeyStoreAutoLockTimerAndCancel(t *testing.T) {
	ks := NewKeyStore(50 * time.Millisecond)
	lockedCh := make(chan struct{}, 2)
	ks.SetOnLock(func() {
		lockedCh <- struct{}{}
	})

	key := []byte("01234567890123456789012345678901")
	ks.Unlock(key)

	// Touch extends the deadline.
	time.Sleep(30 * time.Millisecond)
	ks.Touch()
	time.Sleep(30 * time.Millisecond)
	if !ks.IsUnlocked() {
		t.Fatal("expected KeyStore to remain unlocked after Touch()")
	}

	// Wait for idle auto-lock timer to fire and proactively wipe key bytes.
	select {
	case <-lockedCh:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("expected onAutoLock callback to fire")
	}

	if ks.IsUnlocked() {
		t.Fatal("expected KeyStore to be locked after idle timeout")
	}
	if _, err := ks.KeyCopy(); err != ErrVaultLocked {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}
	ks.mu.RLock()
	if ks.key != nil {
		ks.mu.RUnlock()
		t.Fatal("expected ks.key to be wiped and nil after auto-lock")
	}
	ks.mu.RUnlock()

	// Manual Lock cancels timer and does not fire onAutoLock.
	ks.Unlock(key)
	ks.Lock()
	select {
	case <-lockedCh:
		t.Fatal("did not expect onAutoLock callback on manual Lock()")
	case <-time.After(100 * time.Millisecond):
	}
}

func TestSecretKeyValueRoundTripAndRotation(t *testing.T) {
	dir := t.TempDir()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	if _, err := InitWorkspace(dir, "SecretsWS", "pw-one", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	if err := SaveCollection(dir, Collection{
		ID:   "svc",
		Name: "Service",
		Headers: []KeyValue{
			{Key: "X-API-Key", Value: "col_kv_secret_123", Enabled: true, Secret: true},
			{Key: "X-Tpl", Value: "{{colToken}}", Enabled: true, Secret: true},
		},
	}, ks); err != nil {
		t.Fatalf("SaveCollection: %v", err)
	}

	if err := SaveRequest(dir, Request{
		ID:           "r1",
		CollectionID: "svc",
		Name:         "Req 1",
		Method:       "GET",
		URL:          "https://api.example.com/items/:token",
		Headers: []KeyValue{
			{Key: "X-Req-Secret", Value: "req_hdr_secret_456", Enabled: true, Secret: true},
			{Key: "X-Req-Tpl", Value: "{{hdrToken}}", Enabled: true, Secret: true},
		},
		Params: []KeyValue{
			{Key: "api_key", Value: "req_param_secret_789", Enabled: true, Secret: true},
		},
		PathParams: []KeyValue{
			{Key: "token", Value: "req_path_secret_000", Enabled: true, Secret: true},
		},
	}, ks); err != nil {
		t.Fatalf("SaveRequest: %v", err)
	}

	rawCol, err := os.ReadFile(filepath.Join(dir, "collections", "svc.json"))
	if err != nil {
		t.Fatalf("read collection: %v", err)
	}
	colText := string(rawCol)
	if strings.Contains(colText, "col_kv_secret_123") {
		t.Fatalf("expected collection secret header encrypted on disk: %s", colText)
	}
	if !strings.Contains(colText, "{{colToken}}") {
		t.Fatalf("expected template reference preserved in collection header: %s", colText)
	}

	rawReq, err := os.ReadFile(filepath.Join(dir, "requests", "r1.json"))
	if err != nil {
		t.Fatalf("read request: %v", err)
	}
	reqText := string(rawReq)
	for _, secret := range []string{"req_hdr_secret_456", "req_param_secret_789", "req_path_secret_000"} {
		if strings.Contains(reqText, secret) {
			t.Fatalf("expected secret %q encrypted on disk: %s", secret, reqText)
		}
	}
	if !strings.Contains(reqText, "{{hdrToken}}") {
		t.Fatalf("expected template reference preserved in request header: %s", reqText)
	}

	// Verify decrypt on load.
	snap, err := LoadWorkspace(dir, ks)
	if err != nil {
		t.Fatalf("LoadWorkspace: %v", err)
	}
	if snap.Collections[0].Headers[0].Value != "col_kv_secret_123" {
		t.Fatalf("unexpected decrypted collection header: %+v", snap.Collections[0].Headers)
	}
	r := snap.Requests[0]
	if r.Headers[0].Value != "req_hdr_secret_456" ||
		r.Params[0].Value != "req_param_secret_789" ||
		r.PathParams[0].Value != "req_path_secret_000" {
		t.Fatalf("unexpected decrypted request KeyValues: %+v", r)
	}

	// Verify survives ChangeMasterPassword.
	if err := ChangeMasterPassword(dir, "pw-one", "pw-two", ks); err != nil {
		t.Fatalf("ChangeMasterPassword: %v", err)
	}
	ks.Lock()
	rotated, err := UnlockWorkspace(dir, "pw-two", ks)
	if err != nil {
		t.Fatalf("UnlockWorkspace after rotation: %v", err)
	}
	if rotated.Collections[0].Headers[0].Value != "col_kv_secret_123" {
		t.Fatalf("expected collection secret header intact after rotation")
	}
	rr := rotated.Requests[0]
	if rr.Headers[0].Value != "req_hdr_secret_456" ||
		rr.Params[0].Value != "req_param_secret_789" ||
		rr.PathParams[0].Value != "req_path_secret_000" {
		t.Fatalf("expected request secret KeyValues intact after rotation: %+v", rr)
	}
}

func TestStableCiphertextsAcrossSaves(t *testing.T) {
	dir := t.TempDir()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	if _, err := InitWorkspace(dir, "StableWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	// Globals
	if err := SaveGlobals(dir, []Variable{
		{Key: "sec", Value: "global-secret", Secret: true},
		{Key: "plain", Value: "v1"},
	}, ks); err != nil {
		t.Fatalf("SaveGlobals 1: %v", err)
	}
	var g1 []Variable
	_ = readJSON(filepath.Join(dir, "globals.json"), &g1)
	if err := SaveGlobals(dir, []Variable{
		{Key: "sec", Value: "global-secret", Secret: true},
		{Key: "plain", Value: "v2"},
	}, ks); err != nil {
		t.Fatalf("SaveGlobals 2: %v", err)
	}
	var g2 []Variable
	_ = readJSON(filepath.Join(dir, "globals.json"), &g2)
	if g1[0].Value != g2[0].Value {
		t.Fatalf("expected unchanged global secret ciphertext to stay stable")
	}

	// Environment
	if err := SaveEnvironment(dir, Environment{
		ID:   "dev",
		Name: "dev",
		Variables: []Variable{
			{Key: "token", Value: "env-secret-1", Secret: true},
			{Key: "baseUrl", Value: "https://a.example.com"},
		},
	}, ks); err != nil {
		t.Fatalf("SaveEnvironment 1: %v", err)
	}
	var e1, e2, e3 Environment
	_ = readJSON(filepath.Join(dir, "envs", "dev.json"), &e1)
	if err := SaveEnvironment(dir, Environment{
		ID:   "dev",
		Name: "dev",
		Variables: []Variable{
			{Key: "token", Value: "env-secret-1", Secret: true},
			{Key: "baseUrl", Value: "https://b.example.com"},
		},
	}, ks); err != nil {
		t.Fatalf("SaveEnvironment 2: %v", err)
	}
	_ = readJSON(filepath.Join(dir, "envs", "dev.json"), &e2)
	if e1.Variables[0].Value != e2.Variables[0].Value {
		t.Fatalf("expected unchanged env secret ciphertext to stay stable")
	}
	if err := SaveEnvironment(dir, Environment{
		ID:   "dev",
		Name: "dev",
		Variables: []Variable{
			{Key: "token", Value: "env-secret-2", Secret: true},
			{Key: "baseUrl", Value: "https://b.example.com"},
		},
	}, ks); err != nil {
		t.Fatalf("SaveEnvironment 3: %v", err)
	}
	_ = readJSON(filepath.Join(dir, "envs", "dev.json"), &e3)
	if e2.Variables[0].Value == e3.Variables[0].Value {
		t.Fatalf("expected modified env secret to produce a new ciphertext")
	}

	// Preset
	if err := SavePreset(dir, Preset{
		ID:   "p1",
		Name: "p1",
		Variables: []Variable{
			{Key: "pSec", Value: "preset-secret", Secret: true},
			{Key: "pPlain", Value: "a"},
		},
	}, ks); err != nil {
		t.Fatalf("SavePreset 1: %v", err)
	}
	var p1, p2 Preset
	_ = readJSON(filepath.Join(dir, "presets", "p1.json"), &p1)
	if err := SavePreset(dir, Preset{
		ID:   "p1",
		Name: "p1",
		Variables: []Variable{
			{Key: "pSec", Value: "preset-secret", Secret: true},
			{Key: "pPlain", Value: "b"},
		},
	}, ks); err != nil {
		t.Fatalf("SavePreset 2: %v", err)
	}
	_ = readJSON(filepath.Join(dir, "presets", "p1.json"), &p2)
	if p1.Variables[0].Value != p2.Variables[0].Value {
		t.Fatalf("expected unchanged preset secret ciphertext to stay stable")
	}

	// Collection
	if err := SaveCollection(dir, Collection{
		ID:        "col1",
		Name:      "Col 1",
		Variables: []Variable{{Key: "cSec", Value: "col-secret", Secret: true}},
		Headers:   []KeyValue{{Key: "X-Key", Value: "col-hdr", Enabled: true, Secret: true}},
		Auth:      AuthConfig{Type: "bearer", BearerToken: "col-bearer"},
	}, ks); err != nil {
		t.Fatalf("SaveCollection 1: %v", err)
	}
	var c1, c2 Collection
	_ = readJSON(filepath.Join(dir, "collections", "col1.json"), &c1)
	if err := SaveCollection(dir, Collection{
		ID:        "col1",
		Name:      "Col 1 Renamed",
		Variables: []Variable{{Key: "cSec", Value: "col-secret", Secret: true}},
		Headers:   []KeyValue{{Key: "X-Key", Value: "col-hdr", Enabled: true, Secret: true}},
		Auth:      AuthConfig{Type: "bearer", BearerToken: "col-bearer"},
	}, ks); err != nil {
		t.Fatalf("SaveCollection 2: %v", err)
	}
	_ = readJSON(filepath.Join(dir, "collections", "col1.json"), &c2)
	if c1.Variables[0].Value != c2.Variables[0].Value ||
		c1.Headers[0].Value != c2.Headers[0].Value ||
		c1.Auth.BearerToken != c2.Auth.BearerToken {
		t.Fatalf("expected unchanged collection secrets to stay stable")
	}

	// Request
	req := Request{
		ID:      "r1",
		Name:    "Req 1",
		Method:  "GET",
		URL:     "https://api.example.com",
		Headers: []KeyValue{{Key: "X-H", Value: "h-sec", Enabled: true, Secret: true}},
		Params:  []KeyValue{{Key: "q", Value: "p-sec", Enabled: true, Secret: true}},
		Auth:    AuthConfig{Type: "bearer", BearerToken: "req-bearer"},
	}
	if err := SaveRequest(dir, req, ks); err != nil {
		t.Fatalf("SaveRequest 1: %v", err)
	}
	var r1, r2 Request
	_ = readJSON(filepath.Join(dir, "requests", "r1.json"), &r1)
	req.Name = "Req 1 Renamed"
	if err := SaveRequest(dir, req, ks); err != nil {
		t.Fatalf("SaveRequest 2: %v", err)
	}
	_ = readJSON(filepath.Join(dir, "requests", "r1.json"), &r2)
	if r1.Headers[0].Value != r2.Headers[0].Value ||
		r1.Params[0].Value != r2.Params[0].Value ||
		r1.Auth.BearerToken != r2.Auth.BearerToken {
		t.Fatalf("expected unchanged request secrets to stay stable")
	}

	// Password rotation still re-encrypts every secret with the new key.
	if err := ChangeMasterPassword(dir, "pw1", "pw2", ks); err != nil {
		t.Fatalf("ChangeMasterPassword: %v", err)
	}
	var r3 Request
	rawR3, _ := os.ReadFile(filepath.Join(dir, "requests", "r1.json"))
	_ = json.Unmarshal(rawR3, &r3)
	if r2.Auth.BearerToken == r3.Auth.BearerToken {
		t.Fatalf("expected password rotation to re-encrypt bearer token")
	}
}

func TestDuplicateSecretKeysDoNotReuseNonce(t *testing.T) {
	dir := t.TempDir()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()
	if _, err := InitWorkspace(dir, "DupWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	vars := []Variable{
		{Key: "dup", Value: "same", Secret: true},
		{Key: "dup", Value: "same", Secret: true},
	}
	if err := SaveGlobals(dir, vars, ks); err != nil {
		t.Fatalf("SaveGlobals 1: %v", err)
	}
	if err := SaveGlobals(dir, vars, ks); err != nil {
		t.Fatalf("SaveGlobals 2: %v", err)
	}
	var disk []Variable
	_ = readJSON(filepath.Join(dir, "globals.json"), &disk)
	if len(disk) != 2 || disk[0].Value == disk[1].Value {
		t.Fatalf("expected distinct ciphertexts for duplicate keys, got %+v", disk)
	}
}

func TestWorkspaceFingerprintAndRemoveFiles(t *testing.T) {
	dir := t.TempDir()
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()
	if _, err := InitWorkspace(dir, "FpWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	fp1, err := WorkspaceFingerprint(dir)
	if err != nil || fp1 == "" {
		t.Fatalf("WorkspaceFingerprint 1: err=%v fp=%q", err, fp1)
	}
	// No-op save keeps fingerprint identical.
	if err := SaveGlobals(dir, []Variable{}, ks); err != nil {
		t.Fatalf("SaveGlobals: %v", err)
	}
	fp2, err := WorkspaceFingerprint(dir)
	if err != nil || fp1 != fp2 {
		t.Fatalf("expected unchanged fingerprint across no-op save: %q vs %q (err=%v)", fp1, fp2, err)
	}

	// External add changes fingerprint.
	if err := SaveRequest(dir, Request{ID: "req1", Name: "R1", Method: "GET", URL: "https://example.com"}, ks); err != nil {
		t.Fatalf("SaveRequest: %v", err)
	}
	fp3, err := WorkspaceFingerprint(dir)
	if err != nil || fp3 == fp2 {
		t.Fatalf("expected fingerprint to change after adding request")
	}

	// External edit changes fingerprint.
	reqPath := filepath.Join(dir, "requests", "req1.json")
	raw, _ := os.ReadFile(reqPath)
	_ = os.WriteFile(reqPath, append(raw, ' '), 0o600)
	fp4, err := WorkspaceFingerprint(dir)
	if err != nil || fp4 == fp3 {
		t.Fatalf("expected fingerprint to change after external edit")
	}

	// External delete changes fingerprint.
	_ = os.Remove(reqPath)
	fp5, err := WorkspaceFingerprint(dir)
	if err != nil || fp5 == fp4 {
		t.Fatalf("expected fingerprint to change after delete")
	}

	// RemoveWorkspaceFiles preserves unrelated files.
	unrelated := filepath.Join(dir, "README.txt")
	if err := os.WriteFile(unrelated, []byte("keep me"), 0o644); err != nil {
		t.Fatalf("write unrelated: %v", err)
	}
	if err := RemoveWorkspaceFiles(dir); err != nil {
		t.Fatalf("RemoveWorkspaceFiles: %v", err)
	}
	if WorkspaceExists(dir) {
		t.Fatal("expected manifest.json removed")
	}
	if data, err := os.ReadFile(unrelated); err != nil || string(data) != "keep me" {
		t.Fatalf("expected unrelated file preserved, err=%v data=%q", err, string(data))
	}

	// RemoveWorkspaceFiles deletes an isolated workspace directory completely.
	iso := filepath.Join(t.TempDir(), "isolated")
	if _, err := InitWorkspace(iso, "Iso", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace isolated: %v", err)
	}
	if err := RemoveWorkspaceFiles(iso); err != nil {
		t.Fatalf("RemoveWorkspaceFiles isolated: %v", err)
	}
	if _, err := os.Stat(iso); !os.IsNotExist(err) {
		t.Fatalf("expected isolated directory removed, err=%v", err)
	}
}

func TestSuggestAndExpandWorkspacePath(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("AppData", home)

	p1, err := SuggestWorkspaceDir("My API")
	if err != nil || !strings.HasSuffix(p1, filepath.Join("pendulum", "workspaces", "my-api")) {
		t.Fatalf("unexpected SuggestWorkspaceDir: %q (err=%v)", p1, err)
	}
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()
	if _, err := InitWorkspace(p1, "My API", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	p2, err := SuggestWorkspaceDir("My API")
	if err != nil || p2 == p1 {
		t.Fatalf("expected collision-free suggested path, got p1=%q p2=%q (err=%v)", p1, p2, err)
	}

	exp, err := ExpandWorkspacePath("~/repos/api")
	if err != nil || exp != filepath.Join(home, "repos", "api") {
		t.Fatalf("unexpected ExpandWorkspacePath: %q (err=%v)", exp, err)
	}
	if _, err := ExpandWorkspacePath("   "); err == nil {
		t.Fatal("expected error for empty workspace path")
	}
}

func TestRenameWorkspace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ws")
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	if _, err := InitWorkspace(dir, "Original", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	if _, err := RenameWorkspace(dir, "   ", ks); err == nil {
		t.Fatal("expected empty workspace name to fail")
	}

	m, err := RenameWorkspace(dir, "  Renamed API  ", ks)
	if err != nil {
		t.Fatalf("RenameWorkspace: %v", err)
	}
	if m.Name != "Renamed API" {
		t.Fatalf("expected renamed manifest name, got %q", m.Name)
	}

	var onDisk Manifest
	if err := readJSON(filepath.Join(dir, "manifest.json"), &onDisk); err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if onDisk.Name != "Renamed API" {
		t.Fatalf("expected manifest.json name updated, got %q", onDisk.Name)
	}

	ks.Lock()
	if _, err := RenameWorkspace(dir, "While Locked", ks); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}
}

func TestWorkspaceSettingsEncryptPresetDescriptions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ws")
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	if _, err := InitWorkspace(dir, "SecureWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	pWithDesc := Preset{ID: "p1", Name: "With Desc", Description: "Internal customer note"}
	pEmpty := Preset{ID: "p2", Name: "Empty Desc", Description: ""}
	if err := SavePreset(dir, pWithDesc, ks); err != nil {
		t.Fatalf("SavePreset p1: %v", err)
	}
	if err := SavePreset(dir, pEmpty, ks); err != nil {
		t.Fatalf("SavePreset p2: %v", err)
	}

	// Default is plaintext on disk.
	var diskP1 Preset
	if err := readJSON(filepath.Join(dir, "presets", "p1.json"), &diskP1); err != nil {
		t.Fatalf("read p1: %v", err)
	}
	if diskP1.Description != "Internal customer note" {
		t.Fatalf("expected plaintext description by default, got %q", diskP1.Description)
	}

	// Enable encryption -> rewrites p1 description as enc:v1:, leaves empty p2 empty.
	m, err := UpdateWorkspaceSettings(dir, WorkspaceSettings{EncryptPresetDescriptions: true}, ks)
	if err != nil || !m.Settings.EncryptPresetDescriptions {
		t.Fatalf("UpdateWorkspaceSettings enable: err=%v m=%+v", err, m)
	}
	if err := readJSON(filepath.Join(dir, "presets", "p1.json"), &diskP1); err != nil {
		t.Fatalf("read p1 encrypted: %v", err)
	}
	if !strings.HasPrefix(diskP1.Description, encPrefix) {
		t.Fatalf("expected encrypted description, got %q", diskP1.Description)
	}
	var diskP2 Preset
	if err := readJSON(filepath.Join(dir, "presets", "p2.json"), &diskP2); err != nil {
		t.Fatalf("read p2: %v", err)
	}
	if diskP2.Description != "" {
		t.Fatalf("expected empty description untouched, got %q", diskP2.Description)
	}

	// Re-saving unchanged description keeps exact same ciphertext.
	firstCipher := diskP1.Description
	if err := SavePreset(dir, pWithDesc, ks); err != nil {
		t.Fatalf("SavePreset p1 again: %v", err)
	}
	if err := readJSON(filepath.Join(dir, "presets", "p1.json"), &diskP1); err != nil {
		t.Fatalf("read p1 stable: %v", err)
	}
	if diskP1.Description != firstCipher {
		t.Fatalf("expected stable ciphertext on unchanged re-save")
	}

	// LoadWorkspace decrypts description cleanly.
	snap, err := LoadWorkspace(dir, ks)
	if err != nil {
		t.Fatalf("LoadWorkspace: %v", err)
	}
	var gotDesc string
	for _, p := range snap.Presets {
		if p.ID == "p1" {
			gotDesc = p.Description
		}
	}
	if gotDesc != "Internal customer note" {
		t.Fatalf("expected decrypted description, got %q", gotDesc)
	}

	// Password rotation preserves decryptable preset description.
	if err := ChangeMasterPassword(dir, "pw1", "pw2", ks); err != nil {
		t.Fatalf("ChangeMasterPassword: %v", err)
	}
	if err := readJSON(filepath.Join(dir, "presets", "p1.json"), &diskP1); err != nil {
		t.Fatalf("read p1 after rotation: %v", err)
	}
	if !strings.HasPrefix(diskP1.Description, encPrefix) || diskP1.Description == firstCipher {
		t.Fatalf("expected re-encrypted description after password rotation, got %q", diskP1.Description)
	}
	snap2, err := LoadWorkspace(dir, ks)
	if err != nil {
		t.Fatalf("LoadWorkspace after rotation: %v", err)
	}
	for _, p := range snap2.Presets {
		if p.ID == "p1" && p.Description != "Internal customer note" {
			t.Fatalf("expected decrypted description after rotation, got %q", p.Description)
		}
	}

	// Disabling rewrites description back to plaintext.
	if _, err := UpdateWorkspaceSettings(dir, WorkspaceSettings{EncryptPresetDescriptions: false}, ks); err != nil {
		t.Fatalf("UpdateWorkspaceSettings disable: %v", err)
	}
	if err := readJSON(filepath.Join(dir, "presets", "p1.json"), &diskP1); err != nil {
		t.Fatalf("read p1 plaintext: %v", err)
	}
	if diskP1.Description != "Internal customer note" {
		t.Fatalf("expected plaintext description after disabling, got %q", diskP1.Description)
	}

	// Locked vault rejects update.
	ks.Lock()
	if _, err := UpdateWorkspaceSettings(dir, WorkspaceSettings{EncryptPresetDescriptions: true}, ks); !errors.Is(err, ErrVaultLocked) {
		t.Fatalf("expected ErrVaultLocked, got %v", err)
	}
}

func TestAuthConfigEncryptionAndStability(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ws-auth")
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	if _, err := InitWorkspace(dir, "AuthWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	col := Collection{
		ID:   "c-basic",
		Name: "Basic Col",
		Auth: AuthConfig{
			Type:          "basic",
			BasicUsername: "alice",
			BasicPassword: "super-basic-password",
		},
	}
	reqTmpl := Request{
		ID:     "r-tmpl",
		Name:   "Template Req",
		Method: "GET",
		URL:    "https://example.com",
		Auth: AuthConfig{
			Type:          "basic",
			BasicUsername: "bob",
			BasicPassword: "{{basicPass}}",
		},
	}
	if err := SaveCollection(dir, col, ks); err != nil {
		t.Fatalf("SaveCollection: %v", err)
	}
	if err := SaveRequest(dir, reqTmpl, ks); err != nil {
		t.Fatalf("SaveRequest template: %v", err)
	}

	var diskCol Collection
	var diskTmpl Request
	_ = readJSON(filepath.Join(dir, "collections", "c-basic.json"), &diskCol)
	_ = readJSON(filepath.Join(dir, "requests", "r-tmpl.json"), &diskTmpl)

	if !strings.HasPrefix(diskCol.Auth.BasicPassword, encPrefix) {
		t.Fatalf("expected BasicPassword encrypted, got %q", diskCol.Auth.BasicPassword)
	}
	if diskTmpl.Auth.BasicPassword != "{{basicPass}}" {
		t.Fatalf("expected template BasicPassword kept in plaintext, got %q", diskTmpl.Auth.BasicPassword)
	}

	// Re-saving unchanged values preserves exact ciphertexts.
	pwCipher := diskCol.Auth.BasicPassword
	if err := SaveCollection(dir, col, ks); err != nil {
		t.Fatalf("SaveCollection again: %v", err)
	}
	_ = readJSON(filepath.Join(dir, "collections", "c-basic.json"), &diskCol)
	if diskCol.Auth.BasicPassword != pwCipher {
		t.Fatal("expected stable auth ciphertexts on unchanged re-save")
	}

	// LoadWorkspace decrypts all auth fields; ChangeMasterPassword rotates them.
	if err := ChangeMasterPassword(dir, "pw1", "pw2", ks); err != nil {
		t.Fatalf("ChangeMasterPassword: %v", err)
	}
	snap, err := LoadWorkspace(dir, ks)
	if err != nil {
		t.Fatalf("LoadWorkspace: %v", err)
	}
	if len(snap.Collections) != 1 || snap.Collections[0].Auth.BasicPassword != "super-basic-password" {
		t.Fatalf("unexpected decrypted collection auth: %+v", snap.Collections)
	}
}

func TestCountWorkspaceEntities(t *testing.T) {
	empty := CountWorkspaceEntities(t.TempDir())
	if empty != (WorkspaceCounts{}) {
		t.Fatalf("expected zero counts for empty dir, got %+v", empty)
	}

	dir := filepath.Join(t.TempDir(), "ws-counts")
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()
	if _, err := InitWorkspace(dir, "CountsWS", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	if err := SaveCollection(dir, Collection{ID: "c1", Name: "Col1"}, ks); err != nil {
		t.Fatalf("SaveCollection: %v", err)
	}
	if err := SaveRequest(dir, Request{ID: "r1", Name: "R1", Method: "GET", URL: "https://example.com"}, ks); err != nil {
		t.Fatalf("SaveRequest r1: %v", err)
	}
	if err := SaveRequest(dir, Request{ID: "r2", Name: "R2", Method: "POST", URL: "https://example.com"}, ks); err != nil {
		t.Fatalf("SaveRequest r2: %v", err)
	}
	if err := SaveEnvironment(dir, Environment{ID: "e1", Name: "dev"}, ks); err != nil {
		t.Fatalf("SaveEnvironment: %v", err)
	}
	if err := SavePreset(dir, Preset{ID: "p1", Name: "Preset1"}, ks); err != nil {
		t.Fatalf("SavePreset: %v", err)
	}
	// Non-JSON file should be ignored.
	if err := os.WriteFile(filepath.Join(dir, "requests", "README.md"), []byte("ignore"), 0o644); err != nil {
		t.Fatalf("write non-json: %v", err)
	}

	got := CountWorkspaceEntities(dir)
	want := WorkspaceCounts{Requests: 2, Collections: 1, Environments: 1, Presets: 1}
	if got != want {
		t.Fatalf("CountWorkspaceEntities() = %+v, want %+v", got, want)
	}
}

func TestSeedStarterWorkspace(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ws-starter")
	ks := NewKeyStore(5 * time.Minute)
	defer ks.Lock()

	if _, err := InitWorkspace(dir, "Starter", "pw1", ks); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	snap, err := SeedStarterWorkspace(dir, ks)
	if err != nil {
		t.Fatalf("SeedStarterWorkspace: %v", err)
	}
	if len(snap.Environments) != 1 || snap.Environments[0].Name != "dev" {
		t.Fatalf("expected 1 dev environment, got %+v", snap.Environments)
	}
	if len(snap.Collections) != 1 || snap.Collections[0].Name != "Getting Started" {
		t.Fatalf("expected 1 Getting Started collection, got %+v", snap.Collections)
	}
	if len(snap.Requests) != 2 {
		t.Fatalf("expected 2 starter requests, got %+v", snap.Requests)
	}

	// Re-unlock and confirm everything decrypts and reloads cleanly.
	ks.Lock()
	reloaded, err := UnlockWorkspace(dir, "pw1", ks)
	if err != nil {
		t.Fatalf("UnlockWorkspace: %v", err)
	}
	if len(reloaded.Environments) != 1 || len(reloaded.Collections) != 1 || len(reloaded.Requests) != 2 {
		t.Fatalf("unexpected reloaded starter counts: %d/%d/%d", len(reloaded.Environments), len(reloaded.Collections), len(reloaded.Requests))
	}
}
