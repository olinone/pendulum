import { ChangeDetectionStrategy, Component, input, output, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataCardComponent,
  StrataDividerComponent,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataSelectItemComponent,
  StrataSingleSelectComponent,
  StrataTagComponent,
  StrataToggleComponent,
} from 'ngx-strata';
import type {
  PluginInfo,
  SettingField,
} from '../../../../bindings/github.com/olinone/pendulum/internal/plugins/models';

export interface PluginConfigUpdateEvent {
  pluginId: string;
  enabled: boolean;
  config: Record<string, unknown>;
}

@Component({
  selector: 'app-settings-plugins-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataCardComponent,
    StrataDividerComponent,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSelectItemComponent,
    StrataSingleSelectComponent,
    StrataTagComponent,
    StrataToggleComponent,
  ],
  templateUrl: './settings-plugins-tab.html',
  styleUrl: './settings-plugins-tab.css',
})
export class SettingsPluginsTabComponent {
  readonly plugins = input<PluginInfo[]>([]);
  readonly busyPluginId = input<string>('');
  readonly error = input<string>('');

  readonly pluginConfigChange = output<PluginConfigUpdateEvent>();
  readonly testPluginStatus = output<string>();
  readonly clearPluginCache = output<string>();

  readonly expandedIds = signal<ReadonlySet<string>>(new Set());

  isExpanded(pluginId: string): boolean {
    return this.expandedIds().has(pluginId);
  }

  toggleExpanded(pluginId: string): void {
    this.expandedIds.update((prev) => {
      const next = new Set(prev);
      if (next.has(pluginId)) {
        next.delete(pluginId);
      } else {
        next.add(pluginId);
      }
      return next;
    });
  }

  onToggleEnabled(plugin: PluginInfo, enabled: boolean): void {
    if (!enabled) {
      this.expandedIds.update((prev) => {
        if (!prev.has(plugin.manifest.id)) {
          return prev;
        }
        const next = new Set(prev);
        next.delete(plugin.manifest.id);
        return next;
      });
    }
    this.pluginConfigChange.emit({
      pluginId: plugin.manifest.id,
      enabled,
      config: { ...(plugin.config ?? {}) },
    });
  }

  fieldStringValue(plugin: PluginInfo, field: SettingField): string {
    const raw = plugin.config?.[field.key] ?? field.default ?? '';
    return String(raw);
  }

  fieldBooleanValue(plugin: PluginInfo, field: SettingField): boolean {
    const raw = plugin.config?.[field.key] ?? field.default ?? false;
    return Boolean(raw);
  }

  onSelectFieldChange(plugin: PluginInfo, field: SettingField, rawVal: unknown): void {
    if (typeof rawVal !== 'string') {
      return;
    }
    const matched = (field.options ?? []).find((o) => String(o.value) === rawVal);
    const nextVal = matched ? matched.value : rawVal;
    this.pluginConfigChange.emit({
      pluginId: plugin.manifest.id,
      enabled: plugin.enabled,
      config: { ...(plugin.config ?? {}), [field.key]: nextVal },
    });
  }

  onTextFieldCommit(plugin: PluginInfo, field: SettingField, rawVal: string): void {
    const nextVal = field.type === 'number' ? Number(rawVal) || 0 : rawVal;
    this.pluginConfigChange.emit({
      pluginId: plugin.manifest.id,
      enabled: plugin.enabled,
      config: { ...(plugin.config ?? {}), [field.key]: nextVal },
    });
  }

  onBoolFieldChange(plugin: PluginInfo, field: SettingField, checked: boolean): void {
    this.pluginConfigChange.emit({
      pluginId: plugin.manifest.id,
      enabled: plugin.enabled,
      config: { ...(plugin.config ?? {}), [field.key]: checked },
    });
  }
}
