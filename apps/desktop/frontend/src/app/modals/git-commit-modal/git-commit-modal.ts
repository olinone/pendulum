import { ChangeDetectionStrategy, Component, OnInit, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  ModalService,
  StrataButtonDirective,
  StrataButtonGroupComponent,
  StrataCheckboxComponent,
  StrataInputFieldComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
  StrataNativeInputRefDirective,
  StrataTagComponent,
  StrataThemeDirective,
  StrataToggleComponent,
  Theme,
} from 'ngx-strata';
import type { GitStatus } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { SettingsStore } from '../../core/state/settings-store';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { GitDiffViewerComponent, diffLineClass } from './git-diff-viewer/git-diff-viewer';

export interface GitCommitModalResult {
  committed?: boolean;
  message?: string;
  branch?: string;
  prUrl?: string;
  autoOpenPR?: boolean;
}

function slugifyBranch(message: string): string {
  const slug = message
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48)
    .replace(/-+$/g, '');
  return slug ? `pendulum/${slug}` : 'pendulum/changes';
}

@Component({
  selector: 'app-git-commit-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonGroupComponent,
    StrataButtonDirective,
    StrataCheckboxComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataTagComponent,
    StrataThemeDirective,
    StrataToggleComponent,
    GitDiffViewerComponent,
  ],
  templateUrl: './git-commit-modal.html',
  styleUrl: './git-commit-modal.css',
})
export class GitCommitModalComponent implements OnInit {
  private readonly api = inject(PendulumApi);
  private readonly modalService = inject(ModalService);
  private readonly settings = inject(SettingsStore);
  readonly workspace = inject(WorkspaceStore);
  private readonly modalRef = inject(StrataModalRef);

  readonly status = signal<GitStatus | null>(null);
  readonly selectedPath = signal('');
  readonly selectedFiles = signal<Set<string>>(new Set());
  readonly diffText = signal('');
  readonly loadingDiff = signal(false);
  readonly discarding = signal(false);
  readonly commitMessage = signal('');
  readonly createNewBranch = signal(false);
  readonly newBranchName = signal('');
  readonly openPRAfterPush = signal(false);
  readonly pushing = signal(false);
  readonly error = signal('');

  readonly diffLineClass = diffLineClass;

  private diffReqGen = 0;
  private knownPaths = new Set<string>();
  private initializedBranchPref = false;
  private branchNameTouched = false;
  private openPRTouched = false;

  readonly selectedCount = computed(() => {
    const changes = this.status()?.changes ?? [];
    const sel = this.selectedFiles();
    return changes.filter((c) => sel.has(c.path)).length;
  });

  readonly allSelected = computed(() => {
    const changes = this.status()?.changes ?? [];
    return changes.length > 0 && this.selectedCount() === changes.length;
  });

  readonly diffLines = computed(() => {
    const raw = this.diffText();
    return raw ? raw.replace(/\r\n/g, '\n').replace(/\n$/, '').split('\n') : [];
  });

  readonly primaryLabel = computed(() => {
    const st = this.status();
    if (this.pushing()) {
      return st && !st.hasRemote ? 'Committing…' : 'Committing & Pushing…';
    }
    if ((st?.changes?.length ?? 0) > 0) {
      return st && !st.hasRemote ? 'Commit' : 'Commit & Push';
    }
    if (st && st.hasRemote && st.ahead > 0) {
      return `Push (↑${st.ahead})`;
    }
    return st && !st.hasRemote ? 'Commit' : 'Commit & Push';
  });

  readonly primaryDisabled = computed(() => {
    if (this.pushing() || this.discarding()) {
      return true;
    }
    const st = this.status();
    if (!st || !st.isRepo) {
      return true;
    }
    if ((st.changes?.length ?? 0) > 0) {
      if (this.selectedCount() === 0 || this.commitMessage().trim() === '') {
        return true;
      }
      return this.createNewBranch() && this.newBranchName().trim() === '';
    }
    return !(st.hasRemote && st.ahead > 0);
  });

  async ngOnInit(): Promise<void> {
    await this.refreshStatus();
  }

  isFileSelected(path: string): boolean {
    return this.selectedFiles().has(path);
  }

  toggleFileSelection(path: string, checked: boolean | undefined): void {
    this.selectedFiles.update((prev) => {
      const next = new Set(prev);
      if (checked) {
        next.add(path);
      } else {
        next.delete(path);
      }
      return next;
    });
  }

  toggleAllFiles(): void {
    const changes = this.status()?.changes ?? [];
    this.selectedFiles.set(this.allSelected() ? new Set() : new Set(changes.map((c) => c.path)));
  }

  onCommitMessageChange(msg: string): void {
    this.commitMessage.set(msg);
    this.error.set('');
    if (this.createNewBranch() && !this.branchNameTouched) {
      this.newBranchName.set(slugifyBranch(msg));
    }
  }

  onToggleNewBranch(enabled: boolean): void {
    this.createNewBranch.set(enabled);
    this.error.set('');
    if (enabled) {
      if (!this.branchNameTouched) {
        this.newBranchName.set(slugifyBranch(this.commitMessage()));
      }
      if (!this.openPRTouched) {
        this.openPRAfterPush.set(!!this.status()?.hasRemote && this.settings.gitAutoOpenPR());
      }
    }
  }

  onToggleOpenPR(enabled: boolean): void {
    this.openPRTouched = true;
    this.openPRAfterPush.set(enabled);
  }

  onNewBranchNameChange(name: string): void {
    this.branchNameTouched = true;
    this.newBranchName.set(name);
    this.error.set('');
  }

  changeLabel(code: string): string {
    const c = (code || '').trim().toUpperCase();
    if (c.includes('U') || c === 'AA' || c === 'DD') return 'Conflict';
    if (c === '??' || c.includes('A')) return 'New';
    if (c.includes('D')) return 'Deleted';
    if (c.includes('R')) return 'Renamed';
    if (c.includes('M')) return 'Modified';
    return c || 'Changed';
  }

  changeTheme(code: string): Theme | undefined {
    const c = (code || '').trim().toUpperCase();
    if (c.includes('U') || c === 'AA' || c === 'DD') return 'danger';
    if (c === '??' || c.includes('A')) return 'success';
    if (c.includes('D')) return 'warning';
    if (c.includes('R') || c.includes('M')) return 'info';
    return undefined;
  }

  async refreshStatus(): Promise<void> {
    try {
      const st = await this.api.gitStatus();
      if (!st) return;
      this.status.set(st);
      this.workspace.gitStatus.set(st);
      if (!this.initializedBranchPref) {
        this.initializedBranchPref = true;
        if (this.settings.gitAutoBranchOnMain() && (st.branch === 'main' || st.branch === 'master')) {
          this.createNewBranch.set(true);
          if (!this.branchNameTouched) {
            this.newBranchName.set(slugifyBranch(this.commitMessage()));
          }
          if (!this.openPRTouched) {
            this.openPRAfterPush.set(!!st.hasRemote && this.settings.gitAutoOpenPR());
          }
        }
      }
      const changes = st.changes ?? [];
      const currentPaths = new Set(changes.map((c) => c.path));
      this.selectedFiles.update((prev) => {
        const next = new Set<string>();
        for (const p of currentPaths) {
          if (!this.knownPaths.has(p) || prev.has(p)) next.add(p);
        }
        return next;
      });
      this.knownPaths = currentPaths;
      if (changes.length === 0) {
        this.selectedPath.set('');
        this.diffText.set('');
        return;
      }
      const target = changes.some((c) => c.path === this.selectedPath())
        ? this.selectedPath()
        : changes[0].path;
      await this.selectFile(target);
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  async selectFile(path: string): Promise<void> {
    this.selectedPath.set(path);
    const gen = ++this.diffReqGen;
    this.loadingDiff.set(true);
    try {
      const diff = await this.api.gitFileDiff(path);
      if (gen === this.diffReqGen) this.diffText.set(diff || '');
    } catch (err) {
      if (gen === this.diffReqGen) {
        this.diffText.set('');
        this.error.set(err instanceof Error ? err.message : String(err));
      }
    } finally {
      if (gen === this.diffReqGen) this.loadingDiff.set(false);
    }
  }

  confirmDiscardSelected(): void {
    const path = this.selectedPath();
    if (!path || this.discarding() || this.pushing()) return;
    this.modalService.showAlert(
      {
        title: 'Discard Changes?',
        message: `Discard changes to "${path}"? This cannot be undone.`,
        affirmativeButton: 'Discard',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      (confirmed) => {
        if (confirmed) void this.discardFile(path);
      },
    );
  }

  async discardFile(path: string): Promise<void> {
    this.error.set('');
    this.discarding.set(true);
    try {
      await this.api.gitDiscardFile(path);
      await this.workspace.reloadFromDisk();
      await this.refreshStatus();
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.discarding.set(false);
    }
  }

  async saveActiveRequest(): Promise<void> {
    await this.workspace.saveRequest();
    await this.refreshStatus();
  }

  async commitAndPush(): Promise<void> {
    if (this.primaryDisabled()) return;
    this.error.set('');
    this.pushing.set(true);
    try {
      const changes = this.status()?.changes ?? [];
      const sel = this.selectedFiles();
      const filesToCommit = changes.filter((c) => sel.has(c.path)).map((c) => c.path);
      const branchArg = this.createNewBranch() ? this.newBranchName().trim() : '';
      const res = await this.api.gitCommitAndPushOptions(
        this.commitMessage().trim(),
        filesToCommit,
        branchArg,
      );
      this.modalRef.close({
        committed: true,
        message: res?.message || 'Committed and pushed.',
        branch: res?.branch,
        prUrl: res?.prUrl,
        autoOpenPR: this.createNewBranch() && this.openPRAfterPush(),
      } satisfies GitCommitModalResult);
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.pushing.set(false);
    }
  }

  close(): void {
    this.modalRef.close();
  }
}
