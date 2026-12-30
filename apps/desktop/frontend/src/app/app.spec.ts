import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { App } from './app';
import { PendulumApi } from './core/api/pendulum-api';
import { createMockPendulumApi } from './core/api/pendulum-api.mock';
import { ExecutionStore } from './core/state/execution-store';
import { WorkspaceStore } from './core/state/workspace-store';
import { APP_ICONS } from './shared/utils/icon.config';

describe('App', () => {
  beforeAll(() => {
    if (typeof Element.prototype.scrollIntoView !== 'function') {
      Element.prototype.scrollIntoView = () => {};
    }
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
      imports: [App],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();
  });

  it('should render onboarding for first launch, lock screen when initialized, empty state when unlocked, and workbench after adding a request', () => {
    const fixture = TestBed.createComponent(App);
    const workspace = TestBed.inject(WorkspaceStore);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-onboarding')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-lock-screen')).toBeNull();
    expect(fixture.nativeElement.querySelector('app-top-navbar')).toBeNull();

    workspace.workspaceInitialized.set(true);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-onboarding')).toBeNull();
    expect(fixture.nativeElement.querySelector('app-lock-screen')).toBeTruthy();

    workspace.locked.set(false);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('app-lock-screen')).toBeNull();
    expect(fixture.nativeElement.querySelector('app-top-navbar')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-sidebar')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('st-message-state')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('Your workspace is ready');
    expect(fixture.nativeElement.querySelector('app-request-editor')).toBeNull();

    workspace.addRequest();
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.empty-workspace-state st-message-state')).toBeNull();
    expect(fixture.nativeElement.querySelector('app-request-header')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-request-editor')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-response-viewer')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('app-status-bar')).toBeTruthy();
  });

  it('closes drawers and returns to the lock screen on vault:locked event', () => {
    const handlers = new Map<string, () => void>();
    const mockApi = createMockPendulumApi({
      onEvent: (name: string, cb: () => void) => {
        handlers.set(name, cb);
        return () => handlers.delete(name);
      },
    });
    TestBed.overrideProvider(PendulumApi, { useValue: mockApi });

    const fixture = TestBed.createComponent(App);
    const workspace = TestBed.inject(WorkspaceStore);
    workspace.workspaceInitialized.set(true);
    fixture.detectChanges();

    workspace.locked.set(false);
    fixture.componentInstance.drawer.set('env');
    fixture.detectChanges();
    expect(fixture.componentInstance.drawer()).toBe('env');

    handlers.get('vault:locked')?.();
    fixture.detectChanges();

    expect(workspace.locked()).toBe(true);
    expect(fixture.componentInstance.drawer()).toBeNull();
    expect(fixture.nativeElement.querySelector('app-lock-screen')).toBeTruthy();
  });

  it('blocks sendRequest and logs an error when unresolved variables are present', async () => {
    const executeRequest = vi.fn();
    TestBed.overrideProvider(PendulumApi, {
      useValue: createMockPendulumApi({ executeRequest }),
    });

    const fixture = TestBed.createComponent(App);
    const workspace = TestBed.inject(WorkspaceStore);
    const execution = TestBed.inject(ExecutionStore);
    workspace.locked.set(false);
    workspace.url.set('{{missingBase}}/items');
    fixture.detectChanges();

    await fixture.componentInstance.sendRequest();

    expect(executeRequest).not.toHaveBeenCalled();
    expect(execution.consoleEvents()[0]?.level).toBe('error');
    expect(execution.consoleEvents()[0]?.message).toContain('{{missingBase}}');
  });
});
