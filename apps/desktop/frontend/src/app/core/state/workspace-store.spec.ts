import { TestBed } from '@angular/core/testing';
import { vi } from 'vitest';
import {
  Collection as VaultCollection,
  Environment as VaultEnvironment,
  Manifest,
  Preset as VaultPreset,
  Request as VaultRequest,
  WorkspaceSnapshot,
} from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../api/pendulum-api';
import { createMockPendulumApi } from '../api/pendulum-api.mock';
import { USER_AGENT } from '../version';
import { ExecutionStore } from './execution-store';
import { WorkspaceStore } from './workspace-store';

function makeSnapshot(): WorkspaceSnapshot {
  return new WorkspaceSnapshot({
    path: '/tmp/ws',
    manifest: new Manifest({ workspaceId: 'ws-1', name: 'Demo', schemaVersion: 1 }),
    environments: [
      new VaultEnvironment({
        id: 'env-dev',
        name: 'dev',
        color: 'blue',
        variables: [
          { key: 'baseUrl', value: 'https://api.example.com', secret: false },
          { key: 'scopeVar', value: 'env-val', secret: false },
        ],
      }),
    ],
    globals: [{ key: 'scopeVar', value: 'global-val', secret: false }],
    presets: [
      new VaultPreset({
        id: 'preset-1',
        name: 'smoke',
        env: 'env-dev',
        variables: [{ key: 'scopeVar', value: 'preset-val', secret: false }],
      }),
    ],
    collections: [
      new VaultCollection({
        id: 'col-1',
        name: 'Billing',
        variables: [{ key: 'scopeVar', value: 'col-val', secret: false }],
        headers: [
          { key: 'X-Service', value: 'billing', enabled: true },
          { key: 'X-Override', value: 'from-col', enabled: true },
        ],
        auth: { type: 'bearer', bearerToken: 'col-token' },
      }),
    ],
    requests: [
      new VaultRequest({
        id: 'req-1',
        collectionId: 'col-1',
        name: 'Get Invoice',
        method: 'GET',
        url: '{{baseUrl}}/invoices/:id',
        pathParams: [{ key: 'id', value: 'inv 1', enabled: true }],
        params: [{ key: 'expand', value: 'true', enabled: true }],
        headers: [{ key: 'x-override', value: 'from-req', enabled: true }],
      }),
    ],
  });
}

describe('WorkspaceStore', () => {
  it('hydrates state from applySnapshot and restores local preset selection without dirtying request', async () => {
    const mockApi = createMockPendulumApi({
      listHistory: vi.fn().mockResolvedValue([]),
      getRequestPresets: vi.fn().mockResolvedValue({ 'req-1': 'preset-1' }),
    });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    store.applySnapshot(makeSnapshot());
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(store.locked()).toBe(false);
    expect(store.environments()).toHaveLength(1);
    expect(store.collections()).toHaveLength(1);
    expect(store.presets()).toHaveLength(1);
    expect(store.requests()).toHaveLength(1);
    expect(store.activeRequestId()).toBe('req-1');
    expect(store.activeEnvId()).toBe('env-dev');
    expect(store.activePreset()).toBe('preset-1');
    expect(store.dirty()).toBe(false);

    store.setPreset('none');
    expect(store.activePreset()).toBe('none');
    expect(store.dirty()).toBe(false);
    expect(mockApi.setRequestPreset).toHaveBeenCalledWith('req-1', '');

    store.setPreset('preset-1');
    expect(store.dirty()).toBe(false);
    expect(mockApi.setRequestPreset).toHaveBeenCalledWith('req-1', 'preset-1');
    expect('presetId' in store.buildVaultRequest()).toBe(false);
  });

  it('computes resolveContext, resolvedUrl, inheritedHeaders, and autoHeaders', () => {
    const mockApi = createMockPendulumApi({ listHistory: vi.fn().mockResolvedValue([]) });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    store.applySnapshot(makeSnapshot());

    expect(store.resolvedUrl()).toBe('https://api.example.com/invoices/inv%201?expand=true');
    expect(store.inheritedHeaders()).toEqual([
      { key: 'X-Service', value: 'billing', overridden: false },
      { key: 'X-Override', value: 'from-col', overridden: true },
    ]);
    expect(store.autoHeaders().find((h) => h.key === 'Host')?.value).toBe('api.example.com');
    expect(store.autoHeaders().find((h) => h.key === 'User-Agent')?.value).toBe(USER_AGENT);

    // Opt out of inherited headers
    store.inheritHeaders.set(false);
    expect(store.inheritedHeaders()).toEqual([]);

    // Runtime-only helpers stay readable in the preview URL instead of encoding prose descriptions
    store.params.set([
      { id: 1, key: 'Test', value: '{[randomInt:3:300]}', enabled: true },
      { id: 2, key: 'Tag', value: '{[base64:hello]}', enabled: true },
    ]);
    expect(store.resolvedUrl()).toBe(
      'https://api.example.com/invoices/inv%201?Test={[randomInt:3:300]}&Tag=aGVsbG8%3D',
    );
  });

  it('performs addRequest, saveRequest, duplicateRequest, and deleteRequest via PendulumApi', async () => {
    const mockApi = createMockPendulumApi({
      saveRequest: vi.fn().mockResolvedValue(undefined),
      deleteRequest: vi.fn().mockResolvedValue(undefined),
      listHistory: vi.fn().mockResolvedValue([]),
    });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    store.applySnapshot(makeSnapshot());

    await store.addRequest('col-1');
    expect(store.requests()).toHaveLength(2);
    expect(mockApi.saveRequest).toHaveBeenCalledTimes(1);

    store.setRequestName('Renamed Request');
    await store.saveRequest();
    expect(store.dirty()).toBe(false);
    expect(mockApi.saveRequest).toHaveBeenCalledTimes(2);

    await store.duplicateRequest(store.requests()[1]);
    expect(store.requests()).toHaveLength(3);
    expect(store.requests()[2].name).toBe('Renamed Request (Copy)');

    await store.deleteRequest(store.requests()[2]);
    expect(store.requests()).toHaveLength(2);
    expect(mockApi.deleteRequest).toHaveBeenCalledTimes(1);
  });

  it('lockWorkspace calls api.lock, clears workspace and history state, and sets locked=true', async () => {
    const mockApi = createMockPendulumApi({
      lock: vi.fn().mockResolvedValue(undefined),
      workspaceStatus: vi.fn().mockResolvedValue({
        path: '/tmp/ws',
        initialized: true,
        unlocked: false,
        autoLockInSec: 0,
      }),
      listHistory: vi.fn().mockResolvedValue([]),
    });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    const exec = TestBed.inject(ExecutionStore);
    store.applySnapshot(makeSnapshot());
    expect(store.locked()).toBe(false);

    await store.lockWorkspace();
    expect(mockApi.lock).toHaveBeenCalledTimes(1);
    expect(store.locked()).toBe(true);
    expect(store.requests()).toHaveLength(0);
    expect(store.collections()).toHaveLength(0);
    expect(exec.historyEntries()).toHaveLength(0);
  });

  it('preserves operationId and orphaned on saveRequest and clears both on duplicateRequest', async () => {
    const saved: VaultRequest[] = [];
    const mockApi = createMockPendulumApi({
      saveRequest: vi.fn().mockImplementation(async (req: VaultRequest) => {
        saved.push(req);
      }),
      listHistory: vi.fn().mockResolvedValue([]),
    });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    const snap = makeSnapshot();
    snap.requests = [
      new VaultRequest({
        ...snap.requests[0],
        operationId: 'getInvoice',
        orphaned: true,
      }),
    ];
    store.applySnapshot(snap);

    store.setRequestName('Get Invoice Updated');
    await store.saveRequest();
    expect(saved[0].operationId).toBe('getInvoice');
    expect(saved[0].orphaned).toBe(true);

    await store.duplicateRequest(saved[0]);
    expect(saved[1].operationId).toBe('');
    expect(saved[1].orphaned).toBe(false);
  });

  it('handleAutoLock clears state, sets locked=true, and logs an event', () => {
    const mockApi = createMockPendulumApi({ listHistory: vi.fn().mockResolvedValue([]) });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    const exec = TestBed.inject(ExecutionStore);
    store.applySnapshot(makeSnapshot());
    expect(store.locked()).toBe(false);

    store.handleAutoLock();
    expect(store.locked()).toBe(true);
    expect(store.requests()).toHaveLength(0);
    expect(exec.consoleEvents()[0]?.message).toContain('auto-locked');

    // Calling again when already locked is a no-op.
    const count = exec.consoleEvents().length;
    store.handleAutoLock();
    expect(exec.consoleEvents()).toHaveLength(count);
  });

  it('reloadFromDisk preserves selection and updates fields, and locks on decrypt error', async () => {
    const updated = makeSnapshot();
    updated.requests = [
      new VaultRequest({
        ...updated.requests[0],
        url: '{{baseUrl}}/invoices/:id/v2',
      }),
      new VaultRequest({
        id: 'req-2',
        collectionId: 'col-1',
        name: 'Second',
        method: 'GET',
        url: '{{baseUrl}}/second',
      }),
    ];
    const mockApi = createMockPendulumApi({
      loadWorkspace: vi.fn().mockResolvedValueOnce(updated).mockRejectedValueOnce(new Error('bad password')),
      lock: vi.fn().mockResolvedValue(undefined),
      workspaceFingerprint: vi.fn().mockResolvedValue('fp-1'),
      listHistory: vi.fn().mockResolvedValue([]),
    });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    store.applySnapshot(makeSnapshot());
    expect(store.activeRequestId()).toBe('req-1');

    const res1 = await store.reloadFromDisk();
    expect(res1).toBe('reloaded');
    expect(store.activeRequestId()).toBe('req-1');
    expect(store.url()).toBe('{{baseUrl}}/invoices/:id/v2');
    expect(store.requests()).toHaveLength(2);

    const res2 = await store.reloadFromDisk();
    expect(res2).toBe('locked');
    expect(mockApi.lock).toHaveBeenCalledTimes(1);
    expect(store.locked()).toBe(true);
    expect(store.requests()).toHaveLength(0);
  });

  it('checkExternalDiskChanges auto-reloads when clean and flags externalChangesDetected when dirty', async () => {
    const updated = makeSnapshot();
    updated.requests = [
      new VaultRequest({
        ...updated.requests[0],
        name: 'Get Invoice (Remote)',
      }),
    ];
    const mockApi = createMockPendulumApi({
      workspaceFingerprint: vi
        .fn()
        .mockResolvedValueOnce('fp-1')
        .mockResolvedValueOnce('fp-2')
        .mockResolvedValueOnce('fp-2')
        .mockResolvedValueOnce('fp-3')
        .mockResolvedValueOnce('fp-3'),
      loadWorkspace: vi.fn().mockResolvedValue(updated),
      listHistory: vi.fn().mockResolvedValue([]),
    });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    store.applySnapshot(makeSnapshot());
    await new Promise((resolve) => setTimeout(resolve, 0));

    // Clean + changed fingerprint -> auto-reloads.
    expect(await store.checkExternalDiskChanges()).toBe('reloaded');
    expect(store.activeRequestName()).toBe('Get Invoice (Remote)');
    expect(store.externalChangesDetected()).toBe(false);

    // Dirty + changed fingerprint -> warns without discarding edits.
    store.setRequestName('Local Unsaved Edit');
    expect(store.dirty()).toBe(true);
    expect(await store.checkExternalDiskChanges()).toBe('dirty');
    expect(store.externalChangesDetected()).toBe(true);
    expect(store.activeRequestName()).toBe('Local Unsaved Edit');
  });

  it('fetchGitStatus updates gitStatus when unlocked and skips when locked', async () => {
    const fetched = {
      isRepo: true,
      branch: 'main',
      hasRemote: true,
      ahead: 1,
      behind: 2,
      changes: [],
    };
    const mockApi = createMockPendulumApi({
      gitFetch: vi.fn().mockResolvedValue(fetched),
      listHistory: vi.fn().mockResolvedValue([]),
    });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    // Locked -> skipped
    await store.fetchGitStatus();
    expect(mockApi.gitFetch).not.toHaveBeenCalled();

    store.applySnapshot(makeSnapshot());
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(mockApi.gitFetch).toHaveBeenCalledTimes(1);
    expect(store.gitStatus()?.behind).toBe(2);
    expect(store.gitStatus()?.ahead).toBe(1);
  });

  it('tracks unresolvedTokens across only active request fields and ignores overridden/disabled ones', () => {
    const mockApi = createMockPendulumApi({ listHistory: vi.fn().mockResolvedValue([]) });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    const snap = makeSnapshot();
    snap.collections[0].headers = [
      ...(snap.collections[0].headers ?? []),
      {
        key: 'X-Col-Override',
        value: '{{missingColOverride}}',
        enabled: true,
      },
    ];
    snap.requests[0].headers = [
      ...(snap.requests[0].headers ?? []),
      { key: 'X-Col-Override', value: 'overridden', enabled: true },
      { key: 'X-Disabled', value: '{{missingDisabled}}', enabled: false },
      { key: '   ', value: '{{missingEmptyKey}}', enabled: true },
    ];
    snap.requests[0].params = [
      ...(snap.requests[0].params ?? []),
      { key: 'off', value: '{{missingParamOff}}', enabled: false },
      { key: '', value: '{{missingParamEmptyKey}}', enabled: true },
    ];
    snap.requests[0].body = { mode: 'none', text: '{{missingBodyOff}}' };
    snap.requests[0].auth = { type: 'none', bearerToken: '{{missingAuthOff}}' };
    snap.requests[0].inheritOptOut = { auth: true, headers: false, options: false };
    store.applySnapshot(snap);

    expect(store.unresolvedTokenLabels()).toEqual([]);
    expect(store.hasUnresolvedTokens()).toBe(false);

    // Active unresolved path param, unknown helper, enabled header, bearer auth, and enabled body
    store.setPathParamValue('id', '{{missingPath}}');
    store.url.set('{{baseUrl}}/invoices/:id/{[badHelper]}');
    store.headers.update((rows) => [
      ...rows,
      { id: 999, enabled: true, key: 'X-Active', value: '{{missingHeader}}' },
    ]);
    store.authType.set('bearer');
    store.bearerToken.set('{{missingBearer}}');
    store.bodyEnabled.set(true);
    store.bodyText.set('{"x":"{{missingBody}}"}');

    expect(store.hasUnresolvedTokens()).toBe(true);
    expect(store.unresolvedTokenLabels()).toEqual([
      '{[badHelper]}',
      '{{missingBearer}}',
      '{{missingBody}}',
      '{{missingPath}}',
      '{{missingHeader}}',
    ]);

    // Explicitly defined empty-string variable is resolved
    store.globalVariables.set([
      { id: 1000, key: 'emptyOk', value: '', secret: false, revealed: false },
    ]);
    store.url.set('{{baseUrl}}{{emptyOk}}/invoices/:id');
    store.setPathParamValue('id', '42');
    store.headers.update((rows) => rows.filter((r) => r.key !== 'X-Active'));
    store.authType.set('none');
    store.bodyEnabled.set(false);
    expect(store.hasUnresolvedTokens()).toBe(false);
  });

  it('assigns active request when addCollection(true) is called and moves inactive requests via moveRequestToCollection', async () => {
    const savedReqs: VaultRequest[] = [];
    const mockApi = createMockPendulumApi({
      saveCollection: vi.fn().mockResolvedValue(undefined),
      saveRequest: vi.fn().mockImplementation(async (req: VaultRequest) => {
        savedReqs.push(req);
      }),
      listHistory: vi.fn().mockResolvedValue([]),
    });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    const snap = makeSnapshot();
    const otherReq = new VaultRequest({
      id: 'req-2',
      collectionId: '',
      name: 'Other Request',
      method: 'GET',
      url: 'https://api.example.com/other',
    });
    snap.requests = [...snap.requests, otherReq];
    store.applySnapshot(snap);

    const col = await store.addCollection(true);
    expect(store.activeCollectionId()).toBe(col.id);
    expect(store.requests().find((r) => r.id === 'req-1')?.collectionId).toBe(col.id);
    expect(store.dirty()).toBe(true);

    // Move inactive request directly to the new collection (persists via api.saveRequest)
    await store.moveRequestToCollection(otherReq, col.id);
    expect(store.requests().find((r) => r.id === 'req-2')?.collectionId).toBe(col.id);
    expect(savedReqs).toHaveLength(1);
    expect(savedReqs[0].id).toBe('req-2');
    expect(savedReqs[0].collectionId).toBe(col.id);
  });

  it('clears response display and console events on clearWorkspaceState and empty applySnapshot', () => {
    const mockApi = createMockPendulumApi({ listHistory: vi.fn().mockResolvedValue([]) });
    TestBed.configureTestingModule({
      providers: [{ provide: PendulumApi, useValue: mockApi }],
    });

    const store = TestBed.inject(WorkspaceStore);
    const execution = TestBed.inject(ExecutionStore);
    store.applySnapshot(makeSnapshot());

    execution.responseRawBody.set('{"secret":"value"}');
    execution.responsePrettyBody.set('{\n  "secret": "value"\n}');
    execution.responseStatusCode.set(200);
    execution.sentRequest.set({
      method: 'GET',
      url: 'https://api.example.com',
      headers: { Authorization: 'Bearer tok' },
      body: '',
    });
    execution.logEvent('Request', 'Sent request');

    store.clearWorkspaceState();
    expect(execution.responseRawBody()).toBe('');
    expect(execution.responsePrettyBody()).toBe('');
    expect(execution.responseStatusCode()).toBeNull();
    expect(execution.sentRequest()).toBeNull();
    expect(execution.consoleEvents()).toHaveLength(0);

    // Also verify empty-requests snapshot clears response display
    execution.responseRawBody.set('stale-response');
    const emptySnap = makeSnapshot();
    emptySnap.requests = [];
    store.applySnapshot(emptySnap);
    expect(execution.responseRawBody()).toBe('');
  });
});
