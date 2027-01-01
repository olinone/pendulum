package settings

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestSettingsRoundTripAndNormalize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	def, err := LoadFromPath(path)
	if err != nil {
		t.Fatalf("LoadFromPath default: %v", err)
	}
	if def.Theme != "SYSTEM" || def.AutoLockMinutes != 15 || def.HistoryRetentionCap != 200 || !def.CurlMaskSecrets {
		t.Fatalf("unexpected defaults: %+v", def)
	}
	if def.Proxy.Mode != "system" || def.Proxy.Bypass != "localhost, 127.0.0.1" {
		t.Fatalf("unexpected proxy defaults: %+v", def.Proxy)
	}

	saved, err := SaveToPath(path, Settings{
		Theme:               "dark",
		AutoLockMinutes:     30,
		HistoryRetentionCap: 500,
		CurlMaskSecrets:     false,
		Proxy: ProxySettings{
			Mode:     " CUSTOM ",
			URL:      "  http://127.0.0.1:8888  ",
			Username: "  alice  ",
			Password: " pw with spaces ",
			Bypass:   "  localhost, .internal  ",
		},
	})
	if err != nil {
		t.Fatalf("SaveToPath: %v", err)
	}
	if saved.Theme != "DARK" {
		t.Fatalf("expected normalized theme DARK, got %q", saved.Theme)
	}
	if saved.Proxy.Mode != "custom" || saved.Proxy.URL != "http://127.0.0.1:8888" || saved.Proxy.Username != "alice" || saved.Proxy.Password != " pw with spaces " || saved.Proxy.Bypass != "localhost, .internal" {
		t.Fatalf("unexpected normalized proxy settings: %+v", saved.Proxy)
	}

	loaded, err := LoadFromPath(path)
	if err != nil {
		t.Fatalf("LoadFromPath: %v", err)
	}
	if !reflect.DeepEqual(loaded, saved) {
		t.Fatalf("round-trip mismatch: got %+v want %+v", loaded, saved)
	}
}
