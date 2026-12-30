import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ModalService, StrataModalRef, provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { SettingsStore } from '../../core/state/settings-store';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { GitCommitModalComponent } from './git-commit-modal';

describe('GitCommitModalComponent', () => {
  let fixture: ComponentFixture<GitCommitModalComponent>;
  let component: GitCommitModalComponent;

  it('auto-selects first file, supports selective commits, loads diffs, and returns prUrl', async () => {
    const status = {
      isRepo: true,
      repoRoot: '/repos/api',
      branch: 'main',
      branches: ['main'],
      hasRemote: true,
      ahead: 0,
      behind: 0,
      changes: [
        { status: '??', path: 'requests/new.json' },
        { status: 'M', path: 'requests/mod.json' },
        { status: 'D', path: 'requests/del.json' },
        { status: 'R', path: 'requests/ren.json' },
        { status: 'UU', path: 'requests/conf.json' },
      ],
    };
    const mockApi = createMockPendulumApi({
      gitStatus: vi.fn().mockResolvedValue(status),
      gitFileDiff: vi.fn().mockImplementation(async (p: string) => {
        if (p === 'requests/new.json') {
          return '--- /dev/null\n+++ b/requests/new.json\n@@ -0,0 +1,1 @@\n+{"name":"New"}';
        }
        return '--- a/requests/mod.json\n+++ b/requests/mod.json\n@@ -1 +1 @@\n-old\n+new';
      }),
      gitCommitAndPushOptions: vi.fn().mockResolvedValue({
        message: 'Committed and pushed.',
        branch: 'pendulum/update-requests',
        prUrl: 'https://github.com/org/repo/pull/new/pendulum/update-requests',
      }),
      gitDiscardFile: vi.fn().mockResolvedValue(undefined),
    });
    const closeSpy = vi.fn();

    await TestBed.configureTestingModule({
      imports: [GitCommitModalComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    const settings = TestBed.inject(SettingsStore);
    settings.gitAutoBranchOnMain.set(true);
    settings.gitAutoOpenPR.set(true);

    fixture = TestBed.createComponent(GitCommitModalComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();

    expect(mockApi.gitFileDiff).toHaveBeenCalledWith('requests/new.json');
    expect(component.createNewBranch()).toBe(true);
    expect(component.openPRAfterPush()).toBe(true);
    expect(component.selectedCount()).toBe(5);
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('New');
    expect(text).toContain('Modified');
    expect(text).toContain('Deleted');
    expect(text).toContain('Renamed');
    expect(text).toContain('Conflict');
    expect(text).not.toContain('??');
    expect(text).toContain('+{"name":"New"}');

    component.toggleAllFiles();
    expect(component.selectedCount()).toBe(0);
    component.onCommitMessageChange('Update requests');
    expect(component.newBranchName()).toBe('pendulum/update-requests');
    expect(component.primaryDisabled()).toBe(true);

    component.toggleFileSelection('requests/new.json', true);
    component.toggleFileSelection('requests/mod.json', true);
    expect(component.selectedCount()).toBe(2);
    expect(component.primaryDisabled()).toBe(false);

    await component.selectFile('requests/mod.json');
    fixture.detectChanges();
    expect(mockApi.gitFileDiff).toHaveBeenCalledWith('requests/mod.json');
    expect(fixture.nativeElement.textContent).toContain('-old');
    expect(fixture.nativeElement.textContent).toContain('+new');

    expect(component.diffLineClass('+++ b/x')).toBe('diff-meta');
    expect(component.diffLineClass('@@ -1 +1 @@')).toBe('diff-hunk');
    expect(component.diffLineClass('+added')).toBe('diff-add');
    expect(component.diffLineClass('-removed')).toBe('diff-del');

    await component.commitAndPush();
    expect(mockApi.gitCommitAndPushOptions).toHaveBeenCalledWith(
      'Update requests',
      ['requests/new.json', 'requests/mod.json'],
      'pendulum/update-requests',
    );
    expect(closeSpy).toHaveBeenCalledWith({
      committed: true,
      message: 'Committed and pushed.',
      branch: 'pendulum/update-requests',
      prUrl: 'https://github.com/org/repo/pull/new/pendulum/update-requests',
      autoOpenPR: true,
    });
  });

  it('confirms and discards the selected file', async () => {
    const status = {
      isRepo: true,
      repoRoot: '/repos/api',
      branch: 'feat/x',
      branches: ['main', 'feat/x'],
      hasRemote: true,
      ahead: 0,
      behind: 0,
      changes: [{ status: 'M', path: 'requests/a.json' }],
    };
    const mockApi = createMockPendulumApi({
      gitStatus: vi.fn().mockResolvedValue(status),
      gitFileDiff: vi.fn().mockResolvedValue('-old\n+new'),
      gitDiscardFile: vi.fn().mockResolvedValue(undefined),
    });
    const showAlertSpy = vi.fn((_cfg, cb: (confirmed: boolean) => void) => cb(true));

    await TestBed.configureTestingModule({
      imports: [GitCommitModalComponent],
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

    fixture = TestBed.createComponent(GitCommitModalComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();

    expect(component.createNewBranch()).toBe(false);
    component.confirmDiscardSelected();
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(showAlertSpy).toHaveBeenCalledTimes(1);
    expect(mockApi.gitDiscardFile).toHaveBeenCalledWith('requests/a.json');
  });
});
