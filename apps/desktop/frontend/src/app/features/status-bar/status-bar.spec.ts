import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { SettingsStore } from '../../core/state/settings-store';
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
});
