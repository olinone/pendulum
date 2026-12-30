import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { StrataDividerComponent } from 'ngx-strata';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { KvEditorComponent } from '../../shared/ui/kv-editor/kv-editor';
import { VarInputComponent } from '../../shared/ui/var-input/var-input';

@Component({
  selector: 'app-params-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [StrataDividerComponent, KvEditorComponent, VarInputComponent],
  templateUrl: './params-tab.html',
  styleUrl: './params-tab.css',
})
export class ParamsTabComponent {
  readonly workspace = inject(WorkspaceStore);
}
