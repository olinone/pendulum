import { TestBed } from '@angular/core/testing';
import { ModalService, NotificationService, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { GitStatus } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../api/pendulum-api';
import { createMockPendulumApi } from '../api/pendulum-api.mock';
import { WorkspaceStore } from '../state/workspace-store';
import { GitWorkflowService } from './git-workflow.service';

describe('GitWorkflowService', () => {
  it('pulls cleanly and warns when workspace has unsaved edits', async () => {
    const mockApi = createMockPendulumApi({
      gitPull: vi.fn().mockResolvedValue('Fast-forwarded.'),
    });
    const notifySpy = vi.fn();

    TestBed.configureTestingModule({
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: NotificationService, useValue: { showNotification: notifySpy } },
      ],
    });

    const service = TestBed.inject(GitWorkflowService);
    const workspace = TestBed.inject(WorkspaceStore);
    const reloadSpy = vi.spyOn(workspace, 'reloadFromDisk').mockResolvedValue('reloaded');

    await service.gitPull();
    expect(reloadSpy).toHaveBeenCalledTimes(1);
    expect(notifySpy).toHaveBeenLastCalledWith(
      expect.objectContaining({ message: 'Fast-forwarded.', theme: 'success' }),
    );

    workspace.dirty.set(true);
    await service.gitPull();
    expect(reloadSpy).toHaveBeenCalledTimes(1);
    expect(workspace.externalChangesDetected()).toBe(true);
    expect(notifySpy).toHaveBeenLastCalledWith(expect.objectContaining({ theme: 'warning' }));
  });

  it('pushes and surfaces Open PR toast action when prUrl is returned', async () => {
    const mockApi = createMockPendulumApi({
      gitCommitAndPushOptions: vi.fn().mockResolvedValue({
        message: 'Pushed branch.',
        prUrl: 'https://github.com/org/repo/pull/new/feat',
      }),
    });
    const notifySpy = vi.fn();

    TestBed.configureTestingModule({
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: NotificationService, useValue: { showNotification: notifySpy } },
      ],
    });

    const service = TestBed.inject(GitWorkflowService);
    await service.gitPush();

    const call = notifySpy.mock.calls[0][0];
    expect(call.message).toBe('Pushed branch.');
    expect(call.actions?.[0]?.label).toBe('Open PR');
    call.actions[0].onClick();
    expect(mockApi.openExternalURL).toHaveBeenCalledWith(
      'https://github.com/org/repo/pull/new/feat',
    );
  });

  it('blocks switching branches when dirty and switches cleanly when saved', async () => {
    const switched = new GitStatus({ isRepo: true, branch: 'feat/x', branches: ['main', 'feat/x'] });
    const mockApi = createMockPendulumApi({
      gitSwitchBranch: vi.fn().mockResolvedValue(switched),
    });
    const notifySpy = vi.fn();

    TestBed.configureTestingModule({
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: NotificationService, useValue: { showNotification: notifySpy } },
      ],
    });

    const service = TestBed.inject(GitWorkflowService);
    const workspace = TestBed.inject(WorkspaceStore);
    const reloadSpy = vi.spyOn(workspace, 'reloadFromDisk').mockResolvedValue('reloaded');

    workspace.dirty.set(true);
    await service.gitSwitchBranch('feat/x');
    expect(mockApi.gitSwitchBranch).not.toHaveBeenCalled();
    expect(notifySpy).toHaveBeenLastCalledWith(expect.objectContaining({ theme: 'warning' }));

    workspace.dirty.set(false);
    await service.gitSwitchBranch('feat/x');
    expect(mockApi.gitSwitchBranch).toHaveBeenCalledWith('feat/x');
    expect(workspace.gitStatus()?.branch).toBe('feat/x');
    expect(reloadSpy).toHaveBeenCalledTimes(1);
  });

  it('falls back to force delete confirmation when branch is not fully merged', async () => {
    const mockApi = createMockPendulumApi({
      gitDeleteBranch: vi
        .fn()
        .mockRejectedValueOnce(new Error('branch is not fully merged'))
        .mockResolvedValueOnce(new GitStatus({ isRepo: true, branch: 'main', branches: ['main'] })),
    });
    const showAlertSpy = vi.fn((_opts, cb?: (confirmed: boolean) => void) => cb?.(true));

    TestBed.configureTestingModule({
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: ModalService, useValue: { showAlert: showAlertSpy } },
      ],
    });

    const service = TestBed.inject(GitWorkflowService);
    service.confirmDeleteBranch('feat/squashed');
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(showAlertSpy).toHaveBeenCalledTimes(2);
    expect(mockApi.gitDeleteBranch).toHaveBeenNthCalledWith(1, 'feat/squashed', false);
    expect(mockApi.gitDeleteBranch).toHaveBeenNthCalledWith(2, 'feat/squashed', true);
  });
});
