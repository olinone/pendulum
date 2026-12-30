import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataDividerComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
  StrataTagComponent,
  StrataThemeDirective,
  StrataToggleComponent,
} from 'ngx-strata';
import type { Status as CLIStatus } from '../../../../bindings/github.com/olinone/pendulum/internal/cliinstall/models';

@Component({
  selector: 'app-settings-general-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataDividerComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    StrataTagComponent,
    StrataThemeDirective,
    StrataToggleComponent,
  ],
  templateUrl: './settings-general-tab.html',
  styleUrl: './settings-general-tab.css',
})
export class SettingsGeneralTabComponent {
  readonly theme = input<'SYSTEM' | 'LIGHT' | 'DARK'>('SYSTEM');
  readonly historyCap = input<number>(200);
  readonly curlMaskSecrets = input<boolean>(true);
  readonly redactResponseAndSent = input<boolean>(true);
  readonly cliStatus = input<CLIStatus | null>(null);
  readonly cliBusy = input<boolean>(false);
  readonly cliError = input<string>('');
  readonly resetBusy = input<boolean>(false);
  readonly resetError = input<string>('');

  readonly themeChange = output<unknown>();
  readonly historyCapChange = output<number>();
  readonly historyCapBlur = output<void>();
  readonly curlMaskSecretsChange = output<boolean>();
  readonly redactResponseAndSentChange = output<boolean>();
  readonly installCLI = output<void>();
  readonly uninstallCLI = output<void>();
  readonly resetApp = output<void>();
}
