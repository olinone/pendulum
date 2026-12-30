import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import { Entry as HistoryEntry } from '../../../bindings/github.com/olinone/pendulum/internal/history/models';
import { Request as VaultRequest } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../api/pendulum-api';
import { createMockPendulumApi } from '../api/pendulum-api.mock';
import { ExecutionStore } from './execution-store';

describe('ExecutionStore', () => {
  it('executes a request, pretty-prints JSON, sorts headers, and refreshes history', async () => {
    const historyItem = new HistoryEntry({
      id: 'h-1',
      requestId: 'req-1',
      method: 'GET',
      url: 'https://api.example.com/ok',
      status: 200,
      statusText: '200 OK',
      durationMs: 42,
      sizeBytes: 11,
      timestamp: '2026-12-29T09:00:00Z',
    });

    const mockApi = createMockPendulumApi({
      executeRequest: vi.fn().mockResolvedValue({
        status: 200,
        statusText: '200 OK',
        durationMs: 42,
        sizeBytes: 2048,
        body: '{"ok":true}',
        headers: { 'z-header': 'last', 'a-header': 'first' },
        sentRequest: {
          method: 'GET',
          url: 'https://api.example.com/ok',
          headers: { Accept: '*/*' },
          body: '',
        },
      }),
      listHistory: vi.fn().mockResolvedValue([historyItem]),
    });

    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(ExecutionStore);
    const req = new VaultRequest({ id: 'req-1', method: 'GET', url: 'https://api.example.com/ok' });

    await store.executeRequest(req, 'dev', 'none', false);

    expect(store.sending()).toBe(false);
    expect(store.responseStatusCode()).toBe(200);
    expect(store.responseStatus()).toBe('200 OK');
    expect(store.responseTiming()).toBe('42 ms');
    expect(store.responseSize()).toBe('2.0 KB');
    expect(store.responsePrettyBody()).toBe('{\n  "ok": true\n}');
    expect(store.responseHeaders()).toEqual([
      { key: 'a-header', value: 'first' },
      { key: 'z-header', value: 'last' },
    ]);
    expect(store.activeHistoryId()).toBe('h-1');
  });

  it('handles executeRequest failures and logs an error console event', async () => {
    const mockApi = createMockPendulumApi({
      executeRequest: vi.fn().mockRejectedValue(new Error('network down')),
      listHistory: vi.fn().mockResolvedValue([]),
    });

    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(ExecutionStore);
    const req = new VaultRequest({ id: 'req-1', method: 'POST', url: 'https://api.example.com' });

    await store.executeRequest(req, 'dev', 'none', false);

    expect(store.sending()).toBe(false);
    expect(store.responseStatusCode()).toBeNull();
    expect(store.responseStatus()).toBe('Error');
    expect(store.responseRawBody()).toBe('network down');
    expect(store.consoleEvents()[0]?.level).toBe('error');
    expect(store.consoleEvents()[0]?.message).toContain('network down');
  });

  it('selects normal and error history entries', () => {
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: createMockPendulumApi() }],
    });
    const store = TestBed.inject(ExecutionStore);

    store.selectHistoryEntry(
      new HistoryEntry({
        id: 'h-ok',
        requestId: 'r1',
        method: 'GET',
        url: 'https://api.example.com',
        status: 201,
        statusText: '201 Created',
        durationMs: 12,
        sizeBytes: 12,
        body: '{"id":1}',
        headers: { 'content-type': 'application/json' },
      }),
    );
    expect(store.responseStatusCode()).toBe(201);
    expect(store.responsePrettyBody()).toBe('{\n  "id": 1\n}');
    expect(store.sentRequest()?.url).toBe('https://api.example.com');

    store.selectHistoryEntry(
      new HistoryEntry({
        id: 'h-err',
        requestId: 'r1',
        method: 'GET',
        url: 'https://api.example.com',
        durationMs: 5,
        error: 'timeout',
      }),
    );
    expect(store.responseStatusCode()).toBeNull();
    expect(store.responseStatus()).toBe('Error');
    expect(store.responseRawBody()).toBe('timeout');
    expect(store.responseHeaders()).toEqual([]);
  });

  it('parses Set-Cookie headers and maps responseStatusTheme', () => {
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: createMockPendulumApi() }],
    });
    const store = TestBed.inject(ExecutionStore);

    store.responseHeaders.set([
      { key: 'Set-Cookie', value: 'sid=abc; HttpOnly, theme=dark; Path=/' },
    ]);
    expect(store.responseCookies()).toEqual([
      { name: 'sid', value: 'abc', attrs: 'HttpOnly' },
      { name: 'theme', value: 'dark', attrs: 'Path=/' },
    ]);

    store.responseStatusCode.set(200);
    expect(store.responseStatusTheme()).toBe('success');
    store.responseStatusCode.set(302);
    expect(store.responseStatusTheme()).toBe('info');
    store.responseStatusCode.set(404);
    expect(store.responseStatusTheme()).toBe('warning');
    store.responseStatusCode.set(500);
    expect(store.responseStatusTheme()).toBe('danger');
    store.responseStatusCode.set(null);
    store.responseStatus.set('Error');
    expect(store.responseStatusTheme()).toBe('danger');
  });

  it('filters and sorts consoleItems and caps consoleEvents at 200', () => {
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: createMockPendulumApi() }],
    });
    const store = TestBed.inject(ExecutionStore);

    store.historyEntries.set([
      new HistoryEntry({
        id: 'h-1',
        requestId: 'r1',
        requestName: 'List Users',
        method: 'GET',
        url: 'https://api.example.com/users',
        status: 200,
        timestamp: '2026-12-29T09:00:00Z',
      }),
    ]);
    store.logEvent('Workspace', 'Unlocked workspace');

    expect(store.consoleItems().length).toBe(2);
    store.consoleFilter.set('events');
    expect(store.consoleItems().every((i) => i.kind === 'event')).toBe(true);
    store.consoleFilter.set('requests');
    expect(store.consoleItems().every((i) => i.kind === 'request')).toBe(true);
    store.consoleSearch.set('users');
    expect(store.consoleItems()).toHaveLength(1);
    store.consoleSearch.set('nomatch');
    expect(store.consoleItems()).toHaveLength(0);

    for (let i = 0; i < 210; i++) {
      store.logEvent('Request', `event ${i}`);
    }
    expect(store.consoleEvents()).toHaveLength(200);
    expect(store.consoleEvents()[0].message).toBe('event 209');
  });

  it('copyAsCurl preserves tokens and query params when masked, and reveals secrets when unmasked', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });

    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: createMockPendulumApi() }],
    });
    const store = TestBed.inject(ExecutionStore);
    const ctx = {
      envName: 'dev',
      envVars: [
        { key: 'baseUrl', value: 'https://api.example.com', secret: false },
        { key: 'apiKey', value: 'super_secret_123', secret: true },
      ],
      globalVars: [],
    };

    // Masked mode
    await store.copyAsCurl({
      mask: true,
      method: 'POST',
      url: '{{baseUrl}}/users/:id',
      resolvedUrl: 'https://api.example.com/users/42?key=super_secret_123',
      resolveContext: ctx,
      pathParams: [{ key: 'id', value: '42' }],
      params: [{ id: 1, enabled: true, key: 'key', value: '{{apiKey}}' }],
      inheritedHeaders: [],
      headers: [
        { id: 2, enabled: true, key: 'Cookie', value: 'sid=rawcookie' },
        { id: 3, enabled: true, key: 'X-Api-Key', value: '{{apiKey}}' },
      ],
      bearerToken: 'raw_bearer_tok',
      bodyEnabled: true,
      bodyText: '{"token":"{{apiKey}}"}',
    });

    const maskedCurl = writeText.mock.calls[0][0] as string;
    expect(maskedCurl).toContain("curl -X POST '{{baseUrl}}/users/42?key={{apiKey}}'");
    expect(maskedCurl).toContain("Authorization: <REDACTED>");
    expect(maskedCurl).toContain("Cookie: <REDACTED>");
    expect(maskedCurl).toContain("X-Api-Key: {{apiKey}}");
    expect(maskedCurl).toContain('--data-raw \'{"token":"{{apiKey}}"}\'');
    expect(maskedCurl).not.toContain('super_secret_123');
    expect(maskedCurl).not.toContain('raw_bearer_tok');

    // Unmasked mode
    await store.copyAsCurl({
      mask: false,
      method: 'POST',
      url: '{{baseUrl}}/users/:id',
      resolvedUrl: '',
      resolveContext: ctx,
      pathParams: [{ key: 'id', value: '42' }],
      params: [{ id: 1, enabled: true, key: 'key', value: '{{apiKey}}' }],
      inheritedHeaders: [],
      headers: [{ id: 3, enabled: true, key: 'X-Api-Key', value: '{{apiKey}}' }],
      bearerToken: '{{apiKey}}',
      bodyEnabled: true,
      bodyText: '{"token":"{{apiKey}}"}',
    });

    const unmaskedCurl = writeText.mock.calls[1][0] as string;
    expect(unmaskedCurl).toContain("curl -X POST 'https://api.example.com/users/42?key=super_secret_123'");
    expect(unmaskedCurl).toContain("Authorization: Bearer super_secret_123");
    expect(unmaskedCurl).toContain("X-Api-Key: super_secret_123");
    expect(unmaskedCurl).toContain('--data-raw \'{"token":"super_secret_123"}\'');
    expect(unmaskedCurl).not.toContain('••••••••');

    // Basic Auth
    await store.copyAsCurl({
      mask: true,
      method: 'GET',
      url: 'https://api.example.com/me',
      resolvedUrl: '',
      resolveContext: ctx,
      inheritedHeaders: [],
      headers: [],
      auth: {
        type: 'basic',
        bearerToken: '',
        basicUsername: 'alice',
        basicPassword: 'raw_password',
      },
      bodyEnabled: false,
      bodyText: '',
    });
    expect(writeText.mock.calls[2][0]).toContain("-u 'alice:<REDACTED>'");
  });

  it('tracks elapsed time while sending, formats ms/s, and cancels cleanly', async () => {
    let rejectReq!: (err: Error) => void;
    const mockApi = createMockPendulumApi({
      executeRequest: vi.fn().mockImplementation(
        () =>
          new Promise((_resolve, reject) => {
            rejectReq = reject;
          }),
      ),
      cancelRequest: vi.fn().mockImplementation(async () => {
        rejectReq(new Error('context canceled'));
      }),
    });

    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });
    const store = TestBed.inject(ExecutionStore);

    store.sendingElapsedMs.set(420);
    expect(store.formattedElapsed()).toBe('420 ms');
    store.sendingElapsedMs.set(1500);
    expect(store.formattedElapsed()).toBe('1.5 s');

    const req = new VaultRequest({ id: 'req-slow', method: 'GET', url: 'https://api.example.com/slow' });
    const execPromise = store.executeRequest(
      req,
      'dev',
      'none',
      false,
      'https://api.example.com/slow?x=1',
    );
    expect(store.sending()).toBe(true);
    expect(store.sendingMethod()).toBe('GET');
    expect(store.sendingUrl()).toBe('https://api.example.com/slow?x=1');

    await store.cancelActiveRequest();
    await execPromise;

    expect(mockApi.cancelRequest).toHaveBeenCalledTimes(1);
    expect(store.sending()).toBe(false);
    expect(store.canceling()).toBe(false);
    expect(store.responseStatus()).toBe('Canceled');
    expect(store.responseStatusCode()).toBeNull();
    expect(store.consoleEvents()[0]?.message).toContain('canceled');
  });
});
