import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import {
  HelperSpec,
  Manifest,
  PluginInfo,
  Status,
} from '../../../bindings/github.com/olinone/pendulum/internal/plugins/models';
import { PendulumApi } from '../api/pendulum-api';
import { createMockPendulumApi } from '../api/pendulum-api.mock';
import { PluginStore } from './plugin-store';

function makeOPPlugin(enabled: boolean, cacheCount = 2): PluginInfo {
  return new PluginInfo({
    manifest: new Manifest({
      id: '1password',
      name: '1Password',
      version: '1.0.0',
      description: 'Fetch secrets from 1Password',
      builtin: true,
      helpers: [
        new HelperSpec({
          name: 'op',
          argsHint: ':Vault/Item/field',
          requiresArgs: true,
          description: 'Read a secret reference from 1Password',
          external: true,
          secret: true,
        }),
      ],
    }),
    enabled,
    config: { cacheTtlSeconds: 300, account: '' },
    status: new Status({ available: true, version: '2.30.0', message: 'op 2.30.0' }),
    cacheCount,
  });
}

describe('PluginStore', () => {
  it('loads plugins, derives external helpers, updates config, and clears cache', async () => {
    const disabledOP = makeOPPlugin(false, 0);
    const enabledOP = makeOPPlugin(true, 2);
    const mockApi = createMockPendulumApi({
      listPlugins: vi.fn().mockResolvedValue([disabledOP]),
      updatePluginConfig: vi.fn().mockResolvedValue([enabledOP]),
      clearPluginCache: vi.fn().mockResolvedValue(undefined),
    });

    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(PluginStore);
    await store.load();

    expect(store.plugins()).toHaveLength(1);
    expect(store.externalHelpers()).toHaveLength(1);
    expect(store.enabledExternalHelpers()).toHaveLength(0);

    await store.updateConfig('1password', true, { cacheTtlSeconds: 300 });
    expect(store.enabledExternalHelpers()).toHaveLength(1);
    expect(store.enabledExternalHelpers()[0]).toMatchObject({
      name: 'op',
      pluginName: '1Password',
      secret: true,
      cacheTtlSeconds: 300,
    });

    await store.clearCache('1password');
    expect(store.plugins()[0].cacheCount).toBe(0);
  });
});
