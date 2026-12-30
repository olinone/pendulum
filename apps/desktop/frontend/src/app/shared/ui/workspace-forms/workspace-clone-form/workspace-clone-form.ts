import {
  ChangeDetectionStrategy,
  Component,
  OnInit,
  computed,
  inject,
  input,
  output,
  signal,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataSelectItemComponent,
  StrataSingleSelectComponent,
} from 'ngx-strata';
import type { WorkspaceEntry } from '../../../../../bindings/github.com/olinone/pendulum/internal/registry/models';
import { PendulumApi } from '../../../../core/api/pendulum-api';

export interface EmptyRepoClonedEvent {
  dir: string;
  repoName: string;
}

@Component({
  selector: 'app-workspace-clone-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSingleSelectComponent,
    StrataSelectItemComponent,
  ],
  templateUrl: './workspace-clone-form.html',
  styleUrl: './workspace-clone-form.css',
})
export class WorkspaceCloneFormComponent implements OnInit {
  readonly showSubmitButton = input<boolean>(false);

  readonly opened = output<void>();
  readonly emptyRepoCloned = output<EmptyRepoClonedEvent>();

  readonly repoUrl = signal('');
  readonly cloneLocation = signal('');
  readonly clonedWorkspaces = signal<WorkspaceEntry[]>([]);
  readonly selectedClonedWorkspace = signal('');
  readonly busy = signal(false);
  readonly error = signal('');

  readonly submitDisabled = computed(() => {
    if (this.busy()) {
      return true;
    }
    if (this.clonedWorkspaces().length > 1) {
      return this.selectedClonedWorkspace().trim() === '';
    }
    return this.repoUrl().trim() === '' || this.cloneLocation().trim() === '';
  });

  readonly submitLabel = computed(() => {
    if (this.clonedWorkspaces().length > 1) {
      return this.busy() ? 'Opening…' : 'Open Selected';
    }
    return this.busy() ? 'Cloning…' : 'Clone & Open';
  });

  private clonePathTouched = false;
  private readonly api = inject(PendulumApi);

  async ngOnInit(): Promise<void> {
    if (!this.cloneLocation()) {
      await this.refreshDefaultClonePath();
    }
  }

  onRepoUrlChange(url: string): void {
    this.repoUrl.set(url);
    this.error.set('');
    this.clonedWorkspaces.set([]);
    this.selectedClonedWorkspace.set('');
    if (!this.clonePathTouched) {
      void this.refreshDefaultClonePath();
    }
  }

  onCloneLocationChange(path: string): void {
    this.clonePathTouched = true;
    this.cloneLocation.set(path);
    this.error.set('');
  }

  onSelectClonedWorkspace(value: unknown): void {
    if (typeof value === 'string') {
      this.selectedClonedWorkspace.set(value);
    }
  }

  async browseCloneFolder(): Promise<void> {
    this.error.set('');
    try {
      const picked = await this.api.pickWorkspaceFolder(this.cloneLocation());
      if (picked) {
        this.clonePathTouched = true;
        this.cloneLocation.set(picked);
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  async submit(): Promise<void> {
    if (this.busy()) {
      return;
    }
    if (this.clonedWorkspaces().length > 1) {
      const target = this.selectedClonedWorkspace().trim();
      if (!target) {
        this.error.set('Select a workspace to open.');
        return;
      }
      this.busy.set(true);
      this.error.set('');
      try {
        await this.api.openWorkspaceAt(target);
        this.opened.emit();
      } catch (err) {
        this.error.set(err instanceof Error ? err.message : String(err));
      } finally {
        this.busy.set(false);
      }
      return;
    }

    const url = this.repoUrl().trim();
    const dest = this.cloneLocation().trim();
    if (!url || !dest) {
      this.error.set('Enter a repository URL and destination folder.');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const res = await this.api.cloneWorkspace(url, dest);
      if (res?.workspacePath) {
        this.opened.emit();
        return;
      }
      if (res?.workspaces && res.workspaces.length > 1) {
        this.clonedWorkspaces.set(res.workspaces);
        this.selectedClonedWorkspace.set(res.workspaces[0].path);
        return;
      }
      if (res?.clonedDir) {
        this.emptyRepoCloned.emit({
          dir: res.clonedDir,
          repoName: this.deriveRepoName(url),
        });
        return;
      }
      this.error.set('No Pendulum workspace found in cloned repository.');
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.busy.set(false);
    }
  }

  private deriveRepoName(url: string): string {
    let cleaned = url.trim().replace(/[/\\]+$/, '');
    if (cleaned.endsWith('.git')) {
      cleaned = cleaned.slice(0, -4);
    }
    cleaned = cleaned.replace(/[/\\]+$/, '');
    const parts = cleaned.split(/[/\\:]/);
    const last = parts[parts.length - 1]?.trim();
    return last || 'workspace';
  }

  private async refreshDefaultClonePath(): Promise<void> {
    try {
      const repoName = this.repoUrl().trim() ? this.deriveRepoName(this.repoUrl()) : 'workspace';
      const def = await this.api.defaultWorkspacePath(repoName);
      if (def && !this.clonePathTouched) {
        this.cloneLocation.set(def);
      }
    } catch {
    }
  }
}
