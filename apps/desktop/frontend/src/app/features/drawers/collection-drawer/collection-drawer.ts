import { ChangeDetectionStrategy, Component, inject, model, output } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
  StrataSelectItemComponent,
  StrataSingleSelectComponent,
  StrataToggleComponent,
} from 'ngx-strata';
import { AuthType, CollectionDrawerTab } from '../../../core/state/models';
import { WorkspaceStore } from '../../../core/state/workspace-store';
import { KvEditorComponent } from '../../../shared/ui/kv-editor/kv-editor';
import { VarInputComponent } from '../../../shared/ui/var-input/var-input';

@Component({
  selector: 'app-collection-drawer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    StrataSelectItemComponent,
    StrataSingleSelectComponent,
    StrataToggleComponent,
    KvEditorComponent,
    VarInputComponent,
  ],
  templateUrl: './collection-drawer.html',
  styleUrl: './collection-drawer.css',
})
export class CollectionDrawerComponent {
  readonly workspace = inject(WorkspaceStore);

  readonly activeTab = model<CollectionDrawerTab>('variables');

  readonly exportBundle = output<string>();
  readonly deleteCollection = output<string>();
  readonly syncOpenAPI = output<{ collectionId: string; location: string }>();

  setAuthType(value: unknown): void {
    const col = this.workspace.editingCollection();
    if (col && (value === 'none' || value === 'bearer' || value === 'basic')) {
      col.auth.type = value as AuthType;
      this.bumpVars();
    }
  }

  bumpVars(): void {
    this.workspace.bumpVars('collection', 'environments');
  }
}
