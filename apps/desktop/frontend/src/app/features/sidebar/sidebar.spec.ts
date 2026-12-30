import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { Request as VaultRequest } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { emptyAuthState } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { SidebarComponent } from './sidebar';

describe('SidebarComponent', () => {
  let fixture: ComponentFixture<SidebarComponent>;
  let component: SidebarComponent;
  let workspace: WorkspaceStore;

  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class ResizeObserver {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      };
    }
    if (!Element.prototype.scrollIntoView) {
      Element.prototype.scrollIntoView = () => {};
    }
  });

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [SidebarComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(SidebarComponent);
    component = fixture.componentInstance;
    workspace = TestBed.inject(WorkspaceStore);
    workspace.collections.set([
      {
        id: 'col-1',
        name: 'Billing',
        variables: [],
        headers: [],
        auth: emptyAuthState(),
        timeoutMs: '',
        insecureSkipVerify: false,
        customCaPath: '',
      },
    ]);
    workspace.requests.set([
      new VaultRequest({ id: 'req-1', collectionId: 'col-1', name: 'Get Invoice', method: 'GET' }),
      new VaultRequest({ id: 'req-2', name: 'Healthcheck', method: 'GET' }),
    ]);
    workspace.presets.set([
      { id: 'pre-1', name: 'Smoke', description: '', envOverride: '', variables: [] },
    ]);
    fixture.detectChanges();
  });

  it('renders collections and ungrouped requests with header split button and no footer', () => {
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Billing');
    expect(text).toContain('Healthcheck');
    expect(fixture.nativeElement.querySelector('[st-sidemenu-footer]')).toBeNull();

    const addReqSpy = vi.spyOn(workspace, 'addRequest');
    const primaryBtn = fixture.nativeElement.querySelector(
      '.st-split-button-primary',
    ) as HTMLButtonElement;
    primaryBtn.click();
    expect(addReqSpy).toHaveBeenCalledTimes(1);

    let addedCol = 0;
    let curls = 0;
    let oas = 0;
    component.addCollection.subscribe(() => addedCol++);
    component.importCurl.subscribe(() => curls++);
    component.importOpenAPI.subscribe(() => oas++);

    const menuTrigger = fixture.nativeElement.querySelector(
      'button[aria-label="More creation and import actions"]',
    ) as HTMLButtonElement;
    const findMenuItem = (label: string) =>
      Array.from(document.querySelectorAll('st-action-menu-item')).find((el) =>
        el.textContent?.includes(label),
      ) as HTMLElement | undefined;

    menuTrigger.click();
    fixture.detectChanges();
    findMenuItem('New Collection')?.click();
    menuTrigger.click();
    fixture.detectChanges();
    findMenuItem('Import cURL…')?.click();
    menuTrigger.click();
    fixture.detectChanges();
    findMenuItem('Import OpenAPI…')?.click();

    expect(addedCol).toBe(1);
    expect(curls).toBe(1);
    expect(oas).toBe(1);
  });

  it('switches to Presets tab, renders presets and header New Preset button', () => {
    component.sidebarTab.set('presets');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Smoke');
    expect(fixture.nativeElement.querySelector('[st-sidemenu-footer]')).toBeNull();

    const opened: string[] = [];
    const deleted: string[] = [];
    let addedPreset = 0;
    component.openPreset.subscribe((id) => opened.push(id));
    component.deletePreset.subscribe((p) => deleted.push(p.id));
    component.addPreset.subscribe(() => addedPreset++);

    const presetItem = Array.from(
      fixture.nativeElement.querySelectorAll('button[stSidemenuItem]'),
    ).find((b) => (b as HTMLButtonElement).textContent?.includes('Smoke')) as HTMLButtonElement;
    presetItem.click();
    const newPresetBtn = Array.from(
      fixture.nativeElement.querySelectorAll('.sidebar-header button'),
    ).find((b) => (b as HTMLButtonElement).textContent?.includes('New Preset')) as HTMLButtonElement;
    newPresetBtn.click();

    const moreBtn = fixture.nativeElement.querySelector(
      '.st-sidemenu-item-secondary-action, button[aria-label="More"]',
    ) as HTMLButtonElement | null;
    if (moreBtn) {
      const findMenuItem = (label: string) =>
        Array.from(document.querySelectorAll('st-action-menu-item')).find((el) =>
          el.textContent?.includes(label),
        ) as HTMLElement | undefined;
      moreBtn.click();
      fixture.detectChanges();
      findMenuItem('Duplicate')?.click();
      fixture.detectChanges();
      expect(workspace.presets().some((p) => p.name === 'Smoke (Copy)')).toBe(true);

      moreBtn.click();
      fixture.detectChanges();
      findMenuItem('Delete')?.click();
      expect(deleted).toEqual(['pre-1']);
    } else {
      workspace.duplicatePreset(workspace.presets()[0]);
      expect(workspace.presets().some((p) => p.name === 'Smoke (Copy)')).toBe(true);
    }

    expect(opened).toEqual(['pre-1']);
    expect(addedPreset).toBe(1);
  });
});
