package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const SettingsFile = "settings.json"

// ProxySettings holds machine-local HTTP/HTTPS/SOCKS5 proxy configuration.
type ProxySettings struct {
	Mode     string `json:"mode"`               // "system" | "custom" | "none"
	URL      string `json:"url,omitempty"`      // e.g. "http://127.0.0.1:8888", "socks5://127.0.0.1:1080"
	Username string `json:"username,omitempty"` // optional proxy auth username
	Password string `json:"password,omitempty"` // optional proxy auth password
	Bypass   string `json:"bypass,omitempty"`   // comma-separated hosts/domains/CIDRs
}

// PluginConfig holds machine-local enablement and settings for a single plugin.
type PluginConfig struct {
	Enabled bool           `json:"enabled"`
	Config  map[string]any `json:"config,omitempty"`
}

// Settings holds user-level preferences stored outside Git in the OS config dir.
type Settings struct {
	Theme                 string                  `json:"theme"`                 // "SYSTEM" | "LIGHT" | "DARK"
	AutoLockMinutes       int                     `json:"autoLockMinutes"`       // 0 = never, default 15
	HistoryRetentionCap   int                     `json:"historyRetentionCap"`   // default 200
	CurlMaskSecrets       bool                    `json:"curlMaskSecrets"`       // default true
	RedactResponseAndSent bool                    `json:"redactResponseAndSent"` // default true
	GitAutoBranchOnMain   bool                    `json:"gitAutoBranchOnMain"`   // default false
	GitAutoOpenPR         bool                    `json:"gitAutoOpenPR"`         // default false
	Proxy                 ProxySettings           `json:"proxy"`
	Plugins               map[string]PluginConfig `json:"plugins,omitempty"`
}

// Default returns the default user settings.
func Default() Settings {
	return Settings{
		Theme:                 "SYSTEM",
		AutoLockMinutes:       15,
		HistoryRetentionCap:   200,
		CurlMaskSecrets:       true,
		RedactResponseAndSent: true,
		Proxy: ProxySettings{
			Mode:   "system",
			Bypass: "localhost, 127.0.0.1",
		},
	}
}

// ConfigDir returns the OS-level pendulum config directory.
func ConfigDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "pendulum"), nil
}

// FilePath returns the path to settings.json.
func FilePath() (string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, SettingsFile), nil
}

// Load reads settings.json from the OS config dir, returning defaults if absent.
func Load() (Settings, error) {
	path, err := FilePath()
	if err != nil {
		return Default(), err
	}
	return LoadFromPath(path)
}

// LoadFromPath reads settings from a specific path, returning defaults if absent.
func LoadFromPath(path string) (Settings, error) {
	def := Default()
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return def, nil
	}
	if err != nil {
		return def, err
	}
	s := def
	if err := json.Unmarshal(data, &s); err != nil {
		return def, err
	}
	return Normalize(s), nil
}

// Save writes settings.json to the OS config dir.
func Save(s Settings) (Settings, error) {
	path, err := FilePath()
	if err != nil {
		return Normalize(s), err
	}
	return SaveToPath(path, s)
}

// SaveToPath writes settings to a specific path with 0600 permissions.
func SaveToPath(path string, s Settings) (Settings, error) {
	s = Normalize(s)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return s, err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return s, err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return s, err
	}
	return s, nil
}

// Normalize clamps and validates settings values.
func Normalize(s Settings) Settings {
	switch strings.ToUpper(strings.TrimSpace(s.Theme)) {
	case "DARK":
		s.Theme = "DARK"
	case "LIGHT":
		s.Theme = "LIGHT"
	default:
		s.Theme = "SYSTEM"
	}
	if s.AutoLockMinutes < 0 {
		s.AutoLockMinutes = 0
	}
	if s.HistoryRetentionCap < 10 {
		s.HistoryRetentionCap = 200
	}
	if s.HistoryRetentionCap > 5000 {
		s.HistoryRetentionCap = 5000
	}
	switch strings.ToLower(strings.TrimSpace(s.Proxy.Mode)) {
	case "custom":
		s.Proxy.Mode = "custom"
	case "none":
		s.Proxy.Mode = "none"
	default:
		s.Proxy.Mode = "system"
	}
	s.Proxy.URL = strings.TrimSpace(s.Proxy.URL)
	s.Proxy.Username = strings.TrimSpace(s.Proxy.Username)
	s.Proxy.Bypass = strings.TrimSpace(s.Proxy.Bypass)
	return s
}
