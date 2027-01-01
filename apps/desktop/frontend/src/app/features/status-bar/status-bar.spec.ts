import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { UpdateCheckResult } from '../../../bindings/github.com/olinone/pendulum/apps/desktop/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { SettingsStore } from '../../core/state/settings-store';
import { UpdateStore } from '../../core/state/update-store';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { StatusBarComponent } from './status-bar';

describe('StatusBarComponent', () => {
  let fixture: ComponentFixture<StatusBarComponent>;
  let component: StatusBarComponent;
  let settings: SettingsStore;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [StatusBarComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(StatusBarComponent);
    component = fixture.componentInstance;
    settings = TestBed.inject(SettingsStore);
    fixture.componentRef.setInput('consoleCount', 7);
    fixture.detectChanges();
  });

  it('renders console count and shortcut kbds', () => {
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Console (7)');
    expect(fixture.nativeElement.querySelectorAll('st-kbd').length).toBe(2);
    expect(text).not.toContain('Proxy:');
  });

  it('shows proxy indicator in custom and none modes and emits openSettings on click', () => {
    let openedSettings = 0;
    component.openSettings.subscribe(() => openedSettings++);

    settings.proxyMode.set('custom');
    settings.proxyUrl.set('http://127.0.0.1:8888');
    fixture.detectChanges();

    const proxyBtn = fixture.nativeElement.querySelector('.proxy-indicator-btn') as HTMLButtonElement;
    expect(proxyBtn).toBeTruthy();
    expect(proxyBtn.textContent).toContain('Proxy: 127.0.0.1:8888');
    proxyBtn.click();
    expect(openedSettings).toBe(1);

    settings.proxyMode.set('none');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Proxy: Off');
  });

  it('emits toggleConsole and openSettings when buttons are clicked', () => {
    let toggled = 0;
    let openedSettings = 0;
    component.toggleConsole.subscribe(() => toggled++);
    component.openSettings.subscribe(() => openedSettings++);

    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];
    buttons[0].click();
    const settingsBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Settings"]',
    ) as HTMLButtonElement;
    settingsBtn.click();

    expect(toggled).toBe(1);
    expect(openedSettings).toBe(1);
  });

  it('shows update indicator pill when an update is available and emits openUpdate on click', () => {
    const updates = TestBed.inject(UpdateStore);
    let openedUpdate = 0;
    component.openUpdate.subscribe(() => openedUpdate++);

    expect(fixture.nativeElement.querySelector('.update-indicator-btn')).toBeNull();

    updates.result.set(
      new UpdateCheckResult({
        currentVersion: 'v0.9.1',
        latestVersion: 'v0.9.2',
        updateAvailable: true,
        message: 'Update available: v0.9.2',
      }),
    );
    fixture.detectChanges();

    const updateBtn = fixture.nativeElement.querySelector(
      '.update-indicator-btn',
    ) as HTMLButtonElement;
    expect(updateBtn).toBeTruthy();
    expect(updateBtn.textContent).toContain('Update v0.9.2');
    updateBtn.click();
    expect(openedUpdate).toBe(1);
  });

  it('always displays the current version and emits openAbout on click', () => {
    const updates = TestBed.inject(UpdateStore);
    let openedAbout = 0;
    component.openAbout.subscribe(() => openedAbout++);

    const versionBtn = fixture.nativeElement.querySelector(
      '.version-indicator-btn',
    ) as HTMLButtonElement;
    expect(versionBtn).toBeTruthy();
    expect(versionBtn.textContent).toContain(updates.currentVersion);
    versionBtn.click();
    expect(openedAbout).toBe(1);
  });
});
