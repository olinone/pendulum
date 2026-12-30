import {
  ChangeDetectionStrategy,
  Component,
  OnInit,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataToggleComponent,
} from 'ngx-strata';
import { WorkspaceSnapshot } from '../../../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../../../core/api/pendulum-api';

@Component({
  selector: 'app-workspace-create-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataToggleComponent,
  ],
  templateUrl: './workspace-create-form.html',
  styleUrl: './workspace-create-form.css',
})
export class WorkspaceCreateFormComponent implements OnInit {
  readonly initialName = input<string>('My Workspace');
  readonly initialLocation = input<string>('');
  readonly notice = input<string>('');
  readonly showSubmitButton = input<boolean>(false);
  readonly submitButtonLabel = input<string>('Create Workspace');

  readonly created = output<WorkspaceSnapshot>();

  readonly workspaceName = signal('My Workspace');
  readonly workspaceLocation = signal('');
  readonly password = signal('');
  readonly confirmPassword = signal('');
  readonly showPassword = signal(false);
  readonly includeStarter = signal(false);

  readonly busy = signal(false);
  readonly error = signal('');

  readonly passwordMismatch = computed(
    () => this.confirmPassword().length > 0 && this.password() !== this.confirmPassword(),
  );

  readonly submitDisabled = computed(
    () =>
      this.busy() ||
      this.workspaceLocation().trim() === '' ||
      this.password().trim() === '' ||
      this.confirmPassword().trim() === '' ||
      this.password() !== this.confirmPassword(),
  );

  private pathTouched = false;
  private readonly api = inject(PendulumApi);

  constructor() {
    effect(() => {
      const name = this.initialName();
      const loc = this.initialLocation();
      untracked(() => {
        if (loc) {
          this.workspaceName.set(name || 'My Workspace');
          this.workspaceLocation.set(loc);
          this.pathTouched = true;
        } else if (name && name !== 'My Workspace') {
          this.workspaceName.set(name);
        }
      });
    });
  }

  async ngOnInit(): Promise<void> {
    if (!this.workspaceLocation()) {
      await this.refreshDefaultPath();
    }
  }

  onWorkspaceNameChange(name: string): void {
    this.workspaceName.set(name);
    if (!this.pathTouched) {
      void this.refreshDefaultPath();
    }
  }

  onLocationChange(path: string): void {
    this.pathTouched = true;
    this.workspaceLocation.set(path);
    this.error.set('');
  }

  async browseFolder(): Promise<void> {
    this.error.set('');
    try {
      const picked = await this.api.pickWorkspaceFolder(this.workspaceLocation());
      if (picked) {
        this.pathTouched = true;
        this.workspaceLocation.set(picked);
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  async submit(): Promise<void> {
    if (this.busy()) {
      return;
    }
    const loc = this.workspaceLocation().trim();
    const pw = this.password();
    if (!loc) {
      this.error.set('Choose a folder for the workspace.');
      return;
    }
    if (!pw || pw !== this.confirmPassword()) {
      this.error.set('Passwords do not match.');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      let snap = await this.api.createWorkspace(
        this.workspaceName().trim() || 'Pendulum',
        loc,
        pw,
      );
      if (snap && this.includeStarter()) {
        const seeded = await this.api.seedStarterWorkspace();
        if (seeded) {
          snap = seeded;
        }
      }
      if (snap) {
        this.password.set('');
        this.confirmPassword.set('');
        this.includeStarter.set(false);
        this.created.emit(snap);
      } else {
        this.error.set('Failed to create workspace.');
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.busy.set(false);
    }
  }

  private async refreshDefaultPath(): Promise<void> {
    try {
      const def = await this.api.defaultWorkspacePath(this.workspaceName().trim() || 'Pendulum');
      if (def && !this.pathTouched) {
        this.workspaceLocation.set(def);
      }
    } catch {
    }
  }
}
