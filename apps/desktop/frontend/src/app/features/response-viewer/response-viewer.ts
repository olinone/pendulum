import { ChangeDetectionStrategy, Component, computed, inject, output, viewChild } from '@angular/core';
import {
  StrataActionMenuComponent,
  StrataActionMenuItemComponent,
  StrataActionMenuTriggerDirective,
  StrataButtonDirective,
  StrataIconComponent,
  StrataKbdComponent,
  StrataMessageStateComponent,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
  StrataSpinnerComponent,
  StrataTabItemComponent,
  StrataTabsComponent,
} from 'ngx-strata';
import type { Entry as HistoryEntry } from '../../../bindings/github.com/olinone/pendulum/internal/history/models';
import { ExecutionStore } from '../../core/state/execution-store';
import { methodColor } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { CodeEditorComponent } from '../../shared/ui/code-editor/code-editor';
import { ResponseHistoryMenuComponent } from './response-history-menu/response-history-menu';
import { ResponseTableComponent } from './response-table/response-table';

@Component({
  selector: 'app-response-viewer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataActionMenuComponent,
    StrataActionMenuItemComponent,
    StrataActionMenuTriggerDirective,
    StrataButtonDirective,
    StrataIconComponent,
    StrataKbdComponent,
    StrataMessageStateComponent,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    StrataSpinnerComponent,
    StrataTabItemComponent,
    StrataTabsComponent,
    CodeEditorComponent,
    ResponseHistoryMenuComponent,
    ResponseTableComponent,
  ],
  templateUrl: './response-viewer.html',
  styleUrl: './response-viewer.css',
})
export class ResponseViewerComponent {
  readonly execution = inject(ExecutionStore);
  readonly workspace = inject(WorkspaceStore);
  private readonly responseEditor = viewChild<CodeEditorComponent>('responseEditor');

  readonly copyAsCurl = output<void>();
  readonly methodColor = methodColor;

  readonly isEmpty = computed(
    () =>
      !this.execution.sending() &&
      this.execution.responseStatus() === '—' &&
      !this.execution.responseRawBody() &&
      !this.execution.sentRequest(),
  );

  selectHistoryEntry(entry: HistoryEntry): void {
    this.execution.selectHistoryEntry(entry);
  }

  openFind(): void {
    this.responseEditor()?.openSearch();
  }
}
