import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';
import { StrataButtonDirective, StrataIconComponent, StrataKbdComponent } from 'ngx-strata';
import { SettingsStore } from '../../core/state/settings-store';
import { UpdateStore } from '../../core/state/update-store';

@Component({
  selector: 'app-status-bar',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [StrataButtonDirective, StrataIconComponent, StrataKbdComponent],
  templateUrl: './status-bar.html',
  styleUrl: './status-bar.css',
})
export class StatusBarComponent {
  readonly settings = inject(SettingsStore);
  readonly updates = inject(UpdateStore);
  readonly consoleCount = input.required<number>();

  readonly toggleConsole = output<void>();
  readonly openSettings = output<void>();
  readonly openAbout = output<void>();
  readonly openUpdate = output<void>();

  readonly proxyIndicator = computed<{ label: string; title: string } | null>(() => {
    const mode = this.settings.proxyMode();
    if (mode === 'none') {
      return {
        label: 'Proxy: Off',
        title: 'Direct mode (proxy disabled) — click to configure',
      };
    }
    if (mode === 'custom') {
      const rawUrl = this.settings.proxyUrl().trim();
      if (!rawUrl) {
        return {
          label: 'Proxy: Custom',
          title: 'Custom proxy selected — click to configure URL',
        };
      }
      let displayHost = rawUrl;
      try {
        displayHost = new URL(rawUrl).host || rawUrl;
      } catch {
      }
      return {
        label: `Proxy: ${displayHost}`,
        title: `Custom proxy active (${rawUrl}) — click to configure`,
      };
    }
    return null;
  });
}
