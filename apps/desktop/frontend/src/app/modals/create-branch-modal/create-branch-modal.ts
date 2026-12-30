import { ChangeDetectionStrategy, Component, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataButtonGroupComponent,
  StrataInputFieldComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
  StrataNativeInputRefDirective,
} from 'ngx-strata';
import { PendulumApi } from '../../core/api/pendulum-api';
import { WorkspaceStore } from '../../core/state/workspace-store';

export interface CreateBranchModalResult {
  branch?: string;
}

@Component({
  selector: 'app-create-branch-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonGroupComponent,
    StrataButtonDirective,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
  ],
  templateUrl: './create-branch-modal.html',
  styleUrl: './create-branch-modal.css',
})
export class CreateBranchModalComponent {
  readonly currentBranch = input<string>('HEAD');

  private readonly api = inject(PendulumApi);
  private readonly workspace = inject(WorkspaceStore);
  private readonly modalRef = inject(StrataModalRef);

  readonly branchName = signal('');
  readonly busy = signal(false);
  readonly error = signal('');

  cancel(): void {
    this.modalRef.close();
  }

  async submit(): Promise<void> {
    const name = this.branchName().trim();
    if (!name || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const st = await this.api.gitCreateBranch(name);
      if (st) {
        this.workspace.gitStatus.set(st);
      }
      this.modalRef.close({ branch: name } satisfies CreateBranchModalResult);
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.busy.set(false);
    }
  }
}
