import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  HotkeyService,
  StrataButtonDirective,
  StrataDividerComponent,
  StrataIconComponent,
  StrataMessageStateComponent,
  StrataShellComponent,
} from 'ngx-strata';
import { Entry as HistoryEntry } from '../bindings/github.com/olinone/pendulum/internal/history/models';
import { WorkspaceSnapshot } from '../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from './core/api/pendulum-api';
import { GitWorkflowService } from './core/services/git-workflow.service';
import { GlobalErrorHandler } from './core/services/global-error-handler';
import { WorkspaceModalsService } from './core/services/workspace-modals.service';
import { ExecutionStore } from './core/state/execution-store';
import {
  CollectionDrawerTab,
  ConsoleEventCategory,
  DrawerMode,
  PresetItem,
} from './core/state/models';
import { PluginStore } from './core/state/plugin-store';
import { SettingsStore } from './core/state/settings-store';
import { UpdateStore } from './core/state/update-store';
import { WorkspaceStore } from './core/state/workspace-store';
import { ConsoleDockComponent } from './features/console-dock/console-dock';
import { CollectionDrawerComponent } from './features/drawers/collection-drawer/collection-drawer';
import { EnvDrawerComponent } from './features/drawers/env-drawer/env-drawer';
import { PresetDrawerComponent } from './features/drawers/preset-drawer/preset-drawer';
import { LockScreenComponent } from './features/lock-screen/lock-screen';
import { OnboardingComponent } from './features/onboarding/onboarding';
import { RequestEditorComponent } from './features/request-editor/request-editor';
import { RequestHeaderComponent } from './features/request-editor/request-header';
import { ResponseViewerComponent } from './features/response-viewer/response-viewer';
import { SidebarComponent } from './features/sidebar/sidebar';
import { StatusBarComponent } from './features/status-bar/status-bar';
import { TopNavbarComponent } from './features/top-navbar/top-navbar';

@Component({
  selector: 'app-root',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataShellComponent,
    StrataButtonDirective,
    StrataDividerComponent,
    StrataIconComponent,
    StrataMessageStateComponent,
    LockScreenComponent,
    OnboardingComponent,
    CollectionDrawerComponent,
    ConsoleDockComponent,
    EnvDrawerComponent,
    PresetDrawerComponent,
    RequestEditorComponent,
    RequestHeaderComponent,
    ResponseViewerComponent,
    SidebarComponent,
    StatusBarComponent,
    TopNavbarComponent,
  ],
  templateUrl: './app.html',
  styleUrl: './app.css',
})
export class App implements OnInit {
  private readonly api = inject(PendulumApi);
  private readonly settings = inject(SettingsStore);
  private readonly plugins = inject(PluginStore);
  private readonly updates = inject(UpdateStore);
  private readonly errorHandler = inject(GlobalErrorHandler);
  readonly workspace = inject(WorkspaceStore);
  private readonly execution = inject(ExecutionStore);
  readonly git = inject(GitWorkflowService);
  readonly modals = inject(WorkspaceModalsService);
  private readonly hotkeys = inject(HotkeyService);
  private readonly destroyRef = inject(DestroyRef);

  readonly closeDrawer = () => this.drawer.set(null);

  readonly drawer = signal<DrawerMode>(null);
  readonly collectionDrawerTab = signal<CollectionDrawerTab>('variables');
  readonly gitBusy = this.git.gitBusy;

  readonly locked = this.workspace.locked;
  readonly workspaceInitialized = this.workspace.workspaceInitialized;
  readonly workspaceCounts = this.workspace.workspaceCounts;
  readonly workspaceIsGitRepo = this.workspace.workspaceIsGitRepo;
  readonly workspaceGitBranch = this.workspace.workspaceGitBranch;
  readonly externalChangesDetected = this.workspace.externalChangesDetected;
  readonly gitStatus = this.workspace.gitStatus;
  readonly workspaces = this.workspace.workspaces;
  readonly showOnboarding = computed(
    () => this.locked() && !this.workspaceInitialized() && this.workspaces().length === 0,
  );
  readonly showEmptyWorkspace = computed(
    () =>
      this.workspace.requests().length === 0 &&
      !this.workspace.activeRequestId() &&
      !this.workspace.dirty(),
  );
  readonly activeWorkspacePath = this.workspace.activeWorkspacePath;
  readonly activeWorkspaceName = this.workspace.activeWorkspaceName;
  readonly collections = this.workspace.collections;
  readonly environments = this.workspace.environments;
  readonly activeEnvId = this.workspace.activeEnvId;
  readonly activeEnv = this.workspace.activeEnv;

  readonly consoleOpen = this.execution.consoleOpen;
  readonly consoleItems = this.execution.consoleItems;

  constructor() {
    const unregister = [
      this.hotkeys.register('meta+s', () => void this.saveRequest(), { allowInInput: true }),
      this.hotkeys.register('meta+enter', () => void this.sendRequest(), { allowInInput: true }),
      this.hotkeys.register('meta+j', () => this.toggleConsole(), { allowInInput: true }),
      this.hotkeys.register('meta+,', () => this.modals.openSettingsModal(this.closeDrawer), { allowInInput: true }),
      this.hotkeys.register('meta+shift+r', () => void this.reloadWorkspace(), { allowInInput: true }),
    ];
    let unsubSettingsEvent: (() => void) | null = null;
    let unsubLockedEvent: (() => void) | null = null;
    try {
      unsubSettingsEvent = this.api.onEvent('settings:open', () =>
        this.modals.openSettingsModal(this.closeDrawer),
      );
      unsubLockedEvent = this.api.onEvent('vault:locked', () => {
        this.drawer.set(null);
        this.workspace.handleAutoLock();
      });
    } catch {
    }
    const checkBrokerAndDisk = async () => {
      if (this.locked()) {
        return;
      }
      try {
        const status = await this.api.brokerStatus();
        if (status && status.unlocked === false) {
          this.drawer.set(null);
          this.workspace.handleAutoLock();
          return;
        }
      } catch {
        return;
      }
      const res = await this.workspace.checkExternalDiskChanges();
      if (res === 'locked') {
        this.drawer.set(null);
      }
    };
    const onFocus = () => void checkBrokerAndDisk();
    const onVisibilityChange = () => {
      if (document.visibilityState === 'visible') {
        void checkBrokerAndDisk();
      }
    };
    const gitFetchTimer = setInterval(() => {
      if (
        !this.locked() &&
        document.visibilityState === 'visible' &&
        this.workspace.gitStatus()?.isRepo &&
        this.workspace.gitStatus()?.hasRemote
      ) {
        void this.workspace.fetchGitStatus();
      }
    }, 5 * 60 * 1000);
    const stopUpdateChecks = this.updates.startPeriodicChecks();
    window.addEventListener('focus', onFocus);
    document.addEventListener('visibilitychange', onVisibilityChange);
    this.destroyRef.onDestroy(() => {
      clearInterval(gitFetchTimer);
      stopUpdateChecks();
      for (const fn of unregister) {
        fn();
      }
      unsubSettingsEvent?.();
      unsubLockedEvent?.();
      window.removeEventListener('focus', onFocus);
      document.removeEventListener('visibilitychange', onVisibilityChange);
    });
  }

  async ngOnInit(): Promise<void> {
    await this.settings.load();
    void this.plugins.load();
    await this.workspace.initWorkspaceState();
    void this.errorHandler.checkPreviousCrash();
  }

  async onLockScreenUnlocked(snap: WorkspaceSnapshot): Promise<void> {
    await this.workspace.refreshWorkspaces();
    this.workspace.activeWorkspacePath.set(snap.path);
    this.workspace.workspaceInitialized.set(true);
    this.workspace.applySnapshot(snap);
    this.logEvent('Workspace', `Unlocked workspace "${snap.manifest.name}"`);
  }

  async onLockScreenOpened(): Promise<void> {
    const status = await this.syncLockedWorkspaceStatus();
    this.logEvent('Workspace', `Opened workspace folder "${status.path}"`);
  }

  async onLockScreenDeleted(): Promise<void> {
    await this.syncLockedWorkspaceStatus();
  }

  private async syncLockedWorkspaceStatus() {
    this.workspace.clearWorkspaceState();
    this.drawer.set(null);
    await this.workspace.refreshWorkspaces();
    const status = await this.api.workspaceStatus();
    this.workspace.activeWorkspacePath.set(status.path);
    this.workspace.workspaceInitialized.set(status.initialized);
    this.workspace.workspaceCounts.set(status.counts ?? null);
    this.workspace.workspaceIsGitRepo.set(!!status.isGitRepo);
    this.workspace.workspaceGitBranch.set(status.gitBranch || '');
    this.workspace.locked.set(true);
    return status;
  }

  async revealWorkspaceFolder(): Promise<void> {
    try {
      await this.api.revealWorkspaceFolder();
    } catch (err) {
      this.logEvent(
        'Workspace',
        err instanceof Error ? err.message : 'Failed to open workspace folder',
        'error',
      );
    }
  }

  reloadWorkspace(): Promise<void> {
    return this.modals.reloadWorkspace(this.closeDrawer);
  }

  async switchWorkspace(value: unknown): Promise<void> {
    if (typeof value !== 'string') {
      return;
    }
    this.drawer.set(null);
    await this.workspace.switchWorkspace(value);
  }

  confirmDeleteCollection(collectionId: string): void {
    this.modals.confirmDeleteCollection(collectionId, () => {
      if (this.drawer() === 'collection') {
        this.drawer.set(null);
      }
    });
  }

  confirmDeletePreset(preset: PresetItem): void {
    this.modals.confirmDeletePreset(preset, () => {
      if (this.drawer() === 'preset') {
        this.drawer.set(null);
      }
    });
  }

  refreshHistory(autoSelect = false): Promise<void> {
    return this.execution.refreshHistory(
      this.locked(),
      this.workspace.activeRequestId(),
      autoSelect,
    );
  }

  logEvent(category: ConsoleEventCategory, message: string, level: 'info' | 'error' = 'info'): void {
    this.execution.logEvent(category, message, level);
  }

  toggleConsole(): void {
    this.execution.toggleConsole(this.locked());
  }

  openHistoryInWorkbench(entry: HistoryEntry): void {
    const req = this.workspace.requests().find((r) => r.id === entry.requestId);
    if (req) {
      this.workspace.selectRequest(req);
    }
    this.execution.selectHistoryEntry(entry);
    this.execution.responseTab.set('body');
  }

  saveRequest(): Promise<void> {
    return this.workspace.saveRequest();
  }

  sendRequest(): Promise<void> {
    if (this.workspace.hasUnresolvedTokens()) {
      this.logEvent(
        'Request',
        `Cannot send request with unresolved variables: ${this.workspace.unresolvedTokenLabels().join(', ')}`,
        'error',
      );
      return Promise.resolve();
    }
    return this.execution.executeRequest(
      this.workspace.buildVaultRequest(),
      this.activeEnvId(),
      this.workspace.activePreset(),
      this.locked(),
      this.workspace.resolvedUrl(),
    );
  }

  copyAsCurl(): Promise<void> {
    return this.execution.copyAsCurl({
      mask: this.settings.curlMaskSecrets(),
      method: this.workspace.method(),
      url: this.workspace.url(),
      resolvedUrl: this.workspace.resolvedUrl(),
      resolveContext: this.workspace.resolveContext(),
      pathParams: this.workspace.activePathParams(),
      params: this.workspace.params(),
      inheritedHeaders: this.workspace.inheritedHeaders(),
      headers: this.workspace.headers(),
      auth: this.workspace.effectiveAuth(),
      bodyEnabled: this.workspace.bodyEnabled(),
      bodyText: this.workspace.bodyText(),
    });
  }

  async toggleLock(): Promise<void> {
    this.drawer.set(null);
    await this.workspace.lockWorkspace();
  }

  async addCollection(assignActiveRequest = false): Promise<void> {
    await this.workspace.addCollection(assignActiveRequest);
    this.drawer.set('collection');
  }

  openCollectionDrawer(collectionId?: string, tab?: CollectionDrawerTab): void {
    if (collectionId) {
      this.workspace.editingCollectionId.set(collectionId);
    } else if (!this.workspace.editingCollectionId() && this.collections().length > 0) {
      this.workspace.editingCollectionId.set(this.collections()[0].id);
    }
    if (tab) {
      this.collectionDrawerTab.set(tab);
    }
    this.drawer.set('collection');
  }

  addPreset(): void {
    this.workspace.addPreset();
  }

  openPresetDrawer(presetId: string): void {
    this.workspace.editingPresetId.set(presetId);
    this.drawer.set('preset');
  }

  toggleDrawer(mode: DrawerMode): void {
    this.drawer.update((current) => {
      if (current === mode) {
        return null;
      }
      if (mode === 'env') {
        this.workspace.editingEnvId.set(this.activeEnvId());
      }
      return mode;
    });
  }

  setActiveEnv(value: unknown): void {
    if (typeof value === 'string') {
      this.workspace.activeEnvId.set(value);
    }
  }
}
