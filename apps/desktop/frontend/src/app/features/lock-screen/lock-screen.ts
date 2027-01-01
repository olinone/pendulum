import {
  ChangeDetectionStrategy,
  Component,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  ModalService,
  StrataButtonDirective,
  StrataCardComponent,
  StrataDividerComponent,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataSelectItemComponent,
  StrataSingleSelectComponent,
  StrataThemeDirective,
  StrataTooltipDirective,
} from 'ngx-strata';
import { WorkspaceEntry } from '../../../bindings/github.com/olinone/pendulum/internal/registry/models';
import {
  WorkspaceCounts,
  WorkspaceSnapshot,
} from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { UpdateStore } from '../../core/state/update-store';
import {
  AddWorkspaceModalComponent,
  AddWorkspaceModalResult,
  AddWorkspaceMode,
} from '../../modals/add-workspace-modal/add-workspace-modal';

@Component({
  selector: 'app-lock-screen',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataCardComponent,
    StrataDividerComponent,
    StrataButtonDirective,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSingleSelectComponent,
    StrataSelectItemComponent,
    StrataThemeDirective,
    StrataTooltipDirective,
  ],
  templateUrl: './lock-screen.html',
  styleUrl: './lock-screen.css',
})
export class LockScreenComponent {
  readonly initialized = input<boolean>(false);
  readonly workspacePath = input<string>('');
  readonly workspaces = input<WorkspaceEntry[]>([]);
  readonly workspaceCounts = input<WorkspaceCounts | null>(null);
  readonly isGitRepo = input<boolean>(false);
  readonly gitBranch = input<string>('');

  readonly unlocked = output<WorkspaceSnapshot>();
  readonly workspaceChanged = output<string>();
  readonly workspaceOpened = output<void>();
  readonly workspaceDeleted = output<void>();
  readonly openSettings = output<void>();
  readonly openAbout = output<void>();
  readonly openUpdate = output<void>();

  readonly password = signal('');
  readonly showPassword = signal(false);
  readonly busy = signal(false);
  readonly error = signal('');
  readonly updateBannerDismissed = signal(false);

  private readonly api = inject(PendulumApi);
  readonly updates = inject(UpdateStore);
  private readonly modalService = inject(ModalService);

  countsSummary(counts: WorkspaceCounts): string {
    const part = (n: number, singular: string, plural: string) =>
      `${n} ${n === 1 ? singular : plural}`;
    return [
      part(counts.requests, 'request', 'requests'),
      part(counts.collections, 'collection', 'collections'),
      part(counts.environments, 'environment', 'environments'),
      part(counts.presets, 'preset', 'presets'),
    ].join(' · ');
  }

  openAddWorkspaceModal(initialMode: AddWorkspaceMode): void {
    this.error.set('');
    this.modalService.showModal({
      component: AddWorkspaceModalComponent,
      title: 'Add Workspace',
      size: 'md',
      variant: 'raised',
      inputs: { initialMode },
      onModalClosed: (result) => {
        const res = result as AddWorkspaceModalResult | undefined;
        if (res?.snapshot) {
          this.password.set('');
          this.unlocked.emit(res.snapshot);
        } else if (res?.workspaceSwitched) {
          this.password.set('');
          this.workspaceOpened.emit();
        }
      },
    });
  }

  async openExistingFolder(): Promise<void> {
    this.error.set('');
    try {
      const prevPath = this.workspacePath();
      const next = await this.api.openExistingWorkspace();
      if (next && next.path && (next.path !== prevPath || !this.initialized())) {
        this.password.set('');
        this.workspaceOpened.emit();
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  onSwitchWorkspace(value: unknown): void {
    if (typeof value === 'string' && value) {
      this.password.set('');
      this.error.set('');
      this.workspaceChanged.emit(value);
    }
  }

  confirmDelete(): void {
    const path = this.workspacePath();
    if (!path) {
      return;
    }
    this.modalService.showAlert(
      {
        title: 'Delete Workspace',
        message: `Remove Pendulum files at ${path}? Unrelated files in that folder are kept.`,
        affirmativeButton: 'Delete Workspace',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      async (confirmed) => {
        if (!confirmed) {
          return;
        }
        this.busy.set(true);
        try {
          await this.api.deleteWorkspace(path);
          this.password.set('');
          this.workspaceDeleted.emit();
        } catch (err) {
          this.error.set(err instanceof Error ? err.message : 'Failed to delete workspace');
        } finally {
          this.busy.set(false);
        }
      },
    );
  }

  async submit(): Promise<void> {
    const pw = this.password();
    if (!pw || this.busy()) {
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const snap = await this.api.unlock(pw);
      if (snap) {
        this.password.set('');
        this.unlocked.emit(snap);
      } else {
        this.error.set('Failed to open workspace.');
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : 'Incorrect password. Try again.');
    } finally {
      this.busy.set(false);
    }
  }
}
