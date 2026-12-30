import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import {
  DarkmodeService,
  ModalService,
  StrataModalRef,
  provideIcons,
  provideStrata,
} from 'ngx-strata';
import { vi } from 'vitest';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { SettingsModalComponent } from './settings-modal';

describe('SettingsModalComponent', () => {
  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class ResizeObserver {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      };
    }
  });

  it('loads settings and app info, updates theme, and switches tabs', async () => {
    const mockApi = createMockPendulumApi({
      getSettings: vi.fn().mockResolvedValue({
        theme: 'LIGHT',
        autoLockMinutes: 30,
        historyRetentionCap: 150,
        curlMaskSecrets: false,
        redactResponseAndSent: true,
        gitAutoBranchOnMain: true,
        gitAutoOpenPR: true,
      }),
      appInfo: vi.fn().mockResolvedValue({
        version: 'v1.0.0',
        goVersion: 'go1.26.5',
        os: 'darwin',
        arch: 'arm64',
        configDir: '/tmp/cfg',
      }),
      saveSettings: vi.fn().mockImplementation(async (s) => s),
      checkForUpdates: vi.fn().mockResolvedValue({
        currentVersion: 'v1.0.0',
        latestVersion: 'v1.0.0',
        updateAvailable: false,
        message: "You're up to date (v1.0.0).",
      }),
      cliStatus: vi.fn().mockResolvedValue({
        installed: false,
        canInstall: true,
        installPath: '/usr/local/bin/pendulum',
        message: 'Not installed on PATH.',
      }),
      installCLI: vi.fn().mockResolvedValue({
        installed: true,
        canInstall: true,
        installPath: '/usr/local/bin/pendulum',
        message: 'Installed at /usr/local/bin/pendulum',
      }),
      uninstallCLI: vi.fn().mockResolvedValue({
        installed: false,
        canInstall: true,
        installPath: '/usr/local/bin/pendulum',
        message: 'Not installed on PATH.',
      }),
    });
    const closeSpy = vi.fn();

    await TestBed.configureTestingModule({
      imports: [SettingsModalComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    const fixture: ComponentFixture<SettingsModalComponent> =
      TestBed.createComponent(SettingsModalComponent);
    const component = fixture.componentInstance;
    const darkmode = TestBed.inject(DarkmodeService);
    const themeSpy = vi.spyOn(darkmode, 'setDarkmodeSetting');

    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));
    fixture.detectChanges();

    expect(component.theme()).toBe('LIGHT');
    expect(component.historyCap()).toBe(150);
    expect(component.curlMaskSecrets()).toBe(false);
    expect(component.gitAutoOpenPR()).toBe(true);
    expect(fixture.nativeElement.textContent).toContain('Install CLI');

    await component.installCLI();
    fixture.detectChanges();
    expect(mockApi.installCLI).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.textContent).toContain('Uninstall CLI');

    await component.uninstallCLI();
    fixture.detectChanges();
    expect(mockApi.uninstallCLI).toHaveBeenCalledTimes(1);
    expect(fixture.nativeElement.textContent).toContain('Install CLI');

    component.onThemeChange('DARK');
    expect(themeSpy).toHaveBeenCalledWith('DARK');

    component.activeTab.set('security');
    fixture.detectChanges();
    const secText = fixture.nativeElement.textContent as string;
    expect(secText).toContain('Idle Auto-Lock Timeout');
    expect(secText).toContain('Auto-branch when committing on main / master');
    expect(secText).toContain('Open PR page in browser after pushing a new branch');
    expect(secText).not.toContain('Change Master Password');
    expect(secText).not.toContain('Open Local Workspace Folder');

    component.activeTab.set('about');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('v1.0.0');

    await component.checkForUpdates();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain("You're up to date (v1.0.0).");

    component.activeTab.set('general');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Reset App…');

    const modalService = TestBed.inject(ModalService);
    const alertSpy = vi
      .spyOn(modalService, 'showAlert')
      .mockImplementation((_opts, cb) => cb?.(true));
    component.confirmResetApp();
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(alertSpy).toHaveBeenCalledTimes(1);
    expect(mockApi.resetApp).toHaveBeenCalledTimes(1);
    expect(closeSpy).toHaveBeenCalledWith({ appReset: true });
  });
});
