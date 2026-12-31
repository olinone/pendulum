import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ModalService, provideIcons, provideStrata } from 'ngx-strata';
import { Request as VaultRequest } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { emptyAuthState } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { TemplateHelpModalComponent } from '../../modals/template-help-modal/template-help-modal';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { RequestHeaderComponent } from './request-header';

describe('RequestHeaderComponent', () => {
  let fixture: ComponentFixture<RequestHeaderComponent>;
  let component: RequestHeaderComponent;
  let workspace: WorkspaceStore;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [RequestHeaderComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(RequestHeaderComponent);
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
      new VaultRequest({
        id: 'req-1',
        collectionId: 'col-1',
        name: 'Old Op',
        method: 'GET',
        url: '{{baseUrl}}/items',
        orphaned: true,
      }),
    ]);
    workspace.activeRequestId.set('req-1');
    workspace.activeCollectionId.set('col-1');
    workspace.activeRequestName.set('Old Op');
    workspace.url.set('{{baseUrl}}/items');
    workspace.dirty.set(true);
    fixture.detectChanges();
  });

  it('renders Orphaned tag, unresolved indicator, and sorts/highlights unresolved tokens in panel', () => {
    workspace.globalVariables.set([
      { id: 1, key: 'baseUrl', value: 'https://api.example.com', secret: false, revealed: false },
    ]);
    workspace.url.set('{{baseUrl}}/{{missingSeg}}');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Orphaned');
    expect(fixture.nativeElement.querySelector('.resolution-panel')).toBeNull();

    const resolvedBtn = Array.from(fixture.nativeElement.querySelectorAll('button')).find((b) =>
      (b as HTMLButtonElement).textContent?.includes('1 unresolved'),
    ) as HTMLButtonElement;
    expect(resolvedBtn).toBeTruthy();
    expect(resolvedBtn.querySelector('.unresolved-btn-content')).toBeTruthy();
    resolvedBtn.click();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.resolution-panel')).toBeTruthy();
    const rows = Array.from(
      fixture.nativeElement.querySelectorAll('.info-table tbody tr'),
    ) as HTMLTableRowElement[];
    expect(rows).toHaveLength(2);
    expect(rows[0].classList.contains('row-unresolved')).toBe(true);
    expect(rows[0].textContent).toContain('{{missingSeg}}');
    expect(rows[0].textContent).toContain('Unresolved');
    expect(rows[1].classList.contains('row-unresolved')).toBe(false);
    expect(rows[1].textContent).toContain('{{baseUrl}}');
  });

  it('disables Send when variables are unresolved, forwards breadcrumb collection events, and emits save/send', () => {
    let saves = 0;
    let sends = 0;
    let created = 0;
    const edited: string[] = [];
    component.save.subscribe(() => saves++);
    component.send.subscribe(() => sends++);
    component.editCollection.subscribe((id) => edited.push(id));
    component.createCollection.subscribe(() => created++);

    // Open breadcrumb collection menu and trigger Edit / New Collection
    const openMenu = () => {
      const colCrumb = fixture.nativeElement.querySelector(
        'button[aria-label="Change parent collection"]',
      ) as HTMLButtonElement;
      colCrumb.click();
      fixture.detectChanges();
    };
    openMenu();
    const editBtn = Array.from(document.querySelectorAll('.collection-overlay-panel button')).find(
      (b) => b.textContent?.includes('Edit Collection'),
    ) as HTMLButtonElement;
    editBtn.click();
    fixture.detectChanges();

    openMenu();
    const newBtn = Array.from(document.querySelectorAll('.collection-overlay-panel button')).find(
      (b) => b.textContent?.includes('New Collection'),
    ) as HTMLButtonElement;
    newBtn.click();
    fixture.detectChanges();

    const getButtons = () =>
      Array.from(fixture.nativeElement.querySelectorAll('button')) as HTMLButtonElement[];
    getButtons().find((b) => b.textContent?.includes('Save Request'))?.click();

    const disabledSend = getButtons().find((b) => b.textContent?.includes('Send'))!;
    expect(disabledSend.disabled).toBe(true);
    disabledSend.click();
    component.onSendClick();
    expect(sends).toBe(0);

    workspace.globalVariables.set([
      { id: 1, key: 'baseUrl', value: 'https://api.example.com', secret: false, revealed: false },
    ]);
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Resolved (1)');
    const enabledSend = getButtons().find((b) => b.textContent?.includes('Send'))!;
    expect(enabledSend.disabled).toBe(false);
    enabledSend.click();

    expect(edited).toEqual(['col-1']);
    expect(created).toBe(1);
    expect(saves).toBe(1);
    expect(sends).toBe(1);
  });

  it('opens the template help modal when clicking the legend help button', () => {
    const modalService = TestBed.inject(ModalService);
    const spy = vi.spyOn(modalService, 'showModal').mockReturnValue({} as any);

    const helpBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Variable resolution and runtime helpers reference"]',
    ) as HTMLButtonElement;
    expect(helpBtn).toBeTruthy();
    helpBtn.click();

    expect(spy).toHaveBeenCalledWith(
      expect.objectContaining({
        component: TemplateHelpModalComponent,
        title: 'Variables & Runtime Helpers',
      }),
    );
  });
});
