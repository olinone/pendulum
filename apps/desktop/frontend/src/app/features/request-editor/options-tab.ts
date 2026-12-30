import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataDividerComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataToggleComponent,
} from 'ngx-strata';
import { CollectionItem } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';

@Component({
  selector: 'app-options-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataDividerComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataToggleComponent,
  ],
  templateUrl: './options-tab.html',
  styleUrl: './options-tab.css',
})
export class OptionsTabComponent {
  readonly workspace = inject(WorkspaceStore);

  inheritedDefaultsSummary(col: CollectionItem): string {
    const parts: string[] = [];
    if (col.timeoutMs) {
      parts.push(`Timeout ${col.timeoutMs} ms`);
    }
    if (col.insecureSkipVerify) {
      parts.push('Skip TLS verify');
    }
    if (col.customCaPath) {
      parts.push(`CA: ${col.customCaPath}`);
    }
    return parts.join(' · ');
  }
}
