import { TestBed } from '@angular/core/testing';
import { UpdateCheckResult } from '../../../bindings/github.com/olinone/pendulum/apps/desktop/models';
import { PendulumApi } from '../api/pendulum-api';
import { createMockPendulumApi } from '../api/pendulum-api.mock';
import { UpdateStore } from './update-store';

describe('UpdateStore', () => {
  afterEach(() => {
    vi.useRealTimers();
  });

  it('stores manual check results and handles network errors', async () => {
    const mockApi = createMockPendulumApi({
      checkForUpdates: vi.fn().mockResolvedValueOnce(
        new UpdateCheckResult({
          currentVersion: 'v0.9.1',
          latestVersion: 'v0.9.2',
          updateAvailable: true,
          message: 'Update available: v0.9.2',
        }),
      ),
    });

    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });
    const store = TestBed.inject(UpdateStore);

    await store.check(false);
    expect(store.availableVersion()).toBe('v0.9.2');
    expect(store.checking()).toBe(false);

    vi.mocked(mockApi.checkForUpdates).mockRejectedValueOnce(new Error('offline'));
    await store.check(false, 'v0.9.1');
    expect(store.result()?.message).toBe('Could not reach update server.');
    expect(store.result()?.currentVersion).toBe('v0.9.1');
    expect(store.checking()).toBe(false);
  });

  it('ignores errors on silent checks and only stores available updates', async () => {
    const mockApi = createMockPendulumApi({
      checkForUpdates: vi
        .fn()
        .mockResolvedValueOnce(
          new UpdateCheckResult({
            currentVersion: 'v0.9.1',
            latestVersion: 'v0.9.1',
            updateAvailable: false,
            message: "You're up to date.",
          }),
        )
        .mockRejectedValueOnce(new Error('offline'))
        .mockResolvedValueOnce(
          new UpdateCheckResult({
            currentVersion: 'v0.9.1',
            latestVersion: 'v0.9.3',
            updateAvailable: true,
            message: 'Update available: v0.9.3',
          }),
        ),
    });

    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });
    const store = TestBed.inject(UpdateStore);

    await store.check(true);
    expect(store.result()).toBeNull();

    await store.check(true);
    expect(store.result()).toBeNull();

    await store.check(true);
    expect(store.availableVersion()).toBe('v0.9.3');
  });

  it('runs periodic checks and stops on cleanup', async () => {
    vi.useFakeTimers();
    const checkForUpdates = vi.fn().mockResolvedValue(
      new UpdateCheckResult({
        currentVersion: 'v0.9.1',
        latestVersion: 'v0.9.2',
        updateAvailable: true,
        message: 'Update available: v0.9.2',
      }),
    );
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: createMockPendulumApi({ checkForUpdates }) }],
    });
    const store = TestBed.inject(UpdateStore);

    const stop = store.startPeriodicChecks(1000, 5000);
    expect(checkForUpdates).not.toHaveBeenCalled();

    await vi.advanceTimersByTimeAsync(1000);
    expect(checkForUpdates).toHaveBeenCalledTimes(1);

    await vi.advanceTimersByTimeAsync(5000);
    expect(checkForUpdates).toHaveBeenCalledTimes(2);

    stop();
    await vi.advanceTimersByTimeAsync(10000);
    expect(checkForUpdates).toHaveBeenCalledTimes(2);
  });
});
