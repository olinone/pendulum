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
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
} from 'ngx-strata';
import type { InspectResult as BundleInspectResult } from '../../../../../bindings/github.com/olinone/pendulum/internal/bundle/models';
import { WorkspaceSnapshot } from '../../../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../../../core/api/pendulum-api';

@Component({
  selector: 'app-workspace-import-bundle-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
  ],
  templateUrl: './workspace-import-bundle-form.html',
  styleUrl: './workspace-import-bundle-form.css',
})
export class WorkspaceImportBundleFormComponent implements OnInit {
  readonly showSubmitButton = input<boolean>(false);
  readonly imported = output<WorkspaceSnapshot>();

  readonly bundlePath = signal('');
  readonly bundleInspect = signal<BundleInspectResult | null>(null);
  readonly bundlePassphrase = signal('');
  readonly showBundlePassphrase = signal(false);

  readonly workspaceName = signal('Imported Workspace');
  readonly workspaceLocation = signal('');
  readonly password = signal('');
  readonly confirmPassword = signal('');
  readonly showPassword = signal(false);

  readonly busy = signal(false);
  readonly error = signal('');

  readonly passwordMismatch = computed(
    () => this.confirmPassword().length > 0 && this.password() !== this.confirmPassword(),
  );

  readonly submitDisabled = computed(
    () =>
      this.busy() ||
      this.bundlePath().trim() === '' ||
      this.workspaceLocation().trim() === '' ||
      this.password().trim() === '' ||
      this.confirmPassword().trim() === '' ||
      this.password() !== this.confirmPassword() ||
      (!!this.bundleInspect()?.encrypted && this.bundlePassphrase().trim() === ''),
  );

  private pathTouched = false;
  private readonly api = inject(PendulumApi);

  async ngOnInit(): Promise<void> {
    if (!this.workspaceLocation()) {
      await this.refreshDefaultPath();
    }
  }

  bundleSummary(info: BundleInspectResult): string {
    const part = (n: number, s: string, p: string) => `${n} ${n === 1 ? s : p}`;
    return [
      part(info.requests, 'request', 'requests'),
      part(info.collections, 'collection', 'collections'),
      part(info.environments, 'environment', 'environments'),
      part(info.presets, 'preset', 'presets'),
    ].join(' · ');
  }

  onBundlePathChange(path: string): void {
    this.bundlePath.set(path);
    this.error.set('');
    this.bundleInspect.set(null);
    this.bundlePassphrase.set('');
    if (path.trim()) {
      void this.inspectBundle(path.trim());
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

  async browseBundleFile(): Promise<void> {
    this.error.set('');
    try {
      const picked = await this.api.pickBundleFile();
      if (picked) {
        this.bundlePath.set(picked);
        this.bundlePassphrase.set('');
        await this.inspectBundle(picked);
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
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
    const file = this.bundlePath().trim();
    const loc = this.workspaceLocation().trim();
    const pw = this.password();
    if (!file || !loc) {
      this.error.set('Choose a bundle file and destination folder.');
      return;
    }
    if (!pw || pw !== this.confirmPassword()) {
      this.error.set('Passwords do not match.');
      return;
    }
    if (this.bundleInspect()?.encrypted && !this.bundlePassphrase().trim()) {
      this.error.set('Enter the bundle passphrase.');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      const snap = await this.api.importBundleAsWorkspace(
        file,
        this.bundleInspect()?.encrypted ? this.bundlePassphrase() : '',
        this.workspaceName().trim(),
        loc,
        pw,
      );
      if (snap) {
        this.password.set('');
        this.confirmPassword.set('');
        this.bundlePassphrase.set('');
        this.imported.emit(snap);
      } else {
        this.error.set('Failed to import bundle.');
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.busy.set(false);
    }
  }

  private async inspectBundle(filePath: string): Promise<void> {
    try {
      const info = await this.api.inspectBundleFile(filePath);
      this.bundleInspect.set(info);
      if (info && !info.encrypted && info.workspaceName) {
        this.workspaceName.set(info.workspaceName);
        if (!this.pathTouched) {
          void this.refreshDefaultPath();
        }
      }
    } catch (err) {
      this.bundleInspect.set(null);
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  private async refreshDefaultPath(): Promise<void> {
    try {
      const def = await this.api.defaultWorkspacePath(
        this.workspaceName().trim() || 'imported-workspace',
      );
      if (def && !this.pathTouched) {
        this.workspaceLocation.set(def);
      }
    } catch {
    }
  }
}
