import { ComponentFixture, TestBed } from '@angular/core/testing';
import { StrataModalRef, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { CreateBranchModalComponent } from './create-branch-modal';

describe('CreateBranchModalComponent', () => {
  let fixture: ComponentFixture<CreateBranchModalComponent>;
  let component: CreateBranchModalComponent;

  it('creates a new branch, updates workspace gitStatus, and closes with branch name', async () => {
    const createdStatus = {
      isRepo: true,
      branch: 'feat/auth',
      branches: ['feat/auth', 'main'],
      hasRemote: true,
      ahead: 0,
      behind: 0,
      changes: [],
    };
    const mockApi = createMockPendulumApi({
      gitCreateBranch: vi.fn().mockResolvedValue(createdStatus),
    });
    const closeSpy = vi.fn();

    await TestBed.configureTestingModule({
      imports: [CreateBranchModalComponent],
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    const workspace = TestBed.inject(WorkspaceStore);
    fixture = TestBed.createComponent(CreateBranchModalComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('currentBranch', 'main');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Branching from main');

    component.branchName.set('feat/auth');
    await component.submit();

    expect(mockApi.gitCreateBranch).toHaveBeenCalledWith('feat/auth');
    expect(workspace.gitStatus()?.branch).toBe('feat/auth');
    expect(closeSpy).toHaveBeenCalledWith({ branch: 'feat/auth' });
  });

  it('displays an inline error when branch creation fails', async () => {
    const mockApi = createMockPendulumApi({
      gitCreateBranch: vi.fn().mockRejectedValue(new Error('branch already exists')),
    });
    const closeSpy = vi.fn();

    await TestBed.configureTestingModule({
      imports: [CreateBranchModalComponent],
      providers: [
        provideStrata(),
        { provide: PendulumApi, useValue: mockApi },
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(CreateBranchModalComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();

    component.branchName.set('main');
    await component.submit();
    fixture.detectChanges();

    expect(component.error()).toBe('branch already exists');
    expect(fixture.nativeElement.textContent).toContain('branch already exists');
    expect(closeSpy).not.toHaveBeenCalled();
  });
});
