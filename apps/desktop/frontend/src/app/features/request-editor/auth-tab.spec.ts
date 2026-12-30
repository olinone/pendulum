import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { emptyAuthState } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { AuthTabComponent } from './auth-tab';

describe('AuthTabComponent', () => {
  let fixture: ComponentFixture<AuthTabComponent>;
  let workspace: WorkspaceStore;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [AuthTabComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(AuthTabComponent);
    workspace = TestBed.inject(WorkspaceStore);
    workspace.collections.set([
      {
        id: 'col-1',
        name: 'Billing',
        variables: [],
        headers: [],
        auth: { ...emptyAuthState(), type: 'bearer', bearerToken: '{{colToken}}' },
        timeoutMs: '',
        insecureSkipVerify: false,
        customCaPath: '',
      },
    ]);
    workspace.activeCollectionId.set('col-1');
    fixture.detectChanges();
  });

  it('shows read-only inherited fields under divider and hides editable inputs when inheritAuth is true', () => {
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('st-alert')).toBeNull();
    expect(el.querySelector('st-divider')?.textContent).toContain('Inherited · Billing');
    expect(el.textContent).toContain('Auth Type');
    expect(el.textContent).toContain('Bearer Token');
    expect(el.textContent).toContain('{{colToken}}');
    expect(el.querySelector('st-single-select')).toBeNull();
    expect(el.querySelectorAll('input').length).toBe(0);
  });

  it('shows quiet empty message under divider when parent collection has no auth', () => {
    workspace.collections.update((cols) =>
      cols.map((c) => ({ ...c, auth: emptyAuthState() })),
    );
    fixture.detectChanges();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('st-alert')).toBeNull();
    expect(el.querySelector('st-divider')?.textContent).toContain('Inherited · Billing');
    expect(el.textContent).toContain('No auth configured on Billing.');
    expect(el.textContent).not.toContain('Auth Type');
    expect(el.querySelector('st-single-select')).toBeNull();
    expect(el.querySelectorAll('input').length).toBe(0);
  });

  it('shows editable Auth Type and fields when inheritAuth is false', () => {
    workspace.inheritAuth.set(false);
    workspace.authType.set('bearer');
    fixture.detectChanges();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.querySelector('st-divider')).toBeNull();
    expect(el.querySelector('st-single-select')).not.toBeNull();
    expect(el.textContent).toContain('Auth Type');
    expect(el.textContent).toContain('Bearer Token');
    expect(el.querySelectorAll('input').length).toBe(1);

    workspace.authType.set('basic');
    fixture.detectChanges();
    expect(el.textContent).toContain('Username');
    expect(el.textContent).toContain('Password');
    expect(el.querySelectorAll('input').length).toBe(2);
  });
});
