import { Injectable, computed, inject, signal } from '@angular/core';
import type { PluginInfo } from '../../../bindings/github.com/olinone/pendulum/internal/plugins/models';
import type { ExternalHelperDef } from '../../shared/utils/template-resolver';
import { PendulumApi } from '../api/pendulum-api';

@Injectable({ providedIn: 'root' })
export class PluginStore {
  private readonly api = inject(PendulumApi);

  readonly plugins = signal<PluginInfo[]>([]);
  readonly loading = signal(false);

  readonly externalHelpers = computed<ExternalHelperDef[]>(() => {
    const out: ExternalHelperDef[] = [];
    for (const plugin of this.plugins()) {
      const ttl = Number(plugin.config?.['cacheTtlSeconds'] ?? 0);
      for (const h of plugin.manifest.helpers ?? []) {
        out.push({
          name: h.name,
          pluginId: plugin.manifest.id,
          pluginName: plugin.manifest.name,
          enabled: plugin.enabled,
          argsHint: h.argsHint,
          requiresArgs: h.requiresArgs,
          description: h.description,
          external: h.external !== false,
          secret: !!h.secret,
          cacheTtlSeconds: Number.isFinite(ttl) ? ttl : 0,
        });
      }
    }
    return out;
  });

  readonly enabledExternalHelpers = computed<ExternalHelperDef[]>(() =>
    this.externalHelpers().filter((h) => h.enabled),
  );

  async load(): Promise<void> {
    this.loading.set(true);
    try {
      const list = await this.api.listPlugins();
      if (Array.isArray(list)) {
        this.plugins.set(list);
      }
    } catch {
    } finally {
      this.loading.set(false);
    }
  }

  async updateConfig(
    pluginID: string,
    enabled: boolean,
    config: Record<string, unknown>,
  ): Promise<void> {
    const updated = await this.api.updatePluginConfig(pluginID, enabled, config);
    if (Array.isArray(updated)) {
      this.plugins.set(updated);
    }
  }

  async checkStatus(pluginID: string): Promise<void> {
    const status = await this.api.checkPluginStatus(pluginID);
    this.plugins.update((list) =>
      list.map((p) => (p.manifest.id === pluginID ? { ...p, status } : p)),
    );
  }

  async clearCache(pluginID: string): Promise<void> {
    await this.api.clearPluginCache(pluginID);
    this.plugins.update((list) =>
      list.map((p) => (!pluginID || p.manifest.id === pluginID ? { ...p, cacheCount: 0 } : p)),
    );
  }
}
