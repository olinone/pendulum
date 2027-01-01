import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ModalService, provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { UpdateCheckResult } from '../../../bindings/github.com/olinone/pendulum/apps/desktop/models';
import {
  Manifest,
  WorkspaceCounts,
  WorkspaceSnapshot,
} from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { UpdateStore } from '../../core/state/update-store';
import { AddWorkspaceModalComponent } from '../../modals/add-workspace-modal/add-workspace-modal';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { LockScreenComponent } from './lock-screen';

describe('LockScreenComponent', () => {
  let fixture: ComponentFixture<LockScreenComponent>;
  let component: LockScreenComponent;

  it('unlocks an initialized workspace via PendulumApi and emits unlocked', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/tmp/ws',
      manifest: new Manifest({ workspaceId: 'ws-1', name: 'Demo', schemaVersion: 1 }),
    });
    const mockApi = createMockPendulumApi({
      unlock: vi.fn().mockResolvedValue(snap),
    });

    await TestBed.configureTestingModule({
      imports: [LockScreenComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(LockScreenComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('initialized', true);
    fixture.componentRef.setInput('workspacePath', '/tmp/ws');
    fixture.detectChanges();

    const emitted: WorkspaceSnapshot[] = [];
    component.unlocked.subscribe((s) => emitted.push(s));

    component.password.set('secret');
    await component.submit();

    expect(mockApi.unlock).toHaveBeenCalledWith('secret');
    expect(emitted).toHaveLength(1);
    expect(emitted[0].path).toBe('/tmp/ws');
  });

  it('shows an error message when unlock fails', async () => {
    const mockApi = createMockPendulumApi({
      unlock: vi.fn().mockRejectedValue(new Error('wrong password')),
    });

    await TestBed.configureTestingModule({
      imports: [LockScreenComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(LockScreenComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('initialized', true);
    fixture.detectChanges();

    component.password.set('bad');
    await component.submit();
    fixture.detectChanges();

    expect(component.error()).toBe('wrong password');
    expect(fixture.nativeElement.textContent).toContain('wrong password');
  });

  it('emits workspaceOpened when opening an existing folder', async () => {
    const mockApi = createMockPendulumApi({
      openExistingWorkspace: vi.fn().mockResolvedValue({
        path: '/repos/existing',
        initialized: true,
        unlocked: false,
        autoLockInSec: 0,
      }),
    });

    await TestBed.configureTestingModule({
      imports: [LockScreenComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(LockScreenComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('initialized', true);
    fixture.componentRef.setInput('workspacePath', '/tmp/other');
    fixture.detectChanges();

    let opened = 0;
    component.workspaceOpened.subscribe(() => opened++);

    await component.openExistingFolder();
    expect(opened).toBe(1);
  });

  it('opens AddWorkspaceModalComponent for new, clone, and import modes', async () => {
    const snap = new WorkspaceSnapshot({
      path: '/repos/new-ws',
      manifest: new Manifest({ workspaceId: 'ws-new', name: 'New WS', schemaVersion: 1 }),
    });
    const mockApi = createMockPendulumApi();

    await TestBed.configureTestingModule({
      imports: [LockScreenComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
      ],
    }).compileComponents();

    const modalService = TestBed.inject(ModalService);
    const showModalSpy = vi.spyOn(modalService, 'showModal').mockImplementation((cfg) => {
      cfg.onModalClosed?.({ snapshot: snap });
      return undefined as never;
    });

    fixture = TestBed.createComponent(LockScreenComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('initialized', true);
    fixture.componentRef.setInput('workspacePath', '/tmp/ws');
    fixture.detectChanges();

    const emitted: WorkspaceSnapshot[] = [];
    component.unlocked.subscribe((s) => emitted.push(s));

    component.openAddWorkspaceModal('new');
    component.openAddWorkspaceModal('clone');
    component.openAddWorkspaceModal('import');

    expect(showModalSpy).toHaveBeenCalledTimes(3);
    expect(showModalSpy).toHaveBeenNthCalledWith(
      1,
      expect.objectContaining({ component: AddWorkspaceModalComponent, inputs: { initialMode: 'new' } }),
    );
    expect(showModalSpy).toHaveBeenNthCalledWith(
      2,
      expect.objectContaining({ component: AddWorkspaceModalComponent, inputs: { initialMode: 'clone' } }),
    );
    expect(showModalSpy).toHaveBeenNthCalledWith(
      3,
      expect.objectContaining({ component: AddWorkspaceModalComponent, inputs: { initialMode: 'import' } }),
    );
    expect(emitted).toHaveLength(3);
  });

  it('separates workspace options outside the card, removes AES tag, and keeps icon-only delete next to Unlock', async () => {
    const mockApi = createMockPendulumApi();

    await TestBed.configureTestingModule({
      imports: [LockScreenComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(LockScreenComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('initialized', true);
    fixture.componentRef.setInput('workspacePath', '/tmp/ws');
    fixture.componentRef.setInput(
      'workspaceCounts',
      new WorkspaceCounts({ requests: 2, collections: 1, environments: 3, presets: 1 }),
    );
    fixture.componentRef.setInput('isGitRepo', true);
    fixture.componentRef.setInput('gitBranch', 'main');
    fixture.detectChanges();

    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('header')?.textContent).not.toContain('AES-256-GCM');
    let settingsClicks = 0;
    component.openSettings.subscribe(() => settingsClicks++);
    const settingsBtn = el.querySelector('header button[aria-label="Settings"]') as HTMLButtonElement | null;
    expect(settingsBtn).not.toBeNull();
    settingsBtn?.click();
    expect(settingsClicks).toBe(1);

    const card = el.querySelector('st-card')!;
    const deleteBtn = card.querySelector('button[aria-label="Delete workspace"]');
    expect(deleteBtn).not.toBeNull();
    const rowButtons = Array.from(card.querySelectorAll('.unlock-action-row button'));
    expect(rowButtons[0]).toBe(deleteBtn);
    expect(rowButtons[1]?.textContent).toContain('Unlock Workspace');
    expect(card.textContent).toContain('2 requests · 1 collection · 3 environments · 1 preset');
    expect(card.querySelector('.workspace-git-badge')?.textContent).toContain('main');
    expect(card.textContent).not.toContain('New Workspace');
    expect(card.textContent).not.toContain('Open Folder…');
    expect(card.textContent).not.toContain('Clone Git…');
    expect(card.textContent).not.toContain('Import Bundle…');

    const side = el.querySelector('.lock-side-actions')!;
    expect(side.textContent).toContain('New Workspace');
    expect(side.textContent).toContain('Open Folder…');
    expect(side.textContent).toContain('Clone Git…');
    expect(side.textContent).toContain('Import Bundle…');

    fixture.componentRef.setInput('isGitRepo', false);
    fixture.detectChanges();
    expect(card.querySelector('.workspace-git-badge')).toBeNull();
  });

  it('shows current version in header and a dismissible update banner when an update is available', async () => {
    await TestBed.configureTestingModule({
      imports: [LockScreenComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    const updates = TestBed.inject(UpdateStore);
    fixture = TestBed.createComponent(LockScreenComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();

    const el: HTMLElement = fixture.nativeElement;
    let aboutClicks = 0;
    let updateClicks = 0;
    component.openAbout.subscribe(() => aboutClicks++);
    component.openUpdate.subscribe(() => updateClicks++);

    const versionBtn = el.querySelector('.lock-version-btn') as HTMLButtonElement | null;
    expect(versionBtn?.textContent).toContain(updates.currentVersion);
    versionBtn?.click();
    expect(aboutClicks).toBe(1);

    expect(el.querySelector('.lock-update-banner')).toBeNull();

    updates.result.set(
      new UpdateCheckResult({
        currentVersion: 'v0.9.3',
        latestVersion: 'v0.9.4',
        updateAvailable: true,
        message: 'Update available: v0.9.4',
      }),
    );
    fixture.detectChanges();

    const banner = el.querySelector('.lock-update-banner');
    expect(banner?.textContent).toContain('Pendulum v0.9.4 is available');

    const bannerButtons = Array.from(banner!.querySelectorAll('button')) as HTMLButtonElement[];
    bannerButtons.find((b) => b.textContent?.includes('Update…'))!.click();
    expect(updateClicks).toBe(1);

    const dismissBtn = banner!.querySelector(
      'button[aria-label="Dismiss update notice"]',
    ) as HTMLButtonElement;
    dismissBtn.click();
    fixture.detectChanges();
    expect(el.querySelector('.lock-update-banner')).toBeNull();
  });
});
