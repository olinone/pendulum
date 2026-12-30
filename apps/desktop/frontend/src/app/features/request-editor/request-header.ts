import { ChangeDetectionStrategy, Component, computed, inject, output, signal } from '@angular/core';
import {
  StrataButtonDirective,
  StrataKbdComponent,
  StrataSelectItemComponent,
  StrataSelectTriggerDirective,
  StrataSingleSelectComponent,
  StrataTagComponent,
  StrataThemeDirective,
} from 'ngx-strata';
import { ExecutionStore } from '../../core/state/execution-store';
import { HTTP_METHODS, methodColor } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { VarInputComponent } from '../../shared/ui/var-input/var-input';
import { RequestBreadcrumbComponent } from './request-breadcrumb/request-breadcrumb';

@Component({
  selector: 'app-request-header',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    RequestBreadcrumbComponent,
    StrataButtonDirective,
    StrataKbdComponent,
    StrataSelectItemComponent,
    StrataSelectTriggerDirective,
    StrataSingleSelectComponent,
    StrataTagComponent,
    StrataThemeDirective,
    VarInputComponent,
  ],
  templateUrl: './request-header.html',
  styleUrl: './request-header.css',
})
export class RequestHeaderComponent {
  readonly workspace = inject(WorkspaceStore);
  readonly execution = inject(ExecutionStore);

  readonly showResolutionPanel = signal(false);
  readonly methods = HTTP_METHODS;
  readonly methodColor = methodColor;

  readonly sendDisabled = computed(
    () => this.workspace.hasUnresolvedTokens() || this.execution.sending(),
  );
  readonly sendDisabledTooltip = computed(() => {
    const missing = this.workspace.unresolvedTokenLabels();
    return missing.length > 0 ? `Unresolved variables: ${missing.join(', ')}` : '';
  });
  readonly sortedReferencedTokens = computed(() => {
    const tokens = this.workspace.referencedTokens();
    return [...tokens.filter((t) => !t.found), ...tokens.filter((t) => t.found)];
  });

  readonly editCollection = output<string>();
  readonly createCollection = output<void>();
  readonly save = output<void>();
  readonly send = output<void>();

  onSendClick(): void {
    if (!this.sendDisabled()) {
      this.send.emit();
    }
  }
}
