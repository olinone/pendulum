import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { APP_ICONS } from '../../../shared/utils/icon.config';
import { SettingsNetworkTabComponent } from './settings-network-tab';

describe('SettingsNetworkTabComponent', () => {
  let fixture: ComponentFixture<SettingsNetworkTabComponent>;
  let component: SettingsNetworkTabComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [SettingsNetworkTabComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsNetworkTabComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('hides custom fields in system mode and shows them in custom mode with URL validation', () => {
    expect(fixture.nativeElement.querySelector('input[placeholder*="127.0.0.1:8888"]')).toBeNull();

    fixture.componentRef.setInput('proxyMode', 'custom');
    fixture.componentRef.setInput('proxyUrl', 'ftp://bad-proxy');
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('input[placeholder*="127.0.0.1:8888"]')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('URL must start with');

    fixture.componentRef.setInput('proxyUrl', 'socks5://127.0.0.1:1080');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('URL must start with');
  });

  it('toggles password visibility and emits mode changes', () => {
    const modes: string[] = [];
    component.proxyModeChange.subscribe((m) => modes.push(m));
    component.onModeChange('custom');
    component.onModeChange('none');
    expect(modes).toEqual(['custom', 'none']);

    fixture.componentRef.setInput('proxyMode', 'custom');
    fixture.detectChanges();

    const pwInput = fixture.nativeElement.querySelector(
      'input[placeholder="Proxy password"]',
    ) as HTMLInputElement;
    expect(pwInput.type).toBe('password');

    const revealBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Show proxy password"]',
    ) as HTMLButtonElement;
    revealBtn.click();
    fixture.detectChanges();
    expect(pwInput.type).toBe('text');
  });
});
