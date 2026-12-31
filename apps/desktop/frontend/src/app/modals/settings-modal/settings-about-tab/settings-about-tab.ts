import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import {
  StrataButtonDirective,
  StrataDividerComponent,
  StrataIconComponent,
  StrataTagComponent,
  StrataThemeDirective,
} from 'ngx-strata';
import type {
  AppInfo,
  UpdateCheckResult,
} from '../../../../bindings/github.com/olinone/pendulum/apps/desktop/models';
import type { Status as DiagnosticsStatus } from '../../../../bindings/github.com/olinone/pendulum/internal/diagnostics/models';
import type { UpdateProgress } from '../../../core/api/pendulum-api';
import { APP_VERSION } from '../../../core/version';

@Component({
  selector: 'app-settings-about-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataButtonDirective,
    StrataDividerComponent,
    StrataIconComponent,
    StrataTagComponent,
    StrataThemeDirective,
  ],
  templateUrl: './settings-about-tab.html',
  styleUrl: './settings-about-tab.css',
})
export class SettingsAboutTabComponent {
  readonly fallbackVersion = `v${APP_VERSION}`;
  readonly appInfo = input<AppInfo | null>(null);
  readonly updateResult = input<UpdateCheckResult | null>(null);
  readonly checkingUpdates = input<boolean>(false);
  readonly updating = input<boolean>(false);
  readonly updateProgress = input<UpdateProgress | null>(null);
  readonly updateError = input<string>('');
  readonly diagnostics = input<DiagnosticsStatus | null>(null);
  readonly copiedDiagnostics = input<boolean>(false);
  readonly dismissingCrash = input<boolean>(false);

  readonly checkForUpdates = output<void>();
  readonly installUpdate = output<void>();
  readonly downloadUpdate = output<void>();
  readonly openReleaseNotes = output<void>();
  readonly copyDiagnostics = output<void>();
  readonly revealLogs = output<void>();
  readonly reportIssue = output<void>();
  readonly dismissCrash = output<void>();
}
