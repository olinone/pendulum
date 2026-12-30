import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { Entry as HistoryEntry } from '../../../bindings/github.com/olinone/pendulum/internal/history/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { ExecutionStore } from '../../core/state/execution-store';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { ConsoleDockComponent } from './console-dock';

describe('ConsoleDockComponent', () => {
  let fixture: ComponentFixture<ConsoleDockComponent>;
  let component: ConsoleDockComponent;
  let execution: ExecutionStore;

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
      imports: [ConsoleDockComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(ConsoleDockComponent);
    component = fixture.componentInstance;
    execution = TestBed.inject(ExecutionStore);
    fixture.detectChanges();
  });

  it('renders empty state when no console items exist', () => {
    expect(fixture.nativeElement.textContent).toContain('No activity recorded yet.');
  });

  it('renders request & event rows, expands request details, and emits openInWorkbench', () => {
    const entry = new HistoryEntry({
      id: 'h-1',
      requestId: 'r-1',
      requestName: 'List Items',
      method: 'GET',
      url: 'https://api.example.com/items',
      status: 200,
      statusText: '200 OK',
      durationMs: 18,
      timestamp: '2026-12-29T09:00:00Z',
      sentHeaders: { Accept: '*/*' },
      headers: { 'content-type': 'application/json' },
      body: '{"ok":true}',
    });
    execution.historyEntries.set([entry]);
    execution.logEvent('Workspace', 'Unlocked workspace');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('List Items');
    expect(fixture.nativeElement.textContent).toContain('Unlocked workspace');

    const rowBtn = fixture.nativeElement.querySelector('button.console-row') as HTMLButtonElement;
    rowBtn.click();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Open in Workbench');
    expect(fixture.nativeElement.textContent).toContain('{"ok":true}');

    const opened: HistoryEntry[] = [];
    component.openInWorkbench.subscribe((e) => opened.push(e));
    const openBtn = Array.from(fixture.nativeElement.querySelectorAll('button')).find((b) =>
      (b as HTMLButtonElement).textContent?.includes('Open in Workbench'),
    ) as HTMLButtonElement;
    openBtn.click();
    expect(opened).toHaveLength(1);
    expect(opened[0].id).toBe('h-1');
  });

  it('emits refresh, clear, and closeDock actions', () => {
    execution.logEvent('Workspace', 'Unlocked');
    fixture.detectChanges();

    let refreshes = 0;
    let clears = 0;
    let closes = 0;
    component.refresh.subscribe(() => refreshes++);
    component.clear.subscribe(() => clears++);
    component.closeDock.subscribe(() => closes++);

    const buttons = Array.from(
      fixture.nativeElement.querySelectorAll('.console-toolbar button'),
    ) as HTMLButtonElement[];
    buttons.find((b) => b.textContent?.trim() === 'Refresh')?.click();
    buttons.find((b) => b.textContent?.trim() === 'Clear')?.click();
    (fixture.nativeElement.querySelector('button[aria-label="Close console"]') as HTMLButtonElement).click();

    expect(refreshes).toBe(1);
    expect(clears).toBe(1);
    expect(closes).toBe(1);
  });
});
