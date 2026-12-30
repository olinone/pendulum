package registry

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const (
	EnvWorkspaceVar = "PENDULUM_WORKSPACE"
	MarkerFileName  = ".pendulum"
	RegistryFile    = "workspaces.json"
	StateFile       = "state.json"
)

type registryState struct {
	LastWorkspacePath string                       `json:"lastWorkspacePath"`
	RequestPresets    map[string]map[string]string `json:"requestPresets,omitempty"`
}

var ErrWorkspaceNotFound = errors.New("pendulum workspace not found")

// WorkspaceEntry represents a registered workspace in the OS workspace registry.
type WorkspaceEntry struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Path      string `json:"path"`
	IsGitRepo bool   `json:"isGitRepo,omitempty"`
	GitBranch string `json:"gitBranch,omitempty"`
}

// RegistryFilePath returns the path to the OS-level workspaces.json file.
func RegistryFilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "pendulum", RegistryFile), nil
}

// StateFilePath returns the path to the OS-level state.json file.
func StateFilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "pendulum", StateFile), nil
}

func loadState() (registryState, error) {
	path, err := StateFilePath()
	if err != nil {
		return registryState{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return registryState{}, nil
	}
	if err != nil {
		return registryState{}, err
	}
	var st registryState
	if err := json.Unmarshal(data, &st); err != nil {
		return registryState{}, nil
	}
	return st, nil
}

func saveState(st registryState) error {
	path, err := StateFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// LastWorkspace reads the last-opened workspace path from state.json, returning "" if absent.
func LastWorkspace() (string, error) {
	st, err := loadState()
	if err != nil {
		return "", err
	}
	return st.LastWorkspacePath, nil
}

// SetLastWorkspace persists the last-opened workspace path to state.json.
func SetLastWorkspace(workspacePath string) error {
	st, err := loadState()
	if err != nil {
		return err
	}
	st.LastWorkspacePath = workspacePath
	return saveState(st)
}

// RequestPresets returns the local selected preset IDs keyed by request ID for workspaceID.
func RequestPresets(workspaceID string) (map[string]string, error) {
	out := map[string]string{}
	if workspaceID == "" {
		return out, nil
	}
	st, err := loadState()
	if err != nil {
		return nil, err
	}
	for reqID, presetID := range st.RequestPresets[workspaceID] {
		out[reqID] = presetID
	}
	return out, nil
}

// SetRequestPreset saves or clears the locally selected preset ID for a request.
func SetRequestPreset(workspaceID, requestID, presetID string) error {
	if workspaceID == "" || requestID == "" {
		return nil
	}
	st, err := loadState()
	if err != nil {
		return err
	}
	if presetID == "" || presetID == "none" {
		if wsMap := st.RequestPresets[workspaceID]; wsMap != nil {
			delete(wsMap, requestID)
			if len(wsMap) == 0 {
				delete(st.RequestPresets, workspaceID)
			}
			return saveState(st)
		}
		return nil
	}
	if st.RequestPresets == nil {
		st.RequestPresets = map[string]map[string]string{}
	}
	if st.RequestPresets[workspaceID] == nil {
		st.RequestPresets[workspaceID] = map[string]string{}
	}
	st.RequestPresets[workspaceID][requestID] = presetID
	return saveState(st)
}

// DeleteRequestPreset removes any local preset selection stored for requestID.
func DeleteRequestPreset(workspaceID, requestID string) error {
	return SetRequestPreset(workspaceID, requestID, "")
}

// ClearPresetSelections clears every local request selection pointing at presetID.
func ClearPresetSelections(workspaceID, presetID string) error {
	if workspaceID == "" || presetID == "" {
		return nil
	}
	st, err := loadState()
	if err != nil {
		return err
	}
	wsMap := st.RequestPresets[workspaceID]
	if len(wsMap) == 0 {
		return nil
	}
	changed := false
	for reqID, cur := range wsMap {
		if cur == presetID {
			delete(wsMap, reqID)
			changed = true
		}
	}
	if !changed {
		return nil
	}
	if len(wsMap) == 0 {
		delete(st.RequestPresets, workspaceID)
	}
	return saveState(st)
}

// DeleteWorkspaceState removes all locally stored per-workspace state for workspaceID.
func DeleteWorkspaceState(workspaceID string) error {
	if workspaceID == "" {
		return nil
	}
	st, err := loadState()
	if err != nil {
		return err
	}
	if _, ok := st.RequestPresets[workspaceID]; !ok {
		return nil
	}
	delete(st.RequestPresets, workspaceID)
	return saveState(st)
}

// List reads all registered workspaces from workspaces.json.
func List() ([]WorkspaceEntry, error) {
	path, err := RegistryFilePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return []WorkspaceEntry{}, nil
	}
	if err != nil {
		return nil, err
	}
	var entries []WorkspaceEntry
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}

// Register adds or updates a workspace entry in the OS-level workspaces.json file.
func Register(entry WorkspaceEntry) error {
	entry.IsGitRepo = false
	entry.GitBranch = ""
	path, err := RegistryFilePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	entries, err := List()
	if err != nil {
		entries = []WorkspaceEntry{}
	}
	updated := false
	for i := range entries {
		if entries[i].ID == entry.ID || entries[i].Path == entry.Path {
			entries[i] = entry
			updated = true
			break
		}
	}
	if !updated {
		entries = append(entries, entry)
	}
	data, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Unregister removes a workspace matching id or path from workspaces.json.
func Unregister(idOrPath string) error {
	path, err := RegistryFilePath()
	if err != nil {
		return err
	}
	entries, err := List()
	if err != nil {
		return err
	}
	filtered := make([]WorkspaceEntry, 0, len(entries))
	for _, e := range entries {
		if e.ID == idOrPath || e.Path == idOrPath {
			continue
		}
		filtered = append(filtered, e)
	}
	data, err := json.MarshalIndent(filtered, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// Discover resolves a workspace path in precedence order:
// 1. explicitFlag (--workspace)
// 2. PENDULUM_WORKSPACE environment variable
// 3. Walk up from cwd looking for .pendulum
// 4. OS workspace registry lookup by name or ID
func Discover(explicitFlag, cwd string) (string, error) {
	if explicitFlag != "" {
		if info, err := os.Stat(explicitFlag); err == nil && info.IsDir() {
			return filepath.Abs(explicitFlag)
		}
		// Fallback: check if explicitFlag matches a registered workspace name/ID.
		if entries, err := List(); err == nil {
			for _, e := range entries {
				if e.Name == explicitFlag || e.ID == explicitFlag {
					return e.Path, nil
				}
			}
		}
		return "", ErrWorkspaceNotFound
	}

	if found, ok := DiscoverLocal(cwd); ok {
		return found, nil
	}

	entries, err := List()
	if err == nil && len(entries) == 1 {
		return entries[0].Path, nil
	}

	return "", ErrWorkspaceNotFound
}

// DiscoverLocal checks only PENDULUM_WORKSPACE and walks up from cwd for a .pendulum marker.
func DiscoverLocal(cwd string) (string, bool) {
	if envPath := os.Getenv(EnvWorkspaceVar); envPath != "" {
		abs, err := filepath.Abs(envPath)
		if err == nil {
			return abs, true
		}
	}
	if cwd != "" {
		if found, ok := walkUpForMarker(cwd); ok {
			return found, true
		}
	}
	return "", false
}

func walkUpForMarker(start string) (string, bool) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", false
	}
	for {
		marker := filepath.Join(dir, MarkerFileName)
		if _, err := os.Stat(marker); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}
