import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ModalService, StrataModalRef, provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { WorkspaceSettingsModalComponent } from './workspace-settings-modal';

describe('WorkspaceSettingsModalComponent', () => {
  it('renames workspace, reveals folder, rotates password, and requests delete', async () => {
    const mockApi = createMockPendulumApi({
      renameWorkspace: vi.fn().mockResolvedValue({
        schemaVersion: 1,
        workspaceId: 'ws-1',
        name: 'Team API',
      }),
      listWorkspaces: vi.fn().mockResolvedValue([
        { id: 'ws-1', name: 'Team API', path: '/repos/api' },
      ]),
      changeMasterPassword: vi.fn().mockResolvedValue(undefined),
    });
    const closeSpy = vi.fn();

    await TestBed.configureTestingModule({
      imports: [WorkspaceSettingsModalComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    const fixture: ComponentFixture<WorkspaceSettingsModalComponent> = TestBed.createComponent(
      WorkspaceSettingsModalComponent,
    );
    const component = fixture.componentInstance;
    fixture.componentRef.setInput('workspaceName', 'Original API');
    fixture.componentRef.setInput('workspacePath', '/repos/api');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('/repos/api');
    expect(component.saveNameDisabled()).toBe(true);

    component.nameInput.set('Team API');
    expect(component.saveNameDisabled()).toBe(false);
    await component.saveName();
    expect(mockApi.renameWorkspace).toHaveBeenCalledWith('Team API');
    expect(component.nameSuccess()).toContain('Workspace renamed');

    await component.revealFolder();
    expect(mockApi.revealWorkspaceFolder).toHaveBeenCalledTimes(1);

    component.currentPassword.set('old');
    component.newPassword.set('new1');
    component.confirmPassword.set('new2');
    await component.changeMasterPassword();
    expect(component.pwError()).toContain('do not match');
    expect(mockApi.changeMasterPassword).not.toHaveBeenCalled();

    component.confirmPassword.set('new1');
    await component.changeMasterPassword();
    expect(mockApi.changeMasterPassword).toHaveBeenCalledWith('old', 'new1');
    expect(component.pwSuccess()).toContain('Master password updated');

    component.requestDelete();
    expect(closeSpy).toHaveBeenCalledWith({ renamed: 'Team API', deleteRequested: true });
  });

  it('saves preset description encryption immediately on enable and confirms on disable', async () => {
    const mockApi = createMockPendulumApi({
      updateWorkspaceSettings: vi.fn().mockImplementation(async (s) => ({
        schemaVersion: 1,
        workspaceId: 'ws-1',
        name: 'API',
        settings: s,
      })),
    });
    let alertCallback: ((confirmed: boolean) => void) | undefined;
    const showAlertSpy = vi.fn((_cfg, cb: (confirmed: boolean) => void) => {
      alertCallback = cb;
    });

    await TestBed.configureTestingModule({
      imports: [WorkspaceSettingsModalComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: vi.fn() } },
        { provide: ModalService, useValue: { showAlert: showAlertSpy } },
      ],
    }).compileComponents();

    const workspace = TestBed.inject(WorkspaceStore);
    workspace.locked.set(false);
    const fixture = TestBed.createComponent(WorkspaceSettingsModalComponent);
    const component = fixture.componentInstance;
    fixture.detectChanges();

    component.onToggleEncryptDescriptions(true);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(showAlertSpy).not.toHaveBeenCalled();
    expect(mockApi.updateWorkspaceSettings).toHaveBeenCalledWith(
      expect.objectContaining({ encryptPresetDescriptions: true }),
    );
    expect(workspace.encryptPresetDescriptions()).toBe(true);

    component.onToggleEncryptDescriptions(false);
    expect(showAlertSpy).toHaveBeenCalledTimes(1);
    alertCallback?.(false);
    expect(component.encryptPresetDescriptions()).toBe(true);
    expect(mockApi.updateWorkspaceSettings).toHaveBeenCalledTimes(1);

    component.onToggleEncryptDescriptions(false);
    alertCallback?.(true);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(mockApi.updateWorkspaceSettings).toHaveBeenLastCalledWith(
      expect.objectContaining({ encryptPresetDescriptions: false }),
    );
    expect(workspace.encryptPresetDescriptions()).toBe(false);
  });
});
