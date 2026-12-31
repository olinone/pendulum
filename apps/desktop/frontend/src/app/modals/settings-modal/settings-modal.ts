import { ChangeDetectionStrategy, Component, OnDestroy, OnInit, inject, input, signal } from '@angular/core';
import {
  DarkmodeService,
  ModalService,
  StrataButtonDirective,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
  StrataTabItemComponent,
  StrataTabsComponent,
} from 'ngx-strata';
import {
  AppInfo,
} from '../../../bindings/github.com/olinone/pendulum/apps/desktop/models';
import type { Status as CLIStatus } from '../../../bindings/github.com/olinone/pendulum/internal/cliinstall/models';
import type { Status as DiagnosticsStatus } from '../../../bindings/github.com/olinone/pendulum/internal/diagnostics/models';
import {
  ProxySettings,
  Settings,
} from '../../../bindings/github.com/olinone/pendulum/internal/settings/models';
import { PendulumApi, UpdateProgress } from '../../core/api/pendulum-api';
import { UpdateStore } from '../../core/state/update-store';
import { APP_VERSION } from '../../core/version';
import { SettingsAboutTabComponent } from './settings-about-tab/settings-about-tab';
import { SettingsGeneralTabComponent } from './settings-general-tab/settings-general-tab';
import { ProxyMode, SettingsNetworkTabComponent } from './settings-network-tab/settings-network-tab';
import { SettingsSecurityTabComponent } from './settings-security-tab/settings-security-tab';

export interface SettingsModalResult {
  settings?: Settings;
  appReset?: boolean;
}

export type SettingsTab = 'general' | 'network' | 'security' | 'about';

@Component({
  selector: 'app-settings-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonDirective,
    StrataTabsComponent,
    StrataTabItemComponent,
    SettingsGeneralTabComponent,
    SettingsNetworkTabComponent,
    SettingsSecurityTabComponent,
    SettingsAboutTabComponent,
  ],
  templateUrl: './settings-modal.html',
  styleUrl: './settings-modal.css',
})
export class SettingsModalComponent implements OnInit, OnDestroy {
  readonly initialTab = input<SettingsTab>('general');

  private readonly api = inject(PendulumApi);
  readonly updates = inject(UpdateStore);
  private readonly modalRef = inject(StrataModalRef);
  private readonly darkmode = inject(DarkmodeService);
  private readonly modalService = inject(ModalService);

  readonly activeTab = signal<SettingsTab>('general');

  readonly theme = signal<'SYSTEM' | 'LIGHT' | 'DARK'>('SYSTEM');
  readonly autoLockMinutes = signal<number>(15);
  readonly historyCap = signal<number>(200);
  readonly curlMaskSecrets = signal<boolean>(true);
  readonly redactResponseAndSent = signal<boolean>(true);
  readonly gitAutoBranchOnMain = signal<boolean>(false);
  readonly gitAutoOpenPR = signal<boolean>(false);
  readonly proxyMode = signal<ProxyMode>('system');
  readonly proxyUrl = signal<string>('');
  readonly proxyUsername = signal<string>('');
  readonly proxyPassword = signal<string>('');
  readonly proxyBypass = signal<string>('localhost, 127.0.0.1');

  readonly appInfo = signal<AppInfo | null>(null);
  readonly cliStatus = signal<CLIStatus | null>(null);
  readonly diagnostics = signal<DiagnosticsStatus | null>(null);
  readonly copiedDiagnostics = signal(false);
  readonly dismissingCrash = signal(false);
  readonly cliBusy = signal(false);
  readonly cliError = signal('');
  readonly resetBusy = signal(false);
  readonly resetError = signal('');
  readonly updating = signal(false);
  readonly updateProgress = signal<UpdateProgress | null>(null);
  readonly updateError = signal('');

  private lastSaved: Settings | undefined;
  private offUpdateProgress: (() => void) | undefined;

  async ngOnInit(): Promise<void> {
    this.activeTab.set(this.initialTab());
    this.offUpdateProgress = this.api.onEventWithData<UpdateProgress>('update:progress', (p) => {
      if (p) {
        this.updateProgress.set(p);
      }
    });
    try {
      const [cfg, info, cli, diag] = await Promise.all([
        this.api.getSettings(),
        this.api.appInfo(),
        this.api.cliStatus(),
        this.api.diagnosticsStatus(),
      ]);
      if (cfg) {
        this.theme.set((cfg.theme as 'SYSTEM' | 'LIGHT' | 'DARK') || 'SYSTEM');
        this.autoLockMinutes.set(cfg.autoLockMinutes ?? 15);
        this.historyCap.set(cfg.historyRetentionCap ?? 200);
        this.curlMaskSecrets.set(cfg.curlMaskSecrets ?? true);
        this.redactResponseAndSent.set(cfg.redactResponseAndSent ?? true);
        this.gitAutoBranchOnMain.set(cfg.gitAutoBranchOnMain ?? false);
        this.gitAutoOpenPR.set(cfg.gitAutoOpenPR ?? false);
        const mode = cfg.proxy?.mode;
        this.proxyMode.set(mode === 'custom' || mode === 'none' ? mode : 'system');
        this.proxyUrl.set(cfg.proxy?.url ?? '');
        this.proxyUsername.set(cfg.proxy?.username ?? '');
        this.proxyPassword.set(cfg.proxy?.password ?? '');
        this.proxyBypass.set(cfg.proxy?.bypass ?? 'localhost, 127.0.0.1');
        this.lastSaved = cfg;
      }
      if (info) {
        this.appInfo.set(info);
      }
      if (cli) {
        this.cliStatus.set(cli);
      }
      if (diag) {
        this.diagnostics.set(diag);
      }
    } catch {
    }
  }

  async installCLI(): Promise<void> {
    this.cliError.set('');
    this.cliBusy.set(true);
    try {
      const status = await this.api.installCLI();
      if (status) {
        this.cliStatus.set(status);
      }
    } catch (err) {
      this.cliError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.cliBusy.set(false);
    }
  }

  async uninstallCLI(): Promise<void> {
    this.cliError.set('');
    this.cliBusy.set(true);
    try {
      const status = await this.api.uninstallCLI();
      if (status) {
        this.cliStatus.set(status);
      }
    } catch (err) {
      this.cliError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.cliBusy.set(false);
    }
  }

  onThemeChange(value: unknown): void {
    if (value !== 'SYSTEM' && value !== 'LIGHT' && value !== 'DARK') {
      return;
    }
    this.theme.set(value);
    this.darkmode.setDarkmodeSetting(value);
    void this.persistSettings();
  }

  onAutoLockChange(value: unknown): void {
    const mins = Number(value);
    if (Number.isNaN(mins) || mins < 0) {
      return;
    }
    this.autoLockMinutes.set(mins);
    void this.persistSettings();
  }

  async persistSettings(): Promise<void> {
    const payload = new Settings({
      theme: this.theme(),
      autoLockMinutes: this.autoLockMinutes(),
      historyRetentionCap: Number(this.historyCap()) || 200,
      curlMaskSecrets: this.curlMaskSecrets(),
      redactResponseAndSent: this.redactResponseAndSent(),
      gitAutoBranchOnMain: this.gitAutoBranchOnMain(),
      gitAutoOpenPR: this.gitAutoOpenPR(),
      proxy: new ProxySettings({
        mode: this.proxyMode(),
        url: this.proxyUrl(),
        username: this.proxyUsername(),
        password: this.proxyPassword(),
        bypass: this.proxyBypass(),
      }),
    });
    try {
      const saved = await this.api.saveSettings(payload);
      if (saved) {
        this.historyCap.set(saved.historyRetentionCap);
        this.lastSaved = saved;
      }
    } catch {
      this.lastSaved = payload;
    }
  }

  async checkForUpdates(): Promise<void> {
    await this.updates.check(false, this.appInfo()?.version || `v${APP_VERSION}`);
  }

  async installUpdate(): Promise<void> {
    this.updateError.set('');
    this.updating.set(true);
    this.updateProgress.set({
      stage: 'downloading',
      bytesDownloaded: 0,
      totalBytes: 0,
      percent: 0,
      message: 'Preparing update…',
    });
    try {
      await this.api.installUpdate();
    } catch (err) {
      this.updating.set(false);
      this.updateError.set(err instanceof Error ? err.message : String(err));
    }
  }

  async downloadUpdate(): Promise<void> {
    const res = this.updates.result();
    const url = res?.downloadUrl || res?.releaseUrl;
    if (!url) {
      return;
    }
    try {
      await this.api.openExternalURL(url);
    } catch {
    }
  }

  async openReleaseNotes(): Promise<void> {
    const url = this.updates.result()?.releaseUrl;
    if (!url) {
      return;
    }
    try {
      await this.api.openExternalURL(url);
    } catch {
    }
  }

  confirmResetApp(): void {
    this.resetError.set('');
    this.modalService.showAlert(
      {
        title: 'Reset App',
        message:
          'Reset all preferences, clear execution history, and unregister all workspaces? Your workspace folders on disk will not be deleted and can be reopened anytime.',
        affirmativeButton: 'Reset App',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      async (confirmed) => {
        if (!confirmed) {
          return;
        }
        this.resetBusy.set(true);
        this.resetError.set('');
        try {
          await this.api.resetApp();
          this.modalRef.close({ appReset: true } satisfies SettingsModalResult);
        } catch (err) {
          this.resetError.set(err instanceof Error ? err.message : String(err));
        } finally {
          this.resetBusy.set(false);
        }
      },
    );
  }

  async copyDiagnostics(): Promise<void> {
    try {
      const summary = await this.api.getDiagnosticsSummary();
      await navigator.clipboard.writeText(summary);
      this.copiedDiagnostics.set(true);
      setTimeout(() => this.copiedDiagnostics.set(false), 2000);
    } catch {
    }
  }

  async revealLogs(): Promise<void> {
    try {
      await this.api.revealLogsFolder();
    } catch {
    }
  }

  async dismissCrash(): Promise<void> {
    this.dismissingCrash.set(true);
    try {
      await this.api.dismissCrashReport();
      const updated = await this.api.diagnosticsStatus();
      this.diagnostics.set(updated ?? null);
    } catch {
    } finally {
      this.dismissingCrash.set(false);
    }
  }

  async reportIssue(): Promise<void> {
    const info = this.appInfo();
    const version = info?.version || 'dev';
    const platform = info ? `${info.os}/${info.arch}` : 'unknown';
    const title = encodeURIComponent(`Bug report (${version}, ${platform})`);
    const body = encodeURIComponent(
      `## Description\n\n\n## Diagnostics\n(Paste output from Settings → About → Copy Diagnostics)\n`,
    );
    try {
      await this.api.openExternalURL(
        `https://github.com/olinone/pendulum/issues/new?title=${title}&body=${body}`,
      );
    } catch {
    }
  }

  ngOnDestroy(): void {
    this.offUpdateProgress?.();
  }

  close(): void {
    void this.persistSettings();
    this.modalRef.close({ settings: this.lastSaved } satisfies SettingsModalResult);
  }
}
