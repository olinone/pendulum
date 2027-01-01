import { TestBed } from '@angular/core/testing';
import { ModalService, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import {
  Manifest,
  WorkspaceSnapshot,
} from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../api/pendulum-api';
import { createMockPendulumApi } from '../api/pendulum-api.mock';
import { WorkspaceStore } from '../state/workspace-store';
import { WorkspaceModalsService } from './workspace-modals.service';

describe('WorkspaceModalsService', () => {
  it('applies snapshot or switches locked workspace when AddWorkspaceModal closes', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/repos/new',
      manifest: new Manifest({ workspaceId: 'ws-1', name: 'New', schemaVersion: 1 }),
    });
    const mockApi = createMockPendulumApi({
      workspaceStatus: vi.fn().mockResolvedValue({
        path: '/repos/other',
        initialized: true,
        unlocked: false,
        autoLockInSec: 0,
      }),
    });
    const showModalSpy = vi.fn();

    TestBed.configureTestingModule({
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: ModalService, useValue: { showModal: showModalSpy, showAlert: vi.fn() } },
      ],
    });

    const service = TestBed.inject(WorkspaceModalsService);
    const workspace = TestBed.inject(WorkspaceStore);
    const closeDrawer = vi.fn();

    showModalSpy.mockImplementationOnce((cfg) => cfg.onModalClosed?.({ snapshot: snap }));
    service.openAddWorkspaceModal(closeDrawer, 'new');
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(workspace.activeWorkspacePath()).toBe('/repos/new');
    expect(workspace.workspaceInitialized()).toBe(true);

    showModalSpy.mockImplementationOnce((cfg) => cfg.onModalClosed?.({ workspaceSwitched: true }));
    service.openAddWorkspaceModal(closeDrawer, 'open');
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(closeDrawer).toHaveBeenCalledTimes(1);
    expect(workspace.activeWorkspacePath()).toBe('/repos/other');
    expect(workspace.locked()).toBe(true);
  });

  it('guards double-opening Settings and clears state on appReset', () => {
    const showModalSpy = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
        { provide: ModalService, useValue: { showModal: showModalSpy, showAlert: vi.fn() } },
      ],
    });

    const service = TestBed.inject(WorkspaceModalsService);
    const workspace = TestBed.inject(WorkspaceStore);
    const closeDrawer = vi.fn();
    workspace.locked.set(false);
    workspace.activeWorkspacePath.set('/repos/api');
    workspace.workspaceInitialized.set(true);

    service.openSettingsModal(closeDrawer);
    service.openSettingsModal(closeDrawer);
    expect(showModalSpy).toHaveBeenCalledTimes(1);

    showModalSpy.mock.calls[0][0].onModalClosed?.({ appReset: true });
    expect(closeDrawer).toHaveBeenCalledTimes(1);
    expect(workspace.activeWorkspacePath()).toBe('');
    expect(workspace.workspaceInitialized()).toBe(false);
    expect(workspace.locked()).toBe(true);
  });

  it('reloads immediately when clean and confirms before discarding dirty changes', async () => {
    const showAlertSpy = vi.fn((_opts, cb?: (confirmed: boolean) => void) => cb?.(true));
    TestBed.configureTestingModule({
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
        { provide: ModalService, useValue: { showModal: vi.fn(), showAlert: showAlertSpy } },
      ],
    });

    const service = TestBed.inject(WorkspaceModalsService);
    const workspace = TestBed.inject(WorkspaceStore);
    const reloadSpy = vi.spyOn(workspace, 'reloadFromDisk').mockResolvedValue('reloaded');
    const closeDrawer = vi.fn();

    workspace.locked.set(false);
    workspace.dirty.set(false);
    await service.reloadWorkspace(closeDrawer);
    expect(showAlertSpy).not.toHaveBeenCalled();
    expect(reloadSpy).toHaveBeenCalledTimes(1);

    workspace.dirty.set(true);
    await service.reloadWorkspace(closeDrawer);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(showAlertSpy).toHaveBeenCalledTimes(1);
    expect(reloadSpy).toHaveBeenCalledTimes(2);
  });

  it('guards double-opening the Update modal and resets flag on close', () => {
    const showModalSpy = vi.fn();
    TestBed.configureTestingModule({
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
        { provide: ModalService, useValue: { showModal: showModalSpy, showAlert: vi.fn() } },
      ],
    });

    const service = TestBed.inject(WorkspaceModalsService);
    service.openUpdateModal();
    service.openUpdateModal();
    expect(showModalSpy).toHaveBeenCalledTimes(1);
    expect(showModalSpy.mock.calls[0][0]).toMatchObject({
      title: 'Software Update',
      size: 'sm',
    });

    showModalSpy.mock.calls[0][0].onModalClosed?.();
    service.openUpdateModal();
    expect(showModalSpy).toHaveBeenCalledTimes(2);
  });
});
