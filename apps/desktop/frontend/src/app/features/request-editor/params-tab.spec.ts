import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { ParamsTabComponent } from './params-tab';

describe('ParamsTabComponent', () => {
  let fixture: ComponentFixture<ParamsTabComponent>;
  let workspace: WorkspaceStore;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ParamsTabComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(ParamsTabComponent);
    workspace = TestBed.inject(WorkspaceStore);
    workspace.url.set('https://api.example.com/users/:id');
    workspace.params.set([{ id: 1, enabled: true, key: 'expand', value: 'roles' }]);
    fixture.detectChanges();
  });

  it('renders Path Params and Query Params sections and updates path param values', () => {
    expect(fixture.nativeElement.textContent).toContain('Path Params');
    expect(fixture.nativeElement.textContent).toContain('Query Params');
    expect(fixture.nativeElement.textContent).toContain('id');

    workspace.setPathParamValue('id', 'u_42');
    expect(workspace.pathParamValues()['id']).toBe('u_42');
    expect(workspace.dirty()).toBe(true);
  });

  it('removes a query param row via kv-editor delete button', () => {
    const deleteBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Delete expand"]',
    ) as HTMLButtonElement;
    deleteBtn.click();
    fixture.detectChanges();

    expect(workspace.params()).toHaveLength(0);
  });
});
