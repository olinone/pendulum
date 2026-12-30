import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import {
  StrataDividerComponent,
  StrataSelectItemComponent,
  StrataSingleSelectComponent,
  StrataToggleComponent,
} from 'ngx-strata';

@Component({
  selector: 'app-settings-security-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataDividerComponent,
    StrataSingleSelectComponent,
    StrataSelectItemComponent,
    StrataToggleComponent,
  ],
  templateUrl: './settings-security-tab.html',
  styleUrl: './settings-security-tab.css',
})
export class SettingsSecurityTabComponent {
  readonly autoLockMinutes = input<number>(15);
  readonly gitAutoBranchOnMain = input<boolean>(false);
  readonly gitAutoOpenPR = input<boolean>(false);

  readonly autoLockChange = output<unknown>();
  readonly gitAutoBranchOnMainChange = output<boolean>();
  readonly gitAutoOpenPRChange = output<boolean>();

  readonly String = String;
}
