import { TestBed } from '@angular/core/testing';
import { NotificationService } from 'ngx-strata';
import { vi } from 'vitest';
import { PendulumApi } from '../api/pendulum-api';
import { createMockPendulumApi } from '../api/pendulum-api.mock';
import { ExecutionStore } from '../state/execution-store';
import { GlobalErrorHandler } from './global-error-handler';

describe('GlobalErrorHandler', () => {
  it('logs errors, forwards them to backend diagnostics, and throttles notifications', () => {
    const reportFrontendError = vi.fn().mockResolvedValue(undefined);
    const showNotification = vi.fn();
    const consoleSpy = vi.spyOn(console, 'error').mockImplementation(() => undefined);

    TestBed.configureTestingModule({
      providers: [
        { provide: PendulumApi, useValue: createMockPendulumApi({ reportFrontendError }) },
        { provide: NotificationService, useValue: { showNotification } },
      ],
    });

    const handler = TestBed.inject(GlobalErrorHandler);
    const execution = TestBed.inject(ExecutionStore);

    handler.handleError(new Error('first boom'));
    handler.handleError(new Error('second boom'));

    expect(reportFrontendError).toHaveBeenCalledTimes(2);
    expect(reportFrontendError).toHaveBeenNthCalledWith(
      1,
      'angular',
      'first boom',
      expect.stringContaining('first boom'),
    );
    expect(execution.consoleEvents()[0]?.category).toBe('App');
    expect(execution.consoleEvents()[0]?.level).toBe('error');
    expect(showNotification).toHaveBeenCalledTimes(1);
    consoleSpy.mockRestore();
  });

  it('notifies once when diagnostics reports a previous crash and stays quiet otherwise', async () => {
    const showNotification = vi.fn();
    const diagnosticsStatus = vi
      .fn()
      .mockResolvedValueOnce({
        logsDir: '/tmp/logs',
        logSizeBytes: 120,
        hasPreviousCrash: false,
        previousCrashPreview: '',
      })
      .mockResolvedValueOnce({
        logsDir: '/tmp/logs',
        logSizeBytes: 120,
        hasPreviousCrash: true,
        previousCrashPreview: 'panic: test',
      });

    TestBed.configureTestingModule({
      providers: [
        { provide: PendulumApi, useValue: createMockPendulumApi({ diagnosticsStatus }) },
        { provide: NotificationService, useValue: { showNotification } },
      ],
    });

    const handler = TestBed.inject(GlobalErrorHandler);
    await handler.checkPreviousCrash();
    expect(showNotification).not.toHaveBeenCalled();

    await handler.checkPreviousCrash();
    expect(showNotification).toHaveBeenCalledTimes(1);
    expect(showNotification).toHaveBeenCalledWith(
      expect.objectContaining({
        theme: 'danger',
        message: expect.stringContaining('Settings → About'),
      }),
    );
  });
});
