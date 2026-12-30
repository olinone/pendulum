import { TestBed } from '@angular/core/testing';
import { DarkmodeService, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { PendulumApi } from '../api/pendulum-api';
import { createMockPendulumApi } from '../api/pendulum-api.mock';
import { SettingsStore } from './settings-store';

describe('SettingsStore', () => {
  it('loads settings, applies theme, and updates curlMaskSecrets', async () => {
    const mockApi = createMockPendulumApi({
      getSettings: vi.fn().mockResolvedValue({
        theme: 'DARK',
        curlMaskSecrets: false,
        gitAutoBranchOnMain: true,
        gitAutoOpenPR: true,
        proxy: { mode: 'custom', url: 'http://127.0.0.1:8888' },
      }),
    });

    TestBed.configureTestingModule({
      providers: [provideStrata(), { provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(SettingsStore);
    const darkmode = TestBed.inject(DarkmodeService);
    const spy = vi.spyOn(darkmode, 'setDarkmodeSetting');

    await store.load();

    expect(mockApi.getSettings).toHaveBeenCalledTimes(1);
    expect(spy).toHaveBeenCalledWith('DARK');
    expect(store.curlMaskSecrets()).toBe(false);
    expect(store.gitAutoBranchOnMain()).toBe(true);
    expect(store.gitAutoOpenPR()).toBe(true);
    expect(store.proxyMode()).toBe('custom');
    expect(store.proxyUrl()).toBe('http://127.0.0.1:8888');
  });

  it('swallows load errors outside Wails and keeps defaults', async () => {
    const mockApi = createMockPendulumApi({
      getSettings: vi.fn().mockRejectedValue(new Error('no runtime')),
    });

    TestBed.configureTestingModule({
      providers: [provideStrata(), { provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(SettingsStore);
    await expect(store.load()).resolves.toBeUndefined();
    expect(store.curlMaskSecrets()).toBe(true);
    expect(store.gitAutoBranchOnMain()).toBe(false);
    expect(store.gitAutoOpenPR()).toBe(false);
  });

  it('applySettings ignores invalid theme values and handles undefined', () => {
    const mockApi = createMockPendulumApi();

    TestBed.configureTestingModule({
      providers: [provideStrata(), { provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(SettingsStore);
    const darkmode = TestBed.inject(DarkmodeService);
    const spy = vi.spyOn(darkmode, 'setDarkmodeSetting');

    store.applySettings(undefined);
    expect(spy).not.toHaveBeenCalled();

    store.applySettings({
      theme: 'INVALID',
      curlMaskSecrets: false,
      gitAutoBranchOnMain: true,
      gitAutoOpenPR: true,
    });
    expect(spy).not.toHaveBeenCalled();
    expect(store.curlMaskSecrets()).toBe(false);
    expect(store.gitAutoBranchOnMain()).toBe(true);
    expect(store.gitAutoOpenPR()).toBe(true);

    store.applySettings({ theme: 'LIGHT' });
    expect(spy).toHaveBeenCalledWith('LIGHT');
    expect(store.curlMaskSecrets()).toBe(true);
    expect(store.gitAutoBranchOnMain()).toBe(false);
    expect(store.gitAutoOpenPR()).toBe(false);
  });
});
