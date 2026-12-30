import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { Request as VaultRequest } from '../../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../../core/api/pendulum-api.mock';
import { emptyAuthState } from '../../../core/state/models';
import { WorkspaceStore } from '../../../core/state/workspace-store';
import { APP_ICONS } from '../../../shared/utils/icon.config';
import { RequestBreadcrumbComponent } from './request-breadcrumb';

describe('RequestBreadcrumbComponent', () => {
  let fixture: ComponentFixture<RequestBreadcrumbComponent>;
  let component: RequestBreadcrumbComponent;
  let workspace: WorkspaceStore;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [RequestBreadcrumbComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(RequestBreadcrumbComponent);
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
      {
        id: 'col-2',
        name: 'Users',
        variables: [],
        headers: [],
        auth: emptyAuthState(),
        timeoutMs: '',
        insecureSkipVerify: false,
        customCaPath: '',
      },
    ]);
    workspace.requests.set([
      new VaultRequest({
        id: 'req-1',
        collectionId: 'col-1',
        name: 'Get Invoice',
        method: 'GET',
        url: 'https://api.example.com/invoices',
        orphaned: true,
      }),
    ]);
    workspace.activeRequestId.set('req-1');
    workspace.activeCollectionId.set('col-1');
    workspace.activeRequestName.set('Get Invoice');
    fixture.detectChanges();
  });

  afterEach(() => {
    component.menuOpen.set(false);
    fixture.detectChanges();
  });

  it('renders collection label, request name, and Orphaned tag, falling back to Ungrouped', () => {
    expect(fixture.nativeElement.textContent).toContain('Billing');
    expect(fixture.nativeElement.textContent).toContain('Get Invoice');
    expect(fixture.nativeElement.textContent).toContain('Orphaned');

    workspace.activeCollectionId.set('');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Ungrouped');
  });

  it('opens inline collection picker, switches collection, and emits edit/create actions', () => {
    const edited: string[] = [];
    let created = 0;
    component.editCollection.subscribe((id) => edited.push(id));
    component.createCollection.subscribe(() => created++);

    const colBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Change parent collection"]',
    ) as HTMLButtonElement;
    colBtn.click();
    fixture.detectChanges();

    expect(component.menuOpen()).toBe(true);
    const panel = document.querySelector('.collection-overlay-panel')!;
    expect(panel).toBeTruthy();
    const options = Array.from(panel.querySelectorAll('button')) as HTMLButtonElement[];
    const billingBtn = options.find((b) => b.textContent?.includes('Billing'))!;
    expect(billingBtn.getAttribute('aria-checked')).toBe('true');

    // Switch to Users
    options.find((b) => b.textContent?.includes('Users'))!.click();
    fixture.detectChanges();
    expect(workspace.activeCollectionId()).toBe('col-2');
    expect(component.menuOpen()).toBe(false);

    // Re-open and trigger Edit & New Collection
    colBtn.click();
    fixture.detectChanges();
    const panel2 = document.querySelector('.collection-overlay-panel')!;
    const buttons2 = Array.from(panel2.querySelectorAll('button')) as HTMLButtonElement[];
    buttons2.find((b) => b.textContent?.includes('Edit Collection'))!.click();
    expect(edited).toEqual(['col-2']);

    colBtn.click();
    fixture.detectChanges();
    const panel3 = document.querySelector('.collection-overlay-panel')!;
    const buttons3 = Array.from(panel3.querySelectorAll('button')) as HTMLButtonElement[];
    buttons3.find((b) => b.textContent?.includes('New Collection'))!.click();
    expect(created).toBe(1);
  });

  it('supports inline click-to-edit request renaming with Enter commit and Escape cancel', () => {
    const renameBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Rename request"]',
    ) as HTMLButtonElement;
    expect(renameBtn.querySelector('.edit-hint-icon')).toBeTruthy();
    renameBtn.click();
    fixture.detectChanges();

    const input = fixture.nativeElement.querySelector(
      'input[aria-label="Request name"]',
    ) as HTMLInputElement;
    expect(input).toBeTruthy();

    // Cancel with Escape preserves original name
    component.nameDraft.set('Cancelled Name');
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    fixture.detectChanges();
    expect(component.editingName()).toBe(false);
    expect(workspace.activeRequestName()).toBe('Get Invoice');

    // Commit with Enter updates request name
    (
      fixture.nativeElement.querySelector(
        'button[aria-label="Rename request"]',
      ) as HTMLButtonElement
    ).click();
    fixture.detectChanges();
    component.nameDraft.set('List Invoices');
    const input2 = fixture.nativeElement.querySelector(
      'input[aria-label="Request name"]',
    ) as HTMLInputElement;
    input2.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    fixture.detectChanges();
    expect(component.editingName()).toBe(false);
    expect(workspace.activeRequestName()).toBe('List Invoices');
  });
});
