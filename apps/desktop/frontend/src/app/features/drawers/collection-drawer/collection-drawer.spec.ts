import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../../core/api/pendulum-api.mock';
import { emptyAuthState } from '../../../core/state/models';
import { WorkspaceStore } from '../../../core/state/workspace-store';
import { APP_ICONS } from '../../../shared/utils/icon.config';
import { CollectionDrawerComponent } from './collection-drawer';

describe('CollectionDrawerComponent', () => {
  let fixture: ComponentFixture<CollectionDrawerComponent>;
  let component: CollectionDrawerComponent;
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
      imports: [CollectionDrawerComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(CollectionDrawerComponent);
    component = fixture.componentInstance;
    workspace = TestBed.inject(WorkspaceStore);
    workspace.collections.set([
      {
        id: 'col-1',
        name: 'Billing',
        variables: [{ id: 1, key: 'tier', value: 'pro', secret: false, revealed: false }],
        headers: [{ id: 2, enabled: true, key: 'X-App', value: 'pendulum' }],
        auth: { ...emptyAuthState(), type: 'bearer', bearerToken: '{{apiToken}}' },
        timeoutMs: '5000',
        insecureSkipVerify: false,
        customCaPath: '',
        source: {
          kind: 'inline',
          location: '',
          specVersion: '3.0.3',
          lastFetchedAt: '',
          specHash: 'abc',
          etag: '',
          lastModified: '',
        },
      },
    ]);
    workspace.editingCollectionId.set('col-1');
    fixture.detectChanges();
  });

  it('renders OpenAPI pasted spec label and emits exportBundle, deleteCollection, and syncOpenAPI', () => {
    expect(fixture.nativeElement.textContent).toContain('Pasted spec');

    const exported: string[] = [];
    const deleted: string[] = [];
    const synced: { collectionId: string; location: string }[] = [];
    component.exportBundle.subscribe((id) => exported.push(id));
    component.deleteCollection.subscribe((id) => deleted.push(id));
    component.syncOpenAPI.subscribe((e) => synced.push(e));

    (
      fixture.nativeElement.querySelector(
        'button[aria-label="Export collection bundle"]',
      ) as HTMLButtonElement
    ).click();
    (
      fixture.nativeElement.querySelector(
        'button[aria-label="Delete collection"]',
      ) as HTMLButtonElement
    ).click();
    const syncBtn = Array.from(fixture.nativeElement.querySelectorAll('button')).find((b) =>
      (b as HTMLButtonElement).textContent?.trim() === 'Sync',
    ) as HTMLButtonElement;
    syncBtn.click();

    expect(exported).toEqual(['col-1']);
    expect(deleted).toEqual(['col-1']);
    expect(synced).toEqual([{ collectionId: 'col-1', location: '' }]);
  });

  it('switches between Vars, Headers, Auth, and Options tabs', () => {
    expect(fixture.nativeElement.textContent).toContain('Secret');

    component.activeTab.set('headers');
    fixture.detectChanges();
    expect(
      Array.from(fixture.nativeElement.querySelectorAll('input')).some(
        (i) => (i as HTMLInputElement).placeholder === 'Header',
      ),
    ).toBe(true);

    component.activeTab.set('auth');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Auth Type');
    expect(fixture.nativeElement.textContent).toContain('Bearer Token');

    component.setAuthType('basic');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Username');
    expect(fixture.nativeElement.textContent).toContain('Password');

    component.activeTab.set('options');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Timeout (ms)');
  });
});
