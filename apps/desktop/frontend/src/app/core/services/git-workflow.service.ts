import { Injectable, inject, signal } from '@angular/core';
import { ModalService, NotificationService } from 'ngx-strata';
import {
  CreateBranchModalComponent,
  CreateBranchModalResult,
} from '../../modals/create-branch-modal/create-branch-modal';
import {
  GitCommitModalComponent,
  GitCommitModalResult,
} from '../../modals/git-commit-modal/git-commit-modal';
import { PendulumApi } from '../api/pendulum-api';
import { ExecutionStore } from '../state/execution-store';
import { WorkspaceStore } from '../state/workspace-store';

@Injectable({ providedIn: 'root' })
export class GitWorkflowService {
  private readonly api = inject(PendulumApi);
  private readonly workspace = inject(WorkspaceStore);
  private readonly execution = inject(ExecutionStore);
  private readonly modalService = inject(ModalService);
  private readonly notifications = inject(NotificationService);

  readonly gitBusy = signal(false);

  openGitCommitModal(): void {
    const hasRemote = !!this.workspace.gitStatus()?.hasRemote;
    this.modalService.showModal({
      component: GitCommitModalComponent,
      title: hasRemote ? 'Commit & Push' : 'Commit Changes',
      size: 'lg',
      variant: 'raised',
      onModalClosed: (result) => {
        const res = result as GitCommitModalResult | undefined;
        void this.workspace.refreshGitStatus();
        if (res?.committed) {
          const msg = res.message || 'Committed changes.';
          this.execution.logEvent('Workspace', `Git: ${msg}`);
          if (res.prUrl && res.autoOpenPR) {
            void this.api.openExternalURL(res.prUrl);
          }
          this.showGitResultToast(msg, res.prUrl);
        }
      },
    });
  }

  openNewBranchModal(): void {
    this.modalService.showModal({
      component: CreateBranchModalComponent,
      title: 'New Branch',
      size: 'sm',
      variant: 'raised',
      inputs: {
        currentBranch: this.workspace.gitStatus()?.branch || 'HEAD',
      },
      onModalClosed: (result) => {
        const res = result as CreateBranchModalResult | undefined;
        void this.workspace.refreshGitStatus();
        if (res?.branch) {
          const msg = `Created branch "${res.branch}".`;
          this.execution.logEvent('Workspace', msg);
          this.notifications.showNotification({ message: msg, theme: 'success' });
        }
      },
    });
  }

  async gitPull(): Promise<void> {
    if (this.gitBusy()) {
      return;
    }
    this.gitBusy.set(true);
    try {
      const msg = await this.api.gitPull();
      await this.workspace.refreshGitStatus();
      if (!this.workspace.dirty()) {
        await this.workspace.reloadFromDisk();
        this.execution.logEvent('Workspace', `Git pull: ${msg}`);
        this.notifications.showNotification({
          message: msg || 'Pulled latest changes.',
          theme: 'success',
        });
      } else {
        this.workspace.externalChangesDetected.set(true);
        const text = `${msg || 'Pulled latest changes.'} Save or reload to sync unsaved edits.`;
        this.execution.logEvent('Workspace', `Git pull: ${text}`);
        this.notifications.showNotification({ message: text, theme: 'warning' });
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      this.execution.logEvent('Workspace', `Git pull failed: ${msg}`, 'error');
      this.notifications.showNotification({ message: msg, theme: 'danger' });
    } finally {
      this.gitBusy.set(false);
    }
  }

  async gitPush(): Promise<void> {
    if (this.gitBusy()) {
      return;
    }
    this.gitBusy.set(true);
    try {
      const res = await this.api.gitCommitAndPushOptions('', [], '');
      await this.workspace.refreshGitStatus();
      const msg = res?.message || 'Pushed to remote.';
      this.execution.logEvent('Workspace', `Git push: ${msg}`);
      this.showGitResultToast(msg, res?.prUrl);
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      this.execution.logEvent('Workspace', `Git push failed: ${msg}`, 'error');
      this.notifications.showNotification({ message: msg, theme: 'danger' });
    } finally {
      this.gitBusy.set(false);
    }
  }

  async gitFetch(): Promise<void> {
    if (this.gitBusy()) {
      return;
    }
    this.gitBusy.set(true);
    try {
      await this.workspace.fetchGitStatus();
      const behind = this.workspace.gitStatus()?.behind ?? 0;
      const msg =
        behind > 0
          ? `${behind} commit${behind === 1 ? '' : 's'} available to pull.`
          : 'Up to date with remote.';
      this.notifications.showNotification({ message: msg, theme: 'info' });
    } finally {
      this.gitBusy.set(false);
    }
  }

  async gitSwitchBranch(branch: string): Promise<void> {
    if (this.gitBusy() || !branch) {
      return;
    }
    if (this.workspace.dirty()) {
      this.notifications.showNotification({
        message: 'Save or discard unsaved request changes before switching branches.',
        theme: 'warning',
      });
      return;
    }
    this.gitBusy.set(true);
    try {
      const st = await this.api.gitSwitchBranch(branch);
      if (st) {
        this.workspace.gitStatus.set(st);
      }
      await this.workspace.reloadFromDisk();
      const msg = `Switched to branch "${branch}".`;
      this.execution.logEvent('Workspace', msg);
      this.notifications.showNotification({ message: msg, theme: 'success' });
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      this.execution.logEvent('Workspace', `Switch branch failed: ${msg}`, 'error');
      this.notifications.showNotification({ message: msg, theme: 'danger' });
    } finally {
      this.gitBusy.set(false);
    }
  }

  confirmDeleteBranch(branch: string): void {
    if (this.gitBusy() || !branch) {
      return;
    }
    this.modalService.showAlert(
      {
        title: 'Delete Branch?',
        message: `Delete local branch "${branch}"?`,
        affirmativeButton: 'Delete',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      (confirmed) => {
        if (confirmed) {
          void this.deleteBranch(branch, false);
        }
      },
    );
  }

  confirmPruneBranches(): void {
    const branches = this.workspace.gitStatus()?.prunableBranches ?? [];
    if (this.gitBusy() || branches.length === 0) {
      return;
    }
    this.modalService.showAlert(
      {
        title: 'Clean Up Merged Branches?',
        message: `Delete ${branches.length} local branch${branches.length === 1 ? '' : 'es'} that ${branches.length === 1 ? 'is' : 'are'} merged or gone on the remote: ${branches.join(', ')}?`,
        affirmativeButton: 'Clean Up',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      (confirmed) => {
        if (confirmed) {
          void this.pruneBranches();
        }
      },
    );
  }

  private async deleteBranch(branch: string, force: boolean): Promise<void> {
    this.gitBusy.set(true);
    try {
      const st = await this.api.gitDeleteBranch(branch, force);
      if (st) {
        this.workspace.gitStatus.set(st);
      }
      const msg = `Deleted branch "${branch}".`;
      this.execution.logEvent('Workspace', msg);
      this.notifications.showNotification({ message: msg, theme: 'success' });
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      if (!force && msg.toLowerCase().includes('not fully merged')) {
        this.modalService.showAlert(
          {
            title: 'Branch Not Fully Merged',
            message: `"${branch}" has unmerged commits (or was squash-merged). Force delete it?`,
            affirmativeButton: 'Force Delete',
            cancelButton: 'Cancel',
            theme: 'danger',
          },
          (confirmed) => {
            if (confirmed) {
              void this.deleteBranch(branch, true);
            }
          },
        );
        return;
      }
      this.execution.logEvent('Workspace', `Delete branch failed: ${msg}`, 'error');
      this.notifications.showNotification({ message: msg, theme: 'danger' });
    } finally {
      this.gitBusy.set(false);
    }
  }

  private async pruneBranches(): Promise<void> {
    this.gitBusy.set(true);
    try {
      const res = await this.api.gitPruneBranches();
      if (res?.status) {
        this.workspace.gitStatus.set(res.status);
      }
      const deleted = res?.deleted ?? [];
      if (deleted.length > 0) {
        const msg = `Deleted ${deleted.length} branch${deleted.length === 1 ? '' : 'es'}: ${deleted.join(', ')}.`;
        this.execution.logEvent('Workspace', msg);
        this.notifications.showNotification({ message: msg, theme: 'success' });
      } else {
        this.notifications.showNotification({
          message: 'No merged or gone branches to remove.',
          theme: 'info',
        });
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      this.execution.logEvent('Workspace', `Clean up branches failed: ${msg}`, 'error');
      this.notifications.showNotification({ message: msg, theme: 'danger' });
    } finally {
      this.gitBusy.set(false);
    }
  }

  private showGitResultToast(message: string, prUrl?: string): void {
    if (prUrl) {
      this.notifications.showNotification({
        message,
        theme: 'success',
        duration: 8000,
        actions: [
          {
            label: 'Open PR',
            onClick: () => void this.api.openExternalURL(prUrl),
          },
        ],
      });
      return;
    }
    this.notifications.showNotification({ message, theme: 'success' });
  }
}
