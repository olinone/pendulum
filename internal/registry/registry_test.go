package registry

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func setTestConfigDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv(EnvWorkspaceVar, "")
	return dir
}

func TestRegistryListRegisterUnregister(t *testing.T) {
	setTestConfigDir(t)

	// Absent file returns empty list without error.
	entries, err := List()
	if err != nil {
		t.Fatalf("List empty: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected 0 entries, got %d", len(entries))
	}

	ws1 := WorkspaceEntry{ID: "ws-1", Name: "Billing", Path: filepath.Join(t.TempDir(), "billing")}
	if err := Register(ws1); err != nil {
		t.Fatalf("Register ws1: %v", err)
	}

	regPath, err := RegistryFilePath()
	if err != nil {
		t.Fatalf("RegistryFilePath: %v", err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(filepath.Dir(regPath)); err != nil {
			t.Fatalf("stat registry dir: %v", err)
		} else if perm := info.Mode().Perm(); perm != 0o700 {
			t.Fatalf("expected registry dir perm 0700, got %04o", perm)
		}
		if info, err := os.Stat(regPath); err != nil {
			t.Fatalf("stat registry file: %v", err)
		} else if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("expected registry file perm 0600, got %04o", perm)
		}
	}

	entries, err = List()
	if err != nil {
		t.Fatalf("List after ws1: %v", err)
	}
	if len(entries) != 1 || entries[0] != ws1 {
		t.Fatalf("unexpected entries: %+v", entries)
	}

	// Update existing entry by matching ID (no duplicate).
	ws1Renamed := WorkspaceEntry{ID: "ws-1", Name: "Billing v2", Path: filepath.Join(t.TempDir(), "billing-v2")}
	if err := Register(ws1Renamed); err != nil {
		t.Fatalf("Register update by ID: %v", err)
	}
	entries, err = List()
	if err != nil {
		t.Fatalf("List after update by ID: %v", err)
	}
	if len(entries) != 1 || entries[0] != ws1Renamed {
		t.Fatalf("expected single updated entry, got %+v", entries)
	}

	// Update existing entry by matching Path (no duplicate).
	ws1NewID := WorkspaceEntry{ID: "ws-1-new", Name: "Billing Final", Path: ws1Renamed.Path}
	if err := Register(ws1NewID); err != nil {
		t.Fatalf("Register update by Path: %v", err)
	}
	entries, err = List()
	if err != nil {
		t.Fatalf("List after update by Path: %v", err)
	}
	if len(entries) != 1 || entries[0] != ws1NewID {
		t.Fatalf("expected single updated entry by path, got %+v", entries)
	}

	// Add second entry and unregister both (one by ID, one by Path).
	ws2 := WorkspaceEntry{ID: "ws-2", Name: "Auth", Path: filepath.Join(t.TempDir(), "auth")}
	if err := Register(ws2); err != nil {
		t.Fatalf("Register ws2: %v", err)
	}
	entries, err = List()
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected 2 entries, got %d (err=%v)", len(entries), err)
	}

	if err := Unregister(ws1NewID.ID); err != nil {
		t.Fatalf("Unregister by ID: %v", err)
	}
	entries, err = List()
	if err != nil || len(entries) != 1 || entries[0] != ws2 {
		t.Fatalf("expected only ws2 remaining, got %+v (err=%v)", entries, err)
	}

	if err := Unregister(ws2.Path); err != nil {
		t.Fatalf("Unregister by Path: %v", err)
	}
	entries, err = List()
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected empty registry after unregistering both, got %+v (err=%v)", entries, err)
	}
}

func TestDiscoverPrecedence(t *testing.T) {
	setTestConfigDir(t)

	explicitDir := t.TempDir()
	envDir := t.TempDir()
	markerRoot := t.TempDir()
	nestedCwd := filepath.Join(markerRoot, "a", "b", "c")
	if err := os.MkdirAll(nestedCwd, 0o755); err != nil {
		t.Fatalf("MkdirAll nestedCwd: %v", err)
	}
	if err := os.WriteFile(filepath.Join(markerRoot, MarkerFileName), []byte("version=1\n"), 0o644); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	if _, err := Discover("", t.TempDir()); err != ErrWorkspaceNotFound {
		t.Fatalf("expected ErrWorkspaceNotFound with empty registry, got %v", err)
	}

	// Register one workspace for fallback & explicit lookup.
	regPath1 := filepath.Join(t.TempDir(), "registered-one")
	if err := Register(WorkspaceEntry{ID: "id-one", Name: "One", Path: regPath1}); err != nil {
		t.Fatalf("Register one: %v", err)
	}

	got, err := Discover("", t.TempDir())
	if err != nil || got != regPath1 {
		t.Fatalf("expected single registry fallback %q, got %q (err=%v)", regPath1, got, err)
	}

	got, err = Discover("", nestedCwd)
	wantMarker, _ := filepath.Abs(markerRoot)
	if err != nil || got != wantMarker {
		t.Fatalf("expected marker root %q, got %q (err=%v)", wantMarker, got, err)
	}

	t.Setenv(EnvWorkspaceVar, envDir)
	got, err = Discover("", nestedCwd)
	wantEnv, _ := filepath.Abs(envDir)
	if err != nil || got != wantEnv {
		t.Fatalf("expected PENDULUM_WORKSPACE %q, got %q (err=%v)", wantEnv, got, err)
	}

	got, err = Discover(explicitDir, nestedCwd)
	wantExplicit, _ := filepath.Abs(explicitDir)
	if err != nil || got != wantExplicit {
		t.Fatalf("expected explicit dir %q, got %q (err=%v)", wantExplicit, got, err)
	}

	if got, err = Discover("One", nestedCwd); err != nil || got != regPath1 {
		t.Fatalf("expected name lookup %q, got %q (err=%v)", regPath1, got, err)
	}
	if got, err = Discover("id-one", nestedCwd); err != nil || got != regPath1 {
		t.Fatalf("expected ID lookup %q, got %q (err=%v)", regPath1, got, err)
	}
	if _, err = Discover("does-not-exist", nestedCwd); err != ErrWorkspaceNotFound {
		t.Fatalf("expected ErrWorkspaceNotFound for unknown explicit flag, got %v", err)
	}

	t.Setenv(EnvWorkspaceVar, "")
	if err := Register(WorkspaceEntry{ID: "id-two", Name: "Two", Path: filepath.Join(t.TempDir(), "registered-two")}); err != nil {
		t.Fatalf("Register two: %v", err)
	}
	if _, err := Discover("", t.TempDir()); err != ErrWorkspaceNotFound {
		t.Fatalf("expected ErrWorkspaceNotFound with ambiguous 2-entry registry, got %v", err)
	}
}

func TestLastWorkspacePersistence(t *testing.T) {
	setTestConfigDir(t)

	got, err := LastWorkspace()
	if err != nil || got != "" {
		t.Fatalf("expected empty last workspace initially, got %q (err=%v)", got, err)
	}

	wsPath := filepath.Join(t.TempDir(), "last-ws")
	if err := SetLastWorkspace(wsPath); err != nil {
		t.Fatalf("SetLastWorkspace: %v", err)
	}
	statePath, err := StateFilePath()
	if err != nil {
		t.Fatalf("StateFilePath: %v", err)
	}
	if runtime.GOOS != "windows" {
		if info, err := os.Stat(statePath); err != nil {
			t.Fatalf("stat state file: %v", err)
		} else if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("expected state file perm 0600, got %04o", perm)
		}
	}

	got, err = LastWorkspace()
	if err != nil || got != wsPath {
		t.Fatalf("expected %q, got %q (err=%v)", wsPath, got, err)
	}

	if err := SetLastWorkspace(""); err != nil {
		t.Fatalf("clear SetLastWorkspace: %v", err)
	}
	got, err = LastWorkspace()
	if err != nil || got != "" {
		t.Fatalf("expected cleared last workspace, got %q (err=%v)", got, err)
	}
}

func TestRequestPresetStatePersistence(t *testing.T) {
	setTestConfigDir(t)

	wsPath := filepath.Join(t.TempDir(), "ws-a")
	if err := SetLastWorkspace(wsPath); err != nil {
		t.Fatalf("SetLastWorkspace: %v", err)
	}
	if err := SetRequestPreset("ws-1", "req-1", "preset-a"); err != nil {
		t.Fatalf("SetRequestPreset req-1: %v", err)
	}
	if err := SetRequestPreset("ws-1", "req-2", "preset-a"); err != nil {
		t.Fatalf("SetRequestPreset req-2: %v", err)
	}
	if err := SetRequestPreset("ws-1", "req-3", "preset-b"); err != nil {
		t.Fatalf("SetRequestPreset req-3: %v", err)
	}
	if err := SetRequestPreset("ws-2", "req-9", "preset-z"); err != nil {
		t.Fatalf("SetRequestPreset ws-2: %v", err)
	}

	if got, err := LastWorkspace(); err != nil || got != wsPath {
		t.Fatalf("expected LastWorkspace preserved %q, got %q (err=%v)", wsPath, got, err)
	}
	presets, err := RequestPresets("ws-1")
	if err != nil || len(presets) != 3 || presets["req-1"] != "preset-a" || presets["req-3"] != "preset-b" {
		t.Fatalf("unexpected RequestPresets ws-1: %+v (err=%v)", presets, err)
	}

	if err := ClearPresetSelections("ws-1", "preset-a"); err != nil {
		t.Fatalf("ClearPresetSelections: %v", err)
	}
	presets, _ = RequestPresets("ws-1")
	if len(presets) != 1 || presets["req-3"] != "preset-b" {
		t.Fatalf("expected only req-3 left after ClearPresetSelections, got %+v", presets)
	}

	if err := DeleteRequestPreset("ws-1", "req-3"); err != nil {
		t.Fatalf("DeleteRequestPreset: %v", err)
	}
	presets, _ = RequestPresets("ws-1")
	if len(presets) != 0 {
		t.Fatalf("expected empty ws-1 presets, got %+v", presets)
	}

	if err := DeleteWorkspaceState("ws-2"); err != nil {
		t.Fatalf("DeleteWorkspaceState: %v", err)
	}
	presets, _ = RequestPresets("ws-2")
	if len(presets) != 0 {
		t.Fatalf("expected empty ws-2 presets, got %+v", presets)
	}
}
