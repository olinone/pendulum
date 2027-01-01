import { Injectable } from '@angular/core';
import { Events } from '@wailsio/runtime';
import * as PendulumService from '../../../bindings/github.com/olinone/pendulum/apps/desktop/pendulumservice';
import type {
  AppInfo,
  CloneWorkspaceResult,
  UpdateCheckResult,
  WorkspaceStatus,
} from '../../../bindings/github.com/olinone/pendulum/apps/desktop/models';
import type { StatusResult } from '../../../bindings/github.com/olinone/pendulum/internal/broker/models';
import type {
  ExportResult,
  InspectResult as BundleInspectResult,
} from '../../../bindings/github.com/olinone/pendulum/internal/bundle/models';
import type { Status as CLIStatus } from '../../../bindings/github.com/olinone/pendulum/internal/cliinstall/models';
import type { Status as DiagnosticsStatus } from '../../../bindings/github.com/olinone/pendulum/internal/diagnostics/models';
import type { Entry as HistoryEntry } from '../../../bindings/github.com/olinone/pendulum/internal/history/models';
import type { ImportResult } from '../../../bindings/github.com/olinone/pendulum/internal/openapi/models';
import type {
  PluginInfo,
  Status as PluginStatus,
} from '../../../bindings/github.com/olinone/pendulum/internal/plugins/models';
import type { WorkspaceEntry } from '../../../bindings/github.com/olinone/pendulum/internal/registry/models';
import type { Response as RunnerResponse } from '../../../bindings/github.com/olinone/pendulum/internal/runner/models';
import type { Settings } from '../../../bindings/github.com/olinone/pendulum/internal/settings/models';
import type {
  Collection,
  Environment,
  GitCommitResult,
  GitPruneResult,
  GitStatus,
  Manifest,
  Preset,
  Request as VaultRequest,
  Variable,
  WorkspaceSettings,
  WorkspaceSnapshot,
} from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';

export interface UpdateProgress {
  stage: 'downloading' | 'verifying' | 'installing' | 'restarting';
  bytesDownloaded: number;
  totalBytes: number;
  percent: number;
  message: string;
}

/**
 * Injectable facade around Wails v3 auto-generated `PendulumService` bindings
 * and runtime events so stores and components remain fully unit-testable.
 */
@Injectable({ providedIn: 'root' })
export class PendulumApi {
  appInfo(): Promise<AppInfo> {
    return PendulumService.AppInfo();
  }

  diagnosticsStatus(): Promise<DiagnosticsStatus> {
    return PendulumService.DiagnosticsStatus();
  }

  getDiagnosticsSummary(): Promise<string> {
    return PendulumService.GetDiagnosticsSummary();
  }

  dismissCrashReport(): Promise<void> {
    return PendulumService.DismissCrashReport();
  }

  reportFrontendError(source: string, message: string, stack: string): Promise<void> {
    return PendulumService.ReportFrontendError(source, message, stack);
  }

  revealLogsFolder(): Promise<void> {
    return PendulumService.RevealLogsFolder();
  }

  applyOpenAPIImport(
    source: string,
    rawSpec: string,
    collectionID: string,
    headers: Record<string, string | undefined>,
  ): Promise<ImportResult | null> {
    return PendulumService.ApplyOpenAPIImport(source, rawSpec, collectionID, headers);
  }

  brokerStatus(): Promise<StatusResult> {
    return PendulumService.BrokerStatus();
  }

  cancelRequest(): Promise<void> {
    return PendulumService.CancelRequest();
  }

  changeMasterPassword(currentPassword: string, newPassword: string): Promise<void> {
    return PendulumService.ChangeMasterPassword(currentPassword, newPassword);
  }

  checkForUpdates(): Promise<UpdateCheckResult> {
    return PendulumService.CheckForUpdates();
  }

  installUpdate(): Promise<void> {
    return PendulumService.InstallUpdate();
  }

  listPlugins(): Promise<PluginInfo[]> {
    return PendulumService.ListPlugins();
  }

  checkPluginStatus(pluginID: string): Promise<PluginStatus> {
    return PendulumService.CheckPluginStatus(pluginID);
  }

  updatePluginConfig(
    pluginID: string,
    enabled: boolean,
    config: Record<string, unknown>,
  ): Promise<PluginInfo[]> {
    return PendulumService.UpdatePluginConfig(pluginID, enabled, config);
  }

  clearPluginCache(pluginID: string): Promise<void> {
    return PendulumService.ClearPluginCache(pluginID);
  }

  clearHistory(): Promise<void> {
    return PendulumService.ClearHistory();
  }

  cliStatus(): Promise<CLIStatus> {
    return PendulumService.CLIStatus();
  }

  installCLI(): Promise<CLIStatus> {
    return PendulumService.InstallCLI();
  }

  uninstallCLI(): Promise<CLIStatus> {
    return PendulumService.UninstallCLI();
  }

  cloneWorkspace(repoURL: string, destDir: string): Promise<CloneWorkspaceResult | null> {
    return PendulumService.CloneWorkspace(repoURL, destDir);
  }

  createWorkspace(
    name: string,
    dir: string,
    masterPassword: string,
  ): Promise<WorkspaceSnapshot | null> {
    return PendulumService.CreateWorkspace(name, dir, masterPassword);
  }

  seedStarterWorkspace(): Promise<WorkspaceSnapshot | null> {
    return PendulumService.SeedStarterWorkspace();
  }

  resetApp(): Promise<void> {
    return PendulumService.ResetApp();
  }

  defaultWorkspacePath(name: string): Promise<string> {
    return PendulumService.DefaultWorkspacePath(name);
  }

  deleteCollection(id: string): Promise<void> {
    return PendulumService.DeleteCollection(id);
  }

  deleteEnvironment(id: string): Promise<void> {
    return PendulumService.DeleteEnvironment(id);
  }

  deletePreset(id: string): Promise<void> {
    return PendulumService.DeletePreset(id);
  }

  deleteRequest(id: string): Promise<void> {
    return PendulumService.DeleteRequest(id);
  }

  deleteWorkspace(path: string): Promise<WorkspaceStatus> {
    return PendulumService.DeleteWorkspace(path);
  }

  executeRequest(
    req: VaultRequest,
    activeEnvID: string,
    presetID: string,
  ): Promise<RunnerResponse | null> {
    return PendulumService.ExecuteRequest(req, activeEnvID, presetID);
  }

  exportBundle(
    collectionID: string,
    mode: string,
    passphrase: string,
  ): Promise<ExportResult | null> {
    return PendulumService.ExportBundle(collectionID, mode, passphrase);
  }

  pickBundleFile(): Promise<string> {
    return PendulumService.PickBundleFile();
  }

  inspectBundleFile(filePath: string): Promise<BundleInspectResult | null> {
    return PendulumService.InspectBundleFile(filePath);
  }

  importBundleAsWorkspace(
    filePath: string,
    bundlePassphrase: string,
    name: string,
    dir: string,
    masterPassword: string,
  ): Promise<WorkspaceSnapshot | null> {
    return PendulumService.ImportBundleAsWorkspace(
      filePath,
      bundlePassphrase,
      name,
      dir,
      masterPassword,
    );
  }

  getSettings(): Promise<Settings> {
    return PendulumService.GetSettings();
  }

  getRequestPresets(): Promise<Record<string, string | undefined>> {
    return PendulumService.GetRequestPresets();
  }

  setRequestPreset(requestId: string, presetId: string): Promise<void> {
    return PendulumService.SetRequestPreset(requestId, presetId);
  }

  gitCommitAndPush(message: string): Promise<string> {
    return PendulumService.GitCommitAndPush(message);
  }

  gitCommitAndPushOptions(
    message: string,
    files: string[],
    newBranch: string,
  ): Promise<GitCommitResult> {
    return PendulumService.GitCommitAndPushOptions(message, files, newBranch);
  }

  gitDiscardFile(relPath: string): Promise<void> {
    return PendulumService.GitDiscardFile(relPath);
  }

  openExternalURL(rawURL: string): Promise<void> {
    return PendulumService.OpenExternalURL(rawURL);
  }

  gitCreateBranch(branch: string): Promise<GitStatus> {
    return PendulumService.GitCreateBranch(branch);
  }

  gitDeleteBranch(branch: string, force: boolean): Promise<GitStatus> {
    return PendulumService.GitDeleteBranch(branch, force);
  }

  gitPruneBranches(): Promise<GitPruneResult> {
    return PendulumService.GitPruneBranches();
  }

  gitFetch(): Promise<GitStatus> {
    return PendulumService.GitFetch();
  }

  gitFileDiff(relPath: string): Promise<string> {
    return PendulumService.GitFileDiff(relPath);
  }

  gitPull(): Promise<string> {
    return PendulumService.GitPull();
  }

  gitStatus(): Promise<GitStatus> {
    return PendulumService.GitStatus();
  }

  gitSwitchBranch(branch: string): Promise<GitStatus> {
    return PendulumService.GitSwitchBranch(branch);
  }

  importCurl(curlCmd: string, collectionID: string): Promise<VaultRequest | null> {
    return PendulumService.ImportCurl(curlCmd, collectionID);
  }

  initWorkspace(name: string, masterPassword: string): Promise<WorkspaceSnapshot | null> {
    return PendulumService.InitWorkspace(name, masterPassword);
  }

  listHistory(): Promise<HistoryEntry[]> {
    return PendulumService.ListHistory();
  }

  listWorkspaces(): Promise<WorkspaceEntry[]> {
    return PendulumService.ListWorkspaces();
  }

  renameWorkspace(name: string): Promise<Manifest> {
    return PendulumService.RenameWorkspace(name);
  }

  updateWorkspaceSettings(wsSettings: WorkspaceSettings): Promise<Manifest> {
    return PendulumService.UpdateWorkspaceSettings(wsSettings);
  }

  loadWorkspace(): Promise<WorkspaceSnapshot | null> {
    return PendulumService.LoadWorkspace();
  }

  lock(): Promise<void> {
    return PendulumService.Lock();
  }

  openExistingWorkspace(): Promise<WorkspaceStatus> {
    return PendulumService.OpenExistingWorkspace();
  }

  openWorkspaceAt(dir: string): Promise<WorkspaceStatus> {
    return PendulumService.OpenWorkspaceAt(dir);
  }

  pickOpenAPIFile(): Promise<string> {
    return PendulumService.PickOpenAPIFile();
  }

  pickWorkspaceFolder(defaultDir: string): Promise<string> {
    return PendulumService.PickWorkspaceFolder(defaultDir);
  }

  previewOpenAPIImport(
    source: string,
    rawSpec: string,
    collectionID: string,
    headers: Record<string, string | undefined>,
  ): Promise<ImportResult | null> {
    return PendulumService.PreviewOpenAPIImport(source, rawSpec, collectionID, headers);
  }

  revealWorkspaceFolder(): Promise<void> {
    return PendulumService.RevealWorkspaceFolder();
  }

  saveCollection(col: Collection): Promise<void> {
    return PendulumService.SaveCollection(col);
  }

  saveEnvironment(env: Environment): Promise<void> {
    return PendulumService.SaveEnvironment(env);
  }

  saveGlobals(vars: Variable[]): Promise<void> {
    return PendulumService.SaveGlobals(vars);
  }

  savePreset(p: Preset): Promise<void> {
    return PendulumService.SavePreset(p);
  }

  saveRequest(req: VaultRequest): Promise<void> {
    return PendulumService.SaveRequest(req);
  }

  saveResponseFile(defaultName: string, content: string): Promise<string> {
    return PendulumService.SaveResponseFile(defaultName, content);
  }

  saveSettings(cfg: Settings): Promise<Settings> {
    return PendulumService.SaveSettings(cfg);
  }

  switchWorkspace(path: string): Promise<WorkspaceStatus> {
    return PendulumService.SwitchWorkspace(path);
  }

  unlock(masterPassword: string): Promise<WorkspaceSnapshot | null> {
    return PendulumService.Unlock(masterPassword);
  }

  workspaceFingerprint(): Promise<string> {
    return PendulumService.WorkspaceFingerprint();
  }

  workspaceStatus(): Promise<WorkspaceStatus> {
    return PendulumService.WorkspaceStatus();
  }

  onEvent(name: string, callback: () => void): () => void {
    return Events.On(name, callback);
  }

  onEventWithData<T>(name: string, callback: (data: T) => void): () => void {
    return Events.On(name, (ev) => {
      callback(ev.data as T);
    });
  }
}
