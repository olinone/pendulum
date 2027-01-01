import { Injectable, inject } from '@angular/core';
import { ModalService } from 'ngx-strata';
import { Request as VaultRequest } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import {
  AddWorkspaceModalComponent,
  AddWorkspaceModalResult,
  AddWorkspaceMode,
} from '../../modals/add-workspace-modal/add-workspace-modal';
import {
  ExportBundleModalComponent,
  ExportBundleModalResult,
} from '../../modals/export-bundle-modal/export-bundle-modal';
import {
  ImportCurlModalComponent,
  ImportCurlModalResult,
} from '../../modals/import-curl-modal/import-curl-modal';
import {
  ImportOpenAPIModalComponent,
  ImportOpenAPIModalResult,
} from '../../modals/import-openapi-modal/import-openapi-modal';
import {
  SettingsModalComponent,
  SettingsModalResult,
  SettingsTab,
} from '../../modals/settings-modal/settings-modal';
import { UpdateModalComponent } from '../../modals/update-modal/update-modal';
import {
  WorkspaceSettingsModalComponent,
  WorkspaceSettingsModalResult,
} from '../../modals/workspace-settings-modal/workspace-settings-modal';
import { PendulumApi } from '../api/pendulum-api';
import { ExecutionStore } from '../state/execution-store';
import { PresetItem } from '../state/models';
import { PluginStore } from '../state/plugin-store';
import { SettingsStore } from '../state/settings-store';
import { WorkspaceStore } from '../state/workspace-store';

@Injectable({ providedIn: 'root' })
export class WorkspaceModalsService {
  private readonly api = inject(PendulumApi);
  private readonly settings = inject(SettingsStore);
  private readonly plugins = inject(PluginStore);
  private readonly workspace = inject(WorkspaceStore);
  private readonly execution = inject(ExecutionStore);
  private readonly modalService = inject(ModalService);

  private settingsModalOpen = false;
  private updateModalOpen = false;

  openAddWorkspaceModal(closeDrawer: () => void, initialMode: AddWorkspaceMode = 'new'): void {
    this.modalService.showModal({
      component: AddWorkspaceModalComponent,
      title: 'Add Workspace',
      size: 'md',
      variant: 'raised',
      inputs: { initialMode },
      onModalClosed: async (result) => {
        const res = result as AddWorkspaceModalResult | undefined;
        await this.workspace.refreshWorkspaces();
        if (res?.snapshot) {
          this.workspace.activeWorkspacePath.set(res.snapshot.path);
          this.workspace.workspaceInitialized.set(true);
          this.workspace.applySnapshot(res.snapshot);
        } else if (res?.workspaceSwitched) {
          this.workspace.clearWorkspaceState();
          closeDrawer();
          const nextStatus = await this.api.workspaceStatus();
          this.workspace.activeWorkspacePath.set(nextStatus.path);
          this.workspace.workspaceInitialized.set(nextStatus.initialized);
          this.workspace.workspaceCounts.set(nextStatus.counts ?? null);
          this.workspace.workspaceIsGitRepo.set(!!nextStatus.isGitRepo);
          this.workspace.workspaceGitBranch.set(nextStatus.gitBranch || '');
          this.workspace.locked.set(true);
          this.execution.logEvent('Workspace', `Opened workspace folder "${nextStatus.path}"`);
        }
      },
    });
  }

  openImportCurlModal(defaultCollectionId = ''): void {
    this.modalService.showModal({
      component: ImportCurlModalComponent,
      title: 'Import cURL',
      size: 'md',
      variant: 'raised',
      inputs: {
        collections: this.workspace.collections().map((c) => ({ id: c.id, name: c.name })),
        defaultCollectionId: defaultCollectionId || this.workspace.activeCollectionId(),
      },
      onModalClosed: (result) => {
        const res = result as ImportCurlModalResult | undefined;
        if (res?.request) {
          this.workspace.requests.update((list) => [...list, res.request!]);
          this.workspace.selectRequest(res.request);
          void this.workspace.syncDiskFingerprint();
          this.execution.logEvent('Request', `Imported cURL "${res.request.name}"`);
        }
      },
    });
  }

  openExportBundleModal(defaultCollectionId = ''): void {
    this.modalService.showModal({
      component: ExportBundleModalComponent,
      title: 'Export Bundle',
      size: 'md',
      variant: 'raised',
      inputs: {
        collections: this.workspace.collections().map((c) => ({ id: c.id, name: c.name })),
        defaultCollectionId,
      },
      onModalClosed: (result) => {
        const res = result as ExportBundleModalResult | undefined;
        if (res?.savedPath) {
          this.execution.logEvent('Workspace', `Exported bundle to ${res.savedPath}`);
        }
      },
    });
  }

  openImportOpenAPIModal(collectionId = '', defaultSource = ''): void {
    this.modalService.showModal({
      component: ImportOpenAPIModalComponent,
      title: collectionId ? 'Sync OpenAPI Specification' : 'Import OpenAPI Specification',
      size: 'md',
      variant: 'raised',
      inputs: { collectionId, defaultSource },
      onModalClosed: async (result) => {
        const res = result as ImportOpenAPIModalResult | undefined;
        if (res?.imported) {
          const snap = await this.api.loadWorkspace();
          if (snap) {
            this.workspace.applySnapshot(snap);
            if (res.collectionId) {
              this.workspace.editingCollectionId.set(res.collectionId);
            }
          }
          this.execution.logEvent(
            'Collection',
            collectionId ? 'Synced OpenAPI specification' : 'Imported OpenAPI specification',
          );
        }
      },
    });
  }

  openWorkspaceSettingsModal(closeDrawer: () => void): void {
    this.modalService.showModal({
      component: WorkspaceSettingsModalComponent,
      title: 'Workspace Settings',
      size: 'md',
      variant: 'raised',
      inputs: {
        workspaceName: this.workspace.activeWorkspaceName(),
        workspacePath: this.workspace.activeWorkspacePath(),
      },
      onModalClosed: (result) => {
        const res = result as WorkspaceSettingsModalResult | undefined;
        if (res?.renamed) {
          this.execution.logEvent('Workspace', `Renamed workspace to "${res.renamed}"`);
        }
        if (res?.deleteRequested) {
          this.confirmDeleteActiveWorkspace(closeDrawer);
        }
      },
    });
  }

  openUpdateModal(): void {
    if (this.updateModalOpen) {
      return;
    }
    this.updateModalOpen = true;
    this.modalService.showModal({
      component: UpdateModalComponent,
      title: 'Software Update',
      size: 'sm',
      variant: 'raised',
      onModalClosed: () => {
        this.updateModalOpen = false;
      },
    });
  }

  openSettingsModal(closeDrawer: () => void, initialTab: SettingsTab = 'general'): void {
    if (this.settingsModalOpen) {
      return;
    }
    this.settingsModalOpen = true;
    this.modalService.showModal({
      component: SettingsModalComponent,
      title: 'Settings',
      size: 'md',
      variant: 'raised',
      inputs: { initialTab },
      onModalClosed: (result) => {
        this.settingsModalOpen = false;
        const res = result as SettingsModalResult | undefined;
        if (res?.appReset) {
          this.workspace.clearWorkspaceState();
          closeDrawer();
          this.workspace.workspaces.set([]);
          this.workspace.activeWorkspacePath.set('');
          this.workspace.workspaceInitialized.set(false);
          this.workspace.workspaceCounts.set(null);
          this.workspace.workspaceIsGitRepo.set(false);
          this.workspace.workspaceGitBranch.set('');
          this.workspace.locked.set(true);
          void this.settings.load();
          void this.plugins.load();
          return;
        }
        if (res?.settings) {
          this.settings.applySettings(res.settings);
        }
      },
    });
  }

  async reloadWorkspace(closeDrawer: () => void): Promise<void> {
    if (this.workspace.locked()) {
      return;
    }
    if (this.workspace.dirty()) {
      this.modalService.showAlert(
        {
          title: 'Reload Workspace?',
          message:
            'You have unsaved changes in the current request. Reloading from disk will discard them.',
          affirmativeButton: 'Discard & Reload',
          cancelButton: 'Cancel',
          theme: 'danger',
        },
        async (confirmed) => {
          if (!confirmed) {
            return;
          }
          const res = await this.workspace.reloadFromDisk();
          if (res === 'locked') {
            closeDrawer();
          }
        },
      );
      return;
    }
    const res = await this.workspace.reloadFromDisk();
    if (res === 'locked') {
      closeDrawer();
    }
  }

  confirmDeleteActiveWorkspace(closeDrawer: () => void): void {
    const path = this.workspace.activeWorkspacePath();
    if (!path) {
      return;
    }
    const name = this.workspace.workspaces().find((w) => w.path === path)?.name || 'this workspace';
    this.modalService.showAlert(
      {
        title: 'Delete Workspace',
        message: `Remove Pendulum files for "${name}" at ${path}? Unrelated files in that folder are kept.`,
        affirmativeButton: 'Delete Workspace',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      async (confirmed) => {
        if (!confirmed) {
          return;
        }
        closeDrawer();
        await this.workspace.deleteWorkspace(path);
      },
    );
  }

  confirmDeleteRequest(req: VaultRequest): void {
    this.modalService.showAlert(
      {
        title: 'Delete Request',
        message: `Are you sure you want to delete "${req.name}"?`,
        affirmativeButton: 'Delete',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      async (confirmed) => {
        if (confirmed) {
          await this.workspace.deleteRequest(req);
        }
      },
    );
  }

  confirmDeleteCollection(collectionId: string, onEmpty: () => void): void {
    const col = this.workspace.collections().find((c) => c.id === collectionId);
    if (!col) {
      return;
    }
    this.modalService.showAlert(
      {
        title: 'Delete Collection',
        message: `Delete collection "${col.name}"? Requests inside it will be kept as ungrouped.`,
        affirmativeButton: 'Delete',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      async (confirmed) => {
        if (!confirmed) {
          return;
        }
        const becameEmpty = await this.workspace.deleteCollection(collectionId);
        if (becameEmpty) {
          onEmpty();
        }
      },
    );
  }

  confirmDeletePreset(preset: PresetItem, onEmpty: () => void): void {
    this.modalService.showAlert(
      {
        title: 'Delete Preset',
        message: `Are you sure you want to delete "${preset.name}"? This cannot be undone.`,
        affirmativeButton: 'Delete',
        cancelButton: 'Cancel',
        theme: 'danger',
      },
      (confirmed) => {
        if (confirmed) {
          const becameEmpty = this.workspace.deletePresetById(preset.id);
          if (becameEmpty) {
            onEmpty();
          }
        }
      },
    );
  }

  confirmClearConsole(): void {
    this.execution.clearConsoleEvents();
    if (this.execution.historyEntries().length === 0) {
      return;
    }
    this.modalService.showAlert(
      {
        title: 'Clear Request History',
        message: 'Also clear all persisted HTTP run history for this workspace?',
        affirmativeButton: 'Clear History',
        cancelButton: 'Keep History',
        theme: 'danger',
      },
      async (confirmed) => {
        if (confirmed) {
          await this.execution.clearPersistedHistory();
        }
      },
    );
  }
}
