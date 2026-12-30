import { ChangeDetectionStrategy, Component, inject, output } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataAutoResizeDirective,
  StrataButtonDirective,
  StrataDividerComponent,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataSelectItemComponent,
  StrataSelectTriggerDirective,
  StrataSingleSelectComponent,
} from 'ngx-strata';
import { PresetItem, envTextColor } from '../../../core/state/models';
import { WorkspaceStore } from '../../../core/state/workspace-store';
import { KvEditorComponent } from '../../../shared/ui/kv-editor/kv-editor';

@Component({
  selector: 'app-preset-drawer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataAutoResizeDirective,
    StrataButtonDirective,
    StrataDividerComponent,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSelectItemComponent,
    StrataSelectTriggerDirective,
    StrataSingleSelectComponent,
    KvEditorComponent,
  ],
  templateUrl: './preset-drawer.html',
  styleUrl: './preset-drawer.css',
})
export class PresetDrawerComponent {
  readonly workspace = inject(WorkspaceStore);

  readonly deletePreset = output<PresetItem>();

  readonly envTextColor = envTextColor;

  bumpVars(): void {
    this.workspace.bumpVars('preset', 'environments');
  }

  onDeleteClick(): void {
    const current = this.workspace.editingPreset();
    if (current) {
      this.deletePreset.emit(current);
    }
  }
}
