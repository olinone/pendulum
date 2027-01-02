package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/olinone/pendulum"
	"github.com/olinone/pendulum/internal/broker"
	"github.com/olinone/pendulum/internal/bundle"
	"github.com/olinone/pendulum/internal/cliinstall"
	"github.com/olinone/pendulum/internal/diagnostics"
	"github.com/olinone/pendulum/internal/history"
	"github.com/olinone/pendulum/internal/openapi"
	"github.com/olinone/pendulum/internal/plugins"
	"github.com/olinone/pendulum/internal/registry"
	"github.com/olinone/pendulum/internal/runner"
	"github.com/olinone/pendulum/internal/settings"
	"github.com/olinone/pendulum/internal/updater"
	"github.com/olinone/pendulum/internal/vault"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// AppVersion can be overridden at build time via -ldflags "-X main.AppVersion=v0.9.0".
var AppVersion = "dev"

var releasesAPIURL = "https://api.github.com/repos/olinone/pendulum/releases/latest"

type AppInfo struct {
	Version   string `json:"version"`
	GoVersion string `json:"goVersion"`
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	ConfigDir string `json:"configDir"`
}

type UpdateCheckResult struct {
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	DownloadURL     string `json:"downloadUrl,omitempty"`
	CanSelfUpdate   bool   `json:"canSelfUpdate"`
	SelfUpdateHint  string `json:"selfUpdateHint,omitempty"`
	Message         string `json:"message"`
}

type WorkspaceStatus struct {
	Path          string                 `json:"path"`
	Initialized   bool                   `json:"initialized"`
	Unlocked      bool                   `json:"unlocked"`
	AutoLockInSec int                    `json:"autoLockInSec"`
	Counts        *vault.WorkspaceCounts `json:"counts,omitempty"`
	IsGitRepo     bool                   `json:"isGitRepo,omitempty"`
	GitBranch     string                 `json:"gitBranch,omitempty"`
}

// PendulumService is exposed to the frontend via generated Wails v3 bindings.
type PendulumService struct {
	mu            sync.RWMutex
	keyStore      *vault.KeyStore
	workspacePath string
	diagMgr       *diagnostics.Manager
	pluginMgr     *plugins.Manager

	reqMu     sync.Mutex
	reqCancel context.CancelFunc
	reqSeq    uint64
}

// SetDiagnosticsManager overrides the diagnostics manager (used by tests).
func (s *PendulumService) SetDiagnosticsManager(m *diagnostics.Manager) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.diagMgr = m
}

func (s *PendulumService) diagnosticsManager() *diagnostics.Manager {
	s.mu.RLock()
	m := s.diagMgr
	s.mu.RUnlock()
	if m != nil {
		return m
	}
	return diagnostics.Default()
}

func NewPendulumService(ks *vault.KeyStore) *PendulumService {
	dir := ""
	if last, err := registry.LastWorkspace(); err == nil && last != "" && vault.WorkspaceExists(last) {
		dir = last
	} else if entries, err := registry.List(); err == nil && len(entries) > 0 {
		dir = entries[0].Path
		for _, e := range entries {
			if vault.WorkspaceExists(e.Path) {
				dir = e.Path
				break
			}
		}
	}
	pm := plugins.NewDefaultManager()
	if cfg, err := settings.Load(); err == nil {
		pm.ApplySettings(cfg.Plugins)
	}
	return &PendulumService{
		keyStore:      ks,
		workspacePath: dir,
		pluginMgr:     pm,
	}
}

// PluginManager returns the shared plugin manager instance.
func (s *PendulumService) PluginManager() *plugins.Manager {
	return s.pluginMgr
}

func (s *PendulumService) currentDir() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.workspacePath
}

func (s *PendulumService) WorkspaceStatus() WorkspaceStatus {
	dir := s.currentDir()
	initialized := vault.WorkspaceExists(dir)
	var counts *vault.WorkspaceCounts
	var isGit bool
	var branch string
	if initialized {
		c := vault.CountWorkspaceEntities(dir)
		counts = &c
		isGit, branch = vault.DetectWorkspaceGit(dir)
	}
	return WorkspaceStatus{
		Path:          dir,
		Initialized:   initialized,
		Unlocked:      s.keyStore.IsUnlocked(),
		AutoLockInSec: s.keyStore.AutoLockInSec(),
		Counts:        counts,
		IsGitRepo:     isGit,
		GitBranch:     branch,
	}
}

func (s *PendulumService) BrokerStatus() broker.StatusResult {
	return broker.StatusResult{
		Unlocked:      s.keyStore.IsUnlocked(),
		AutoLockInSec: s.keyStore.AutoLockInSec(),
	}
}

func (s *PendulumService) InitWorkspace(name, masterPassword string) (*vault.WorkspaceSnapshot, error) {
	dir := s.currentDir()
	if dir == "" {
		var err error
		dir, err = vault.DefaultWorkspaceDir()
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		s.workspacePath = dir
		s.mu.Unlock()
	}
	snap, err := vault.InitWorkspace(dir, name, masterPassword, s.keyStore)
	if err != nil {
		return nil, err
	}
	_ = registry.Register(registry.WorkspaceEntry{
		ID:   snap.Manifest.WorkspaceID,
		Name: snap.Manifest.Name,
		Path: dir,
	})
	_ = registry.SetLastWorkspace(dir)
	return snap, nil
}

func (s *PendulumService) DefaultWorkspacePath(name string) string {
	dir, err := vault.SuggestWorkspaceDir(name)
	if err != nil {
		return ""
	}
	return dir
}

func (s *PendulumService) PickWorkspaceFolder(defaultDir string) (string, error) {
	dialog := application.Get().Dialog.OpenFile().
		SetTitle("Choose Workspace Folder").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true)
	if trimmed := strings.TrimSpace(defaultDir); trimmed != "" {
		if expanded, err := vault.ExpandWorkspacePath(trimmed); err == nil {
			dir := expanded
			for {
				if info, statErr := os.Stat(dir); statErr == nil && info.IsDir() {
					dialog.SetDirectory(dir)
					break
				}
				parent := filepath.Dir(dir)
				if parent == dir {
					break
				}
				dir = parent
			}
		}
	}
	return dialog.PromptForSingleSelection()
}

func (s *PendulumService) WorkspaceFingerprint() (string, error) {
	return vault.WorkspaceFingerprint(s.currentDir())
}

func (s *PendulumService) clearPluginCaches() {
	if s.pluginMgr != nil {
		s.pluginMgr.ClearAllCaches()
	}
}

func (s *PendulumService) CreateWorkspace(name, dir, masterPassword string) (*vault.WorkspaceSnapshot, error) {
	var (
		resolved string
		err      error
	)
	if strings.TrimSpace(dir) == "" {
		resolved, err = vault.SuggestWorkspaceDir(name)
	} else {
		resolved, err = vault.ExpandWorkspacePath(dir)
	}
	if err != nil {
		return nil, err
	}
	if vault.WorkspaceExists(resolved) {
		return nil, errors.New("a workspace already exists at this path; use Open Folder instead")
	}
	s.clearPluginCaches()
	snap, err := vault.InitWorkspace(resolved, name, masterPassword, s.keyStore)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.workspacePath = resolved
	s.mu.Unlock()
	_ = registry.Register(registry.WorkspaceEntry{
		ID:   snap.Manifest.WorkspaceID,
		Name: snap.Manifest.Name,
		Path: resolved,
	})
	_ = registry.SetLastWorkspace(resolved)
	return snap, nil
}

func (s *PendulumService) SwitchWorkspace(path string) WorkspaceStatus {
	s.keyStore.Lock()
	s.clearPluginCaches()
	s.mu.Lock()
	s.workspacePath = path
	s.mu.Unlock()
	_ = registry.SetLastWorkspace(path)
	return s.WorkspaceStatus()
}

func (s *PendulumService) activeWorkspaceID(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return ""
	}
	var m struct {
		WorkspaceID string `json:"workspaceId"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return ""
	}
	return m.WorkspaceID
}

func (s *PendulumService) GetRequestPresets() (map[string]string, error) {
	wsID := s.activeWorkspaceID(s.currentDir())
	if wsID == "" {
		return map[string]string{}, nil
	}
	return registry.RequestPresets(wsID)
}

func (s *PendulumService) SetRequestPreset(requestID, presetID string) error {
	wsID := s.activeWorkspaceID(s.currentDir())
	if wsID == "" {
		return nil
	}
	return registry.SetRequestPreset(wsID, requestID, presetID)
}

func (s *PendulumService) DeleteWorkspace(path string) (WorkspaceStatus, error) {
	wsID := s.activeWorkspaceID(path)
	if s.currentDir() == path {
		s.keyStore.Lock()
		s.clearPluginCaches()
	}
	if err := vault.RemoveWorkspaceFiles(path); err != nil {
		return s.WorkspaceStatus(), err
	}
	_ = registry.Unregister(path)
	_ = registry.DeleteWorkspaceState(wsID)

	if s.currentDir() == path {
		nextDir := ""
		lastPath := ""
		if entries, err := registry.List(); err == nil && len(entries) > 0 {
			nextDir = entries[0].Path
			lastPath = nextDir
		}
		s.mu.Lock()
		s.workspacePath = nextDir
		s.mu.Unlock()
		_ = registry.SetLastWorkspace(lastPath)
	}
	return s.WorkspaceStatus(), nil
}

// ResetApp locks the session, resets preferences to defaults, clears execution
// history, and unregisters all workspaces without deleting workspace folders on disk.
func (s *PendulumService) ResetApp() error {
	s.keyStore.Lock()
	s.keyStore.SetAutoLockTimeout(time.Duration(settings.Default().AutoLockMinutes) * time.Minute)
	if s.pluginMgr != nil {
		s.pluginMgr.ApplySettings(nil)
		s.pluginMgr.ClearAllCaches()
	}
	if cfgDir, err := settings.ConfigDir(); err == nil && cfgDir != "" {
		for _, name := range []string{settings.SettingsFile, registry.RegistryFile, registry.StateFile, "history"} {
			if err := os.RemoveAll(filepath.Join(cfgDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	s.mu.Lock()
	s.workspacePath = ""
	s.mu.Unlock()
	return nil
}

func (s *PendulumService) Unlock(masterPassword string) (*vault.WorkspaceSnapshot, error) {
	dir := s.currentDir()
	snap, err := vault.UnlockWorkspace(dir, masterPassword, s.keyStore)
	if err != nil {
		return nil, err
	}
	_ = registry.Register(registry.WorkspaceEntry{
		ID:   snap.Manifest.WorkspaceID,
		Name: snap.Manifest.Name,
		Path: dir,
	})
	_ = registry.SetLastWorkspace(dir)
	return snap, nil
}

// SeedStarterWorkspace populates the active unlocked workspace with a small
// starter environment, collection, and two sample requests.
func (s *PendulumService) SeedStarterWorkspace() (*vault.WorkspaceSnapshot, error) {
	return vault.SeedStarterWorkspace(s.currentDir(), s.keyStore)
}

func (s *PendulumService) LoadWorkspace() (*vault.WorkspaceSnapshot, error) {
	return vault.LoadWorkspace(s.currentDir(), s.keyStore)
}

func (s *PendulumService) Lock() {
	s.keyStore.Lock()
	if s.pluginMgr != nil {
		s.pluginMgr.ClearAllCaches()
	}
}

func (s *PendulumService) ListWorkspaces() ([]registry.WorkspaceEntry, error) {
	entries, err := registry.List()
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].IsGitRepo, entries[i].GitBranch = vault.DetectWorkspaceGit(entries[i].Path)
	}
	return entries, nil
}

func (s *PendulumService) RenameWorkspace(name string) (vault.Manifest, error) {
	dir := s.currentDir()
	m, err := vault.RenameWorkspace(dir, name, s.keyStore)
	if err != nil {
		return vault.Manifest{}, err
	}
	_ = registry.Register(registry.WorkspaceEntry{
		ID:   m.WorkspaceID,
		Name: m.Name,
		Path: dir,
	})
	return m, nil
}

func (s *PendulumService) UpdateWorkspaceSettings(wsSettings vault.WorkspaceSettings) (vault.Manifest, error) {
	return vault.UpdateWorkspaceSettings(s.currentDir(), wsSettings, s.keyStore)
}

func (s *PendulumService) SaveEnvironment(env vault.Environment) error {
	return vault.SaveEnvironment(s.currentDir(), env, s.keyStore)
}

func (s *PendulumService) DeleteEnvironment(id string) error {
	return vault.DeleteEnvironment(s.currentDir(), id, s.keyStore)
}

func (s *PendulumService) SaveGlobals(vars []vault.Variable) error {
	return vault.SaveGlobals(s.currentDir(), vars, s.keyStore)
}

func (s *PendulumService) SavePreset(p vault.Preset) error {
	return vault.SavePreset(s.currentDir(), p, s.keyStore)
}

func (s *PendulumService) DeletePreset(id string) error {
	dir := s.currentDir()
	if err := vault.DeletePreset(dir, id, s.keyStore); err != nil {
		return err
	}
	_ = registry.ClearPresetSelections(s.activeWorkspaceID(dir), id)
	return nil
}

func (s *PendulumService) SaveCollection(col vault.Collection) error {
	return vault.SaveCollection(s.currentDir(), col, s.keyStore)
}

// DeleteCollection removes a collection file and ungroups its requests.
func (s *PendulumService) DeleteCollection(id string) error {
	return vault.DeleteCollection(s.currentDir(), id, s.keyStore)
}

func (s *PendulumService) SaveRequest(req vault.Request) error {
	return vault.SaveRequest(s.currentDir(), req, s.keyStore)
}

func (s *PendulumService) DeleteRequest(id string) error {
	dir := s.currentDir()
	if err := vault.DeleteRequest(dir, id, s.keyStore); err != nil {
		return err
	}
	_ = registry.DeleteRequestPreset(s.activeWorkspaceID(dir), id)
	return nil
}

// ListHistory returns execution history for the active workspace (newest first).
func (s *PendulumService) ListHistory() ([]history.Entry, error) {
	snap, err := vault.LoadWorkspace(s.currentDir(), s.keyStore)
	if err != nil {
		return nil, err
	}
	cfg, _ := settings.Load()
	store, err := history.Open(snap.Manifest.WorkspaceID, cfg.HistoryRetentionCap, s.keyStore)
	if err != nil {
		return nil, err
	}
	entries, err := store.List()
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}
	return entries, nil
}

func (s *PendulumService) ClearHistory() error {
	snap, err := vault.LoadWorkspace(s.currentDir(), s.keyStore)
	if err != nil {
		return err
	}
	store, err := history.Open(snap.Manifest.WorkspaceID, history.DefaultRetentionCap)
	if err != nil {
		return err
	}
	return store.Clear()
}

func (s *PendulumService) ExecuteRequest(
	ctx context.Context,
	req vault.Request,
	activeEnvID string,
	presetID string,
) (*runner.Response, error) {
	snap, err := vault.LoadWorkspace(s.currentDir(), s.keyStore)
	if err != nil {
		return nil, err
	}
	cfg, _ := settings.Load()
	runCtx, cancel := context.WithCancel(ctx)
	s.reqMu.Lock()
	s.reqSeq++
	seq := s.reqSeq
	s.reqCancel = cancel
	s.reqMu.Unlock()
	defer func() {
		cancel()
		s.reqMu.Lock()
		if s.reqSeq == seq {
			s.reqCancel = nil
		}
		s.reqMu.Unlock()
	}()
	return runner.ExecuteWorkspaceRequest(runCtx, snap, req, runner.ExecOptions{
		ActiveEnv:           activeEnvID,
		Preset:              presetID,
		Source:              "ui",
		RedactOutput:        cfg.RedactResponseAndSent,
		RecordHistory:       true,
		HistoryRetentionCap: cfg.HistoryRetentionCap,
		KeyStore:            s.keyStore,
		Proxy:               cfg.Proxy,
		PluginManager:       s.pluginMgr,
	})
}

func (s *PendulumService) CancelRequest() {
	s.reqMu.Lock()
	cancel := s.reqCancel
	s.reqMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (s *PendulumService) GetSettings() (settings.Settings, error) {
	return settings.Load()
}

func (s *PendulumService) SaveSettings(cfg settings.Settings) (settings.Settings, error) {
	// Preserve plugin configs if the caller omitted the map.
	if cfg.Plugins == nil {
		if existing, err := settings.Load(); err == nil && existing.Plugins != nil {
			cfg.Plugins = existing.Plugins
		}
	}
	saved, err := settings.Save(cfg)
	if err != nil {
		return saved, err
	}
	s.keyStore.SetAutoLockTimeout(time.Duration(saved.AutoLockMinutes) * time.Minute)
	if s.pluginMgr != nil {
		s.pluginMgr.ApplySettings(saved.Plugins)
	}
	return saved, nil
}

func (s *PendulumService) ListPlugins(ctx context.Context) []plugins.PluginInfo {
	if s.pluginMgr == nil {
		return []plugins.PluginInfo{}
	}
	return s.pluginMgr.List(ctx)
}

func (s *PendulumService) CheckPluginStatus(ctx context.Context, pluginID string) (plugins.Status, error) {
	if s.pluginMgr == nil {
		return plugins.Status{}, errors.New("plugin manager unavailable")
	}
	return s.pluginMgr.CheckStatus(ctx, pluginID)
}

func (s *PendulumService) UpdatePluginConfig(
	ctx context.Context,
	pluginID string,
	enabled bool,
	config map[string]any,
) ([]plugins.PluginInfo, error) {
	cfg, err := settings.Load()
	if err != nil {
		return nil, err
	}
	if cfg.Plugins == nil {
		cfg.Plugins = make(map[string]settings.PluginConfig)
	}
	cfg.Plugins[pluginID] = settings.PluginConfig{
		Enabled: enabled,
		Config:  config,
	}
	saved, err := settings.Save(cfg)
	if err != nil {
		return nil, err
	}
	if s.pluginMgr != nil {
		s.pluginMgr.ApplySettings(saved.Plugins)
		return s.pluginMgr.List(ctx), nil
	}
	return []plugins.PluginInfo{}, nil
}

func (s *PendulumService) ClearPluginCache(pluginID string) {
	if s.pluginMgr != nil {
		s.pluginMgr.ClearCache(pluginID)
	}
}

// ChangeMasterPassword rotates the master password for the active workspace
// and re-encrypts any existing execution history with the new vault key.
func (s *PendulumService) ChangeMasterPassword(currentPassword, newPassword string) error {
	var (
		histStore       *history.Store
		existingEntries []history.Entry
		hadHistory      bool
		histErr         error
	)
	if snap, err := vault.LoadWorkspace(s.currentDir(), s.keyStore); err == nil && snap.Manifest.WorkspaceID != "" {
		cfg, _ := settings.Load()
		if hs, err := history.Open(snap.Manifest.WorkspaceID, cfg.HistoryRetentionCap, s.keyStore); err == nil && hs.Exists() {
			histStore = hs
			hadHistory = true
			existingEntries, histErr = hs.List()
		}
	}

	if err := vault.ChangeMasterPassword(s.currentDir(), currentPassword, newPassword, s.keyStore); err != nil {
		return err
	}

	if histStore != nil && hadHistory && histErr == nil {
		if len(existingEntries) > 0 {
			if err := histStore.SaveAll(existingEntries); err != nil {
				return err
			}
		} else {
			_ = histStore.Clear()
		}
	}
	return nil
}

type CloneWorkspaceResult struct {
	ClonedDir     string                    `json:"clonedDir"`
	WorkspacePath string                    `json:"workspacePath,omitempty"`
	Workspaces    []registry.WorkspaceEntry `json:"workspaces,omitempty"`
	Status        WorkspaceStatus           `json:"status"`
}

// OpenWorkspaceAt validates, registers, and switches to an existing local
// Pendulum workspace directory.
func (s *PendulumService) OpenWorkspaceAt(dir string) (WorkspaceStatus, error) {
	resolved, err := vault.ExpandWorkspacePath(dir)
	if err != nil {
		return s.WorkspaceStatus(), err
	}
	if !vault.WorkspaceExists(resolved) {
		return s.WorkspaceStatus(), errors.New("selected folder does not contain a Pendulum workspace (manifest.json not found)")
	}
	var manifest vault.Manifest
	raw, err := os.ReadFile(filepath.Join(resolved, "manifest.json"))
	if err != nil {
		return s.WorkspaceStatus(), err
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return s.WorkspaceStatus(), fmt.Errorf("invalid manifest.json: %w", err)
	}
	name := manifest.Name
	if name == "" {
		name = filepath.Base(resolved)
	}
	_ = registry.Register(registry.WorkspaceEntry{
		ID:   manifest.WorkspaceID,
		Name: name,
		Path: resolved,
	})
	return s.SwitchWorkspace(resolved), nil
}

// OpenExistingWorkspace opens a native OS folder picker to load an existing local
// Pendulum workspace directory (e.g., from a cloned Git repository).
func (s *PendulumService) OpenExistingWorkspace() (WorkspaceStatus, error) {
	dir, err := application.Get().Dialog.OpenFile().
		SetTitle("Open Pendulum Workspace Folder").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		PromptForSingleSelection()
	if err != nil {
		return s.WorkspaceStatus(), err
	}
	if dir == "" {
		return s.WorkspaceStatus(), nil
	}
	return s.OpenWorkspaceAt(dir)
}

// CloneWorkspace clones a Git repository into destDir and opens the discovered
// workspace (or returns the list when multiple workspaces are found).
func (s *PendulumService) CloneWorkspace(ctx context.Context, repoURL, destDir string) (*CloneWorkspaceResult, error) {
	cloneCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()

	clonedDir, workspaces, err := vault.CloneWorkspaceRepo(cloneCtx, repoURL, destDir)
	if err != nil {
		return nil, err
	}
	if len(workspaces) == 0 {
		return &CloneWorkspaceResult{
			ClonedDir: clonedDir,
			Status:    s.WorkspaceStatus(),
		}, nil
	}
	if len(workspaces) == 1 {
		status, err := s.OpenWorkspaceAt(workspaces[0])
		if err != nil {
			return nil, err
		}
		return &CloneWorkspaceResult{
			ClonedDir:     clonedDir,
			WorkspacePath: workspaces[0],
			Status:        status,
		}, nil
	}

	entries := make([]registry.WorkspaceEntry, 0, len(workspaces))
	for _, wsPath := range workspaces {
		var manifest vault.Manifest
		if raw, readErr := os.ReadFile(filepath.Join(wsPath, "manifest.json")); readErr == nil {
			_ = json.Unmarshal(raw, &manifest)
		}
		name := manifest.Name
		if name == "" {
			name = filepath.Base(wsPath)
		}
		entries = append(entries, registry.WorkspaceEntry{
			ID:   manifest.WorkspaceID,
			Name: name,
			Path: wsPath,
		})
	}
	return &CloneWorkspaceResult{
		ClonedDir:  clonedDir,
		Workspaces: entries,
		Status:     s.WorkspaceStatus(),
	}, nil
}

func (s *PendulumService) GitStatus(ctx context.Context) (vault.GitStatus, error) {
	statusCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return vault.GetGitStatus(statusCtx, s.currentDir())
}

func (s *PendulumService) GitFetch(ctx context.Context) (vault.GitStatus, error) {
	fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return vault.GitFetch(fetchCtx, s.currentDir())
}

func (s *PendulumService) GitPull(ctx context.Context) (string, error) {
	pullCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return vault.GitPull(pullCtx, s.currentDir())
}

func (s *PendulumService) GitCommitAndPush(ctx context.Context, message string) (string, error) {
	pushCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return vault.GitCommitAndPush(pushCtx, s.currentDir(), message)
}

func (s *PendulumService) GitCommitAndPushOptions(ctx context.Context, message string, files []string, newBranch string) (vault.GitCommitResult, error) {
	pushCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	return vault.GitCommitAndPushWithOptions(pushCtx, s.currentDir(), message, files, newBranch)
}

func (s *PendulumService) GitDiscardFile(ctx context.Context, relPath string) error {
	discardCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return vault.GitDiscardFile(discardCtx, s.currentDir(), relPath)
}

func (s *PendulumService) OpenExternalURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return errors.New("invalid URL")
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
	default:
		return errors.New("only http and https URLs are supported")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", u.String())
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", u.String())
	default:
		cmd = exec.Command("xdg-open", u.String())
	}
	return cmd.Start()
}

func (s *PendulumService) GitSwitchBranch(ctx context.Context, branch string) (vault.GitStatus, error) {
	swCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := vault.GitSwitchBranch(swCtx, s.currentDir(), branch); err != nil {
		return vault.GitStatus{}, err
	}
	return vault.GetGitStatus(swCtx, s.currentDir())
}

func (s *PendulumService) GitCreateBranch(ctx context.Context, branch string) (vault.GitStatus, error) {
	crCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := vault.GitCreateBranch(crCtx, s.currentDir(), branch); err != nil {
		return vault.GitStatus{}, err
	}
	return vault.GetGitStatus(crCtx, s.currentDir())
}

func (s *PendulumService) GitDeleteBranch(ctx context.Context, branch string, force bool) (vault.GitStatus, error) {
	delCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := vault.GitDeleteBranch(delCtx, s.currentDir(), branch, force); err != nil {
		return vault.GitStatus{}, err
	}
	return vault.GetGitStatus(delCtx, s.currentDir())
}

func (s *PendulumService) GitPruneBranches(ctx context.Context) (vault.GitPruneResult, error) {
	pruneCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return vault.GitPruneBranches(pruneCtx, s.currentDir())
}

func (s *PendulumService) GitFileDiff(ctx context.Context, relPath string) (string, error) {
	diffCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return vault.GitFileDiff(diffCtx, s.currentDir(), relPath)
}

func revealFolder(dir string) error {
	if _, err := os.Stat(dir); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "windows":
		cmd = exec.Command("explorer", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	return cmd.Start()
}

func (s *PendulumService) RevealWorkspaceFolder() error {
	return revealFolder(s.currentDir())
}

func (s *PendulumService) RevealLogsFolder() error {
	dir := s.DiagnosticsStatus().LogsDir
	if dir == "" {
		return errors.New("logs directory is not available")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return revealFolder(dir)
}

func (s *PendulumService) ReportFrontendError(source, message, stack string) {
	if m := s.diagnosticsManager(); m != nil {
		m.ReportFrontendError(source, message, stack)
		return
	}
	log.Printf("[ERROR] [frontend:%s] %s", source, diagnostics.Sanitize(message))
}

func (s *PendulumService) DiagnosticsStatus() diagnostics.Status {
	if m := s.diagnosticsManager(); m != nil {
		return m.Status()
	}
	cfgDir, _ := settings.ConfigDir()
	logsDir := ""
	if cfgDir != "" {
		logsDir = filepath.Join(cfgDir, "logs")
	}
	return diagnostics.Status{LogsDir: logsDir}
}

func (s *PendulumService) GetDiagnosticsSummary() (string, error) {
	if m := s.diagnosticsManager(); m != nil {
		return m.BuildSummary(diagnostics.SummaryMeta{
			Version:   AppVersion,
			GoVersion: runtime.Version(),
			OS:        runtime.GOOS,
			Arch:      runtime.GOARCH,
		}), nil
	}
	return fmt.Sprintf("### Pendulum Diagnostics\n- **Version:** %s\n- **Runtime:** %s\n- **Platform:** %s/%s\n", AppVersion, runtime.Version(), runtime.GOOS, runtime.GOARCH), nil
}

func (s *PendulumService) DismissCrashReport() error {
	if m := s.diagnosticsManager(); m != nil {
		return m.DismissCrash()
	}
	return nil
}

func (s *PendulumService) AppInfo() AppInfo {
	cfgDir, _ := settings.ConfigDir()
	return AppInfo{
		Version:   AppVersion,
		GoVersion: runtime.Version(),
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		ConfigDir: cfgDir,
	}
}

func (s *PendulumService) CLIStatus() cliinstall.Status {
	return cliinstall.GetStatus()
}

func (s *PendulumService) InstallCLI() (cliinstall.Status, error) {
	return cliinstall.Install()
}

func (s *PendulumService) UninstallCLI() (cliinstall.Status, error) {
	return cliinstall.Uninstall()
}

func (s *PendulumService) CheckForUpdates() UpdateCheckResult {
	client := &http.Client{Timeout: 5 * time.Second}
	if cfg, err := settings.Load(); err == nil {
		if proxyFunc, _, err := runner.BuildProxyFunc(cfg.Proxy); err == nil {
			client.Transport = &http.Transport{Proxy: proxyFunc}
		}
	}
	req, err := http.NewRequest(http.MethodGet, releasesAPIURL, nil)
	if err != nil {
		return UpdateCheckResult{
			CurrentVersion: AppVersion,
			Message:        fmt.Sprintf("Running %s (update check unavailable).", AppVersion),
		}
	}
	req.Header.Set("User-Agent", pendulum.UserAgent())
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return UpdateCheckResult{
			CurrentVersion: AppVersion,
			Message:        fmt.Sprintf("Running %s (could not reach update server).", AppVersion),
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return UpdateCheckResult{
			CurrentVersion: AppVersion,
			Message:        fmt.Sprintf("Running %s (no published releases found yet).", AppVersion),
		}
	}
	if resp.StatusCode != http.StatusOK {
		return UpdateCheckResult{
			CurrentVersion: AppVersion,
			Message:        fmt.Sprintf("Running %s (update check returned HTTP %d).", AppVersion, resp.StatusCode),
		}
	}

	var rel struct {
		TagName string          `json:"tag_name"`
		HTMLURL string          `json:"html_url"`
		Assets  []updater.Asset `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil || rel.TagName == "" {
		return UpdateCheckResult{
			CurrentVersion: AppVersion,
			Message:        fmt.Sprintf("Running %s (up to date).", AppVersion),
		}
	}

	latest := strings.TrimSpace(rel.TagName)
	current := strings.TrimSpace(AppVersion)
	if latest != current && !strings.HasPrefix(current, latest) {
		exe, _ := os.Executable()
		selected := updater.SelectAssets(runtime.GOOS, exe, rel.Assets)
		canSelf, hint := updater.CanSelfUpdate()
		if canSelf && (selected.DownloadURL == "" || selected.ChecksumsURL == "") {
			canSelf = false
			hint = "Release is missing a verified package for this platform."
		}
		return UpdateCheckResult{
			CurrentVersion:  current,
			LatestVersion:   latest,
			UpdateAvailable: true,
			ReleaseURL:      rel.HTMLURL,
			DownloadURL:     selected.DownloadURL,
			CanSelfUpdate:   canSelf,
			SelfUpdateHint:  hint,
			Message:         fmt.Sprintf("Update available: %s (you have %s).", latest, current),
		}
	}
	return UpdateCheckResult{
		CurrentVersion: current,
		LatestVersion:  latest,
		ReleaseURL:     rel.HTMLURL,
		Message:        fmt.Sprintf("You're up to date (%s).", current),
	}
}

func (s *PendulumService) InstallUpdate() error {
	apiClient := &http.Client{Timeout: 15 * time.Second}
	dlClient := &http.Client{Timeout: 10 * time.Minute}
	if cfg, err := settings.Load(); err == nil {
		if proxyFunc, _, err := runner.BuildProxyFunc(cfg.Proxy); err == nil {
			tr := &http.Transport{Proxy: proxyFunc}
			apiClient.Transport = tr
			dlClient.Transport = tr
		}
	}

	req, err := http.NewRequest(http.MethodGet, releasesAPIURL, nil)
	if err != nil {
		return fmt.Errorf("build release request: %w", err)
	}
	req.Header.Set("User-Agent", pendulum.UserAgent())
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := apiClient.Do(req)
	if err != nil {
		return fmt.Errorf("could not reach update server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("update server returned HTTP %d", resp.StatusCode)
	}

	var rel struct {
		TagName string          `json:"tag_name"`
		Assets  []updater.Asset `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return fmt.Errorf("parse release metadata: %w", err)
	}

	exe, _ := os.Executable()
	selected := updater.SelectAssets(runtime.GOOS, exe, rel.Assets)
	err = updater.Apply(context.Background(), dlClient, pendulum.UserAgent(), selected, func(p updater.Progress) {
		if app := application.Get(); app != nil {
			app.Event.Emit("update:progress", p)
		}
	})
	if err != nil {
		return err
	}

	s.keyStore.Lock()
	time.AfterFunc(300*time.Millisecond, func() {
		if app := application.Get(); app != nil {
			app.Quit()
		}
	})
	return nil
}

func (s *PendulumService) SaveResponseFile(defaultName, content string) (string, error) {
	if defaultName == "" {
		defaultName = "response.json"
	}
	path, err := application.Get().Dialog.SaveFile().
		SetFilename(defaultName).
		CanCreateDirectories(true).
		PromptForSingleSelection()
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", nil
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func (s *PendulumService) ImportCurl(curlCmd, collectionID string) (*vault.Request, error) {
	req, err := runner.ParseCurl(curlCmd)
	if err != nil {
		return nil, err
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	req.ID = fmt.Sprintf("req-%x", b)
	req.CollectionID = strings.TrimSpace(collectionID)
	if err := vault.SaveRequest(s.currentDir(), req, s.keyStore); err != nil {
		return nil, err
	}
	return &req, nil
}

// PickBundleFile opens a native file dialog to select an exported Pendulum bundle JSON file.
func (s *PendulumService) PickBundleFile() (string, error) {
	return application.Get().Dialog.OpenFile().
		SetTitle("Select Pendulum Bundle").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("Pendulum Bundles (*.json)", "*.json").
		PromptForSingleSelection()
}

// InspectBundleFile reads and inspects a Pendulum bundle without decrypting encrypted payloads.
func (s *PendulumService) InspectBundleFile(filePath string) (*bundle.InspectResult, error) {
	resolved, err := vault.ExpandWorkspacePath(filePath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(resolved)
	if err != nil {
		return nil, err
	}
	return bundle.Inspect(raw)
}

// ImportBundleAsWorkspace parses (and decrypts, if encrypted) a Pendulum bundle
// before creating a new workspace directory, imports all entities under masterPassword,
// registers the workspace, and sets it as active.
func (s *PendulumService) ImportBundleAsWorkspace(
	filePath string,
	bundlePassphrase string,
	name string,
	dir string,
	masterPassword string,
) (*vault.WorkspaceSnapshot, error) {
	resolvedFile, err := vault.ExpandWorkspacePath(filePath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(resolvedFile)
	if err != nil {
		return nil, err
	}
	payload, err := bundle.Parse(raw, bundlePassphrase)
	if err != nil {
		return nil, err
	}

	wsName := strings.TrimSpace(name)
	if wsName == "" {
		wsName = strings.TrimSpace(payload.WorkspaceName)
	}
	if wsName == "" {
		wsName = "Imported Workspace"
	}

	var resolvedDir string
	if strings.TrimSpace(dir) == "" {
		resolvedDir, err = vault.SuggestWorkspaceDir(wsName)
	} else {
		resolvedDir, err = vault.ExpandWorkspacePath(dir)
	}
	if err != nil {
		return nil, err
	}
	if vault.WorkspaceExists(resolvedDir) {
		return nil, errors.New("a workspace already exists at this path; choose an empty folder")
	}

	s.clearPluginCaches()
	snap, err := bundle.ImportAsNewWorkspace(resolvedDir, wsName, masterPassword, payload, s.keyStore)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.workspacePath = resolvedDir
	s.mu.Unlock()
	_ = registry.Register(registry.WorkspaceEntry{
		ID:   snap.Manifest.WorkspaceID,
		Name: snap.Manifest.Name,
		Path: resolvedDir,
	})
	_ = registry.SetLastWorkspace(resolvedDir)
	return snap, nil
}

func (s *PendulumService) ExportBundle(collectionID, mode, passphrase string) (*bundle.ExportResult, error) {
	snap, err := vault.LoadWorkspace(s.currentDir(), s.keyStore)
	if err != nil {
		return nil, err
	}
	return bundle.Export(snap, bundle.ExportOptions{
		CollectionID: collectionID,
		Mode:         bundle.Mode(strings.ToLower(strings.TrimSpace(mode))),
		Passphrase:   passphrase,
	})
}

func (s *PendulumService) PickOpenAPIFile() (string, error) {
	return application.Get().Dialog.OpenFile().
		SetTitle("Select OpenAPI Specification").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("OpenAPI Specs (*.json, *.yaml, *.yml)", "*.json;*.yaml;*.yml").
		PromptForSingleSelection()
}

func (s *PendulumService) planOpenAPIImport(
	ctx context.Context,
	source string,
	rawSpec string,
	collectionID string,
	headers map[string]string,
) (*openapi.ImportResult, error) {
	snap, err := vault.LoadWorkspace(s.currentDir(), s.keyStore)
	if err != nil {
		return nil, err
	}

	var loaded *openapi.LoadedSpec
	if strings.TrimSpace(rawSpec) != "" {
		loaded, err = openapi.LoadRaw([]byte(rawSpec))
	} else {
		fetchOpts := openapi.FetchOptions{Headers: headers}
		if collectionID != "" {
			for _, col := range snap.Collections {
				if col.ID == collectionID && col.Source != nil {
					fetchOpts.ETag = col.Source.ETag
					fetchOpts.LastModified = col.Source.LastModified
					break
				}
			}
		}
		if cfg, err := settings.Load(); err == nil {
			if proxyFunc, _, err := runner.BuildProxyFunc(cfg.Proxy); err == nil {
				fetchOpts.DisableProxy = cfg.Proxy.Mode == "none"
				fetchOpts.ProxyFunc = proxyFunc
			}
		}
		loaded, err = openapi.LoadSource(ctx, source, fetchOpts)
	}
	if err != nil {
		return nil, err
	}
	if loaded.NotModified {
		return &openapi.ImportResult{
			CollectionID: collectionID,
			NotModified:  true,
			Applied:      false,
			Diff: openapi.ShapeDiff{
				Added:           []openapi.DiffItem{},
				Updated:         []openapi.DiffItem{},
				LossyOrOrphaned: []openapi.DiffItem{},
			},
		}, nil
	}

	parsed, err := openapi.ParseSpec(loaded.Raw)
	if err != nil {
		return nil, err
	}
	return openapi.PlanSync(snap, loaded, parsed, collectionID, collectionID != "")
}

// PreviewOpenAPIImport loads and parses an OpenAPI spec (from a file/URL or pasted rawSpec)
// and returns the pre-sync ShapeDiff without modifying workspace files.
func (s *PendulumService) PreviewOpenAPIImport(
	ctx context.Context,
	source string,
	rawSpec string,
	collectionID string,
	headers map[string]string,
) (*openapi.ImportResult, error) {
	return s.planOpenAPIImport(ctx, source, rawSpec, collectionID, headers)
}

// ApplyOpenAPIImport imports or syncs an OpenAPI spec (from a file/URL or pasted rawSpec)
// into the active workspace.
func (s *PendulumService) ApplyOpenAPIImport(
	ctx context.Context,
	source string,
	rawSpec string,
	collectionID string,
	headers map[string]string,
) (*openapi.ImportResult, error) {
	res, err := s.planOpenAPIImport(ctx, source, rawSpec, collectionID, headers)
	if err != nil {
		return nil, err
	}
	if !res.NotModified {
		if err := openapi.ApplyImportResult(s.currentDir(), res, s.keyStore); err != nil {
			return nil, err
		}
		res.Applied = true
	}
	return res, nil
}
