import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { Manifest, WorkspaceSnapshot } from '../../../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../../../core/api/pendulum-api.mock';
import { APP_ICONS } from '../../../utils/icon.config';
import { WorkspaceCreateFormComponent } from './workspace-create-form';

describe('WorkspaceCreateFormComponent', () => {
  let fixture: ComponentFixture<WorkspaceCreateFormComponent>;
  let component: WorkspaceCreateFormComponent;

  async function setup(overrides: Partial<PendulumApi> = {}) {
    const mockApi = createMockPendulumApi(overrides);
    await TestBed.configureTestingModule({
      imports: [WorkspaceCreateFormComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(WorkspaceCreateFormComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();
    return mockApi;
  }

  it('loads default path, rejects mismatched passwords, and emits created snapshot', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/repos/demo',
      manifest: new Manifest({ workspaceId: 'ws-1', name: 'Demo', schemaVersion: 1 }),
    });
    const mockApi = await setup({
      defaultWorkspacePath: vi.fn().mockResolvedValue('/cfg/default-ws'),
      pickWorkspaceFolder: vi.fn().mockResolvedValue('/repos/demo'),
      createWorkspace: vi.fn().mockResolvedValue(snap),
    });

    const emitted: WorkspaceSnapshot[] = [];
    component.created.subscribe((s) => emitted.push(s));

    expect(component.workspaceLocation()).toBe('/cfg/default-ws');
    await component.browseFolder();
    expect(component.workspaceLocation()).toBe('/repos/demo');

    component.workspaceName.set('Demo');
    component.password.set('pw123');
    component.confirmPassword.set('wrong');
    expect(component.submitDisabled()).toBe(true);
    await component.submit();
    expect(mockApi.createWorkspace).not.toHaveBeenCalled();
    expect(component.error()).toContain('match');

    component.confirmPassword.set('pw123');
    expect(component.submitDisabled()).toBe(false);
    await component.submit();

    expect(mockApi.createWorkspace).toHaveBeenCalledWith('Demo', '/repos/demo', 'pw123');
    expect(mockApi.seedStarterWorkspace).not.toHaveBeenCalled();
    expect(emitted).toEqual([snap]);
  });

  it('seeds starter workspace only when includeStarter is toggled on', async () => {
    const baseSnap = new WorkspaceSnapshot({
      path: '/repos/demo',
      manifest: new Manifest({ workspaceId: 'ws-1', name: 'Demo', schemaVersion: 1 }),
    });
    const seededSnap = new WorkspaceSnapshot({
      path: '/repos/demo',
      manifest: new Manifest({ workspaceId: 'ws-1', name: 'Demo', schemaVersion: 1 }),
    });
    const mockApi = await setup({
      defaultWorkspacePath: vi.fn().mockResolvedValue('/repos/demo'),
      createWorkspace: vi.fn().mockResolvedValue(baseSnap),
      seedStarterWorkspace: vi.fn().mockResolvedValue(seededSnap),
    });

    const emitted: WorkspaceSnapshot[] = [];
    component.created.subscribe((s) => emitted.push(s));

    expect(component.includeStarter()).toBe(false);
    component.workspaceName.set('Demo');
    component.password.set('pw123');
    component.confirmPassword.set('pw123');
    component.includeStarter.set(true);
    await component.submit();

    expect(mockApi.seedStarterWorkspace).toHaveBeenCalledTimes(1);
    expect(emitted).toEqual([seededSnap]);
  });
});
