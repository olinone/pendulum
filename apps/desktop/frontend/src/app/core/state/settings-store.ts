import { Injectable, inject, signal } from '@angular/core';
import { DarkmodeService } from 'ngx-strata';
import { PendulumApi } from '../api/pendulum-api';

@Injectable({ providedIn: 'root' })
export class SettingsStore {
  private readonly api = inject(PendulumApi);
  private readonly darkmode = inject(DarkmodeService);

  readonly curlMaskSecrets = signal(true);
  readonly gitAutoBranchOnMain = signal(false);
  readonly gitAutoOpenPR = signal(false);
  readonly proxyMode = signal<'system' | 'custom' | 'none'>('system');
  readonly proxyUrl = signal('');

  async load(): Promise<void> {
    try {
      const cfg = await this.api.getSettings();
      this.applySettings(cfg);
    } catch {
    }
  }

  applySettings(
    cfg:
      | {
          theme?: string;
          curlMaskSecrets?: boolean;
          gitAutoBranchOnMain?: boolean;
          gitAutoOpenPR?: boolean;
          proxy?: {
            mode?: string;
            url?: string;
          };
        }
      | null
      | undefined,
  ): void {
    if (!cfg) {
      return;
    }
    if (cfg.theme === 'SYSTEM' || cfg.theme === 'LIGHT' || cfg.theme === 'DARK') {
      this.darkmode.setDarkmodeSetting(cfg.theme);
    }
    this.curlMaskSecrets.set(cfg.curlMaskSecrets ?? true);
    this.gitAutoBranchOnMain.set(cfg.gitAutoBranchOnMain ?? false);
    this.gitAutoOpenPR.set(cfg.gitAutoOpenPR ?? false);
    const mode = cfg.proxy?.mode;
    this.proxyMode.set(mode === 'custom' || mode === 'none' ? mode : 'system');
    this.proxyUrl.set(cfg.proxy?.url ?? '');
  }
}
