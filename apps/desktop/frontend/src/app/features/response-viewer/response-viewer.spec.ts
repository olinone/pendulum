import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { Entry as HistoryEntry } from '../../../bindings/github.com/olinone/pendulum/internal/history/models';
import { SentRequestInfo } from '../../../bindings/github.com/olinone/pendulum/internal/runner/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../core/api/pendulum-api.mock';
import { ExecutionStore } from '../../core/state/execution-store';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { ResponseViewerComponent } from './response-viewer';

describe('ResponseViewerComponent', () => {
  let fixture: ComponentFixture<ResponseViewerComponent>;
  let component: ResponseViewerComponent;
  let execution: ExecutionStore;
  let mockApi: PendulumApi;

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
    mockApi = createMockPendulumApi();
    await TestBed.configureTestingModule({
      imports: [ResponseViewerComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: mockApi },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(ResponseViewerComponent);
    component = fixture.componentInstance;
    execution = TestBed.inject(ExecutionStore);
    fixture.detectChanges();
  });

  it('shows empty state initially, then spinner, live timer, and Cancel while sending', () => {
    expect(fixture.nativeElement.textContent).toContain('No response yet');
    expect(fixture.nativeElement.querySelector('st-message-state')).toBeTruthy();

    const cancelSpy = vi.spyOn(execution, 'cancelActiveRequest').mockResolvedValue(undefined);
    execution.sending.set(true);
    execution.sendingMethod.set('GET');
    execution.sendingUrl.set('https://api.example.com/slow');
    execution.sendingElapsedMs.set(1300);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('st-spinner')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('Sending request…');
    expect(fixture.nativeElement.textContent).toContain('1.3 s');
    expect(fixture.nativeElement.textContent).toContain('https://api.example.com/slow');

    const cancelBtn = Array.from(fixture.nativeElement.querySelectorAll('button')).find((b) =>
      (b as HTMLButtonElement).textContent?.includes('Cancel'),
    ) as HTMLButtonElement;
    cancelBtn.click();
    expect(cancelSpy).toHaveBeenCalledTimes(1);
  });

  it('displays status, timing, size, tabs, and Table format view', () => {
    const workspace = TestBed.inject(WorkspaceStore);
    workspace.activeRequestId.set('req-1');
    execution.historyEntries.set([
      new HistoryEntry({
        id: 'h-1',
        requestId: 'req-1',
        method: 'GET',
        url: 'https://api.example.com/hello',
        status: 200,
        statusText: '200 OK',
        durationMs: 34,
        sizeBytes: 1229,
        timestamp: new Date().toISOString(),
      }),
    ]);
    execution.activeHistoryId.set('h-1');
    execution.responseStatusCode.set(200);
    execution.responseStatus.set('200 OK');
    execution.responseTiming.set('34 ms');
    execution.responseSize.set('1.2 KB');
    execution.responseRawBody.set('{"hello":"world"}');
    execution.responsePrettyBody.set('{\n  "hello": "world"\n}');
    execution.responseHeaders.set([
      { key: 'Content-Type', value: 'application/json' },
      { key: 'Set-Cookie', value: 'sid=xyz; HttpOnly' },
    ]);
    execution.sentRequest.set(
      new SentRequestInfo({
        method: 'GET',
        url: 'https://api.example.com/hello',
        headers: { Accept: '*/*' },
        body: '',
      }),
    );
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('200 OK');
    expect(fixture.nativeElement.textContent).toContain('34 ms');
    expect(fixture.nativeElement.textContent).toContain('1.2 KB');
    expect(fixture.nativeElement.textContent).toContain('Table');

    execution.responseFormat.set('table');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('app-response-table')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('hello');
    expect(fixture.nativeElement.textContent).toContain('world');

    execution.responseTab.set('headers');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Content-Type');
    expect(fixture.nativeElement.textContent).toContain('application/json');

    execution.responseTab.set('cookies');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('sid');
    expect(fixture.nativeElement.textContent).toContain('HttpOnly');

    execution.responseTab.set('request');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('https://api.example.com/hello');
    expect(fixture.nativeElement.textContent).toContain('Accept');
  });

  it('exposes copyAsCurl output emitter', () => {
    let copied = 0;
    component.copyAsCurl.subscribe(() => copied++);
    component.copyAsCurl.emit();
    expect(copied).toBe(1);
  });
});
