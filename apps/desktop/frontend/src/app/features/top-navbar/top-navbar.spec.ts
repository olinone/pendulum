import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { WorkspaceEntry } from '../../../bindings/github.com/olinone/pendulum/internal/registry/models';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { TopNavbarComponent } from './top-navbar';

describe('TopNavbarComponent', () => {
  let fixture: ComponentFixture<TopNavbarComponent>;
  let component: TopNavbarComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [TopNavbarComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(TopNavbarComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('workspaces', [
      new WorkspaceEntry({ id: 'ws-1', name: 'Core', path: '/tmp/core' }),
    ]);
    fixture.componentRef.setInput('activeWorkspacePath', '/tmp/core');
    fixture.componentRef.setInput('environments', [
      { id: 'env-1', name: 'dev', color: 'blue', variables: [] },
    ]);
    fixture.componentRef.setInput('activeEnvId', 'env-1');
    fixture.componentRef.setInput('activeEnv', {
      id: 'env-1',
      name: 'dev',
      color: 'blue',
      variables: [],
    });
    fixture.detectChanges();
  });

  it('renders brand title, workspace button, Environment label, and lock icon button', () => {
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Pendulum');
    expect(text).toContain('Core');
    expect(text).toContain('Environment');
    expect(
      fixture.nativeElement.querySelector('button[aria-label="Lock workspace"]'),
    ).toBeTruthy();
  });

  it('emits workspace menu actions, toggleLock, and editEnvironments', () => {
    let newWorkspaces = 0;
    let reloads = 0;
    let reveals = 0;
    let exports = 0;
    let settingsOpens = 0;
    let locks = 0;
    let edits = 0;
    component.newWorkspace.subscribe(() => newWorkspaces++);
    component.reloadWorkspace.subscribe(() => reloads++);
    component.revealFolder.subscribe(() => reveals++);
    component.exportBundle.subscribe(() => exports++);
    component.workspaceSettings.subscribe(() => settingsOpens++);
    component.toggleLock.subscribe(() => locks++);
    component.editEnvironments.subscribe(() => edits++);

    const wsBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Workspace menu"]',
    ) as HTMLButtonElement;
    const findMenuItem = (label: string) =>
      Array.from(document.querySelectorAll('st-action-menu-item')).find((el) =>
        el.textContent?.includes(label),
      ) as HTMLElement | undefined;

    wsBtn.click();
    fixture.detectChanges();
    findMenuItem('Reload from Disk')?.click();
    wsBtn.click();
    fixture.detectChanges();
    findMenuItem('Reveal Folder')?.click();
    wsBtn.click();
    fixture.detectChanges();
    findMenuItem('Export Bundle…')?.click();
    wsBtn.click();
    fixture.detectChanges();
    findMenuItem('Workspace Settings…')?.click();
    wsBtn.click();
    fixture.detectChanges();
    expect(findMenuItem('Switch Workspace')).toBeTruthy();
    expect(findMenuItem('Delete Workspace')).toBeUndefined();
    findMenuItem('Add Workspace…')?.click();

    (
      fixture.nativeElement.querySelector(
        'button[aria-label="Edit environments"]',
      ) as HTMLButtonElement
    ).click();
    (
      fixture.nativeElement.querySelector(
        'button[aria-label="Lock workspace"]',
      ) as HTMLButtonElement
    ).click();

    expect(newWorkspaces).toBe(1);
    expect(reloads).toBe(1);
    expect(reveals).toBe(1);
    expect(exports).toBe(1);
    expect(settingsOpens).toBe(1);
    expect(locks).toBe(1);
    expect(edits).toBe(1);
  });

  it('highlights workspace menu button when externalChanges is true', () => {
    fixture.componentRef.setInput('externalChanges', true);
    fixture.detectChanges();

    const wsBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Workspace menu"]',
    ) as HTMLButtonElement;
    expect(wsBtn.classList.contains('has-external-changes')).toBe(true);
    expect(wsBtn.getAttribute('title')).toContain('changed on disk');
  });

  it('emits git menu actions when workspace is a Git repo', () => {
    fixture.componentRef.setInput('gitStatus', {
      isRepo: true,
      branch: 'main',
      branches: ['main', 'feat/pay'],
      hasRemote: true,
      ahead: 1,
      behind: 2,
      changes: [{ status: 'M', path: 'requests/r1.json' }],
    });
    fixture.detectChanges();

    let commits = 0;
    let pushes = 0;
    let pulls = 0;
    let fetches = 0;
    let newBranches = 0;
    const switched: string[] = [];
    component.gitCommit.subscribe(() => commits++);
    component.gitPush.subscribe(() => pushes++);
    component.gitPull.subscribe(() => pulls++);
    component.gitFetch.subscribe(() => fetches++);
    component.gitNewBranch.subscribe(() => newBranches++);
    component.gitSwitchBranch.subscribe((b) => switched.push(b));

    const gitBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Git menu"]',
    ) as HTMLButtonElement;
    expect(gitBtn.textContent).toContain('main');
    expect(gitBtn.textContent).toContain('• 1');
    expect(gitBtn.textContent).toContain('↑1');
    expect(gitBtn.textContent).toContain('↓2');
    expect(gitBtn.classList.contains('has-remote-updates')).toBe(true);
    expect(gitBtn.getAttribute('title')).toContain('2 commits to pull');

    // Open Git action menu and click actions.
    gitBtn.click();
    fixture.detectChanges();

    const findMenuItem = (label: string) =>
      Array.from(document.querySelectorAll('st-action-menu-item')).find((el) =>
        el.textContent?.includes(label),
      ) as HTMLElement | undefined;

    findMenuItem('Commit & Push…')?.click();
    gitBtn.click();
    fixture.detectChanges();
    findMenuItem('Pull (↓2)')?.click();
    gitBtn.click();
    fixture.detectChanges();
    findMenuItem('Fetch')?.click();
    gitBtn.click();
    fixture.detectChanges();
    findMenuItem('New Branch…')?.click();

    expect(commits).toBe(1);
    expect(pulls).toBe(1);
    expect(fetches).toBe(1);
    expect(newBranches).toBe(1);
    expect(pushes).toBe(0);

    // Push appears when ahead > 0 with no uncommitted changes; Delete Branch & Clean Up appear when provided.
    const deleted: string[] = [];
    let pruned = 0;
    component.gitDeleteBranch.subscribe((b) => deleted.push(b));
    component.gitPruneBranches.subscribe(() => pruned++);

    fixture.componentRef.setInput('gitStatus', {
      isRepo: true,
      branch: 'main',
      branches: ['main', 'feat/pay'],
      localBranches: ['main', 'feat/pay', 'master'],
      prunableBranches: ['feat/pay'],
      hasRemote: true,
      ahead: 2,
      behind: 0,
      changes: [],
    });
    fixture.detectChanges();
    gitBtn.click();
    fixture.detectChanges();
    findMenuItem('Push (↑2)')?.click();
    expect(pushes).toBe(1);
    expect(switched).toEqual([]);

    expect(component.deletableBranches()).toEqual(['feat/pay']);
    gitBtn.click();
    fixture.detectChanges();
    expect(findMenuItem('Delete Branch')).toBeTruthy();
    findMenuItem('Clean Up Merged Branches (1)')?.click();
    expect(pruned).toBe(1);
    expect(deleted).toEqual([]);
  });
});
