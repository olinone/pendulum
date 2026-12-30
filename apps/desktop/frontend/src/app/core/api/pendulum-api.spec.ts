import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { PendulumApi } from './pendulum-api';
import { createMockPendulumApi } from './pendulum-api.mock';

describe('PendulumApi', () => {
  it('is injectable from root', () => {
    const api = TestBed.inject(PendulumApi);
    expect(api).toBeTruthy();
    expect(typeof api.executeRequest).toBe('function');
    expect(typeof api.onEvent).toBe('function');
  });

  it('creates a mock API with stubbed methods and applies overrides', async () => {
    const unsubscribe = vi.fn();
    const customLock = vi.fn().mockResolvedValue(undefined);
    const mock = createMockPendulumApi({
      lock: customLock,
      onEvent: vi.fn(() => unsubscribe),
    });

    await mock.lock();
    expect(customLock).toHaveBeenCalledTimes(1);

    const off = mock.onEvent('settings:open', () => undefined);
    off();
    expect(unsubscribe).toHaveBeenCalledTimes(1);
    expect(vi.isMockFunction(mock.workspaceStatus)).toBe(true);
  });
});
