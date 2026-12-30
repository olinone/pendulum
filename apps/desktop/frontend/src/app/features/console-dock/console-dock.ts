import { ChangeDetectionStrategy, Component, inject, output } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
  StrataTagComponent,
  StrataThemeDirective,
} from 'ngx-strata';
import type { Entry as HistoryEntry } from '../../../bindings/github.com/olinone/pendulum/internal/history/models';
import { ExecutionStore } from '../../core/state/execution-store';
import { methodColor, objectEntries, statusThemeForCode } from '../../core/state/models';

@Component({
  selector: 'app-console-dock',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    StrataTagComponent,
    StrataThemeDirective,
  ],
  templateUrl: './console-dock.html',
  styleUrl: './console-dock.css',
  host: {
    '(window:mousemove)': 'onWindowMouseMove($event)',
    '(window:mouseup)': 'onWindowMouseUp()',
  },
})
export class ConsoleDockComponent {
  readonly execution = inject(ExecutionStore);

  readonly refresh = output<void>();
  readonly clear = output<void>();
  readonly openInWorkbench = output<HistoryEntry>();
  readonly closeDock = output<void>();

  readonly methodColor = methodColor;
  readonly statusThemeForCode = statusThemeForCode;
  readonly objectEntries = objectEntries;

  private resizing = false;
  private resizeStartY = 0;
  private resizeStartHeight = 240;

  startResize(event: MouseEvent): void {
    event.preventDefault();
    this.resizing = true;
    this.resizeStartY = event.clientY;
    this.resizeStartHeight = this.execution.consoleHeight();
  }

  onWindowMouseMove(event: MouseEvent): void {
    if (!this.resizing) {
      return;
    }
    const delta = this.resizeStartY - event.clientY;
    const maxH = Math.max(200, Math.floor(window.innerHeight * 0.7));
    const next = Math.min(maxH, Math.max(120, this.resizeStartHeight + delta));
    this.execution.consoleHeight.set(next);
  }

  onWindowMouseUp(): void {
    this.resizing = false;
  }
}
