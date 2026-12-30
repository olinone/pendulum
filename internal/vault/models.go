package vault

import (
	"sync"
	"time"
)

const CurrentSchemaVersion = 1

// WorkspaceSettings holds Git-tracked workspace-level preferences stored in manifest.json.
type WorkspaceSettings struct {
	EncryptPresetDescriptions bool `json:"encryptPresetDescriptions,omitempty"`
}

// Manifest is stored in <workspace>/manifest.json.
type Manifest struct {
	SchemaVersion int               `json:"schemaVersion"`
	WorkspaceID   string            `json:"workspaceId"`
	Name          string            `json:"name"`
	Salt          string            `json:"salt"`
	KDF           KDFParams         `json:"kdf"`
	Verifier      string            `json:"verifier"`
	Settings      WorkspaceSettings `json:"settings,omitempty"`
}

// Variable represents a named value in global, env, preset, or collection scope.
// When Secret is true, Value holds an AES-256-GCM encrypted payload on disk.
type Variable struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Secret bool   `json:"secret,omitempty"`
}

// Environment is stored under envs/<id>.json.
type Environment struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Color     string     `json:"color,omitempty"`
	Variables []Variable `json:"variables"`
}

// Preset is a named variable bundle with an optional environment override,
// stored under presets/<id>.json.
type Preset struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Description string     `json:"description,omitempty"`
	Env         string     `json:"env,omitempty"`
	Variables   []Variable `json:"variables"`
}

// OpenAPISource links a collection back to its OpenAPI spec for sync/diff.
type OpenAPISource struct {
	Kind          string `json:"kind"` // "file" | "url"
	Location      string `json:"location"`
	LastFetchedAt string `json:"lastFetchedAt,omitempty"`
	SpecHash      string `json:"specHash,omitempty"`
	SpecVersion   string `json:"specVersion,omitempty"`
	ETag          string `json:"etag,omitempty"`
	LastModified  string `json:"lastModified,omitempty"`
}

// Collection groups requests under collections/<id>.json and can define shared
// variables, headers, auth, and timeout/TLS defaults inherited by its requests.
type Collection struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Variables []Variable     `json:"variables,omitempty"`
	Headers   []KeyValue     `json:"headers,omitempty"`
	Auth      AuthConfig     `json:"auth,omitempty"`
	TimeoutMs int            `json:"timeoutMs,omitempty"`
	TLS       TLSConfig      `json:"tls,omitempty"`
	Source    *OpenAPISource `json:"source,omitempty"`
}

// InheritOptOut records which collection-level sections a request explicitly
// disables inheriting. Zero value means all sections inherit by default.
type InheritOptOut struct {
	Headers bool `json:"headers,omitempty"`
	Auth    bool `json:"auth,omitempty"`
	Options bool `json:"options,omitempty"`
}

// KeyValue represents a query parameter or HTTP header.
type KeyValue struct {
	Key     string `json:"key"`
	Value   string `json:"value"`
	Enabled bool   `json:"enabled"`
	Secret  bool   `json:"secret,omitempty"`
}

// AuthConfig holds request authentication settings.
type AuthConfig struct {
	Type          string `json:"type"` // "none" | "bearer" | "basic"
	BearerToken   string `json:"bearerToken,omitempty"`
	BasicUsername string `json:"basicUsername,omitempty"`
	BasicPassword string `json:"basicPassword,omitempty"`
}

// BodyConfig holds request body settings.
type BodyConfig struct {
	Mode string `json:"mode"` // "none" | "json" | "raw"
	Text string `json:"text,omitempty"`
}

// TLSConfig holds per-request TLS overrides.
type TLSConfig struct {
	InsecureSkipVerify bool   `json:"insecureSkipVerify,omitempty"`
	CustomCAPath       string `json:"customCaPath,omitempty"`
}

// Request is stored under requests/<id>.json.
type Request struct {
	ID           string     `json:"id"`
	CollectionID string     `json:"collectionId,omitempty"`
	OperationID  string     `json:"operationId,omitempty"`
	Orphaned     bool       `json:"orphaned,omitempty"`
	Name         string     `json:"name"`
	Method       string     `json:"method"`
	URL          string     `json:"url"`
	PathParams   []KeyValue `json:"pathParams,omitempty"`
	Params       []KeyValue `json:"params,omitempty"`
	Headers      []KeyValue `json:"headers,omitempty"`
	Auth         AuthConfig `json:"auth,omitempty"`
	Body         BodyConfig `json:"body,omitempty"`
	TimeoutMs     int           `json:"timeoutMs,omitempty"`
	TLS           TLSConfig     `json:"tls,omitempty"`
	InheritOptOut InheritOptOut `json:"inheritOptOut,omitempty"`
}

// KeyStore holds the derived vault key in memory while unlocked and manages
// idle auto-lock state.
type KeyStore struct {
	mu              sync.RWMutex
	key             []byte
	autoLockTimeout time.Duration
	lastActivity    time.Time
	lockTimer       *time.Timer
	timerGen        uint64
	onAutoLock      func()
}

// NewKeyStore creates a locked KeyStore with the given idle auto-lock timeout.
func NewKeyStore(autoLockTimeout time.Duration) *KeyStore {
	return &KeyStore{
		autoLockTimeout: autoLockTimeout,
	}
}

// SetOnLock registers a callback invoked asynchronously when idle auto-lock wipes the key.
func (ks *KeyStore) SetOnLock(fn func()) {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	ks.onAutoLock = fn
}

func (ks *KeyStore) resetTimerLocked() {
	ks.timerGen++
	if ks.lockTimer != nil {
		ks.lockTimer.Stop()
		ks.lockTimer = nil
	}
	if len(ks.key) > 0 && ks.autoLockTimeout > 0 {
		gen := ks.timerGen
		ks.lockTimer = time.AfterFunc(ks.autoLockTimeout, func() {
			ks.expire(gen)
		})
	}
}

func (ks *KeyStore) expire(gen uint64) {
	ks.mu.Lock()
	if gen != ks.timerGen || len(ks.key) == 0 || ks.autoLockTimeout <= 0 || time.Since(ks.lastActivity) < ks.autoLockTimeout {
		ks.mu.Unlock()
		return
	}
	ZeroBytes(ks.key)
	ks.key = nil
	ks.lockTimer = nil
	cb := ks.onAutoLock
	ks.mu.Unlock()
	if cb != nil {
		cb()
	}
}

// Unlock stores a copy of the derived key in memory.
func (ks *KeyStore) Unlock(key []byte) {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	if ks.key != nil {
		ZeroBytes(ks.key)
	}
	ks.key = make([]byte, len(key))
	copy(ks.key, key)
	ks.lastActivity = time.Now()
	ks.resetTimerLocked()
}

// Lock wipes the derived key from memory.
func (ks *KeyStore) Lock() {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	ks.timerGen++
	if ks.lockTimer != nil {
		ks.lockTimer.Stop()
		ks.lockTimer = nil
	}
	if ks.key != nil {
		ZeroBytes(ks.key)
		ks.key = nil
	}
}

// IsUnlocked reports whether a derived key is currently held in memory and has
// not expired past the idle auto-lock timeout.
func (ks *KeyStore) IsUnlocked() bool {
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	if len(ks.key) == 0 {
		return false
	}
	if ks.autoLockTimeout > 0 && time.Since(ks.lastActivity) >= ks.autoLockTimeout {
		return false
	}
	return true
}

// SetAutoLockTimeout updates the idle auto-lock duration (0 disables idle auto-lock).
func (ks *KeyStore) SetAutoLockTimeout(d time.Duration) {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	ks.autoLockTimeout = d
	if len(ks.key) > 0 {
		ks.lastActivity = time.Now()
	}
	ks.resetTimerLocked()
}

// AutoLockInSec returns the remaining seconds before idle auto-lock, or 0 if locked.
func (ks *KeyStore) AutoLockInSec() int {
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	if len(ks.key) == 0 || ks.autoLockTimeout <= 0 {
		return 0
	}
	rem := ks.autoLockTimeout - time.Since(ks.lastActivity)
	if rem <= 0 {
		return 0
	}
	return int(rem.Seconds())
}

// KeyCopy returns a copy of the derived key if unlocked, or ErrVaultLocked.
func (ks *KeyStore) KeyCopy() ([]byte, error) {
	ks.mu.RLock()
	defer ks.mu.RUnlock()
	if len(ks.key) == 0 {
		return nil, ErrVaultLocked
	}
	if ks.autoLockTimeout > 0 && time.Since(ks.lastActivity) >= ks.autoLockTimeout {
		return nil, ErrVaultLocked
	}
	out := make([]byte, len(ks.key))
	copy(out, ks.key)
	return out, nil
}

// Touch resets the idle auto-lock timer.
func (ks *KeyStore) Touch() {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	if len(ks.key) > 0 {
		ks.lastActivity = time.Now()
		ks.resetTimerLocked()
	}
}
