import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { StrataDividerComponent, StrataToggleComponent } from 'ngx-strata';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { KvEditorComponent } from '../../shared/ui/kv-editor/kv-editor';
import { VarInputComponent } from '../../shared/ui/var-input/var-input';

@Component({
  selector: 'app-headers-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [StrataDividerComponent, StrataToggleComponent, KvEditorComponent, VarInputComponent],
  templateUrl: './headers-tab.html',
  styleUrl: './headers-tab.css',
})
export class HeadersTabComponent {
  readonly workspace = inject(WorkspaceStore);
  readonly showAutoHeaders = signal(false);
}
