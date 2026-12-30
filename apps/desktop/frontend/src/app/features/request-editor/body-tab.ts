import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import {
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
  StrataToggleComponent,
} from 'ngx-strata';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { CodeEditorComponent } from '../../shared/ui/code-editor/code-editor';

@Component({
  selector: 'app-body-tab',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    StrataToggleComponent,
    CodeEditorComponent,
  ],
  templateUrl: './body-tab.html',
  styleUrl: './body-tab.css',
})
export class BodyTabComponent {
  readonly workspace = inject(WorkspaceStore);
}
