import { ChangeDetectionStrategy, Component, OnInit, inject, input, signal } from '@angular/core';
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
import { PendulumApi } from '../../core/api/pendulum-api';
import { PluginStore } from '../../core/state/plugin-store';
import { UpdateStore } from '../../core/state/update-store';
import { APP_VERSION } from '../../core/version';
import { UpdateModalComponent } from '../update-modal/update-modal';
import { SettingsAboutTabComponent } from './settings-about-tab/settings-about-tab';
import { SettingsGeneralTabComponent } from './settings-general-tab/settings-general-tab';
import { ProxyMode, SettingsNetworkTabComponent } from './settings-network-tab/settings-network-tab';
import {
  PluginConfigUpdateEvent,
  SettingsPluginsTabComponent,
} from './settings-plugins-tab/settings-plugins-tab';
import { SettingsSecurityTabComponent } from './settings-security-tab/settings-security-tab';

export interface SettingsModalResult {
  settings?: Settings;
  appReset?: boolean;
}

export type SettingsTab = 'general' | 'network' | 'security' | 'plugins' | 'about';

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
    SettingsPluginsTabComponent,
    SettingsAboutTabComponent,
  ],
  templateUrl: './settings-modal.html',
  styleUrl: './settings-modal.css',
})
export class SettingsModalComponent implements OnInit {
  readonly initialTab = input<SettingsTab>('general');

  private readonly api = inject(PendulumApi);
  readonly plugins = inject(PluginStore);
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
  readonly pluginBusyId = signal('');
  readonly pluginError = signal('');

  private lastSaved: Settings | undefined;

  async ngOnInit(): Promise<void> {
    this.activeTab.set(this.initialTab());
    void this.plugins.load();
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

  openUpdateModal(): void {
    this.modalService.showModal({
      component: UpdateModalComponent,
      title: 'Software Update',
      size: 'sm',
      variant: 'raised',
    });
  }

  async onPluginConfigChange(evt: PluginConfigUpdateEvent): Promise<void> {
    this.pluginError.set('');
    this.pluginBusyId.set(evt.pluginId);
    try {
      await this.plugins.updateConfig(evt.pluginId, evt.enabled, evt.config);
    } catch (err) {
      this.pluginError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.pluginBusyId.set('');
    }
  }

  async onTestPluginStatus(pluginId: string): Promise<void> {
    this.pluginError.set('');
    this.pluginBusyId.set(pluginId);
    try {
      await this.plugins.checkStatus(pluginId);
    } catch (err) {
      this.pluginError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.pluginBusyId.set('');
    }
  }

  async onClearPluginCache(pluginId: string): Promise<void> {
    this.pluginError.set('');
    try {
      await this.plugins.clearCache(pluginId);
    } catch (err) {
      this.pluginError.set(err instanceof Error ? err.message : String(err));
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

  close(): void {
    void this.persistSettings();
    this.modalRef.close({ settings: this.lastSaved } satisfies SettingsModalResult);
  }
}
