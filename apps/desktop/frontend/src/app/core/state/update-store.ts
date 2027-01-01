import { Injectable, computed, inject, signal } from '@angular/core';
import { UpdateCheckResult } from '../../../bindings/github.com/olinone/pendulum/apps/desktop/models';
import { PendulumApi } from '../api/pendulum-api';
import { APP_VERSION } from '../version';

export const UPDATE_CHECK_INITIAL_DELAY_MS = 1_000;
export const UPDATE_CHECK_INTERVAL_MS = 6 * 60 * 60 * 1000;

@Injectable({ providedIn: 'root' })
export class UpdateStore {
  private readonly api = inject(PendulumApi);

  readonly currentVersion = `v${APP_VERSION}`;
  readonly result = signal<UpdateCheckResult | null>(null);
  readonly checking = signal(false);

  readonly availableVersion = computed(() => {
    const r = this.result();
    return r?.updateAvailable ? r.latestVersion || 'Update' : '';
  });

  async check(silent = false, fallbackVersion = `v${APP_VERSION}`): Promise<void> {
    if (this.checking()) {
      return;
    }
    if (!silent) {
      this.checking.set(true);
    }
    try {
      const res = await this.api.checkForUpdates();
      if (!res) {
        return;
      }
      if (!silent || res.updateAvailable || this.result()?.updateAvailable) {
        this.result.set(res);
      }
    } catch {
      if (!silent) {
        this.result.set(
          new UpdateCheckResult({
            currentVersion: fallbackVersion,
            message: 'Could not reach update server.',
          }),
        );
      }
    } finally {
      if (!silent) {
        this.checking.set(false);
      }
    }
  }

  startPeriodicChecks(
    initialDelayMs = UPDATE_CHECK_INITIAL_DELAY_MS,
    intervalMs = UPDATE_CHECK_INTERVAL_MS,
  ): () => void {
    const initialTimer = setTimeout(() => {
      void this.check(true);
    }, initialDelayMs);
    const intervalTimer = setInterval(() => {
      void this.check(true);
    }, intervalMs);
    return () => {
      clearTimeout(initialTimer);
      clearInterval(intervalTimer);
    };
  }
}
