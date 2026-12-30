import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { PendulumApi } from '../../../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../../../core/api/pendulum-api.mock';
import { WorkspaceOpenFormComponent } from './workspace-open-form';

describe('WorkspaceOpenFormComponent', () => {
  let fixture: ComponentFixture<WorkspaceOpenFormComponent>;
  let component: WorkspaceOpenFormComponent;

  it('browses for a folder, opens it, and emits opened', async () => {
    const mockApi = createMockPendulumApi({
      pickWorkspaceFolder: vi.fn().mockResolvedValue('/repos/cloned-ws'),
      openWorkspaceAt: vi.fn().mockResolvedValue({
        path: '/repos/cloned-ws',
        initialized: true,
        unlocked: false,
        autoLockInSec: 0,
      }),
    });

    await TestBed.configureTestingModule({
      imports: [WorkspaceOpenFormComponent],
      providers: [provideStrata(), { provide: PendulumApi, useValue: mockApi }],
    }).compileComponents();

    fixture = TestBed.createComponent(WorkspaceOpenFormComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();

    let opened = 0;
    component.opened.subscribe(() => opened++);

    expect(component.submitDisabled()).toBe(true);
    await component.browseOpenFolder();
    expect(component.openLocation()).toBe('/repos/cloned-ws');
    expect(component.submitDisabled()).toBe(false);

    await component.submit();
    expect(mockApi.openWorkspaceAt).toHaveBeenCalledWith('/repos/cloned-ws');
    expect(opened).toBe(1);
  });
});
