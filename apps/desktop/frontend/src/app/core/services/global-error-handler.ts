import { ErrorHandler, Injectable, inject } from '@angular/core';
import { NotificationService } from 'ngx-strata';
import { PendulumApi } from '../api/pendulum-api';
import { ExecutionStore } from '../state/execution-store';

const TOAST_THROTTLE_MS = 5000;

@Injectable({ providedIn: 'root' })
export class GlobalErrorHandler implements ErrorHandler {
  private readonly api = inject(PendulumApi);
  private readonly execution = inject(ExecutionStore);
  private readonly notifications = inject(NotificationService);

  private handling = false;
  private lastToastMs = 0;

  handleError(error: unknown): void {
    if (this.handling) {
      return;
    }
    this.handling = true;
    try {
      const { message, stack } = this.extractError(error);
      console.error(error);
      void this.api.reportFrontendError('angular', message, stack).catch(() => undefined);
      this.execution.logEvent('App', message, 'error');

      const now = Date.now();
      if (now - this.lastToastMs >= TOAST_THROTTLE_MS) {
        this.lastToastMs = now;
        this.notifications.showNotification({
          message: 'Something went wrong — details saved to diagnostics log.',
          theme: 'danger',
        });
      }
    } finally {
      this.handling = false;
    }
  }

  async checkPreviousCrash(): Promise<void> {
    try {
      const status = await this.api.diagnosticsStatus();
      if (status?.hasPreviousCrash) {
        this.execution.logEvent(
          'App',
          'Pendulum recovered from a crash in the previous session. Open Settings → About for diagnostics.',
          'error',
        );
        this.notifications.showNotification({
          message:
            'Pendulum recovered from a crash in the previous session — open Settings → About to copy diagnostics or report an issue.',
          theme: 'danger',
        });
      }
    } catch {
    }
  }

  private extractError(error: unknown): { message: string; stack: string } {
    if (error instanceof Error) {
      return {
        message: error.message || error.name || 'Unknown error',
        stack: error.stack || '',
      };
    }
    if (typeof PromiseRejectionEvent !== 'undefined' && error instanceof PromiseRejectionEvent) {
      return this.extractError(error.reason);
    }
    if (typeof ErrorEvent !== 'undefined' && error instanceof ErrorEvent) {
      const nested = error.error instanceof Error ? error.error : null;
      return {
        message: error.message || nested?.message || 'Unhandled error event',
        stack: nested?.stack || '',
      };
    }
    if (typeof error === 'string') {
      return { message: error, stack: '' };
    }
    try {
      return { message: JSON.stringify(error), stack: '' };
    } catch {
      return { message: String(error), stack: '' };
    }
  }
}
