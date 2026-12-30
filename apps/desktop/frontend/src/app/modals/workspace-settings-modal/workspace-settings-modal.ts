import { ChangeDetectionStrategy, Component, OnInit, computed, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  ModalService,
  StrataButtonDirective,
  StrataDividerComponent,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
  StrataNativeInputRefDirective,
  StrataToggleComponent,
} from 'ngx-strata';
import { WorkspaceSettings } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { WorkspaceStore } from '../../core/state/workspace-store';

export interface WorkspaceSettingsModalResult {
  renamed?: string;
  deleteRequested?: boolean;
}

@Component({
  selector: 'app-workspace-settings-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonDirective,
    StrataDividerComponent,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataToggleComponent,
  ],
  templateUrl: './workspace-settings-modal.html',
  styleUrl: './workspace-settings-modal.css',
})
export class WorkspaceSettingsModalComponent implements OnInit {
  readonly workspaceName = input<string>('');
  readonly workspacePath = input<string>('');

  private readonly api = inject(PendulumApi);
  private readonly modalService = inject(ModalService);
  private readonly workspace = inject(WorkspaceStore);
  private readonly modalRef = inject(StrataModalRef);

  readonly nameInput = signal('');
  readonly savingName = signal(false);
  readonly nameError = signal('');
  readonly nameSuccess = signal('');
  private currentName = '';
  private renamedName: string | undefined;

  readonly encryptPresetDescriptions = signal(false);
  readonly savingSettings = signal(false);
  readonly settingsError = signal('');

  readonly currentPassword = signal('');
  readonly newPassword = signal('');
  readonly confirmPassword = signal('');
  readonly pwRevealed = signal(false);
  readonly pwError = signal('');
  readonly pwSuccess = signal('');
  readonly changingPw = signal(false);

  readonly saveNameDisabled = computed(() => {
    if (this.savingName()) {
      return true;
    }
    const trimmed = this.nameInput().trim();
    return trimmed === '' || trimmed === this.currentName;
  });

  ngOnInit(): void {
    this.currentName = this.workspaceName();
    this.nameInput.set(this.workspaceName());
    this.encryptPresetDescriptions.set(this.workspace.encryptPresetDescriptions());
  }

  onToggleEncryptDescriptions(next: boolean): void {
    if (this.savingSettings()) {
      return;
    }
    this.settingsError.set('');
    if (next) {
      void this.persistEncryptDescriptions(true);
      return;
    }
    this.encryptPresetDescriptions.set(false);
    this.modalService.showAlert(
      {
        title: 'Store Preset Descriptions in Plaintext?',
        message:
          'Turning this off will decrypt and rewrite existing preset descriptions as plaintext in presets/*.json.',
        affirmativeButton: 'Decrypt & Save',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      (confirmed) => {
        if (!confirmed) {
          this.encryptPresetDescriptions.set(true);
          return;
        }
        void this.persistEncryptDescriptions(false);
      },
    );
  }

  async persistEncryptDescriptions(encrypt: boolean): Promise<void> {
    this.savingSettings.set(true);
    this.settingsError.set('');
    try {
      await this.api.updateWorkspaceSettings(
        new WorkspaceSettings({ encryptPresetDescriptions: encrypt }),
      );
      this.encryptPresetDescriptions.set(encrypt);
      this.workspace.encryptPresetDescriptions.set(encrypt);
      await this.workspace.syncDiskFingerprint();
    } catch (err) {
      this.encryptPresetDescriptions.set(!encrypt);
      this.settingsError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.savingSettings.set(false);
    }
  }

  async saveName(): Promise<void> {
    if (this.saveNameDisabled()) {
      return;
    }
    const trimmed = this.nameInput().trim();
    this.nameError.set('');
    this.nameSuccess.set('');
    this.savingName.set(true);
    try {
      const m = await this.api.renameWorkspace(trimmed);
      const saved = m?.name || trimmed;
      this.currentName = saved;
      this.nameInput.set(saved);
      this.renamedName = saved;
      await this.workspace.refreshWorkspaces();
      await this.workspace.syncDiskFingerprint();
      this.nameSuccess.set('Workspace renamed.');
    } catch (err) {
      this.nameError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.savingName.set(false);
    }
  }

  async revealFolder(): Promise<void> {
    await this.api.revealWorkspaceFolder();
  }

  async changeMasterPassword(): Promise<void> {
    this.pwError.set('');
    this.pwSuccess.set('');
    if (!this.currentPassword() || !this.newPassword()) {
      this.pwError.set('Current and new password are required.');
      return;
    }
    if (this.newPassword() !== this.confirmPassword()) {
      this.pwError.set('New passwords do not match.');
      return;
    }
    this.changingPw.set(true);
    try {
      await this.api.changeMasterPassword(this.currentPassword(), this.newPassword());
      this.currentPassword.set('');
      this.newPassword.set('');
      this.confirmPassword.set('');
      await this.workspace.syncDiskFingerprint();
      this.pwSuccess.set('Master password updated and workspace re-encrypted.');
    } catch (err) {
      this.pwError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.changingPw.set(false);
    }
  }

  requestDelete(): void {
    this.modalRef.close({
      renamed: this.renamedName,
      deleteRequested: true,
    } satisfies WorkspaceSettingsModalResult);
  }

  close(): void {
    this.modalRef.close({ renamed: this.renamedName } satisfies WorkspaceSettingsModalResult);
  }
}
