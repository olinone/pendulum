import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { emptyAuthState } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { OptionsTabComponent } from './options-tab';

describe('OptionsTabComponent', () => {
  let fixture: ComponentFixture<OptionsTabComponent>;
  let workspace: WorkspaceStore;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [OptionsTabComponent],
      providers: [provideStrata(), { provide: PendulumApi, useValue: createMockPendulumApi() }],
    }).compileComponents();

    fixture = TestBed.createComponent(OptionsTabComponent);
    workspace = TestBed.inject(WorkspaceStore);
    workspace.collections.set([
      {
        id: 'col-1',
        name: 'Billing',
        variables: [],
        headers: [],
        auth: emptyAuthState(),
        timeoutMs: '15000',
        insecureSkipVerify: true,
        customCaPath: '/etc/ca.pem',
      },
    ]);
    workspace.activeCollectionId.set('col-1');
    fixture.detectChanges();
  });

  it('renders inherited collection defaults summary and hides it when opted out', () => {
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Timeout 15000 ms');
    expect(text).toContain('Skip TLS verify');
    expect(text).toContain('/etc/ca.pem');

    workspace.inheritOptions.set(false);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('Inherited · Billing');
  });

  it('marks workspace dirty when timeout input changes', () => {
    const timeoutInput = fixture.nativeElement.querySelector(
      'input[type="number"]',
    ) as HTMLInputElement;
    timeoutInput.value = '30000';
    timeoutInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(String(workspace.timeoutMs())).toBe('30000');
    expect(workspace.dirty()).toBe(true);
  });
});
