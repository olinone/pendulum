import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../../core/api/pendulum-api.mock';
import { WorkspaceStore } from '../../../core/state/workspace-store';
import { APP_ICONS } from '../../../shared/utils/icon.config';
import { EnvDrawerComponent } from './env-drawer';

describe('EnvDrawerComponent', () => {
  let fixture: ComponentFixture<EnvDrawerComponent>;
  let component: EnvDrawerComponent;
  let workspace: WorkspaceStore;

  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class ResizeObserver {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      };
    }
  });

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [EnvDrawerComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(EnvDrawerComponent);
    component = fixture.componentInstance;
    workspace = TestBed.inject(WorkspaceStore);
    workspace.locked.set(false);
    workspace.environments.set([
      {
        id: 'env-1',
        name: 'dev',
        color: 'blue',
        variables: [{ id: 1, key: 'baseUrl', value: 'http://localhost', secret: false, revealed: false }],
      },
    ]);
    workspace.editingEnvId.set('env-1');
    workspace.globalVariables.set([
      { id: 2, key: 'org', value: 'acme', secret: false, revealed: false },
    ]);
    fixture.detectChanges();
  });

  it('renders active environment, creates a new environment, and updates color', () => {
    expect(fixture.nativeElement.textContent).toContain('dev');
    expect(fixture.nativeElement.textContent).toContain('Variables');

    (
      fixture.nativeElement.querySelector('button[aria-label="New environment"]') as HTMLButtonElement
    ).click();
    fixture.detectChanges();
    expect(workspace.environments()).toHaveLength(2);

    component.setColor('emerald');
    expect(workspace.editingEnv()?.color).toBe('emerald');
    expect(component.colorPickerOpen()).toBe(false);
  });

  it('switches to Globals tab and renders global variables', () => {
    component.activeTab.set('globals');
    fixture.detectChanges();

    const inputs = Array.from(fixture.nativeElement.querySelectorAll('input')) as HTMLInputElement[];
    expect(inputs.some((i) => i.placeholder === 'Name')).toBe(true);
    expect(fixture.nativeElement.textContent).toContain('Secret');
  });
});
