import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { Manifest, WorkspaceSnapshot } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { WorkspaceCloneFormComponent } from '../../shared/ui/workspace-forms/workspace-clone-form/workspace-clone-form';
import { WorkspaceCreateFormComponent } from '../../shared/ui/workspace-forms/workspace-create-form/workspace-create-form';
import { WorkspaceImportBundleFormComponent } from '../../shared/ui/workspace-forms/workspace-import-bundle-form/workspace-import-bundle-form';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { OnboardingComponent } from './onboarding';

describe('OnboardingComponent', () => {
  let fixture: ComponentFixture<OnboardingComponent>;
  let component: OnboardingComponent;

  async function setup(overrides: Partial<PendulumApi> = {}) {
    const mockApi = createMockPendulumApi(overrides);
    await TestBed.configureTestingModule({
      imports: [OnboardingComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(OnboardingComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();
    return mockApi;
  }

  it('renders the four entry-path cards on initial load', async () => {
    await setup();
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Welcome to Pendulum');
    expect(text).toContain('Create a Workspace');
    expect(text).toContain('Clone from Git');
    expect(text).toContain('Open Existing Folder');
    expect(text).toContain('Import Bundle');
  });

  it('delegates create flow to WorkspaceCreateFormComponent and emits unlocked', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/repos/demo',
      manifest: new Manifest({ workspaceId: 'ws-1', name: 'Demo', schemaVersion: 1 }),
    });
    const mockApi = await setup({
      defaultWorkspacePath: vi.fn().mockResolvedValue('/repos/demo'),
      createWorkspace: vi.fn().mockResolvedValue(snap),
    });

    const emitted: WorkspaceSnapshot[] = [];
    component.unlocked.subscribe((s) => emitted.push(s));

    component.enterCreate();
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));

    const form = fixture.debugElement.query(By.directive(WorkspaceCreateFormComponent))
      .componentInstance as WorkspaceCreateFormComponent;
    form.workspaceName.set('Demo');
    form.password.set('pw123');
    form.confirmPassword.set('pw123');
    await form.submit();

    expect(mockApi.createWorkspace).toHaveBeenCalledWith('Demo', '/repos/demo', 'pw123');
    expect(emitted).toEqual([snap]);
  });

  it('shows dedicated skippable CLI install step when canInstall and not installed', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/repos/demo',
      manifest: new Manifest({ workspaceId: 'ws-1', name: 'Demo', schemaVersion: 1 }),
    });
    const mockApi = await setup({
      cliStatus: vi.fn().mockResolvedValue({
        installed: false,
        canInstall: true,
        managedByOs: false,
        binaryPath: '/app/pendulum',
        targetPath: '/usr/local/bin/pendulum',
        message: 'Not installed',
      }),
      installCLI: vi.fn().mockResolvedValue({
        installed: true,
        canInstall: true,
        managedByOs: false,
        binaryPath: '/app/pendulum',
        targetPath: '/usr/local/bin/pendulum',
        message: 'Installed to /usr/local/bin/pendulum',
      }),
    });

    const emitted: WorkspaceSnapshot[] = [];
    component.unlocked.subscribe((s) => emitted.push(s));

    component.onWorkspaceCreated(snap);
    fixture.detectChanges();

    expect(component.step()).toBe('cli');
    expect(emitted).toHaveLength(0);
    expect(fixture.nativeElement.textContent).toContain('Install Pendulum CLI');
    expect(fixture.nativeElement.textContent).toContain('Skip for now');

    await component.installCLI();
    fixture.detectChanges();
    expect(mockApi.installCLI).toHaveBeenCalledTimes(1);
    expect(component.cliInstalled()).toBe(true);
    expect(fixture.nativeElement.textContent).toContain('Continue to Pendulum');

    component.completeOnboarding();
    expect(emitted).toEqual([snap]);
  });

  it('hands off empty-repo clone to pre-filled create step', async () => {
    await setup();
    component.enterClone();
    fixture.detectChanges();

    const cloneForm = fixture.debugElement.query(By.directive(WorkspaceCloneFormComponent))
      .componentInstance as WorkspaceCloneFormComponent;
    cloneForm.emptyRepoCloned.emit({ dir: '/repos/empty', repoName: 'empty' });
    fixture.detectChanges();

    expect(component.step()).toBe('create');
    expect(component.prefilledLocation()).toBe('/repos/empty');
    expect(component.prefilledName()).toBe('empty');
    expect(component.clonedNotice()).toContain('/repos/empty');
  });

  it('renders WorkspaceImportBundleFormComponent and emits unlocked on import', async () => {
    const importedSnap = new WorkspaceSnapshot({
      path: '/repos/imported',
      manifest: new Manifest({ workspaceId: 'ws-imp', name: 'Team API', schemaVersion: 1 }),
    });
    await setup();

    const emitted: WorkspaceSnapshot[] = [];
    component.unlocked.subscribe((s) => emitted.push(s));

    component.enterImport();
    fixture.detectChanges();

    const importForm = fixture.debugElement.query(By.directive(WorkspaceImportBundleFormComponent))
      .componentInstance as WorkspaceImportBundleFormComponent;
    importForm.imported.emit(importedSnap);
    expect(emitted).toEqual([importedSnap]);
  });

  it('emits workspaceOpened when opening an existing folder', async () => {
    await setup({
      openExistingWorkspace: vi.fn().mockResolvedValue({
        path: '/repos/existing',
        initialized: true,
        unlocked: false,
        autoLockInSec: 0,
      }),
    });

    let opened = 0;
    component.workspaceOpened.subscribe(() => opened++);

    await component.openExistingFolder();
    expect(opened).toBe(1);
  });
});
