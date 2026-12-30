import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { WorkspaceEntry } from '../../../../../bindings/github.com/olinone/pendulum/internal/registry/models';
import { PendulumApi } from '../../../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../../../core/api/pendulum-api.mock';
import { EmptyRepoClonedEvent, WorkspaceCloneFormComponent } from './workspace-clone-form';

describe('WorkspaceCloneFormComponent', () => {
  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class ResizeObserver {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      };
    }
  });

  async function setup(overrides: Partial<PendulumApi> = {}) {
    const mockApi = createMockPendulumApi(overrides);
    await TestBed.configureTestingModule({
      imports: [WorkspaceCloneFormComponent],
      providers: [provideStrata(), { provide: PendulumApi, useValue: mockApi }],
    }).compileComponents();

    const fixture: ComponentFixture<WorkspaceCloneFormComponent> =
      TestBed.createComponent(WorkspaceCloneFormComponent);
    const component = fixture.componentInstance;
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    return { fixture, component, mockApi };
  }

  it('clones a single-workspace repo and emits opened', async () => {
    const { component, mockApi } = await setup({
      defaultWorkspacePath: vi.fn().mockResolvedValue('/cfg/my-api'),
      cloneWorkspace: vi.fn().mockResolvedValue({
        clonedDir: '/cfg/my-api',
        workspacePath: '/cfg/my-api',
        status: { path: '/cfg/my-api', initialized: true, unlocked: false, autoLockInSec: 0 },
      }),
    });

    let opened = 0;
    component.opened.subscribe(() => opened++);

    component.onRepoUrlChange('https://github.com/org/my-api.git');
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(mockApi.defaultWorkspacePath).toHaveBeenCalledWith('my-api');
    expect(component.cloneLocation()).toBe('/cfg/my-api');

    await component.submit();
    expect(mockApi.cloneWorkspace).toHaveBeenCalledWith(
      'https://github.com/org/my-api.git',
      '/cfg/my-api',
    );
    expect(opened).toBe(1);
  });

  it('handles multi-workspace selection and empty-repo handoff', async () => {
    const { component, mockApi } = await setup({
      defaultWorkspacePath: vi.fn().mockResolvedValue('/cfg/mono'),
      cloneWorkspace: vi
        .fn()
        .mockResolvedValueOnce({
          clonedDir: '/cfg/mono',
          workspaces: [
            new WorkspaceEntry({ id: 'a', name: 'API A', path: '/cfg/mono/a' }),
            new WorkspaceEntry({ id: 'b', name: 'API B', path: '/cfg/mono/b' }),
          ],
          status: { path: '', initialized: false, unlocked: false, autoLockInSec: 0 },
        })
        .mockResolvedValueOnce({
          clonedDir: '/cfg/empty-api',
          workspaces: [],
          status: { path: '', initialized: false, unlocked: false, autoLockInSec: 0 },
        }),
      openWorkspaceAt: vi.fn().mockResolvedValue({
        path: '/cfg/mono/b',
        initialized: true,
        unlocked: false,
        autoLockInSec: 0,
      }),
    });

    let opened = 0;
    const emptyEvents: EmptyRepoClonedEvent[] = [];
    component.opened.subscribe(() => opened++);
    component.emptyRepoCloned.subscribe((ev) => emptyEvents.push(ev));

    component.onRepoUrlChange('https://github.com/org/mono.git');
    await component.submit();
    expect(component.clonedWorkspaces()).toHaveLength(2);
    component.onSelectClonedWorkspace('/cfg/mono/b');
    await component.submit();
    expect(mockApi.openWorkspaceAt).toHaveBeenCalledWith('/cfg/mono/b');
    expect(opened).toBe(1);

    component.onRepoUrlChange('https://github.com/org/empty-api.git');
    await component.submit();
    expect(emptyEvents).toEqual([{ dir: '/cfg/empty-api', repoName: 'empty-api' }]);
  });
});
