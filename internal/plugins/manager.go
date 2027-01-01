package plugins

import (
	"context"
	"fmt"
	"maps"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/olinone/pendulum/internal/settings"
)

// Manager owns registered plugins, their runtime settings, and the in-memory TTL cache.
type Manager struct {
	mu      sync.RWMutex
	order   []string
	plugins map[string]Plugin
	helpers map[string]string // helperName -> pluginID
	configs map[string]settings.PluginConfig
	cache   *secretCache
}

// NewManager creates an empty plugin manager.
func NewManager() *Manager {
	return &Manager{
		plugins: make(map[string]Plugin),
		helpers: make(map[string]string),
		configs: make(map[string]settings.PluginConfig),
		cache:   newSecretCache(),
	}
}

// NewDefaultManager creates a Manager pre-loaded with Pendulum's built-in plugins.
func NewDefaultManager() *Manager {
	m := NewManager()
	m.Register(NewOnePasswordPlugin())
	return m
}

// Register adds a plugin and indexes its declared helpers.
func (m *Manager) Register(p Plugin) {
	if p == nil {
		return
	}
	manifest := p.Manifest()
	if manifest.ID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.plugins[manifest.ID]; !exists {
		m.order = append(m.order, manifest.ID)
	}
	m.plugins[manifest.ID] = p
	for _, h := range manifest.Helpers {
		if h.Name != "" {
			m.helpers[h.Name] = manifest.ID
		}
	}
}

// ApplySettings synchronizes plugin enablement and config from settings.json.
// Disabling a plugin or changing its config invalidates that plugin's cache.
func (m *Manager) ApplySettings(cfgs map[string]settings.PluginConfig) {
	m.mu.Lock()
	defer m.mu.Unlock()
	next := make(map[string]settings.PluginConfig, len(cfgs))
	for id, pc := range cfgs {
		copied := settings.PluginConfig{
			Enabled: pc.Enabled,
			Config:  cloneMap(pc.Config),
		}
		next[id] = copied
		m.cache.clearPlugin(id)
	}
	for id := range m.configs {
		if _, ok := next[id]; !ok {
			m.cache.clearPlugin(id)
		}
	}
	m.configs = next
}

// List returns metadata, current config, cache counts, and live status for all registered plugins.
func (m *Manager) List(ctx context.Context) []PluginInfo {
	m.mu.RLock()
	ids := append([]string(nil), m.order...)
	m.mu.RUnlock()

	out := make([]PluginInfo, 0, len(ids))
	for _, id := range ids {
		if info, ok := m.info(ctx, id); ok {
			out = append(out, info)
		}
	}
	return out
}

// CheckStatus refreshes and returns live status for a single plugin.
func (m *Manager) CheckStatus(ctx context.Context, pluginID string) (Status, error) {
	m.mu.RLock()
	p, ok := m.plugins[pluginID]
	cfg := m.effectiveConfigLocked(pluginID)
	m.mu.RUnlock()
	if !ok {
		return Status{}, fmt.Errorf("unknown plugin %q", pluginID)
	}
	return p.Status(ctx, cfg), nil
}

// ClearCache wipes cached helper results for a single plugin (or all plugins if pluginID == "").
func (m *Manager) ClearCache(pluginID string) {
	if pluginID == "" {
		m.cache.clearAll()
		return
	}
	m.cache.clearPlugin(pluginID)
}

// ClearAllCaches wipes all cached secrets across every plugin (called on vault lock).
func (m *Manager) ClearAllCaches() {
	m.cache.clearAll()
}

// EvalHelper dispatches a helper call to the owning plugin when registered.
// Returns handled=false if no plugin declares helperName.
func (m *Manager) EvalHelper(ctx context.Context, helperName, rawArgs string) (val string, secret bool, handled bool, err error) {
	m.mu.RLock()
	pluginID, ok := m.helpers[helperName]
	if !ok {
		m.mu.RUnlock()
		return "", false, false, nil
	}
	p := m.plugins[pluginID]
	manifest := p.Manifest()
	pc := m.configs[pluginID]
	cfg := m.effectiveConfigLocked(pluginID)
	m.mu.RUnlock()

	if !pc.Enabled {
		return "", false, true, fmt.Errorf(
			"helper {[%s:...]} requires enabling the %s plugin in Settings → Plugins",
			helperName, manifest.Name,
		)
	}

	ttl := cacheTTLFromConfig(cfg, manifest)
	if ttl > 0 {
		if cached, hit := m.cache.get(pluginID, helperName, rawArgs); hit {
			return cached.Value, cached.Secret, true, nil
		}
	}

	res, evalErr := p.EvalHelper(ctx, helperName, rawArgs, cfg)
	if evalErr != nil {
		return "", false, true, evalErr
	}
	// Ensure manifest-level Secret=true is always honored.
	for _, hs := range manifest.Helpers {
		if hs.Name == helperName && hs.Secret {
			res.Secret = true
			break
		}
	}
	if ttl > 0 {
		m.cache.set(pluginID, helperName, rawArgs, res, ttl)
	}
	return res.Value, res.Secret, true, nil
}

func (m *Manager) info(ctx context.Context, pluginID string) (PluginInfo, bool) {
	m.mu.RLock()
	p, ok := m.plugins[pluginID]
	if !ok {
		m.mu.RUnlock()
		return PluginInfo{}, false
	}
	manifest := p.Manifest()
	enabled := m.configs[pluginID].Enabled
	cfg := m.effectiveConfigLocked(pluginID)
	m.mu.RUnlock()

	status := p.Status(ctx, cfg)
	return PluginInfo{
		Manifest:   manifest,
		Enabled:    enabled,
		Config:     cfg,
		Status:     status,
		CacheCount: m.cache.countPlugin(pluginID),
	}, true
}

func (m *Manager) effectiveConfigLocked(pluginID string) map[string]any {
	out := make(map[string]any)
	if p, ok := m.plugins[pluginID]; ok {
		for _, field := range p.Manifest().SettingsSchema {
			if field.Default != nil {
				out[field.Key] = field.Default
			}
		}
	}
	if pc, ok := m.configs[pluginID]; ok {
		maps.Copy(out, pc.Config)
	}
	return out
}

func cacheTTLFromConfig(cfg map[string]any, manifest Manifest) time.Duration {
	if raw, ok := cfg["cacheTtlSeconds"]; ok {
		if secs, ok := asInt(raw); ok {
			if secs <= 0 {
				return 0
			}
			return time.Duration(secs) * time.Second
		}
	}
	for _, field := range manifest.SettingsSchema {
		if field.Key == "cacheTtlSeconds" {
			if secs, ok := asInt(field.Default); ok && secs > 0 {
				return time.Duration(secs) * time.Second
			}
		}
	}
	return 0
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	case string:
		i, err := strconv.Atoi(n)
		return i, err == nil
	default:
		return 0, false
	}
}

func cloneMap(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out[k] = in[k]
	}
	return out
}
