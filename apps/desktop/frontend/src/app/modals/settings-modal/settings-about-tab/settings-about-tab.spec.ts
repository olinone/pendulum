import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import {
  AppInfo,
  UpdateCheckResult,
} from '../../../../bindings/github.com/olinone/pendulum/apps/desktop/models';
import { APP_ICONS } from '../../../shared/utils/icon.config';
import { SettingsAboutTabComponent } from './settings-about-tab';

describe('SettingsAboutTabComponent', () => {
  let fixture: ComponentFixture<SettingsAboutTabComponent>;
  let component: SettingsAboutTabComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [SettingsAboutTabComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsAboutTabComponent);
    component = fixture.componentInstance;
  });

  it('renders appInfo and updateResult and emits checkForUpdates on click', () => {
    fixture.componentRef.setInput(
      'appInfo',
      new AppInfo({
        version: 'v0.9.0',
        goVersion: 'go1.26.5',
        os: 'darwin',
        arch: 'arm64',
        configDir: '/tmp/pendulum',
      }),
    );
    fixture.componentRef.setInput(
      'updateResult',
      new UpdateCheckResult({ currentVersion: 'v0.9.0', message: "You're up to date." }),
    );
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('v0.9.0');
    expect(text).toContain('go1.26.5');
    expect(text).toContain('darwin/arm64');
    expect(text).toContain('/tmp/pendulum');
    expect(text).toContain("You're up to date.");

    let checks = 0;
    let copies = 0;
    let reveals = 0;
    let reports = 0;
    let dismissals = 0;
    component.checkForUpdates.subscribe(() => checks++);
    component.copyDiagnostics.subscribe(() => copies++);
    component.revealLogs.subscribe(() => reveals++);
    component.reportIssue.subscribe(() => reports++);
    component.dismissCrash.subscribe(() => dismissals++);

    fixture.componentRef.setInput('diagnostics', {
      logsDir: '/tmp/pendulum/logs',
      logSizeBytes: 512,
      hasPreviousCrash: true,
      previousCrashPreview: 'panic: test crash',
    });
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Previous crash captured');
    expect(fixture.nativeElement.textContent).toContain('panic: test crash');

    const buttons = Array.from(fixture.nativeElement.querySelectorAll('button')) as HTMLButtonElement[];
    buttons.find((b) => b.textContent?.includes('Check for Updates'))!.click();
    buttons.find((b) => b.textContent?.includes('Dismiss'))!.click();
    buttons.find((b) => b.textContent?.includes('Copy Diagnostics'))!.click();
    buttons.find((b) => b.textContent?.includes('Open Logs Folder'))!.click();
    buttons.find((b) => b.textContent?.includes('Report Issue'))!.click();

    expect(checks).toBe(1);
    expect(dismissals).toBe(1);
    expect(copies).toBe(1);
    expect(reveals).toBe(1);
    expect(reports).toBe(1);
  });

  it('shows Install & Restart when self-update is available, progress while updating, and Download fallback otherwise', () => {
    fixture.componentRef.setInput(
      'updateResult',
      new UpdateCheckResult({
        currentVersion: 'v0.9.1',
        latestVersion: 'v0.9.2',
        updateAvailable: true,
        canSelfUpdate: true,
        releaseUrl: 'https://github.com/olinone/pendulum/releases/tag/v0.9.2',
        downloadUrl: 'https://github.com/olinone/pendulum/releases/download/v0.9.2/Pendulum.dmg',
        message: 'Update available: v0.9.2 (you have v0.9.1).',
      }),
    );
    fixture.detectChanges();

    let installs = 0;
    let downloads = 0;
    let notes = 0;
    component.installUpdate.subscribe(() => installs++);
    component.downloadUpdate.subscribe(() => downloads++);
    component.openReleaseNotes.subscribe(() => notes++);

    const getButtons = () =>
      Array.from(fixture.nativeElement.querySelectorAll('button')) as HTMLButtonElement[];
    getButtons().find((b) => b.textContent?.includes('Install & Restart (v0.9.2)'))!.click();
    getButtons().find((b) => b.textContent?.includes('Release Notes'))!.click();
    expect(installs).toBe(1);
    expect(notes).toBe(1);

    // Updating state shows progress bar
    fixture.componentRef.setInput('updating', true);
    fixture.componentRef.setInput('updateProgress', {
      stage: 'downloading',
      bytesDownloaded: 50,
      totalBytes: 100,
      percent: 50,
      message: 'Downloading… 50%',
    });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="progressbar"]')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('Downloading… 50%');

    // Fallback when self-update is unavailable
    fixture.componentRef.setInput('updating', false);
    fixture.componentRef.setInput(
      'updateResult',
      new UpdateCheckResult({
        currentVersion: 'v0.9.1',
        latestVersion: 'v0.9.2',
        updateAvailable: true,
        canSelfUpdate: false,
        selfUpdateHint: 'Self-update is only available in installed app bundles.',
        releaseUrl: 'https://github.com/olinone/pendulum/releases/tag/v0.9.2',
        downloadUrl: 'https://github.com/olinone/pendulum/releases/download/v0.9.2/Pendulum.dmg',
        message: 'Update available: v0.9.2 (you have v0.9.1).',
      }),
    );
    fixture.detectChanges();
    getButtons().find((b) => b.textContent?.includes('Download v0.9.2'))!.click();
    expect(downloads).toBe(1);
    expect(fixture.nativeElement.textContent).toContain(
      'Self-update is only available in installed app bundles.',
    );
  });
});
