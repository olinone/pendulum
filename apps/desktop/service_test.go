package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/olinone/pendulum/internal/bundle"
	"github.com/olinone/pendulum/internal/diagnostics"
	"github.com/olinone/pendulum/internal/settings"
	"github.com/olinone/pendulum/internal/updater"
	"github.com/olinone/pendulum/internal/vault"
)

func isolateServiceEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("AppData", dir)
	t.Setenv("PENDULUM_WORKSPACE", "")
	return dir
}

func TestServiceWorkspaceLifecycleAndCRUD(t *testing.T) {
	isolateServiceEnv(t)

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)

	status := svc.WorkspaceStatus()
	if status.Initialized || status.Unlocked {
		t.Fatalf("expected uninitialized locked workspace initially, got %+v", status)
	}
	if bs := svc.BrokerStatus(); bs.Unlocked {
		t.Fatalf("expected broker locked initially, got %+v", bs)
	}

	snap, err := svc.InitWorkspace("Main", "pw1")
	if err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	if snap.Manifest.Name != "Main" {
		t.Fatalf("unexpected manifest name: %q", snap.Manifest.Name)
	}
	status = svc.WorkspaceStatus()
	if !status.Initialized || !status.Unlocked {
		t.Fatalf("expected initialized unlocked workspace, got %+v", status)
	}
	if !svc.BrokerStatus().Unlocked {
		t.Fatal("expected broker unlocked after InitWorkspace")
	}

	// Lock and Unlock (wrong + right).
	svc.Lock()
	if svc.BrokerStatus().Unlocked {
		t.Fatal("expected broker locked after Lock()")
	}
	if _, err := svc.Unlock("wrong"); err == nil {
		t.Fatal("expected Unlock with wrong password to fail")
	}
	if _, err := svc.Unlock("pw1"); err != nil {
		t.Fatalf("Unlock right password: %v", err)
	}
	if _, err := svc.LoadWorkspace(); err != nil {
		t.Fatalf("LoadWorkspace: %v", err)
	}

	// Rename updates manifest and registry entry.
	renamed, err := svc.RenameWorkspace("Main Renamed")
	if err != nil || renamed.Name != "Main Renamed" {
		t.Fatalf("RenameWorkspace: err=%v manifest=%+v", err, renamed)
	}
	regList, err := svc.ListWorkspaces()
	if err != nil || len(regList) != 1 || regList[0].Name != "Main Renamed" {
		t.Fatalf("expected registry updated after rename, got %+v (err=%v)", regList, err)
	}
	wsManifest, err := svc.UpdateWorkspaceSettings(vault.WorkspaceSettings{EncryptPresetDescriptions: true})
	if err != nil || !wsManifest.Settings.EncryptPresetDescriptions {
		t.Fatalf("UpdateWorkspaceSettings: err=%v manifest=%+v", err, wsManifest)
	}

	if err := svc.SaveGlobals([]vault.Variable{{Key: "gVar", Value: "gVal"}}); err != nil {
		t.Fatalf("SaveGlobals: %v", err)
	}
	if err := svc.SaveEnvironment(vault.Environment{ID: "env-dev", Name: "dev", Variables: []vault.Variable{{Key: "k", Value: "v"}}}); err != nil {
		t.Fatalf("SaveEnvironment: %v", err)
	}
	if err := svc.SavePreset(vault.Preset{ID: "p-1", Name: "smoke", Variables: []vault.Variable{{Key: "pk", Value: "pv"}}}); err != nil {
		t.Fatalf("SavePreset: %v", err)
	}
	if err := svc.SaveCollection(vault.Collection{ID: "col-1", Name: "Billing"}); err != nil {
		t.Fatalf("SaveCollection: %v", err)
	}
	if err := svc.SaveRequest(vault.Request{ID: "req-1", CollectionID: "col-1", Name: "List", Method: "GET", URL: "https://api.example.com"}); err != nil {
		t.Fatalf("SaveRequest: %v", err)
	}

	// Deleting a collection ungroups its requests without deleting them.
	if err := svc.DeleteCollection("col-1"); err != nil {
		t.Fatalf("DeleteCollection: %v", err)
	}
	reloaded, err := svc.LoadWorkspace()
	if err != nil {
		t.Fatalf("LoadWorkspace after DeleteCollection: %v", err)
	}
	if len(reloaded.Collections) != 0 || len(reloaded.Requests) != 1 || reloaded.Requests[0].CollectionID != "" {
		t.Fatalf("expected request ungrouped after DeleteCollection, got cols=%+v reqs=%+v", reloaded.Collections, reloaded.Requests)
	}

	if err := svc.DeleteRequest("req-1"); err != nil {
		t.Fatalf("DeleteRequest: %v", err)
	}
	if err := svc.DeletePreset("p-1"); err != nil {
		t.Fatalf("DeletePreset: %v", err)
	}
	if err := svc.DeleteEnvironment("env-dev"); err != nil {
		t.Fatalf("DeleteEnvironment: %v", err)
	}

	// Create second workspace, list, switch, delete.
	firstPath := svc.WorkspaceStatus().Path
	secondSnap, err := svc.CreateWorkspace("Second", "", "pw2")
	if err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	secondPath := secondSnap.Path
	list, err := svc.ListWorkspaces()
	if err != nil || len(list) != 2 {
		t.Fatalf("expected 2 workspaces, got %+v (err=%v)", list, err)
	}

	swStatus := svc.SwitchWorkspace(firstPath)
	if swStatus.Unlocked || swStatus.Path != firstPath {
		t.Fatalf("expected locked switch to first workspace, got %+v", swStatus)
	}

	delStatus, err := svc.DeleteWorkspace(secondPath)
	if err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}
	if _, err := os.Stat(secondPath); !os.IsNotExist(err) {
		t.Fatalf("expected second workspace dir removed, err=%v", err)
	}
	if delStatus.Path != firstPath {
		t.Fatalf("expected active workspace to remain %q, got %q", firstPath, delStatus.Path)
	}
	list, err = svc.ListWorkspaces()
	if err != nil || len(list) != 1 {
		t.Fatalf("expected 1 workspace after delete, got %+v (err=%v)", list, err)
	}

	// Custom path workspace creation, duplicate guard, fingerprint, and safe delete.
	suggested := svc.DefaultWorkspacePath("Team API")
	if !strings.HasSuffix(suggested, filepath.Join("pendulum", "workspaces", "team-api")) {
		t.Fatalf("unexpected DefaultWorkspacePath: %q", suggested)
	}
	customDir := filepath.Join(t.TempDir(), "repo-api")
	if err := os.MkdirAll(customDir, 0o755); err != nil {
		t.Fatalf("mkdir customDir: %v", err)
	}
	unrelated := filepath.Join(customDir, "notes.txt")
	if err := os.WriteFile(unrelated, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write unrelated: %v", err)
	}
	customSnap, err := svc.CreateWorkspace("Team API", customDir, "pw3")
	if err != nil {
		t.Fatalf("CreateWorkspace custom path: %v", err)
	}
	if customSnap.Path != customDir {
		t.Fatalf("expected custom path %q, got %q", customDir, customSnap.Path)
	}
	if _, err := svc.CreateWorkspace("Dup", customDir, "pw4"); err == nil {
		t.Fatal("expected CreateWorkspace on existing workspace directory to fail")
	}

	fp1, err := svc.WorkspaceFingerprint()
	if err != nil || fp1 == "" {
		t.Fatalf("WorkspaceFingerprint 1: err=%v fp=%q", err, fp1)
	}
	if err := os.WriteFile(filepath.Join(customDir, "requests", "ext.json"), []byte(`{"id":"ext","name":"Ext","method":"GET","url":"https://example.com"}`), 0o600); err != nil {
		t.Fatalf("write external request: %v", err)
	}
	fp2, err := svc.WorkspaceFingerprint()
	if err != nil || fp2 == fp1 {
		t.Fatalf("expected fingerprint to change after external disk change: err=%v", err)
	}

	if _, err := svc.DeleteWorkspace(customDir); err != nil {
		t.Fatalf("DeleteWorkspace customDir: %v", err)
	}
	if vault.WorkspaceExists(customDir) {
		t.Fatal("expected workspace manifest removed from customDir")
	}
	if data, err := os.ReadFile(unrelated); err != nil || string(data) != "keep" {
		t.Fatalf("expected unrelated file preserved in customDir, err=%v data=%q", err, string(data))
	}
}

func TestServiceExecuteHistorySettingsAndPasswordRotation(t *testing.T) {
	isolateServiceEnv(t)

	hitCount := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitCount++
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"hit": hitCount})
	}))
	defer ts.Close()

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)
	if _, err := svc.InitWorkspace("ExecWS", "pw1"); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	if err := svc.SaveEnvironment(vault.Environment{
		ID:        "dev",
		Name:      "dev",
		Variables: []vault.Variable{{Key: "baseUrl", Value: ts.URL}},
	}); err != nil {
		t.Fatalf("SaveEnvironment: %v", err)
	}

	req := vault.Request{ID: "ping", Name: "Ping", Method: "GET", URL: "{{baseUrl}}/ping"}
	if err := svc.SaveRequest(req); err != nil {
		t.Fatalf("SaveRequest: %v", err)
	}

	if _, err := svc.ExecuteRequest(context.Background(), req, "dev", ""); err != nil {
		t.Fatalf("ExecuteRequest 1: %v", err)
	}
	time.Sleep(10 * time.Millisecond)
	if _, err := svc.ExecuteRequest(context.Background(), req, "dev", ""); err != nil {
		t.Fatalf("ExecuteRequest 2: %v", err)
	}

	hist, err := svc.ListHistory()
	if err != nil {
		t.Fatalf("ListHistory: %v", err)
	}
	if len(hist) != 2 {
		t.Fatalf("expected 2 history entries, got %d", len(hist))
	}
	// Newest entry appears first.
	if !strings.Contains(hist[0].Body, `"hit":2`) || !strings.Contains(hist[1].Body, `"hit":1`) {
		t.Fatalf("expected newest-first history order, got [0]=%s [1]=%s", hist[0].Body, hist[1].Body)
	}

	// Settings update applies auto-lock timeout at runtime.
	cfg, err := svc.GetSettings()
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	cfg.AutoLockMinutes = 5
	cfg.HistoryRetentionCap = 50
	if _, err := svc.SaveSettings(cfg); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if rem := svc.BrokerStatus().AutoLockInSec; rem <= 240 || rem > 300 {
		t.Fatalf("expected auto-lock countdown near 300s, got %d", rem)
	}

	// Wrong password fails without corrupting history.
	if err := svc.ChangeMasterPassword("wrong-pw", "pw2"); err == nil {
		t.Fatal("expected ChangeMasterPassword with wrong password to fail")
	}
	if hist, err := svc.ListHistory(); err != nil || len(hist) != 2 {
		t.Fatalf("expected history intact after failed rotation, got len=%d err=%v", len(hist), err)
	}

	// Rotate master password and verify encrypted history survives Lock/Unlock with new password.
	if err := svc.ChangeMasterPassword("pw1", "pw2"); err != nil {
		t.Fatalf("ChangeMasterPassword: %v", err)
	}
	svc.Lock()
	if _, err := svc.Unlock("pw1"); err == nil {
		t.Fatal("expected old password to fail after rotation")
	}
	if _, err := svc.Unlock("pw2"); err != nil {
		t.Fatalf("Unlock with new password: %v", err)
	}
	histAfter, err := svc.ListHistory()
	if err != nil || len(histAfter) != 2 {
		t.Fatalf("expected 2 history entries readable after password rotation, got len=%d err=%v", len(histAfter), err)
	}

	if err := svc.ClearHistory(); err != nil {
		t.Fatalf("ClearHistory: %v", err)
	}
	histCleared, err := svc.ListHistory()
	if err != nil || len(histCleared) != 0 {
		t.Fatalf("expected empty history after ClearHistory, got len=%d err=%v", len(histCleared), err)
	}
}

func TestServiceImportCurlExportBundleAndOpenAPI(t *testing.T) {
	isolateServiceEnv(t)

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)
	if _, err := svc.InitWorkspace("ImportWS", "pw1"); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	if err := svc.SaveGlobals([]vault.Variable{{Key: "apiSecret", Value: "bundle-secret-xyz", Secret: true}}); err != nil {
		t.Fatalf("SaveGlobals: %v", err)
	}

	curlReq, err := svc.ImportCurl(`curl -X POST https://api.example.com/items -H "Authorization: Bearer tok" -d '{"a":1}'`, "")
	if err != nil {
		t.Fatalf("ImportCurl: %v", err)
	}
	if curlReq.ID == "" || curlReq.Method != "POST" {
		t.Fatalf("unexpected imported curl request: %+v", curlReq)
	}

	ph, err := svc.ExportBundle("", string(bundle.ModePlaceholders), "")
	if err != nil || strings.Contains(ph.Content, "bundle-secret-xyz") {
		t.Fatalf("placeholders export failed or leaked secret: err=%v", err)
	}
	raw, err := svc.ExportBundle("", string(bundle.ModeRaw), "")
	if err != nil || !strings.Contains(raw.Content, "bundle-secret-xyz") {
		t.Fatalf("raw export failed or missing secret: err=%v", err)
	}
	enc, err := svc.ExportBundle("", string(bundle.ModeEncrypted), "")
	if err != nil || !enc.GeneratedPassphrase || enc.Passphrase == "" {
		t.Fatalf("encrypted export failed: err=%v res=%+v", err, enc)
	}
	var encBundle bundle.EncryptedBundle
	if err := json.Unmarshal([]byte(enc.Content), &encBundle); err != nil {
		t.Fatalf("unmarshal encrypted bundle: %v", err)
	}
	decrypted, err := bundle.DecryptPayload(&encBundle, enc.Passphrase)
	if err != nil || decrypted.WorkspaceName != "ImportWS" {
		t.Fatalf("DecryptPayload failed: err=%v payload=%+v", err, decrypted)
	}

	// OpenAPI preview + apply (pasted YAML)
	yamlSpec := `openapi: 3.0.3
info:
  title: Pasted API
  version: "1.0"
servers:
  - url: https://api.example.com
paths:
  /health:
    get:
      operationId: getHealth
      responses: { "200": { description: ok } }
`
	preview, err := svc.PreviewOpenAPIImport(context.Background(), "", yamlSpec, "", nil)
	if err != nil || preview.Applied || len(preview.Diff.Added) != 1 {
		t.Fatalf("PreviewOpenAPIImport failed: err=%v preview=%+v", err, preview)
	}
	applied, err := svc.ApplyOpenAPIImport(context.Background(), "", yamlSpec, "", nil)
	if err != nil || !applied.Applied || len(applied.Diff.Added) != 1 {
		t.Fatalf("ApplyOpenAPIImport failed: err=%v applied=%+v", err, applied)
	}

	// Remote OpenAPI URL import + 304 Not Modified on second sync
	const etag = `"spec-v1"`
	specSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", etag)
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte(yamlSpec))
	}))
	defer specSrv.Close()

	firstRemote, err := svc.ApplyOpenAPIImport(context.Background(), specSrv.URL, "", "", nil)
	if err != nil || !firstRemote.Applied || firstRemote.NotModified {
		t.Fatalf("first remote ApplyOpenAPIImport failed: err=%v res=%+v", err, firstRemote)
	}
	secondRemote, err := svc.PreviewOpenAPIImport(context.Background(), specSrv.URL, "", firstRemote.CollectionID, nil)
	if err != nil || !secondRemote.NotModified {
		t.Fatalf("expected NotModified=true on cached ETag sync, got err=%v res=%+v", err, secondRemote)
	}
}

func TestServiceAppInfoAndCheckForUpdates(t *testing.T) {
	isolateServiceEnv(t)

	ks := vault.NewKeyStore(15 * time.Minute)
	svc := NewPendulumService(ks)

	info := svc.AppInfo()
	if info.Version == "" || info.GoVersion == "" || info.OS == "" || info.Arch == "" || info.ConfigDir == "" {
		t.Fatalf("expected populated AppInfo, got %+v", info)
	}
	expectedCfgDir, _ := settings.ConfigDir()
	if info.ConfigDir != expectedCfgDir {
		t.Fatalf("expected ConfigDir %q, got %q", expectedCfgDir, info.ConfigDir)
	}

	var statusCode int
	var respTag string
	mockAssets := []updater.Asset{
		{Name: "checksums.txt", BrowserDownloadURL: "https://example.com/checksums.txt"},
		{Name: "Pendulum-1.1.0-darwin-universal.dmg", BrowserDownloadURL: "https://example.com/Pendulum-1.1.0-darwin-universal.dmg"},
		{Name: "pendulum-cli-1.1.0-windows-amd64.zip", BrowserDownloadURL: "https://example.com/pendulum-cli-1.1.0-windows-amd64.zip"},
		{Name: "Pendulum-1.1.0-windows-amd64-installer.exe", BrowserDownloadURL: "https://example.com/Pendulum-1.1.0-windows-amd64-installer.exe"},
		{Name: "Pendulum-1.1.0-windows-amd64.zip", BrowserDownloadURL: "https://example.com/Pendulum-1.1.0-windows-amd64.zip"},
		{Name: "pendulum_1.1.0_amd64.deb", BrowserDownloadURL: "https://example.com/pendulum_1.1.0_amd64.deb"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(statusCode)
		if statusCode == http.StatusOK {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": respTag,
				"html_url": "https://example.com/releases/" + respTag,
				"assets":   mockAssets,
			})
		}
	}))
	defer srv.Close()

	prevURL := releasesAPIURL
	prevVer := AppVersion
	releasesAPIURL = srv.URL
	AppVersion = "v1.0.0"
	t.Cleanup(func() {
		releasesAPIURL = prevURL
		AppVersion = prevVer
	})

	// Up to date
	statusCode, respTag = http.StatusOK, "v1.0.0"
	if res := svc.CheckForUpdates(); res.UpdateAvailable {
		t.Fatalf("expected no update available, got %+v", res)
	}

	// Update available
	statusCode, respTag = http.StatusOK, "v1.1.0"
	res := svc.CheckForUpdates()
	if !res.UpdateAvailable || res.LatestVersion != "v1.1.0" {
		t.Fatalf("expected update v1.1.0 available, got %+v", res)
	}
	exe, _ := os.Executable()
	if want := updater.SelectAssets(runtime.GOOS, exe, mockAssets).DownloadURL; res.DownloadURL != want {
		t.Fatalf("DownloadURL = %q, want %q", res.DownloadURL, want)
	}

	// HTTP 404
	statusCode = http.StatusNotFound
	if res := svc.CheckForUpdates(); res.UpdateAvailable || !strings.Contains(res.Message, "no published releases") {
		t.Fatalf("unexpected 404 result: %+v", res)
	}
}

func makeLocalRepo(t *testing.T, dir string, populate func(string)) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir repo: %v", err)
	}
	populate(dir)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %s (%v)", args, string(out), err)
		}
	}
	run("init")
	run("add", ".")
	run("commit", "-m", "init")
}

func TestServiceOpenWorkspaceAtAndCloneWorkspace(t *testing.T) {
	isolateServiceEnv(t)
	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)

	// OpenWorkspaceAt rejects non-workspace folder.
	plainDir := t.TempDir()
	if _, err := svc.OpenWorkspaceAt(plainDir); err == nil {
		t.Fatal("expected OpenWorkspaceAt on plain directory to fail")
	}

	// OpenWorkspaceAt registers and switches locked to an existing workspace.
	existingDir := filepath.Join(t.TempDir(), "existing-ws")
	tmpKS := vault.NewKeyStore(5 * time.Minute)
	if _, err := vault.InitWorkspace(existingDir, "Existing", "pw1", tmpKS); err != nil {
		t.Fatalf("InitWorkspace existing: %v", err)
	}
	tmpKS.Lock()

	status, err := svc.OpenWorkspaceAt(existingDir)
	if err != nil {
		t.Fatalf("OpenWorkspaceAt: %v", err)
	}
	if status.Path != existingDir || !status.Initialized || status.Unlocked {
		t.Fatalf("unexpected OpenWorkspaceAt status: %+v", status)
	}

	// Clone single-workspace repo -> auto-opens and registers.
	singleRepo := filepath.Join(t.TempDir(), "single-repo")
	makeLocalRepo(t, singleRepo, func(dir string) {
		k := vault.NewKeyStore(5 * time.Minute)
		defer k.Lock()
		if _, err := vault.InitWorkspace(dir, "SingleRepo", "pw1", k); err != nil {
			t.Fatalf("InitWorkspace single: %v", err)
		}
	})
	destSingle := filepath.Join(t.TempDir(), "single-dest")
	res1, err := svc.CloneWorkspace(context.Background(), singleRepo, destSingle)
	if err != nil {
		t.Fatalf("CloneWorkspace single: %v", err)
	}
	if res1.WorkspacePath != destSingle || !res1.Status.Initialized || res1.Status.Path != destSingle {
		t.Fatalf("unexpected single CloneWorkspace result: %+v", res1)
	}

	// Clone multi-workspace repo -> returns list of workspaces to pick from.
	monoRepo := filepath.Join(t.TempDir(), "mono-repo")
	makeLocalRepo(t, monoRepo, func(dir string) {
		k := vault.NewKeyStore(5 * time.Minute)
		defer k.Lock()
		if _, err := vault.InitWorkspace(filepath.Join(dir, "api-a"), "API A", "pw1", k); err != nil {
			t.Fatalf("InitWorkspace api-a: %v", err)
		}
		if _, err := vault.InitWorkspace(filepath.Join(dir, "api-b"), "API B", "pw1", k); err != nil {
			t.Fatalf("InitWorkspace api-b: %v", err)
		}
	})
	destMono := filepath.Join(t.TempDir(), "mono-dest")
	res2, err := svc.CloneWorkspace(context.Background(), monoRepo, destMono)
	if err != nil {
		t.Fatalf("CloneWorkspace mono: %v", err)
	}
	if len(res2.Workspaces) != 2 || res2.WorkspacePath != "" {
		t.Fatalf("expected 2 discovered workspaces without auto-open, got %+v", res2)
	}
	picked, err := svc.OpenWorkspaceAt(res2.Workspaces[0].Path)
	if err != nil || picked.Path != res2.Workspaces[0].Path {
		t.Fatalf("expected OpenWorkspaceAt on chosen mono workspace, err=%v status=%+v", err, picked)
	}

	// Clone empty/plain repo -> returns ClonedDir with no error so UI can initialize inside it.
	plainRepo := filepath.Join(t.TempDir(), "empty-ws-repo")
	makeLocalRepo(t, plainRepo, func(dir string) {
		_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("empty"), 0o644)
	})
	destEmpty := filepath.Join(t.TempDir(), "empty-dest")
	res3, err := svc.CloneWorkspace(context.Background(), plainRepo, destEmpty)
	if err != nil {
		t.Fatalf("CloneWorkspace plain repo: %v", err)
	}
	if res3.ClonedDir != destEmpty || res3.WorkspacePath != "" || len(res3.Workspaces) != 0 {
		t.Fatalf("unexpected empty CloneWorkspace result: %+v", res3)
	}
	initSnap, err := svc.CreateWorkspace("EmptyRepo", res3.ClonedDir, "pw1")
	if err != nil || initSnap.Path != res3.ClonedDir {
		t.Fatalf("CreateWorkspace inside cloned plain repo failed: err=%v snap=%+v", err, initSnap)
	}
	if _, err := os.Stat(filepath.Join(res3.ClonedDir, ".git")); err != nil {
		t.Fatalf("expected .git directory preserved, err=%v", err)
	}
}

func TestServiceGitSync(t *testing.T) {
	isolateServiceEnv(t)
	ctx := context.Background()

	bare := filepath.Join(t.TempDir(), "remote.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatalf("mkdir bare: %v", err)
	}
	cmd := exec.Command("git", "init", "--bare")
	cmd.Dir = bare
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init --bare: %s (%v)", string(out), err)
	}

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)

	destA := filepath.Join(t.TempDir(), "wsA")
	res, err := svc.CloneWorkspace(ctx, bare, destA)
	if err != nil || res.ClonedDir != destA {
		t.Fatalf("CloneWorkspace empty bare: err=%v res=%+v", err, res)
	}
	if _, err := svc.CreateWorkspace("SyncWS", destA, "pw1"); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}

	// Ensure git author identity is configured in the test clone.
	for _, kv := range [][2]string{{"user.name", "Test"}, {"user.email", "test@example.com"}} {
		cfg := exec.Command("git", "config", kv[0], kv[1])
		cfg.Dir = destA
		if out, err := cfg.CombinedOutput(); err != nil {
			t.Fatalf("git config %s: %s (%v)", kv[0], string(out), err)
		}
	}

	st, err := svc.GitStatus(ctx)
	if err != nil || !st.IsRepo || !st.HasRemote || len(st.Changes) == 0 {
		t.Fatalf("expected dirty repo with remote, got %+v (err=%v)", st, err)
	}
	if _, err := svc.GitCommitAndPush(ctx, "Initial commit"); err != nil {
		t.Fatalf("GitCommitAndPush: %v", err)
	}
	stClean, err := svc.GitStatus(ctx)
	if err != nil || len(stClean.Changes) != 0 {
		t.Fatalf("expected clean status after push, got %+v (err=%v)", stClean, err)
	}

	// Clone B pulls latest cleanly.
	destB := filepath.Join(t.TempDir(), "wsB")
	if _, err := svc.CloneWorkspace(ctx, bare, destB); err != nil {
		t.Fatalf("CloneWorkspace B: %v", err)
	}
	for _, kv := range [][2]string{{"user.name", "Test"}, {"user.email", "test@example.com"}} {
		cfg := exec.Command("git", "config", kv[0], kv[1])
		cfg.Dir = destB
		if out, err := cfg.CombinedOutput(); err != nil {
			t.Fatalf("git config %s: %s (%v)", kv[0], string(out), err)
		}
	}
	if _, err := svc.GitPull(ctx); err != nil {
		t.Fatalf("GitPull B: %v", err)
	}
	if _, err := svc.Unlock("pw1"); err != nil {
		t.Fatalf("Unlock B: %v", err)
	}

	// Create branch, push, and switch back.
	baseBranch := stClean.Branch
	featSt, err := svc.GitCreateBranch(ctx, "feat/test-branch")
	if err != nil || featSt.Branch != "feat/test-branch" {
		t.Fatalf("GitCreateBranch: err=%v status=%+v", err, featSt)
	}
	if err := svc.SaveRequest(vault.Request{ID: "fb1", Name: "FB", Method: "GET", URL: "https://example.com"}); err != nil {
		t.Fatalf("SaveRequest fb1: %v", err)
	}
	newDiff, err := svc.GitFileDiff(ctx, "requests/fb1.json")
	if err != nil || !strings.Contains(newDiff, "--- /dev/null") || !strings.Contains(newDiff, "FB") {
		t.Fatalf("unexpected GitFileDiff for new file: err=%v diff=%q", err, newDiff)
	}
	if _, err := svc.GitCommitAndPush(ctx, "Branch change"); err != nil {
		t.Fatalf("GitCommitAndPush on branch: %v", err)
	}
	if err := svc.SaveRequest(vault.Request{ID: "fb1", Name: "FB Updated", Method: "GET", URL: "https://example.com"}); err != nil {
		t.Fatalf("SaveRequest fb1 updated: %v", err)
	}
	modDiff, err := svc.GitFileDiff(ctx, "requests/fb1.json")
	if err != nil || !strings.Contains(modDiff, `-  "name": "FB"`) || !strings.Contains(modDiff, `+  "name": "FB Updated"`) {
		t.Fatalf("unexpected GitFileDiff for modified file: err=%v diff=%q", err, modDiff)
	}
	if _, err := svc.GitCommitAndPush(ctx, "Update FB"); err != nil {
		t.Fatalf("GitCommitAndPush update: %v", err)
	}
	backSt, err := svc.GitSwitchBranch(ctx, baseBranch)
	if err != nil || backSt.Branch != baseBranch {
		t.Fatalf("GitSwitchBranch back: err=%v status=%+v", err, backSt)
	}

	// Selective commit with new branch + per-file discard.
	if err := svc.SaveRequest(vault.Request{ID: "sel1", Name: "Sel1", Method: "GET", URL: "https://example.com/1"}); err != nil {
		t.Fatalf("SaveRequest sel1: %v", err)
	}
	if err := svc.SaveRequest(vault.Request{ID: "sel2", Name: "Sel2", Method: "GET", URL: "https://example.com/2"}); err != nil {
		t.Fatalf("SaveRequest sel2: %v", err)
	}
	resOpts, err := svc.GitCommitAndPushOptions(ctx, "Add sel1", []string{"requests/sel1.json"}, "feat/sel1")
	if err != nil || resOpts.Branch != "feat/sel1" {
		t.Fatalf("GitCommitAndPushOptions: err=%v res=%+v", err, resOpts)
	}
	stAfterOpts, err := svc.GitStatus(ctx)
	if err != nil || len(stAfterOpts.Changes) != 1 || stAfterOpts.Changes[0].Path != "requests/sel2.json" {
		t.Fatalf("expected only sel2.json uncommitted, got %+v (err=%v)", stAfterOpts, err)
	}
	if err := svc.GitDiscardFile(ctx, "requests/sel2.json"); err != nil {
		t.Fatalf("GitDiscardFile sel2: %v", err)
	}
	stClean2, err := svc.GitStatus(ctx)
	if err != nil || len(stClean2.Changes) != 0 {
		t.Fatalf("expected clean status after discard, got %+v (err=%v)", stClean2, err)
	}

	// Delete branch and prune merged branches via service methods.
	if _, err := svc.GitSwitchBranch(ctx, baseBranch); err != nil {
		t.Fatalf("GitSwitchBranch baseBranch: %v", err)
	}
	if _, err := svc.GitCreateBranch(ctx, "feat/local-unmerged"); err != nil {
		t.Fatalf("GitCreateBranch local-unmerged: %v", err)
	}
	if err := svc.SaveRequest(vault.Request{ID: "lu1", Name: "LU1", Method: "GET", URL: "https://example.com/lu1"}); err != nil {
		t.Fatalf("SaveRequest lu1: %v", err)
	}
	for _, args := range [][]string{{"add", "requests/lu1.json"}, {"commit", "-m", "Local unmerged"}} {
		c := exec.Command("git", args...)
		c.Dir = destB
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s (%v)", args, string(out), err)
		}
	}
	if _, err := svc.GitSwitchBranch(ctx, baseBranch); err != nil {
		t.Fatalf("GitSwitchBranch baseBranch: %v", err)
	}
	if _, err := svc.GitDeleteBranch(ctx, "feat/local-unmerged", false); err == nil {
		t.Fatal("expected safe delete of unmerged feat/local-unmerged to fail")
	}
	delSt, err := svc.GitDeleteBranch(ctx, "feat/local-unmerged", true)
	if err != nil {
		t.Fatalf("GitDeleteBranch force: %v", err)
	}
	for _, b := range delSt.LocalBranches {
		if b == "feat/local-unmerged" {
			t.Fatalf("expected feat/local-unmerged removed from LocalBranches, got %v", delSt.LocalBranches)
		}
	}
	if _, err := svc.GitCreateBranch(ctx, "feat/merged-svc"); err != nil {
		t.Fatalf("GitCreateBranch merged-svc: %v", err)
	}
	if _, err := svc.GitSwitchBranch(ctx, baseBranch); err != nil {
		t.Fatalf("GitSwitchBranch back: %v", err)
	}
	pruneRes, err := svc.GitPruneBranches(ctx)
	if err != nil {
		t.Fatalf("GitPruneBranches: %v", err)
	}
	var sawPruned bool
	for _, b := range pruneRes.Deleted {
		if b == "feat/merged-svc" {
			sawPruned = true
		}
	}
	if !sawPruned {
		t.Fatalf("expected feat/merged-svc in pruned list, got %+v", pruneRes)
	}
}

func TestServiceRemembersLastWorkspace(t *testing.T) {
	isolateServiceEnv(t)

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)

	ws1 := filepath.Join(t.TempDir(), "ws1")
	ws2 := filepath.Join(t.TempDir(), "ws2")
	if _, err := svc.CreateWorkspace("One", ws1, "pw1"); err != nil {
		t.Fatalf("CreateWorkspace ws1: %v", err)
	}
	if _, err := svc.CreateWorkspace("Two", ws2, "pw2"); err != nil {
		t.Fatalf("CreateWorkspace ws2: %v", err)
	}
	if err := svc.SaveRequest(vault.Request{ID: "cnt-r1", Name: "R1", Method: "GET", URL: "https://example.com"}); err != nil {
		t.Fatalf("SaveRequest cnt-r1: %v", err)
	}
	if err := svc.SaveCollection(vault.Collection{ID: "cnt-c1", Name: "C1"}); err != nil {
		t.Fatalf("SaveCollection cnt-c1: %v", err)
	}
	if err := svc.SaveEnvironment(vault.Environment{ID: "cnt-e1", Name: "dev"}); err != nil {
		t.Fatalf("SaveEnvironment cnt-e1: %v", err)
	}
	if err := svc.SavePreset(vault.Preset{ID: "cnt-p1", Name: "P1"}); err != nil {
		t.Fatalf("SavePreset cnt-p1: %v", err)
	}

	svc.SwitchWorkspace(ws1)
	svc.SwitchWorkspace(ws2)

	reopened := NewPendulumService(vault.NewKeyStore(15 * time.Minute))
	if got := reopened.WorkspaceStatus().Path; got != ws2 {
		t.Fatalf("expected last workspace %q after reopen, got %q", ws2, got)
	}

	lockedStatus := reopened.WorkspaceStatus()
	if lockedStatus.Unlocked || lockedStatus.Counts == nil {
		t.Fatalf("expected locked status with counts, got %+v", lockedStatus)
	}
	wantCounts := vault.WorkspaceCounts{Requests: 1, Collections: 1, Environments: 1, Presets: 1}
	if *lockedStatus.Counts != wantCounts {
		t.Fatalf("locked WorkspaceStatus.Counts = %+v, want %+v", *lockedStatus.Counts, wantCounts)
	}
	if lockedStatus.IsGitRepo {
		t.Fatalf("expected plain workspace IsGitRepo=false, got %+v", lockedStatus)
	}

	// Mark ws2 as a git repo and verify WorkspaceStatus + ListWorkspaces detect it.
	if err := os.MkdirAll(filepath.Join(ws2, ".git"), 0o755); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	if err := os.WriteFile(filepath.Join(ws2, ".git", "HEAD"), []byte("ref: refs/heads/develop\n"), 0o644); err != nil {
		t.Fatalf("write HEAD: %v", err)
	}
	gitStatus := reopened.WorkspaceStatus()
	if !gitStatus.IsGitRepo || gitStatus.GitBranch != "develop" {
		t.Fatalf("expected git repo on develop, got IsGitRepo=%v GitBranch=%q", gitStatus.IsGitRepo, gitStatus.GitBranch)
	}
	entries, err := reopened.ListWorkspaces()
	if err != nil {
		t.Fatalf("ListWorkspaces: %v", err)
	}
	for _, e := range entries {
		if e.Path == ws1 && e.IsGitRepo {
			t.Fatalf("expected ws1 not git repo, got %+v", e)
		}
		if e.Path == ws2 && (!e.IsGitRepo || e.GitBranch != "develop") {
			t.Fatalf("expected ws2 git repo on develop, got %+v", e)
		}
	}

	reopened.SwitchWorkspace(ws1)
	reopened2 := NewPendulumService(vault.NewKeyStore(15 * time.Minute))
	if got := reopened2.WorkspaceStatus().Path; got != ws1 {
		t.Fatalf("expected last workspace %q after switching back, got %q", ws1, got)
	}

	if _, err := reopened2.DeleteWorkspace(ws1); err != nil {
		t.Fatalf("DeleteWorkspace ws1: %v", err)
	}
	reopened3 := NewPendulumService(vault.NewKeyStore(15 * time.Minute))
	if got := reopened3.WorkspaceStatus().Path; got != ws2 {
		t.Fatalf("expected fallback to %q after deleting last workspace, got %q", ws2, got)
	}
}

func TestServiceSeedStarterWorkspace(t *testing.T) {
	isolateServiceEnv(t)

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)

	wsDir := filepath.Join(t.TempDir(), "starter")
	if _, err := svc.CreateWorkspace("Starter", wsDir, "pw1"); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	snap, err := svc.SeedStarterWorkspace()
	if err != nil {
		t.Fatalf("SeedStarterWorkspace: %v", err)
	}
	if len(snap.Environments) != 1 || len(snap.Collections) != 1 || len(snap.Requests) != 2 {
		t.Fatalf("unexpected starter snapshot: envs=%d cols=%d reqs=%d", len(snap.Environments), len(snap.Collections), len(snap.Requests))
	}
	st := svc.WorkspaceStatus()
	if st.Counts == nil || st.Counts.Requests != 2 || st.Counts.Collections != 1 || st.Counts.Environments != 1 {
		t.Fatalf("unexpected starter WorkspaceStatus.Counts: %+v", st.Counts)
	}
}

func TestServiceResetApp(t *testing.T) {
	isolateServiceEnv(t)

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)

	wsDir := filepath.Join(t.TempDir(), "keep-me")
	if _, err := svc.CreateWorkspace("Keep", wsDir, "pw1"); err != nil {
		t.Fatalf("CreateWorkspace: %v", err)
	}
	if _, err := svc.SaveSettings(settings.Settings{Theme: "DARK", AutoLockMinutes: 30, HistoryRetentionCap: 500}); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}

	if err := svc.ResetApp(); err != nil {
		t.Fatalf("ResetApp: %v", err)
	}

	st := svc.WorkspaceStatus()
	if st.Initialized || st.Unlocked || st.Path != "" {
		t.Fatalf("expected uninitialized locked empty status after ResetApp, got %+v", st)
	}
	entries, err := svc.ListWorkspaces()
	if err != nil || len(entries) != 0 {
		t.Fatalf("expected empty workspace registry after ResetApp, got %+v (err=%v)", entries, err)
	}
	cfg, err := svc.GetSettings()
	if err != nil || cfg.Theme != "SYSTEM" || cfg.AutoLockMinutes != 15 {
		t.Fatalf("expected default settings after ResetApp, got %+v (err=%v)", cfg, err)
	}
	if !vault.WorkspaceExists(wsDir) {
		t.Fatalf("expected workspace folder %q preserved on disk after ResetApp", wsDir)
	}

	reopened := NewPendulumService(vault.NewKeyStore(15 * time.Minute))
	if rst := reopened.WorkspaceStatus(); rst.Initialized || rst.Path != "" {
		t.Fatalf("expected reopened app to start uninitialized after ResetApp, got %+v", rst)
	}
}

func TestServiceImportBundleAsWorkspace(t *testing.T) {
	isolateServiceEnv(t)

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)

	srcDir := filepath.Join(t.TempDir(), "src-ws")
	if _, err := svc.CreateWorkspace("Source", srcDir, "src-pw"); err != nil {
		t.Fatalf("CreateWorkspace source: %v", err)
	}
	if _, err := svc.SeedStarterWorkspace(); err != nil {
		t.Fatalf("SeedStarterWorkspace: %v", err)
	}
	exported, err := svc.ExportBundle("", "encrypted", "share-pw")
	if err != nil {
		t.Fatalf("ExportBundle: %v", err)
	}
	bundlePath := filepath.Join(t.TempDir(), "source.pendulum.enc.json")
	if err := os.WriteFile(bundlePath, []byte(exported.Content), 0o600); err != nil {
		t.Fatalf("write bundle file: %v", err)
	}

	insp, err := svc.InspectBundleFile(bundlePath)
	if err != nil || !insp.Encrypted {
		t.Fatalf("InspectBundleFile: %+v (err=%v)", insp, err)
	}

	badDir := filepath.Join(t.TempDir(), "should-not-exist")
	if _, err := svc.ImportBundleAsWorkspace(bundlePath, "wrong", "Imported", badDir, "new-pw"); err == nil {
		t.Fatal("expected wrong bundle passphrase to fail")
	}
	if _, err := os.Stat(badDir); !os.IsNotExist(err) {
		t.Fatalf("expected target dir %q not created on failed decrypt", badDir)
	}

	destDir := filepath.Join(t.TempDir(), "imported-ws")
	snap, err := svc.ImportBundleAsWorkspace(bundlePath, "share-pw", "Imported", destDir, "new-pw")
	if err != nil {
		t.Fatalf("ImportBundleAsWorkspace: %v", err)
	}
	if snap.Manifest.Name != "Imported" || len(snap.Requests) != 2 || len(snap.Collections) != 1 || len(snap.Environments) != 1 {
		t.Fatalf("unexpected imported snapshot: %+v", snap)
	}
	reopened := NewPendulumService(vault.NewKeyStore(15 * time.Minute))
	if got := reopened.WorkspaceStatus().Path; got != destDir {
		t.Fatalf("expected imported workspace %q persisted as last workspace, got %q", destDir, got)
	}
}

func TestServiceCancelRequest(t *testing.T) {
	isolateServiceEnv(t)

	started := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-r.Context().Done()
	}))
	defer srv.Close()

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)
	if _, err := svc.InitWorkspace("CancelWS", "pw1"); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}

	errCh := make(chan error, 1)
	go func() {
		_, err := svc.ExecuteRequest(context.Background(), vault.Request{
			ID:     "req-slow",
			Name:   "Slow",
			Method: "GET",
			URL:    srv.URL,
		}, "", "")
		errCh <- err
	}()

	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for slow request to hit server")
	}

	svc.CancelRequest()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("expected error from canceled ExecuteRequest")
		}
		if !errors.Is(err, context.Canceled) && !strings.Contains(strings.ToLower(err.Error()), "canceled") {
			t.Fatalf("expected cancellation error, got %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for canceled ExecuteRequest to return")
	}
}

func TestServiceLocalRequestPresets(t *testing.T) {
	isolateServiceEnv(t)

	ks := vault.NewKeyStore(15 * time.Minute)
	defer ks.Lock()
	svc := NewPendulumService(ks)
	if _, err := svc.InitWorkspace("PresetWS", "pw1"); err != nil {
		t.Fatalf("InitWorkspace: %v", err)
	}
	wsDir := svc.currentDir()

	if err := svc.SavePreset(vault.Preset{ID: "p1", Name: "One"}); err != nil {
		t.Fatalf("SavePreset p1: %v", err)
	}
	if err := svc.SavePreset(vault.Preset{ID: "p2", Name: "Two"}); err != nil {
		t.Fatalf("SavePreset p2: %v", err)
	}
	req := vault.Request{ID: "r1", Name: "Get", Method: "GET", URL: "https://example.com"}
	if err := svc.SaveRequest(req); err != nil {
		t.Fatalf("SaveRequest r1: %v", err)
	}
	if err := svc.SaveRequest(vault.Request{ID: "r2", Name: "Post", Method: "POST", URL: "https://example.com"}); err != nil {
		t.Fatalf("SaveRequest r2: %v", err)
	}

	if err := svc.SetRequestPreset("r1", "p1"); err != nil {
		t.Fatalf("SetRequestPreset r1: %v", err)
	}
	if err := svc.SetRequestPreset("r2", "p2"); err != nil {
		t.Fatalf("SetRequestPreset r2: %v", err)
	}

	rawReq, err := os.ReadFile(filepath.Join(wsDir, "requests", "r1.json"))
	if err != nil {
		t.Fatalf("read r1.json: %v", err)
	}
	if strings.Contains(string(rawReq), "presetId") {
		t.Fatalf("expected requests/r1.json not to contain presetId, got: %s", rawReq)
	}

	reopened := NewPendulumService(vault.NewKeyStore(15 * time.Minute))
	got, err := reopened.GetRequestPresets()
	if err != nil || got["r1"] != "p1" || got["r2"] != "p2" {
		t.Fatalf("expected local presets restored after reopen, got %+v (err=%v)", got, err)
	}

	if err := svc.DeletePreset("p1"); err != nil {
		t.Fatalf("DeletePreset p1: %v", err)
	}
	got, _ = svc.GetRequestPresets()
	if _, ok := got["r1"]; ok {
		t.Fatalf("expected r1 preset cleared on DeletePreset, got %+v", got)
	}

	if err := svc.DeleteRequest("r2"); err != nil {
		t.Fatalf("DeleteRequest r2: %v", err)
	}
	got, _ = svc.GetRequestPresets()
	if len(got) != 0 {
		t.Fatalf("expected empty request presets after DeleteRequest, got %+v", got)
	}
}

func TestServiceDiagnostics(t *testing.T) {
	isolateServiceEnv(t)

	logsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(logsDir, diagnostics.CrashFileName), []byte("panic: disk boom\nmain.go:10\n"), 0o600); err != nil {
		t.Fatalf("seed crash.log: %v", err)
	}
	mgr, err := diagnostics.NewManager(logsDir, "v0.9.0-test", diagnostics.DefaultMaxLogBytes, false, false)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer mgr.Close()

	svc := NewPendulumService(vault.NewKeyStore(15 * time.Minute))
	svc.SetDiagnosticsManager(mgr)

	svc.ReportFrontendError("angular", "Boom with Bearer abcdef123456", "Error: Boom\n at test.ts:1")
	st := svc.DiagnosticsStatus()
	if !st.HasPreviousCrash || !strings.Contains(st.PreviousCrashPreview, "panic: disk boom") {
		t.Fatalf("unexpected DiagnosticsStatus: %+v", st)
	}

	summary, err := svc.GetDiagnosticsSummary()
	if err != nil {
		t.Fatalf("GetDiagnosticsSummary: %v", err)
	}
	if !strings.Contains(summary, "panic: disk boom") || !strings.Contains(summary, "Bearer <REDACTED>") || strings.Contains(summary, "abcdef123456") {
		t.Fatalf("unexpected diagnostics summary:\n%s", summary)
	}

	if err := svc.DismissCrashReport(); err != nil {
		t.Fatalf("DismissCrashReport: %v", err)
	}
	if svc.DiagnosticsStatus().HasPreviousCrash {
		t.Fatal("expected HasPreviousCrash=false after DismissCrashReport")
	}
}
