import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataCardComponent,
  StrataDividerComponent,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataOverlayDirective,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
  StrataSelectItemComponent,
  StrataSelectTriggerDirective,
  StrataSingleSelectComponent,
} from 'ngx-strata';
import { ENV_COLORS, envSwatchColor, envTextColor } from '../../../core/state/models';
import { WorkspaceStore } from '../../../core/state/workspace-store';
import { KvEditorComponent } from '../../../shared/ui/kv-editor/kv-editor';

@Component({
  selector: 'app-env-drawer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataCardComponent,
    StrataDividerComponent,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataOverlayDirective,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    StrataSelectItemComponent,
    StrataSelectTriggerDirective,
    StrataSingleSelectComponent,
    KvEditorComponent,
  ],
  templateUrl: './env-drawer.html',
  styleUrl: './env-drawer.css',
})
export class EnvDrawerComponent {
  readonly workspace = inject(WorkspaceStore);

  readonly activeTab = signal<'environments' | 'globals'>('environments');
  readonly colorPickerOpen = signal(false);

  readonly envColors = ENV_COLORS;
  readonly envTextColor = envTextColor;
  readonly envSwatchColor = envSwatchColor;

  setEditingEnv(value: unknown): void {
    if (typeof value === 'string') {
      this.workspace.editingEnvId.set(value);
    }
  }

  setColor(color: string): void {
    this.workspace.setEditingEnvColor(color);
    this.colorPickerOpen.set(false);
  }

  bumpVars(): void {
    this.workspace.bumpVars('env', this.activeTab());
  }
}
