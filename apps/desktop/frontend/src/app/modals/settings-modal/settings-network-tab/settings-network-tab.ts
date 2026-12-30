import { ChangeDetectionStrategy, Component, computed, input, output, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
} from 'ngx-strata';

export type ProxyMode = 'system' | 'custom' | 'none';

const VALID_SCHEMES = ['http://', 'https://', 'socks5://', 'socks5h://'];

@Component({
  selector: 'app-settings-network-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
  ],
  templateUrl: './settings-network-tab.html',
  styleUrl: './settings-network-tab.css',
})
export class SettingsNetworkTabComponent {
  readonly proxyMode = input<ProxyMode>('system');
  readonly proxyUrl = input<string>('');
  readonly proxyUsername = input<string>('');
  readonly proxyPassword = input<string>('');
  readonly proxyBypass = input<string>('localhost, 127.0.0.1');

  readonly proxyModeChange = output<ProxyMode>();
  readonly proxyUrlChange = output<string>();
  readonly proxyUsernameChange = output<string>();
  readonly proxyPasswordChange = output<string>();
  readonly proxyBypassChange = output<string>();
  readonly proxyFieldBlur = output<void>();

  readonly showPassword = signal(false);

  readonly modeDescription = computed(() => {
    switch (this.proxyMode()) {
      case 'custom':
        return 'Route requests, CLI runs, OpenAPI imports, and update checks through your proxy.';
      case 'none':
        return 'Connect directly and ignore HTTP_PROXY / HTTPS_PROXY environment variables.';
      default:
        return 'Uses HTTP_PROXY, HTTPS_PROXY, and NO_PROXY environment variables when set.';
    }
  });

  readonly urlError = computed(() => {
    if (this.proxyMode() !== 'custom') {
      return '';
    }
    const raw = this.proxyUrl().trim();
    if (!raw) {
      return '';
    }
    const lower = raw.toLowerCase();
    if (!VALID_SCHEMES.some((prefix) => lower.startsWith(prefix))) {
      return 'URL must start with http://, https://, socks5://, or socks5h://';
    }
    return '';
  });

  onModeChange(value: unknown): void {
    if (value === 'system' || value === 'custom' || value === 'none') {
      this.proxyModeChange.emit(value);
    }
  }
}
