package history

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/olinone/pendulum/internal/vault"
)

const DefaultRetentionCap = 200

// Entry represents a single redacted request execution record stored outside Git.
type Entry struct {
	ID          string            `json:"id"`
	Timestamp   time.Time         `json:"timestamp"`
	RequestID   string            `json:"requestId"`
	RequestName string            `json:"requestName,omitempty"`
	Source      string            `json:"source,omitempty"` // "ui" | "cli"
	Method      string            `json:"method"`
	URL         string            `json:"url"`
	Status      int               `json:"status"`
	StatusText  string            `json:"statusText,omitempty"`
	DurationMs  int64             `json:"durationMs"`
	SizeBytes   int               `json:"sizeBytes"`
	Headers     map[string]string `json:"headers,omitempty"`
	Body        string            `json:"body,omitempty"`
	SentHeaders map[string]string `json:"sentHeaders,omitempty"`
	SentBody    string            `json:"sentBody,omitempty"`
	Error       string            `json:"error,omitempty"`
	Redacted    bool              `json:"redacted"`
}

// Store manages the out-of-Git rolling ring buffer of execution history for a workspace.
// When a KeyStore is provided, history is AES-256-GCM encrypted at rest using the workspace key.
type Store struct {
	workspaceID string
	path        string
	cap         int
	keyStore    *vault.KeyStore
}

type encryptedHistoryEnvelope struct {
	Encrypted  bool   `json:"encrypted"`
	Ciphertext string `json:"ciphertext"`
}

// Open returns a Store backed by the OS app-data directory keyed by workspaceID.
// Pass a non-nil KeyStore to encrypt/decrypt history at rest with the vault key.
func Open(workspaceID string, retentionCap int, ks ...*vault.KeyStore) (*Store, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	return OpenInDir(filepath.Join(base, "pendulum", "history"), workspaceID, retentionCap, ks...)
}

// OpenInDir returns a Store backed by dir keyed by workspaceID.
// Pass a non-nil KeyStore to encrypt/decrypt history at rest with the vault key.
func OpenInDir(dir, workspaceID string, retentionCap int, ks ...*vault.KeyStore) (*Store, error) {
	if retentionCap <= 0 {
		retentionCap = DefaultRetentionCap
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	var keyStore *vault.KeyStore
	if len(ks) > 0 {
		keyStore = ks[0]
	}
	return &Store{
		workspaceID: workspaceID,
		path:        filepath.Join(dir, workspaceID+".json"),
		cap:         retentionCap,
		keyStore:    keyStore,
	}, nil
}

// Exists reports whether a history file currently exists on disk for this workspace.
func (s *Store) Exists() bool {
	_, err := os.Stat(s.path)
	return err == nil
}

// List returns all stored history entries from oldest to newest.
func (s *Store) List() ([]Entry, error) {
	data, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return []Entry{}, nil
	}
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return []Entry{}, nil
	}

	// Encrypted envelope format.
	if trimmed[0] == '{' {
		var env encryptedHistoryEnvelope
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Encrypted {
			if s.keyStore == nil {
				return nil, vault.ErrVaultLocked
			}
			key, err := s.keyStore.KeyCopy()
			if err != nil {
				return nil, err
			}
			defer vault.ZeroBytes(key)
			plain, err := vault.Decrypt(key, env.Ciphertext, []byte("history:"+s.workspaceID))
			if err != nil {
				return nil, err
			}
			var entries []Entry
			if err := json.Unmarshal(plain, &entries); err != nil {
				return nil, err
			}
			return entries, nil
		}
	}

	// Legacy plaintext JSON array (encrypted on next write).
	var entries []Entry
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// Append adds an entry and enforces the rolling retention cap.
func (s *Store) Append(e Entry) error {
	entries, err := s.List()
	if err != nil {
		return err
	}
	entries = append(entries, e)
	return s.SaveAll(entries)
}

// SaveAll writes entries (enforcing the rolling retention cap) and encrypts them
// at rest with AES-256-GCM when a KeyStore is attached.
func (s *Store) SaveAll(entries []Entry) error {
	if len(entries) > s.cap {
		entries = entries[len(entries)-s.cap:]
	}
	raw, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}

	if s.keyStore != nil {
		key, err := s.keyStore.KeyCopy()
		if err != nil {
			return err
		}
		defer vault.ZeroBytes(key)
		ct, err := vault.Encrypt(key, raw, []byte("history:"+s.workspaceID))
		if err != nil {
			return err
		}
		envBytes, err := json.MarshalIndent(encryptedHistoryEnvelope{
			Encrypted:  true,
			Ciphertext: ct,
		}, "", "  ")
		if err != nil {
			return err
		}
		return os.WriteFile(s.path, envBytes, 0o600)
	}

	return os.WriteFile(s.path, raw, 0o600)
}

// Clear removes all recorded history entries for this workspace.
func (s *Store) Clear() error {
	err := os.Remove(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
