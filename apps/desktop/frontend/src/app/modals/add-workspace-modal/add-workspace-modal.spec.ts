import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { StrataModalRef, provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { InspectResult } from '../../../bindings/github.com/olinone/pendulum/internal/bundle/models';
import { Manifest, WorkspaceSnapshot } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { WorkspaceCloneFormComponent } from '../../shared/ui/workspace-forms/workspace-clone-form/workspace-clone-form';
import { WorkspaceCreateFormComponent } from '../../shared/ui/workspace-forms/workspace-create-form/workspace-create-form';
import { WorkspaceImportBundleFormComponent } from '../../shared/ui/workspace-forms/workspace-import-bundle-form/workspace-import-bundle-form';
import { WorkspaceOpenFormComponent } from '../../shared/ui/workspace-forms/workspace-open-form/workspace-open-form';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { AddWorkspaceModalComponent, AddWorkspaceMode } from './add-workspace-modal';

describe('AddWorkspaceModalComponent', () => {
  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class ResizeObserver {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      };
    }
  });

  async function setup(initialMode: AddWorkspaceMode = 'new', overrides: Partial<PendulumApi> = {}) {
    const mockApi = createMockPendulumApi(overrides);
    const closeSpy = vi.fn();

    await TestBed.configureTestingModule({
      imports: [AddWorkspaceModalComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    const fixture: ComponentFixture<AddWorkspaceModalComponent> = TestBed.createComponent(
      AddWorkspaceModalComponent,
    );
    const component = fixture.componentInstance;
    fixture.componentRef.setInput('initialMode', initialMode);
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();
    return { fixture, component, mockApi, closeSpy };
  }

  it('creates a new workspace and closes with snapshot', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/cfg/team',
      manifest: new Manifest({ workspaceId: 'ws-1', name: 'Team', schemaVersion: 1 }),
    });
    const { fixture, component, mockApi, closeSpy } = await setup('new', {
      defaultWorkspacePath: vi.fn().mockResolvedValue('/cfg/team'),
      createWorkspace: vi.fn().mockResolvedValue(snap),
    });

    const form = fixture.debugElement.query(By.directive(WorkspaceCreateFormComponent))
      .componentInstance as WorkspaceCreateFormComponent;
    form.workspaceName.set('Team');
    form.password.set('pw123');
    form.confirmPassword.set('pw123');
    fixture.detectChanges();

    expect(component.submitDisabled()).toBe(false);
    component.submit();
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(mockApi.createWorkspace).toHaveBeenCalledWith('Team', '/cfg/team', 'pw123');
    expect(closeSpy).toHaveBeenCalledWith({ snapshot: snap });
  });

  it('opens an existing workspace folder and closes with workspaceSwitched', async () => {
    const { fixture, component, mockApi, closeSpy } = await setup('open', {
      pickWorkspaceFolder: vi.fn().mockResolvedValue('/repos/api'),
      openWorkspaceAt: vi.fn().mockResolvedValue({
        path: '/repos/api',
        initialized: true,
        unlocked: false,
        autoLockInSec: 0,
      }),
    });

    const form = fixture.debugElement.query(By.directive(WorkspaceOpenFormComponent))
      .componentInstance as WorkspaceOpenFormComponent;
    await form.browseOpenFolder();
    fixture.detectChanges();

    component.submit();
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(mockApi.openWorkspaceAt).toHaveBeenCalledWith('/repos/api');
    expect(closeSpy).toHaveBeenCalledWith({ workspaceSwitched: true });
  });

  it('switches to pre-filled create mode when cloning an empty repo', async () => {
    const { fixture, component, closeSpy } = await setup('clone', {
      defaultWorkspacePath: vi.fn().mockResolvedValue('/repos/empty-api'),
      cloneWorkspace: vi.fn().mockResolvedValue({
        clonedDir: '/repos/empty-api',
        workspaces: [],
        status: { path: '', initialized: false, unlocked: false, autoLockInSec: 0 },
      }),
    });

    const cloneForm = fixture.debugElement.query(By.directive(WorkspaceCloneFormComponent))
      .componentInstance as WorkspaceCloneFormComponent;
    cloneForm.onRepoUrlChange('https://github.com/org/empty-api.git');
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();

    component.submit();
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();

    expect(component.mode()).toBe('new');
    expect(component.prefilledName()).toBe('empty-api');
    expect(component.prefilledLocation()).toBe('/repos/empty-api');
    expect(component.clonedNotice()).toContain('/repos/empty-api');
    expect(closeSpy).not.toHaveBeenCalled();
  });

  it('imports a bundle via the import tab and closes with snapshot', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/cfg/team-api',
      manifest: new Manifest({ workspaceId: 'ws-imp', name: 'Team API', schemaVersion: 1 }),
    });
    const { fixture, component, mockApi, closeSpy } = await setup('import', {
      defaultWorkspacePath: vi.fn().mockResolvedValue('/cfg/team-api'),
      pickBundleFile: vi.fn().mockResolvedValue('/tmp/team.pendulum.json'),
      inspectBundleFile: vi.fn().mockResolvedValue(
        new InspectResult({
          encrypted: false,
          workspaceName: 'Team API',
          requests: 2,
          collections: 1,
          environments: 1,
          presets: 0,
        }),
      ),
      importBundleAsWorkspace: vi.fn().mockResolvedValue(snap),
    });

    const importForm = fixture.debugElement.query(By.directive(WorkspaceImportBundleFormComponent))
      .componentInstance as WorkspaceImportBundleFormComponent;
    await importForm.browseBundleFile();
    importForm.password.set('pw123');
    importForm.confirmPassword.set('pw123');
    fixture.detectChanges();

    component.submit();
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(mockApi.importBundleAsWorkspace).toHaveBeenCalledWith(
      '/tmp/team.pendulum.json',
      '',
      'Team API',
      '/cfg/team-api',
      'pw123',
    );
    expect(closeSpy).toHaveBeenCalledWith({ snapshot: snap });
  });
});
