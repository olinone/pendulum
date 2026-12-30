import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import {
  StrataDividerComponent,
  StrataSelectItemComponent,
  StrataSingleSelectComponent,
  StrataToggleComponent,
} from 'ngx-strata';
import { AuthType, authLabel } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { VarInputComponent } from '../../shared/ui/var-input/var-input';

@Component({
  selector: 'app-auth-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataDividerComponent,
    StrataSelectItemComponent,
    StrataSingleSelectComponent,
    StrataToggleComponent,
    VarInputComponent,
  ],
  templateUrl: './auth-tab.html',
  styleUrl: './auth-tab.css',
})
export class AuthTabComponent {
  readonly workspace = inject(WorkspaceStore);
  readonly authLabel = authLabel;

  setAuthType(value: unknown): void {
    if (value === 'none' || value === 'bearer' || value === 'basic') {
      this.workspace.authType.set(value as AuthType);
      this.workspace.markDirty();
    }
  }
}
