import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { emptyAuthState } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { HeadersTabComponent } from './headers-tab';

describe('HeadersTabComponent', () => {
  let fixture: ComponentFixture<HeadersTabComponent>;
  let component: HeadersTabComponent;
  let workspace: WorkspaceStore;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [HeadersTabComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(HeadersTabComponent);
    component = fixture.componentInstance;
    workspace = TestBed.inject(WorkspaceStore);
    workspace.collections.set([
      {
        id: 'col-1',
        name: 'Billing',
        variables: [],
        headers: [{ id: 10, enabled: true, key: 'X-Col', value: 'yes' }],
        auth: emptyAuthState(),
        timeoutMs: '',
        insecureSkipVerify: false,
        customCaPath: '',
      },
    ]);
    workspace.activeCollectionId.set('col-1');
    workspace.headers.set([{ id: 1, enabled: true, key: 'X-Req', value: '1' }]);
    fixture.detectChanges();
  });

  it('hides Added by Pendulum by default and renders Inherited and Request header groups', () => {
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Show Pendulum headers');
    expect(text).not.toContain('Added by Pendulum');
    expect(text).not.toContain('User-Agent');
    expect(text).toContain('Inherited · Billing');
    expect(text).toContain('X-Col');
    expect(text).toContain('Request');
  });

  it('shows auto headers when showAutoHeaders is toggled on', () => {
    component.showAutoHeaders.set(true);
    fixture.detectChanges();
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Added by Pendulum');
    expect(text).toContain('User-Agent');
    expect(text).toContain('X-Col');
  });
});
