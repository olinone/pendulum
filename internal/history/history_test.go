package history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/olinone/pendulum/internal/vault"
)

func TestEncryptedHistoryRoundTripCapAndReencrypt(t *testing.T) {
	dir := t.TempDir()
	wsID := "ws-history-test"

	oldKey := []byte("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	newKey := []byte("bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	ks := vault.NewKeyStore(5 * time.Minute)
	defer ks.Lock()
	ks.Unlock(oldKey)

	store, err := OpenInDir(dir, wsID, 3, ks)
	if err != nil {
		t.Fatalf("OpenInDir: %v", err)
	}
	if store.Exists() {
		t.Fatal("expected history file not to exist yet")
	}

	// Append 4 entries with cap=3 and verify oldest is dropped.
	for i := 1; i <= 4; i++ {
		if err := store.Append(Entry{
			ID:     fmt.Sprintf("e-%d", i),
			Method: "GET",
			URL:    fmt.Sprintf("https://api.example.com/item/%d", i),
			Body:   fmt.Sprintf("secret-body-%d", i),
			Status: 200,
		}); err != nil {
			t.Fatalf("Append %d: %v", i, err)
		}
	}

	if !store.Exists() {
		t.Fatal("expected history file to exist after Append")
	}

	raw, err := os.ReadFile(filepath.Join(dir, wsID+".json"))
	if err != nil {
		t.Fatalf("read history file: %v", err)
	}
	if strings.Contains(string(raw), "secret-body-4") || strings.Contains(string(raw), "api.example.com") {
		t.Fatalf("expected encrypted history on disk, got plaintext: %s", string(raw))
	}

	entries, err := store.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 3 entries due to cap, got %d", len(entries))
	}
	if entries[0].ID != "e-2" || entries[2].ID != "e-4" {
		t.Fatalf("unexpected ring buffer order: %+v", entries)
	}

	// Rotate key and re-encrypt via SaveAll.
	ks.Unlock(newKey)
	if err := store.SaveAll(entries); err != nil {
		t.Fatalf("SaveAll with new key: %v", err)
	}

	// Old key must fail to decrypt.
	ks.Unlock(oldKey)
	if _, err := store.List(); err == nil {
		t.Fatal("expected old key to fail decrypting re-encrypted history")
	}

	ks.Unlock(newKey)
	reloaded, err := store.List()
	if err != nil {
		t.Fatalf("List with new key: %v", err)
	}
	if len(reloaded) != 3 || reloaded[2].Body != "secret-body-4" {
		t.Fatalf("unexpected reloaded entries: %+v", reloaded)
	}
}

func TestHistoryLegacyPlaintextMigration(t *testing.T) {
	dir := t.TempDir()
	wsID := "ws-legacy"
	legacyPath := filepath.Join(dir, wsID+".json")
	legacyJSON := `[{"id":"old-1","method":"GET","url":"https://legacy.example/a","status":200}]`
	if err := os.WriteFile(legacyPath, []byte(legacyJSON), 0o600); err != nil {
		t.Fatalf("write legacy history: %v", err)
	}

	ks := vault.NewKeyStore(5 * time.Minute)
	defer ks.Lock()
	ks.Unlock([]byte("cccccccccccccccccccccccccccccccc"))

	store, err := OpenInDir(dir, wsID, 10, ks)
	if err != nil {
		t.Fatalf("OpenInDir: %v", err)
	}

	entries, err := store.List()
	if err != nil {
		t.Fatalf("List legacy: %v", err)
	}
	if len(entries) != 1 || entries[0].ID != "old-1" {
		t.Fatalf("unexpected legacy entries: %+v", entries)
	}

	if err := store.Append(Entry{ID: "new-2", Method: "POST", URL: "https://new.example/b", Status: 201}); err != nil {
		t.Fatalf("Append after legacy: %v", err)
	}

	raw, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatalf("read migrated history: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, `"encrypted": true`) {
		t.Fatalf("expected encrypted envelope after migration, got: %s", text)
	}
	if strings.Contains(text, "legacy.example") || strings.Contains(text, "new.example") {
		t.Fatalf("expected plaintext URLs encrypted after migration, got: %s", text)
	}

	reloaded, err := store.List()
	if err != nil || len(reloaded) != 2 || reloaded[0].ID != "old-1" || reloaded[1].ID != "new-2" {
		t.Fatalf("unexpected migrated entries: %+v (err=%v)", reloaded, err)
	}
}

func TestHistoryLockedAndNilKeyStoreError(t *testing.T) {
	dir := t.TempDir()
	wsID := "ws-locked"

	ks := vault.NewKeyStore(5 * time.Minute)
	ks.Unlock([]byte("dddddddddddddddddddddddddddddddd"))
	store, err := OpenInDir(dir, wsID, 10, ks)
	if err != nil {
		t.Fatalf("OpenInDir: %v", err)
	}
	if err := store.Append(Entry{ID: "e-1", Method: "GET", URL: "https://secret.example", Status: 200}); err != nil {
		t.Fatalf("Append: %v", err)
	}

	// Locked KeyStore must return ErrVaultLocked.
	ks.Lock()
	if _, err := store.List(); err != vault.ErrVaultLocked {
		t.Fatalf("expected ErrVaultLocked with locked KeyStore, got %v", err)
	}

	// Nil KeyStore must also return ErrVaultLocked.
	noKS, err := OpenInDir(dir, wsID, 10)
	if err != nil {
		t.Fatalf("OpenInDir nil ks: %v", err)
	}
	if _, err := noKS.List(); err != vault.ErrVaultLocked {
		t.Fatalf("expected ErrVaultLocked with nil KeyStore, got %v", err)
	}
}

func TestHistoryClearAndPlaintextMode(t *testing.T) {
	dir := t.TempDir()
	wsID := "ws-plain"

	store, err := OpenInDir(dir, wsID, 0)
	if err != nil {
		t.Fatalf("OpenInDir: %v", err)
	}
	if store.cap != DefaultRetentionCap {
		t.Fatalf("expected DefaultRetentionCap %d, got %d", DefaultRetentionCap, store.cap)
	}

	// Clear on non-existent file is a no-op.
	if err := store.Clear(); err != nil {
		t.Fatalf("Clear non-existent: %v", err)
	}

	if err := store.Append(Entry{ID: "p-1", Method: "GET", URL: "https://plain.example", Status: 200}); err != nil {
		t.Fatalf("Append plaintext: %v", err)
	}
	if !store.Exists() {
		t.Fatal("expected history file to exist")
	}
	entries, err := store.List()
	if err != nil || len(entries) != 1 || entries[0].ID != "p-1" {
		t.Fatalf("unexpected plaintext entries: %+v (err=%v)", entries, err)
	}

	if err := store.Clear(); err != nil {
		t.Fatalf("Clear existing: %v", err)
	}
	if store.Exists() {
		t.Fatal("expected history file removed after Clear")
	}
	entries, err = store.List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected empty list after Clear, got %+v (err=%v)", entries, err)
	}
}
