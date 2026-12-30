import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { BodyTabComponent } from './body-tab';

describe('BodyTabComponent', () => {
  let fixture: ComponentFixture<BodyTabComponent>;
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
      imports: [BodyTabComponent],
      providers: [provideStrata(), { provide: PendulumApi, useValue: createMockPendulumApi() }],
    }).compileComponents();

    fixture = TestBed.createComponent(BodyTabComponent);
    workspace = TestBed.inject(WorkspaceStore);
    fixture.detectChanges();
  });

  it('hides mode control and editor when bodyEnabled is false, preserves text on toggle', () => {
    workspace.bodyText.set('{"a":1}');
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('st-segmented-control')).toBeNull();
    expect(fixture.nativeElement.querySelector('app-code-editor')).toBeNull();

    workspace.bodyEnabled.set(true);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('st-segmented-control')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-code-editor')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.cm-content')?.textContent).toContain('{"a":1}');

    workspace.bodyEnabled.set(false);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('app-code-editor')).toBeNull();
    expect(workspace.bodyText()).toBe('{"a":1}');
  });
});
