package bundle

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/olinone/pendulum/internal/vault"
)

func sampleSnapshot() *vault.WorkspaceSnapshot {
	return &vault.WorkspaceSnapshot{
		Manifest: vault.Manifest{
			WorkspaceID: "ws-1",
			Name:        "Billing API",
		},
		Globals: []vault.Variable{
			{Key: "globalSecret", Value: "g_secret_999", Secret: true},
			{Key: "region", Value: "eu-west-1", Secret: false},
		},
		Environments: []vault.Environment{
			{
				ID:   "dev",
				Name: "dev",
				Variables: []vault.Variable{
					{Key: "apiKey", Value: "env_secret_abc", Secret: true},
				},
			},
		},
		Collections: []vault.Collection{
			{
				ID:   "payments",
				Name: "Payments",
				Variables: []vault.Variable{
					{Key: "colSecret", Value: "col_secret_xyz", Secret: true},
				},
				Auth: vault.AuthConfig{Type: "bearer", BearerToken: "raw_col_tok"},
			},
			{
				ID:   "users",
				Name: "Users",
			},
		},
		Requests: []vault.Request{
			{
				ID:           "r1",
				CollectionID: "payments",
				Name:         "Charge",
				Method:       "POST",
				URL:          "https://api.example.com/charge",
				Auth:         vault.AuthConfig{Type: "bearer", BearerToken: "raw_req_tok"},
			},
			{
				ID:           "r2",
				CollectionID: "users",
				Name:         "List Users",
				Method:       "GET",
				URL:          "https://api.example.com/users",
			},
		},
	}
}

func TestExportModesAndCollectionFilter(t *testing.T) {
	snap := sampleSnapshot()

	res, err := Export(snap, ExportOptions{Mode: ModePlaceholders})
	if err != nil {
		t.Fatalf("Export placeholders: %v", err)
	}
	for _, secret := range []string{"g_secret_999", "env_secret_abc", "col_secret_xyz", "raw_col_tok", "raw_req_tok"} {
		if strings.Contains(res.Content, secret) {
			t.Fatalf("secret %q leaked in placeholders export", secret)
		}
	}
	if !strings.Contains(res.Content, "{{apiKey}}") || !strings.Contains(res.Content, "<REDACTED>") {
		t.Fatalf("expected placeholders/redacted markers in export: %s", res.Content)
	}

	rawRes, err := Export(snap, ExportOptions{CollectionID: "Payments", Mode: ModeRaw})
	if err != nil {
		t.Fatalf("Export raw collection: %v", err)
	}
	if !strings.Contains(rawRes.Content, "col_secret_xyz") || !strings.Contains(rawRes.Content, "raw_req_tok") {
		t.Fatalf("expected raw secrets in raw export")
	}
	if strings.Contains(rawRes.Content, "List Users") {
		t.Fatalf("expected only Payments collection requests, got Users request too")
	}

	encRes, err := Export(snap, ExportOptions{Mode: ModeEncrypted})
	if err != nil {
		t.Fatalf("Export encrypted: %v", err)
	}
	if !encRes.GeneratedPassphrase || encRes.Passphrase == "" {
		t.Fatalf("expected generated passphrase in encrypted export")
	}
	if strings.Contains(encRes.Content, "g_secret_999") {
		t.Fatalf("plaintext secret leaked in encrypted export")
	}

	var enc EncryptedBundle
	if err := json.Unmarshal([]byte(encRes.Content), &enc); err != nil {
		t.Fatalf("unmarshal EncryptedBundle: %v", err)
	}
	if _, err := DecryptPayload(&enc, "wrong-passphrase"); err == nil {
		t.Fatal("expected wrong passphrase to fail decryption")
	}
	dec, err := DecryptPayload(&enc, encRes.Passphrase)
	if err != nil {
		t.Fatalf("DecryptPayload: %v", err)
	}
	if dec.WorkspaceName != "Billing API" || len(dec.Requests) != 2 {
		t.Fatalf("unexpected decrypted payload: %+v", dec)
	}

	// Preset description redaction follows workspace setting on placeholder export.
	snap.Presets = []vault.Preset{{ID: "p1", Name: "Case", Description: "sensitive preset note"}}
	plainRes, err := Export(snap, ExportOptions{Mode: ModePlaceholders})
	if err != nil {
		t.Fatalf("Export placeholders plaintext desc: %v", err)
	}
	if !strings.Contains(plainRes.Content, "sensitive preset note") {
		t.Fatalf("expected plaintext preset description kept when setting off: %s", plainRes.Content)
	}
	snap.Manifest.Settings.EncryptPresetDescriptions = true
	redactedRes, err := Export(snap, ExportOptions{Mode: ModePlaceholders})
	if err != nil {
		t.Fatalf("Export placeholders redacted desc: %v", err)
	}
	if strings.Contains(redactedRes.Content, "sensitive preset note") {
		t.Fatalf("expected encrypted preset description redacted in placeholders export: %s", redactedRes.Content)
	}

	// Basic password values are scrubbed unless templated.
	snap.Requests = append(snap.Requests,
		vault.Request{
			ID:     "r-basic",
			Name:   "Basic",
			Method: "GET",
			URL:    "https://api.example.com",
			Auth:   vault.AuthConfig{Type: "basic", BasicUsername: "alice", BasicPassword: "raw_basic_pw"},
		},
		vault.Request{
			ID:     "r-basic-tmpl",
			Name:   "BasicTmpl",
			Method: "GET",
			URL:    "https://api.example.com",
			Auth:   vault.AuthConfig{Type: "basic", BasicUsername: "alice", BasicPassword: "{{basicPass}}"},
		},
	)
	authRes, err := Export(snap, ExportOptions{Mode: ModePlaceholders})
	if err != nil {
		t.Fatalf("Export placeholders auth: %v", err)
	}
	if strings.Contains(authRes.Content, "raw_basic_pw") {
		t.Fatalf("expected raw basic secret scrubbed: %s", authRes.Content)
	}
	if !strings.Contains(authRes.Content, "{{basicPass}}") {
		t.Fatalf("expected template basicPass preserved: %s", authRes.Content)
	}
}

func TestInspectParseAndImportBundle(t *testing.T) {
	if _, err := Inspect([]byte("not json")); !errors.Is(err, ErrInvalidBundle) {
		t.Fatalf("expected ErrInvalidBundle for invalid JSON, got %v", err)
	}
	if _, err := Inspect([]byte(`{"hello":"world"}`)); !errors.Is(err, ErrInvalidBundle) {
		t.Fatalf("expected ErrInvalidBundle for unrelated JSON, got %v", err)
	}

	src := &vault.WorkspaceSnapshot{
		Manifest: vault.Manifest{WorkspaceID: "ws-src", Name: "Team API"},
		Globals:  []vault.Variable{{Key: "globalKey", Value: "global-secret", Secret: true}},
		Environments: []vault.Environment{
			{ID: "env-1", Name: "prod", Color: "green", Variables: []vault.Variable{{Key: "baseUrl", Value: "https://api.example.com"}}},
		},
		Presets: []vault.Preset{
			{ID: "pre-1", Name: "Smoke", Variables: []vault.Variable{{Key: "flag", Value: "1"}}},
		},
		Collections: []vault.Collection{
			{ID: "col-1", Name: "Billing"},
		},
		Requests: []vault.Request{
			{ID: "req-1", CollectionID: "col-1", Name: "List", Method: "GET", URL: "{{baseUrl}}/invoices"},
		},
	}

	rawExp, err := Export(src, ExportOptions{Mode: ModeRaw})
	if err != nil {
		t.Fatalf("Export raw: %v", err)
	}
	insp, err := Inspect([]byte(rawExp.Content))
	if err != nil {
		t.Fatalf("Inspect raw: %v", err)
	}
	if insp.Encrypted || insp.WorkspaceName != "Team API" || insp.Requests != 1 || insp.Collections != 1 || insp.Environments != 1 || insp.Presets != 1 || insp.Globals != 1 {
		t.Fatalf("unexpected inspect result: %+v", insp)
	}
	parsedPlain, err := Parse([]byte(rawExp.Content), "")
	if err != nil {
		t.Fatalf("Parse raw: %v", err)
	}
	plainDir := filepath.Join(t.TempDir(), "ws-plain")
	ks := vault.NewKeyStore(5 * time.Minute)
	defer ks.Lock()
	importedPlain, err := ImportAsNewWorkspace(plainDir, "Imported Plain", "new-pw", parsedPlain, ks)
	if err != nil {
		t.Fatalf("ImportAsNewWorkspace plain: %v", err)
	}
	if importedPlain.Manifest.Name != "Imported Plain" || len(importedPlain.Requests) != 1 || len(importedPlain.Globals) != 1 || importedPlain.Globals[0].Value != "global-secret" {
		t.Fatalf("unexpected imported plain workspace: %+v", importedPlain)
	}

	encExp, err := Export(src, ExportOptions{Mode: ModeEncrypted, Passphrase: "bundle-secret"})
	if err != nil {
		t.Fatalf("Export encrypted: %v", err)
	}
	encInsp, err := Inspect([]byte(encExp.Content))
	if err != nil || !encInsp.Encrypted {
		t.Fatalf("expected encrypted inspect result, got %+v (err=%v)", encInsp, err)
	}
	if _, err := Parse([]byte(encExp.Content), ""); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for empty passphrase, got %v", err)
	}
	if _, err := Parse([]byte(encExp.Content), "wrong-pw"); !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for wrong passphrase, got %v", err)
	}
	parsedEnc, err := Parse([]byte(encExp.Content), "bundle-secret")
	if err != nil {
		t.Fatalf("Parse encrypted: %v", err)
	}
	encDir := filepath.Join(t.TempDir(), "ws-enc")
	ks2 := vault.NewKeyStore(5 * time.Minute)
	defer ks2.Lock()
	importedEnc, err := ImportAsNewWorkspace(encDir, "", "enc-ws-pw", parsedEnc, ks2)
	if err != nil {
		t.Fatalf("ImportAsNewWorkspace encrypted: %v", err)
	}
	if importedEnc.Manifest.Name != "Team API" || len(importedEnc.Collections) != 1 || len(importedEnc.Environments) != 1 || importedEnc.Globals[0].Value != "global-secret" {
		t.Fatalf("unexpected imported encrypted workspace: %+v", importedEnc)
	}
}

func TestExportPlaceholdersScrubsSecretParamsAndPathParams(t *testing.T) {
	snap := &vault.WorkspaceSnapshot{
		Manifest: vault.Manifest{Name: "API"},
		Requests: []vault.Request{
			{
				ID:     "get-item",
				Name:   "Get Item",
				Method: "GET",
				URL:    "https://api.example.com/items/:token",
				Params: []vault.KeyValue{
					{Key: "api_key", Value: "super-secret-query-key", Enabled: true, Secret: true},
					{Key: "templated", Value: "{{apiKey}}", Enabled: true, Secret: true},
					{Key: "page", Value: "1", Enabled: true, Secret: false},
				},
				PathParams: []vault.KeyValue{
					{Key: "token", Value: "super-secret-path-token", Enabled: true, Secret: true},
					{Key: "id", Value: "123", Enabled: true, Secret: false},
				},
			},
		},
	}

	res, err := Export(snap, ExportOptions{Mode: ModePlaceholders})
	if err != nil {
		t.Fatalf("Export placeholders: %v", err)
	}
	if strings.Contains(res.Content, "super-secret-query-key") {
		t.Fatalf("secret query param leaked in placeholders export:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "super-secret-path-token") {
		t.Fatalf("secret path param leaked in placeholders export:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "{{apiKey}}") {
		t.Fatalf("expected templated secret query param to remain intact:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, `"value": "1"`) || !strings.Contains(res.Content, `"value": "123"`) {
		t.Fatalf("expected non-secret params to remain intact:\n%s", res.Content)
	}
}

func TestImportRejectsPathTraversalIDs(t *testing.T) {
	for _, badID := range []string{"../manifest", "../../outside", `sub\file`, "a/b"} {
		payload := &Payload{
			Version: 1,
			Scope:   "workspace",
			Mode:    ModeRaw,
			Requests: []vault.Request{
				{ID: badID, Name: "Evil", Method: "GET", URL: "https://example.com"},
			},
		}
		dir := filepath.Join(t.TempDir(), "ws")
		ks := vault.NewKeyStore(5 * time.Minute)
		_, err := ImportAsNewWorkspace(dir, "Test", "pw", payload, ks)
		ks.Lock()
		if !errors.Is(err, vault.ErrInvalidEntityID) {
			t.Fatalf("id %q: expected ErrInvalidEntityID, got %v", badID, err)
		}
	}
}

func TestDecryptPayloadRejectsMalformedKDFWithoutPanic(t *testing.T) {
	raw := []byte(`{"version":1,"salt":"AAAAAAAAAAAAAAAAAAAAAA==","ciphertext":"BBBB","kdf":{}}`)
	_, err := Parse(raw, "any-passphrase")
	if !errors.Is(err, ErrDecryptFailed) {
		t.Fatalf("expected ErrDecryptFailed for malformed KDF, got %v", err)
	}
}
