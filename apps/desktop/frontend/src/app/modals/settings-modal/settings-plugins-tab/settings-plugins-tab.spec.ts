import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import {
  HelperSpec,
  Manifest,
  PluginInfo,
  SettingField,
  SettingOption,
  Status,
} from '../../../../bindings/github.com/olinone/pendulum/internal/plugins/models';
import { APP_ICONS } from '../../../shared/utils/icon.config';
import {
  PluginConfigUpdateEvent,
  SettingsPluginsTabComponent,
} from './settings-plugins-tab';

function makePlugin(enabled: boolean, cacheCount = 2): PluginInfo {
  return new PluginInfo({
    manifest: new Manifest({
      id: '1password',
      name: '1Password',
      version: '1.0.0',
      description: 'Fetch secrets on demand from 1Password via the op CLI.',
      builtin: true,
      helpers: [
        new HelperSpec({
          name: 'op',
          argsHint: ':Vault/Item/field',
          requiresArgs: true,
          description: 'Read from 1Password',
          external: true,
          secret: true,
        }),
      ],
      settingsSchema: [
        new SettingField({
          key: 'cacheTtlSeconds',
          label: 'Cache duration',
          type: 'select',
          default: 300,
          options: [
            new SettingOption({ label: 'No cache', value: 0 }),
            new SettingOption({ label: '5 minutes', value: 300 }),
          ],
        }),
        new SettingField({
          key: 'account',
          label: 'Account (optional)',
          type: 'string',
          default: '',
          placeholder: 'my.1password.com',
        }),
      ],
    }),
    enabled,
    config: { cacheTtlSeconds: 300, account: '' },
    status: new Status({ available: true, version: '2.30.0', message: 'op 2.30.0' }),
    cacheCount,
  });
}

describe('SettingsPluginsTabComponent', () => {
  let fixture: ComponentFixture<SettingsPluginsTabComponent>;
  let component: SettingsPluginsTabComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [SettingsPluginsTabComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsPluginsTabComponent);
    component = fixture.componentInstance;
  });

  it('renders compact collapsed plugin card by default, expands options on click, and emits actions', () => {
    fixture.componentRef.setInput('plugins', [makePlugin(true, 2)]);
    fixture.detectChanges();

    const text = () => fixture.nativeElement.textContent as string;
    expect(text()).toContain('1Password');
    expect(text()).toContain('op 2.30.0');
    expect(text()).toContain('{[op:Vault/Item/field]}');
    // Options are collapsed by default to keep vertical space compact
    expect(text()).not.toContain('Test Connection');

    const expandBtn = fixture.nativeElement.querySelector(
      '.plugin-expand-btn',
    ) as HTMLButtonElement;
    expandBtn.click();
    fixture.detectChanges();
    expect(text()).toContain('Test Connection');
    expect(text()).toContain('Clear Cache (2)');

    const updates: PluginConfigUpdateEvent[] = [];
    const tested: string[] = [];
    const cleared: string[] = [];
    component.pluginConfigChange.subscribe((e) => updates.push(e));
    component.testPluginStatus.subscribe((id) => tested.push(id));
    component.clearPluginCache.subscribe((id) => cleared.push(id));

    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('button'),
    ) as HTMLButtonElement[];
    buttons.find((b) => b.textContent?.includes('Test Connection'))!.click();
    buttons.find((b) => b.textContent?.includes('Clear Cache (2)'))!.click();

    expect(tested).toEqual(['1password']);
    expect(cleared).toEqual(['1password']);

    // Collapse back
    expandBtn.click();
    fixture.detectChanges();
    expect(text()).not.toContain('Test Connection');

    component.onToggleEnabled(makePlugin(true), false);
    expect(updates[0]).toMatchObject({ pluginId: '1password', enabled: false });
  });
});
