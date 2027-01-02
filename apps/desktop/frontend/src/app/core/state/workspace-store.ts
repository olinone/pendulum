import { Injectable, computed, inject, signal } from '@angular/core';
import type { Entry as HistoryEntry } from '../../../bindings/github.com/olinone/pendulum/internal/history/models';
import type { WorkspaceEntry } from '../../../bindings/github.com/olinone/pendulum/internal/registry/models';
import {
  AuthConfig,
  BodyConfig,
  Collection as VaultCollection,
  Environment as VaultEnvironment,
  GitStatus,
  InheritOptOut,
  KeyValue as VaultKeyValue,
  Preset as VaultPreset,
  Request as VaultRequest,
  TLSConfig,
  Variable as VaultVariable,
  WorkspaceCounts,
  WorkspaceSnapshot,
} from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import type { KvRow } from '../../shared/ui/kv-editor/kv-editor';
import {
  ResolveContext,
  ResolvedToken,
  TOKEN_REGEX,
  applyPathParams,
  extractPathParamNames,
  resolveTemplateToken,
} from '../../shared/utils/template-resolver';
import { PendulumApi } from '../api/pendulum-api';
import { USER_AGENT } from '../version';
import { ExecutionStore } from './execution-store';
import { PluginStore } from './plugin-store';
import {
  AuthState,
  AuthType,
  CollectionItem,
  DrawerMode,
  EnvironmentItem,
  HTTP_METHODS,
  HttpMethod,
  InheritedHeaderRow,
  KeyValueRow,
  PresetItem,
  VarRow,
  authConfigToState,
  authStateToConfig,
  emptyAuthState,
} from './models';

@Injectable({ providedIn: 'root' })
export class WorkspaceStore {
  private readonly api = inject(PendulumApi);
  private readonly execution = inject(ExecutionStore);
  private readonly plugins = inject(PluginStore);
  private nextId = 100;
  private saveTimer: ReturnType<typeof setTimeout> | null = null;
  private gitFetchInFlight = false;
  private gitStatusGen = 0;

  readonly locked = signal(true);
  readonly workspaceInitialized = signal(false);
  readonly workspaceCounts = signal<WorkspaceCounts | null>(null);
  readonly workspaceIsGitRepo = signal(false);
  readonly workspaceGitBranch = signal('');
  readonly encryptPresetDescriptions = signal(false);
  readonly dirty = signal(false);
  readonly externalChangesDetected = signal(false);
  readonly gitStatus = signal<GitStatus | null>(null);
  readonly varsVersion = signal(0);
  private lastDiskFingerprint = '';

  readonly workspaces = signal<WorkspaceEntry[]>([]);
  readonly activeWorkspacePath = signal<string>('');

  readonly collections = signal<CollectionItem[]>([]);
  readonly requests = signal<VaultRequest[]>([]);
  readonly environments = signal<EnvironmentItem[]>([]);
  readonly globalVariables = signal<VarRow[]>([]);
  readonly presets = signal<PresetItem[]>([]);

  readonly activeRequestId = signal<string>('');
  readonly activeRequestOperationId = signal<string>('');
  readonly activeRequestOrphanedFlag = signal<boolean>(false);
  readonly activeCollectionId = signal<string>('');
  readonly activeRequestName = signal<string>('');
  readonly activeEnvId = signal<string>('');
  readonly editingEnvId = signal<string>('');
  readonly editingPresetId = signal<string>('');
  readonly editingCollectionId = signal<string>('');
  readonly activePreset = signal<string>('none');
  readonly requestPresets = signal<Record<string, string>>({});
  private presetLoadGen = 0;

  readonly method = signal<HttpMethod>('GET');
  readonly url = signal('');
  readonly authType = signal<AuthType>('none');
  readonly bearerToken = signal('');
  readonly basicUsername = signal('');
  readonly basicPassword = signal('');
  readonly bodyEnabled = signal(false);
  readonly bodyMode = signal<'json' | 'raw'>('json');
  readonly bodyText = signal('');
  readonly timeoutMs = signal<string>('');
  readonly insecureSkipVerify = signal(false);
  readonly customCaPath = signal('');
  readonly inheritHeaders = signal(true);
  readonly inheritAuth = signal(true);
  readonly inheritOptions = signal(true);
  readonly pathParamValues = signal<Record<string, string>>({});
  readonly params = signal<KeyValueRow[]>([]);
  readonly headers = signal<KeyValueRow[]>([]);

  readonly activeWorkspaceName = computed(() => {
    const path = this.activeWorkspacePath();
    return this.workspaces().find((w) => w.path === path)?.name || 'Workspace';
  });

  readonly activeCollection = computed(
    () => this.collections().find((c) => c.id === this.activeCollectionId()) ?? null,
  );

  readonly activeRequestOrphaned = computed(
    () => !!this.requests().find((r) => r.id === this.activeRequestId())?.orphaned,
  );

  readonly editingCollection = computed(
    () =>
      this.collections().find((c) => c.id === this.editingCollectionId()) ??
      this.collections()[0] ??
      null,
  );

  readonly activeEnv = computed(
    () =>
      this.environments().find((e) => e.id === this.activeEnvId()) ??
      this.environments()[0] ??
      null,
  );

  readonly editingEnv = computed(
    () =>
      this.environments().find((e) => e.id === this.editingEnvId()) ??
      this.environments()[0] ??
      null,
  );

  readonly editingPreset = computed(
    () =>
      this.presets().find((p) => p.id === this.editingPresetId()) ??
      this.presets()[0] ??
      null,
  );

  readonly activePresetItem = computed<PresetItem | null>(() =>
    this.activePreset() !== 'none'
      ? (this.presets().find((p) => p.id === this.activePreset()) ?? null)
      : null,
  );

  readonly presetOverrideEnv = computed<EnvironmentItem | null>(() => {
    const p = this.activePresetItem();
    if (!p?.envOverride) {
      return null;
    }
    return this.envById(p.envOverride);
  });

  readonly activeRequestHistory = computed<HistoryEntry[]>(() =>
    this.execution.historyForRequest(this.activeRequestId()),
  );

  readonly activeHistoryEntry = computed<HistoryEntry | null>(() => {
    const id = this.execution.activeHistoryId();
    if (!id) {
      return null;
    }
    return this.activeRequestHistory().find((e) => e.id === id) ?? null;
  });

  readonly inheritedHeaders = computed<InheritedHeaderRow[]>(() => {
    this.varsVersion();
    const col = this.activeCollection();
    if (!col || !this.inheritHeaders()) {
      return [];
    }
    const reqHeaderKeys = new Set(
      this.headers()
        .filter((h) => h.enabled && h.key.trim() !== '')
        .map((h) => h.key.trim().toLowerCase()),
    );
    return col.headers
      .filter((h) => h.enabled && h.key.trim() !== '')
      .map((h) => ({
        key: h.key,
        value: h.value,
        overridden: reqHeaderKeys.has(h.key.trim().toLowerCase()),
      }));
  });

  readonly resolveContext = computed<ResolveContext>(() => {
    this.varsVersion();
    const activeP = this.activePresetItem();
    const activeCol = this.activeCollection();
    const effectiveEnv =
      (activeP?.envOverride ? this.envById(activeP.envOverride) : null) ?? this.activeEnv();

    return {
      envName: effectiveEnv?.name ?? 'none',
      envVars: effectiveEnv?.variables ?? [],
      collectionName: activeCol?.name,
      collectionVars: activeCol?.variables,
      presetName: activeP?.name,
      presetVars: activeP?.variables,
      globalVars: this.globalVariables(),
      externalHelpers: this.plugins.externalHelpers(),
    };
  });

  readonly requestAuth = computed<AuthState>(() => ({
    type: this.authType(),
    bearerToken: this.bearerToken(),
    basicUsername: this.basicUsername(),
    basicPassword: this.basicPassword(),
  }));

  readonly effectiveAuth = computed<AuthState>(() => {
    const col = this.activeCollection();
    if (col && this.inheritAuth()) {
      return col.auth;
    }
    return this.requestAuth();
  });

  readonly referencedTokens = computed<ResolvedToken[]>(() => {
    this.varsVersion();
    const ctx = this.resolveContext();
    const auth = this.effectiveAuth();
    const authSources: string[] = [];
    if (auth.type === 'bearer') {
      authSources.push(auth.bearerToken);
    } else if (auth.type === 'basic') {
      authSources.push(auth.basicUsername, auth.basicPassword);
    }
    const sources: string[] = [
      this.url(),
      ...authSources,
      this.bodyEnabled() ? this.bodyText() : '',
      ...this.activePathParams().map((p) => p.value),
      ...this.params()
        .filter((p) => p.enabled && p.key.trim() !== '')
        .flatMap((p) => [p.key, p.value]),
      ...this.inheritedHeaders()
        .filter((h) => !h.overridden)
        .flatMap((h) => [h.key, h.value]),
      ...this.headers()
        .filter((h) => h.enabled && h.key.trim() !== '')
        .flatMap((h) => [h.key, h.value]),
    ];

    const seen = new Set<string>();
    const out: ResolvedToken[] = [];
    for (const src of sources) {
      if (!src) {
        continue;
      }
      const regex = new RegExp(TOKEN_REGEX.source, 'g');
      let match: RegExpExecArray | null;
      while ((match = regex.exec(src)) !== null) {
        const raw = match[0];
        if (seen.has(raw)) {
          continue;
        }
        seen.add(raw);
        out.push(resolveTemplateToken(raw, ctx));
      }
    }
    return out;
  });

  readonly unresolvedTokens = computed<ResolvedToken[]>(() =>
    this.referencedTokens().filter((t) => !t.found),
  );

  readonly hasUnresolvedTokens = computed<boolean>(() => this.unresolvedTokens().length > 0);

  readonly unresolvedTokenLabels = computed<string[]>(() =>
    this.unresolvedTokens().map((t) =>
      t.kind === 'helper' ? `{[${t.name}]}` : `{{${t.name}}}`,
    ),
  );

  readonly activePathParams = computed<{ key: string; value: string }[]>(() =>
    extractPathParamNames(this.url()).map((key) => ({
      key,
      value: this.pathParamValues()[key] ?? '',
    })),
  );

  readonly resolvedUrl = computed<string>(() => {
    this.varsVersion();
    const ctx = this.resolveContext();
    const resolveStr = (input: string) =>
      input.replace(new RegExp(TOKEN_REGEX.source, 'g'), (match) => {
        const res = resolveTemplateToken(match, ctx);
        return res.found && !res.runtimeOnly ? res.value : match;
      });
    const encodeParamPart = (input: string) => {
      const regex = new RegExp(TOKEN_REGEX.source, 'g');
      let out = '';
      let lastIndex = 0;
      let match: RegExpExecArray | null;
      while ((match = regex.exec(input)) !== null) {
        if (match.index > lastIndex) {
          out += encodeURIComponent(input.slice(lastIndex, match.index));
        }
        const res = resolveTemplateToken(match[0], ctx);
        out += res.found && !res.runtimeOnly ? encodeURIComponent(res.value) : match[0];
        lastIndex = regex.lastIndex;
      }
      if (lastIndex < input.length) {
        out += encodeURIComponent(input.slice(lastIndex));
      }
      return out;
    };

    const resolvedPathMap: Record<string, string> = {};
    for (const pp of this.activePathParams()) {
      const val = resolveStr(pp.value);
      if (val) {
        resolvedPathMap[pp.key] = val;
      }
    }
    const base = applyPathParams(resolveStr(this.url()), resolvedPathMap);
    const activeParams = this.params().filter((p) => p.enabled && p.key.trim() !== '');
    if (activeParams.length === 0) {
      return base;
    }
    const qs = activeParams
      .map((p) => `${encodeParamPart(p.key)}=${encodeParamPart(p.value)}`)
      .join('&');
    const sep = base.includes('?') ? '&' : '?';
    return `${base}${sep}${qs}`;
  });

  readonly autoHeaders = computed<InheritedHeaderRow[]>(() => {
    this.varsVersion();
    const explicitKeys = new Set<string>();
    for (const h of this.inheritedHeaders()) {
      explicitKeys.add(h.key.trim().toLowerCase());
    }
    for (const h of this.headers()) {
      if (h.enabled && h.key.trim() !== '') {
        explicitKeys.add(h.key.trim().toLowerCase());
      }
    }

    const out: InheritedHeaderRow[] = [];
    const rawUrl = this.resolvedUrl().trim();
    if (rawUrl) {
      try {
        const parsed = new URL(rawUrl);
        if (parsed.host) {
          out.push({
            key: 'Host',
            value: parsed.host,
            overridden: explicitKeys.has('host'),
          });
        }
      } catch {
        // URL may still be incomplete while typing.
      }
    }

    out.push(
      { key: 'User-Agent', value: USER_AGENT, overridden: explicitKeys.has('user-agent') },
      { key: 'Accept', value: '*/*', overridden: explicitKeys.has('accept') },
      {
        key: 'Accept-Encoding',
        value: 'gzip',
        overridden: explicitKeys.has('accept-encoding'),
      },
    );

    if (this.bodyEnabled() && this.bodyText().length > 0) {
      if (this.bodyMode() === 'json') {
        out.push({
          key: 'Content-Type',
          value: 'application/json',
          overridden: explicitKeys.has('content-type'),
        });
      }
      out.push({
        key: 'Content-Length',
        value: '<calculated on send>',
        overridden: explicitKeys.has('content-length'),
      });
    }

    return out;
  });

  readonly activeParamCount = computed(
    () =>
      this.activePathParams().length +
      this.params().filter((p) => p.key.trim() !== '' || p.value.trim() !== '').length,
  );

  readonly activeHeaderCount = computed(() => {
    const own = this.headers().filter(
      (h) => h.enabled && (h.key.trim() !== '' || h.value.trim() !== ''),
    ).length;
    const inherited = this.inheritedHeaders().filter((h) => !h.overridden).length;
    const auto = this.autoHeaders().filter((h) => !h.overridden).length;
    return own + inherited + auto;
  });

  newEntityId(prefix: string): string {
    if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
      return `${prefix}-${crypto.randomUUID().slice(0, 8)}`;
    }
    return `${prefix}-${Date.now().toString(36)}-${this.nextId++}`;
  }

  private toKeyValueRows(rows: KvRow[]): KeyValueRow[] {
    return rows.map((r) => ({
      id: typeof r.id === 'number' ? r.id : this.nextId++,
      enabled: r.enabled ?? true,
      key: r.key,
      value: r.value,
    }));
  }

  private toVarRows(rows: KvRow[]): VarRow[] {
    return rows.map((r) => ({
      id: typeof r.id === 'number' ? r.id : this.nextId++,
      key: r.key,
      value: r.value,
      secret: !!r.secret,
      revealed: false,
    }));
  }

  envById(id: string): EnvironmentItem | null {
    return this.environments().find((e) => e.id === id) ?? null;
  }

  requestsInCollection(collectionId: string): VaultRequest[] {
    return this.requests().filter((r) => r.collectionId === collectionId);
  }

  ungroupedRequests(): VaultRequest[] {
    const colIds = new Set(this.collections().map((c) => c.id));
    return this.requests().filter((r) => !r.collectionId || !colIds.has(r.collectionId));
  }

  async initWorkspaceState(): Promise<void> {
    try {
      await this.refreshWorkspaces();
      const status = await this.api.workspaceStatus();
      this.activeWorkspacePath.set(status.path);
      this.workspaceInitialized.set(status.initialized);
      this.workspaceCounts.set(status.counts ?? null);
      this.workspaceIsGitRepo.set(!!status.isGitRepo);
      this.workspaceGitBranch.set(status.gitBranch || '');
      if (status.unlocked) {
        const snap = await this.api.loadWorkspace();
        if (snap) {
          this.applySnapshot(snap);
          return;
        }
      }
      this.locked.set(true);
    } catch {
      this.locked.set(false);
    }
  }

  async refreshGitStatus(): Promise<void> {
    if (this.locked()) {
      this.gitStatus.set(null);
      return;
    }
    const gen = ++this.gitStatusGen;
    try {
      const st = await this.api.gitStatus();
      if (!this.locked() && gen === this.gitStatusGen && st && typeof st.isRepo === 'boolean') {
        this.gitStatus.set(st);
      }
    } catch {
    }
  }

  async fetchGitStatus(): Promise<void> {
    if (this.locked() || this.gitFetchInFlight) {
      return;
    }
    const gen = ++this.gitStatusGen;
    this.gitFetchInFlight = true;
    try {
      const st = await this.api.gitFetch();
      if (!this.locked() && gen === this.gitStatusGen && st && typeof st.isRepo === 'boolean') {
        this.gitStatus.set(st);
      }
    } catch {
    } finally {
      this.gitFetchInFlight = false;
    }
  }

  async syncDiskFingerprint(options?: { skipGitRefresh?: boolean }): Promise<void> {
    if (this.locked()) {
      return;
    }
    try {
      const fp = await this.api.workspaceFingerprint();
      if (typeof fp === 'string' && fp) {
        this.lastDiskFingerprint = fp;
        this.externalChangesDetected.set(false);
      }
    } catch {
    }
    if (!options?.skipGitRefresh) {
      void this.refreshGitStatus();
    }
  }

  async reloadFromDisk(): Promise<'reloaded' | 'locked' | 'error'> {
    if (this.locked()) {
      return 'locked';
    }
    try {
      const snap = await this.api.loadWorkspace();
      if (!snap) {
        return 'error';
      }
      this.applySnapshot(snap, { preserveSelection: true });
      this.externalChangesDetected.set(false);
      this.execution.logEvent('Workspace', 'Reloaded workspace from disk');
      return 'reloaded';
    } catch {
      try {
        await this.api.lock();
      } catch {
      }
      this.clearWorkspaceState();
      this.locked.set(true);
      this.execution.logEvent(
        'Workspace',
        'Workspace changed on disk and could not be decrypted. Unlock with the updated password.',
        'error',
      );
      return 'locked';
    }
  }

  async checkExternalDiskChanges(): Promise<'unchanged' | 'reloaded' | 'dirty' | 'locked'> {
    if (this.locked()) {
      return 'unchanged';
    }
    let fp: string;
    try {
      const next = await this.api.workspaceFingerprint();
      if (typeof next !== 'string' || !next) {
        return 'unchanged';
      }
      fp = next;
    } catch {
      return 'unchanged';
    }
    if (!this.lastDiskFingerprint || fp === this.lastDiskFingerprint) {
      this.lastDiskFingerprint = fp;
      return 'unchanged';
    }
    if (this.dirty()) {
      if (!this.externalChangesDetected()) {
        this.externalChangesDetected.set(true);
        this.execution.logEvent(
          'Workspace',
          'Workspace files changed on disk. Save or reload to sync.',
        );
      }
      return 'dirty';
    }
    const res = await this.reloadFromDisk();
    return res === 'locked' ? 'locked' : 'reloaded';
  }

  async refreshWorkspaces(): Promise<void> {
    try {
      const list = await this.api.listWorkspaces();
      this.workspaces.set(list ?? []);
    } catch {
    }
  }

  applySnapshot(snap: WorkspaceSnapshot, options?: { preserveSelection?: boolean }): void {
    const preserve = !!options?.preserveSelection;
    const prevEnvId = preserve ? this.activeEnvId() : '';
    const prevEditEnvId = preserve ? this.editingEnvId() : '';
    const prevEditPresetId = preserve ? this.editingPresetId() : '';
    const prevEditColId = preserve ? this.editingCollectionId() : '';
    const prevReqId = preserve ? this.activeRequestId() : '';

    this.locked.set(false);
    this.encryptPresetDescriptions.set(!!snap.manifest?.settings?.encryptPresetDescriptions);

    const envs: EnvironmentItem[] = (snap.environments ?? []).map((e) => ({
      id: e.id,
      name: e.name,
      color: e.color || 'neutral',
      variables: (e.variables ?? []).map((v) => ({
        id: this.nextId++,
        key: v.key,
        value: v.value,
        secret: !!v.secret,
        revealed: false,
      })),
    }));
    this.environments.set(envs);
    if (envs.length > 0) {
      const nextActiveEnv = envs.some((e) => e.id === prevEnvId)
        ? prevEnvId
        : envs.some((e) => e.id === this.activeEnvId())
          ? this.activeEnvId()
          : envs[0].id;
      this.activeEnvId.set(nextActiveEnv);
      const nextEditEnv = envs.some((e) => e.id === prevEditEnvId)
        ? prevEditEnvId
        : envs.some((e) => e.id === this.editingEnvId())
          ? this.editingEnvId()
          : nextActiveEnv;
      this.editingEnvId.set(nextEditEnv);
    } else {
      this.activeEnvId.set('');
      this.editingEnvId.set('');
    }

    this.globalVariables.set(
      (snap.globals ?? []).map((v) => ({
        id: this.nextId++,
        key: v.key,
        value: v.value,
        secret: !!v.secret,
        revealed: false,
      })),
    );

    const ps: PresetItem[] = (snap.presets ?? []).map((p) => ({
      id: p.id,
      name: p.name,
      description: p.description || '',
      envOverride: p.env || '',
      variables: (p.variables ?? []).map((v) => ({
        id: this.nextId++,
        key: v.key,
        value: v.value,
        secret: !!v.secret,
        revealed: false,
      })),
    }));
    this.presets.set(ps);
    if (ps.length > 0) {
      this.editingPresetId.set(
        preserve && ps.some((p) => p.id === prevEditPresetId) ? prevEditPresetId : ps[0].id,
      );
    } else {
      this.editingPresetId.set('');
    }

    const cols: CollectionItem[] = (snap.collections ?? []).map((c) => ({
      id: c.id,
      name: c.name,
      variables: (c.variables ?? []).map((v) => ({
        id: this.nextId++,
        key: v.key,
        value: v.value,
        secret: !!v.secret,
        revealed: false,
      })),
      headers: (c.headers ?? []).map((h) => ({
        id: this.nextId++,
        enabled: h.enabled,
        key: h.key,
        value: h.value,
      })),
      auth: authConfigToState(c.auth),
      timeoutMs: c.timeoutMs ? String(c.timeoutMs) : '',
      insecureSkipVerify: !!c.tls?.insecureSkipVerify,
      customCaPath: c.tls?.customCaPath || '',
      source: c.source ?? null,
    }));
    this.collections.set(cols);
    if (cols.length > 0) {
      const nextEditCol =
        preserve && cols.some((c) => c.id === prevEditColId)
          ? prevEditColId
          : cols.some((c) => c.id === this.editingCollectionId())
            ? this.editingCollectionId()
            : cols[0].id;
      this.editingCollectionId.set(nextEditCol);
    } else {
      this.editingCollectionId.set('');
    }

    const reqs = snap.requests ?? [];
    this.requests.set(reqs);

    const targetReq =
      (preserve && prevReqId ? reqs.find((r) => r.id === prevReqId) : undefined) ?? reqs[0];
    if (targetReq) {
      this.selectRequest(targetReq);
    } else {
      this.activeRequestId.set('');
      this.activeRequestOperationId.set('');
      this.activeRequestOrphanedFlag.set(false);
      this.activeCollectionId.set('');
      this.activeRequestName.set('');
      this.method.set('GET');
      this.url.set('');
      this.activePreset.set('none');
      this.bearerToken.set('');
      this.bodyEnabled.set(false);
      this.bodyMode.set('json');
      this.bodyText.set('');
      this.inheritHeaders.set(true);
      this.inheritAuth.set(true);
      this.inheritOptions.set(true);
      this.pathParamValues.set({});
      this.params.set([]);
      this.headers.set([]);
      this.execution.clearResponseDisplay();
    }

    this.dirty.set(false);
    this.externalChangesDetected.set(false);
    this.varsVersion.update((n) => n + 1);
    if (!preserve) {
      void this.syncDiskFingerprint({ skipGitRefresh: true });
      void this.fetchGitStatus();
    } else {
      void this.syncDiskFingerprint();
    }
    void this.execution.refreshHistory(this.locked(), this.activeRequestId(), true);
    void this.loadLocalRequestPresets();
  }

  private async loadLocalRequestPresets(): Promise<void> {
    if (this.locked()) {
      return;
    }
    const gen = ++this.presetLoadGen;
    const reqAtStart = this.activeRequestId();
    try {
      const map = await this.api.getRequestPresets();
      if (gen !== this.presetLoadGen || this.locked()) {
        return;
      }
      const next: Record<string, string> = {};
      for (const [k, v] of Object.entries(map ?? {})) {
        if (typeof v === 'string' && v) {
          next[k] = v;
        }
      }
      this.requestPresets.set(next);
      if (reqAtStart && this.activeRequestId() === reqAtStart) {
        const saved = next[reqAtStart];
        const valid = saved && this.presets().some((p) => p.id === saved) ? saved : 'none';
        this.activePreset.set(valid);
        this.varsVersion.update((n) => n + 1);
      }
    } catch {
    }
  }

  clearWorkspaceState(): void {
    if (this.saveTimer) {
      clearTimeout(this.saveTimer);
      this.saveTimer = null;
    }
    this.lastDiskFingerprint = '';
    this.externalChangesDetected.set(false);
    this.encryptPresetDescriptions.set(false);
    this.gitStatus.set(null);
    this.environments.set([]);
    this.globalVariables.set([]);
    this.presets.set([]);
    this.collections.set([]);
    this.editingCollectionId.set('');
    this.requests.set([]);
    this.execution.clearHistoryState();
    this.execution.clearResponseDisplay();
    this.execution.clearConsoleEvents();
    this.activeRequestId.set('');
    this.activeRequestOperationId.set('');
    this.activeRequestOrphanedFlag.set(false);
    this.activeEnvId.set('');
    this.editingEnvId.set('');
    this.activePreset.set('none');
    this.requestPresets.set({});
    this.presetLoadGen++;
    this.url.set('');
    this.authType.set('none');
    this.bearerToken.set('');
    this.basicUsername.set('');
    this.basicPassword.set('');
    this.bodyText.set('');
    this.pathParamValues.set({});
    this.params.set([]);
    this.headers.set([]);
  }

  async switchWorkspace(path: string): Promise<void> {
    if (!path || path === this.activeWorkspacePath()) {
      return;
    }
    const name = this.workspaces().find((w) => w.path === path)?.name || path;
    this.clearWorkspaceState();
    const status = await this.api.switchWorkspace(path);
    this.activeWorkspacePath.set(status.path);
    this.workspaceInitialized.set(status.initialized);
    this.workspaceCounts.set(status.counts ?? null);
    this.workspaceIsGitRepo.set(!!status.isGitRepo);
    this.workspaceGitBranch.set(status.gitBranch || '');
    this.locked.set(true);
    this.execution.logEvent('Workspace', `Switched workspace to "${name}"`);
  }

  async deleteWorkspace(path: string): Promise<void> {
    const status = await this.api.deleteWorkspace(path);
    this.clearWorkspaceState();
    await this.refreshWorkspaces();
    this.activeWorkspacePath.set(status.path);
    this.workspaceInitialized.set(status.initialized);
    this.workspaceCounts.set(status.counts ?? null);
    this.workspaceIsGitRepo.set(!!status.isGitRepo);
    this.workspaceGitBranch.set(status.gitBranch || '');
    this.locked.set(true);
  }

  async lockWorkspace(): Promise<void> {
    if (this.locked()) {
      return;
    }
    await this.api.lock();
    this.clearWorkspaceState();
    const status = await this.api.workspaceStatus();
    this.workspaceInitialized.set(status.initialized);
    this.workspaceCounts.set(status.counts ?? null);
    this.workspaceIsGitRepo.set(!!status.isGitRepo);
    this.workspaceGitBranch.set(status.gitBranch || '');
    this.locked.set(true);
    this.execution.logEvent('Workspace', 'Locked workspace');
  }

  handleAutoLock(): void {
    if (this.locked()) {
      return;
    }
    this.workspaceCounts.set(
      new WorkspaceCounts({
        requests: this.requests().length,
        collections: this.collections().length,
        environments: this.environments().length,
        presets: this.presets().length,
      }),
    );
    const gs = this.gitStatus();
    this.workspaceIsGitRepo.set(!!gs?.isRepo);
    this.workspaceGitBranch.set(gs?.branch || '');
    this.clearWorkspaceState();
    this.locked.set(true);
    this.execution.logEvent('Workspace', 'Workspace auto-locked due to inactivity');
  }

  selectRequest(req: VaultRequest): void {
    this.activeRequestId.set(req.id);
    this.activeRequestOperationId.set(req.operationId || '');
    this.activeRequestOrphanedFlag.set(!!req.orphaned);
    this.activeCollectionId.set(req.collectionId || '');
    this.activeRequestName.set(req.name);
    this.method.set((req.method as HttpMethod) || 'GET');
    this.url.set(req.url || '');
    const savedPreset = this.requestPresets()[req.id];
    const validPreset =
      savedPreset && this.presets().some((p) => p.id === savedPreset) ? savedPreset : 'none';
    this.activePreset.set(validPreset);
    const auth = authConfigToState(req.auth);
    this.authType.set(auth.type);
    this.bearerToken.set(auth.bearerToken);
    this.basicUsername.set(auth.basicUsername);
    this.basicPassword.set(auth.basicPassword);
    this.bodyEnabled.set(!!req.body?.mode && req.body.mode !== 'none');
    this.bodyMode.set(req.body?.mode === 'raw' ? 'raw' : 'json');
    this.bodyText.set(req.body?.text || '');
    this.timeoutMs.set(req.timeoutMs ? String(req.timeoutMs) : '');
    this.insecureSkipVerify.set(!!req.tls?.insecureSkipVerify);
    this.customCaPath.set(req.tls?.customCaPath || '');
    this.inheritHeaders.set(!req.inheritOptOut?.headers);
    this.inheritAuth.set(!req.inheritOptOut?.auth && auth.type === 'none');
    this.inheritOptions.set(!req.inheritOptOut?.options);
    const ppMap: Record<string, string> = {};
    for (const pp of req.pathParams ?? []) {
      if (pp.key) {
        ppMap[pp.key] = pp.value || '';
      }
    }
    this.pathParamValues.set(ppMap);
    this.params.set(
      (req.params ?? []).map((p) => ({
        id: this.nextId++,
        enabled: p.enabled,
        key: p.key,
        value: p.value,
      })),
    );
    this.headers.set(
      (req.headers ?? []).map((h) => ({
        id: this.nextId++,
        enabled: h.enabled,
        key: h.key,
        value: h.value,
      })),
    );
    this.dirty.set(false);
    const latest = this.execution.historyEntries().find((e) => e.requestId === req.id);
    if (latest) {
      this.execution.selectHistoryEntry(latest);
    } else {
      this.execution.clearResponseDisplay();
    }
  }

  async addRequest(collectionId = ''): Promise<void> {
    const id = this.newEntityId('req');
    const req = new VaultRequest({
      id,
      collectionId,
      name: `Request ${this.requests().length + 1}`,
      method: 'GET',
      url: '',
      params: [],
      headers: [],
      auth: new AuthConfig({ type: 'none' }),
      body: new BodyConfig({ mode: 'none', text: '' }),
      tls: new TLSConfig({}),
    });
    this.requests.update((list) => [...list, req]);
    this.selectRequest(req);
    if (!this.locked()) {
      await this.api.saveRequest(req);
      void this.syncDiskFingerprint();
    }
    this.execution.logEvent('Request', `Created request "${req.name}"`);
  }

  async duplicateRequest(req: VaultRequest): Promise<void> {
    const id = this.newEntityId('req');
    const copy = new VaultRequest({
      ...req,
      id,
      operationId: '',
      orphaned: false,
      name: `${req.name} (Copy)`,
      params: (req.params ?? []).map((p) => new VaultKeyValue({ ...p })),
      headers: (req.headers ?? []).map((h) => new VaultKeyValue({ ...h })),
      auth: new AuthConfig({ ...(req.auth ?? { type: 'none' }) }),
      body: new BodyConfig({ ...(req.body ?? { mode: 'none', text: '' }) }),
      tls: new TLSConfig({ ...(req.tls ?? {}) }),
      inheritOptOut: new InheritOptOut({ ...(req.inheritOptOut ?? {}) }),
    });
    this.requests.update((list) => [...list, copy]);
    this.selectRequest(copy);
    if (!this.locked()) {
      await this.api.saveRequest(copy);
      void this.syncDiskFingerprint();
    }
    this.execution.logEvent('Request', `Duplicated "${req.name}"`);
  }

  async deleteRequest(req: VaultRequest): Promise<void> {
    const remaining = this.requests().filter((r) => r.id !== req.id);
    this.requests.set(remaining);
    if (this.activeRequestId() === req.id) {
      if (remaining.length > 0) {
        this.selectRequest(remaining[0]);
      } else {
        this.activeRequestId.set('');
        this.activeRequestOperationId.set('');
        this.activeRequestOrphanedFlag.set(false);
        this.url.set('');
        this.bodyText.set('');
        this.params.set([]);
        this.headers.set([]);
      }
    }
    if (!this.locked()) {
      await this.api.deleteRequest(req.id);
      void this.syncDiskFingerprint();
    }
    this.execution.logEvent('Request', `Deleted request "${req.name}"`);
  }

  buildVaultRequest(): VaultRequest {
    return new VaultRequest({
      id: this.activeRequestId(),
      collectionId: this.activeCollectionId(),
      operationId: this.activeRequestOperationId(),
      orphaned: this.activeRequestOrphanedFlag(),
      name: this.activeRequestName(),
      method: this.method(),
      url: this.url(),
      pathParams: this.activePathParams().map(
        (pp) => new VaultKeyValue({ key: pp.key, value: pp.value, enabled: true }),
      ),
      params: this.params()
        .filter((p) => p.key.trim() !== '' || p.value.trim() !== '')
        .map((p) => new VaultKeyValue({ key: p.key, value: p.value, enabled: p.enabled })),
      headers: this.headers()
        .filter((h) => h.key.trim() !== '' || h.value.trim() !== '')
        .map((h) => new VaultKeyValue({ key: h.key, value: h.value, enabled: h.enabled })),
      auth: new AuthConfig(
        this.activeCollection() && this.inheritAuth()
          ? { type: 'none' }
          : authStateToConfig(this.requestAuth()),
      ),
      body: new BodyConfig({
        mode: this.bodyEnabled() ? this.bodyMode() : 'none',
        text: this.bodyText(),
      }),
      timeoutMs: Number(this.timeoutMs()) > 0 ? Number(this.timeoutMs()) : 0,
      tls: new TLSConfig({
        insecureSkipVerify: this.insecureSkipVerify(),
        customCaPath: this.customCaPath().trim(),
      }),
      inheritOptOut: new InheritOptOut({
        headers: !this.inheritHeaders(),
        auth: !this.inheritAuth(),
        options: !this.inheritOptions(),
      }),
    });
  }

  async saveRequest(): Promise<void> {
    if (!this.activeRequestId()) {
      this.activeRequestId.set(this.newEntityId('req'));
      this.activeRequestName.set(this.url() || `Request ${this.requests().length + 1}`);
    }
    const built = this.buildVaultRequest();
    this.requests.update((list) => {
      const exists = list.some((r) => r.id === built.id);
      return exists ? list.map((r) => (r.id === built.id ? built : r)) : [...list, built];
    });
    this.dirty.set(false);
    if (this.locked()) {
      return;
    }
    try {
      await this.api.saveRequest(built);
      void this.syncDiskFingerprint();
      this.execution.logEvent('Request', `Saved "${built.name}" (${built.method})`);
    } catch {
    }
  }

  async addCollection(assignActiveRequest = false): Promise<CollectionItem> {
    const id = this.newEntityId('col');
    const col: CollectionItem = {
      id,
      name: `Collection ${this.collections().length + 1}`,
      variables: [],
      headers: [],
      auth: emptyAuthState(),
      timeoutMs: '',
      insecureSkipVerify: false,
      customCaPath: '',
    };
    this.collections.update((list) => [...list, col]);
    this.editingCollectionId.set(id);
    if (assignActiveRequest && this.activeRequestId()) {
      this.setRequestCollection(id);
    }
    await this.saveCollectionToDisk(col);
    this.execution.logEvent('Collection', `Created collection "${col.name}"`);
    return col;
  }

  async moveRequestToCollection(req: VaultRequest, collectionId: string): Promise<void> {
    if ((req.collectionId || '') === collectionId) {
      return;
    }
    if (req.id === this.activeRequestId()) {
      this.setRequestCollection(collectionId);
      return;
    }
    const updated = new VaultRequest({ ...req, collectionId });
    this.requests.update((list) => list.map((r) => (r.id === req.id ? updated : r)));
    if (!this.locked()) {
      await this.api.saveRequest(updated);
      void this.syncDiskFingerprint();
    }
    const targetName = collectionId
      ? this.collections().find((c) => c.id === collectionId)?.name || 'collection'
      : 'Ungrouped';
    this.execution.logEvent('Request', `Moved "${req.name}" to "${targetName}"`);
  }

  async deleteCollection(collectionId: string): Promise<boolean> {
    const col = this.collections().find((c) => c.id === collectionId);
    if (!col) {
      return false;
    }
    this.collections.update((list) => list.filter((c) => c.id !== collectionId));
    this.requests.update((list) =>
      list.map((r) => (r.collectionId === collectionId ? { ...r, collectionId: '' } : r)),
    );
    if (this.activeCollectionId() === collectionId) {
      this.activeCollectionId.set('');
    }
    let becameEmpty = false;
    if (this.editingCollectionId() === collectionId) {
      const remaining = this.collections();
      this.editingCollectionId.set(remaining[0]?.id ?? '');
      becameEmpty = remaining.length === 0;
    }
    if (!this.locked()) {
      await this.api.deleteCollection(collectionId);
      void this.syncDiskFingerprint();
    }
    this.execution.logEvent('Collection', `Deleted collection "${col.name}"`);
    return becameEmpty;
  }

  addEnvironment(): void {
    const id = this.newEntityId('env');
    const name = `env-${this.environments().length + 1}`;
    const created: EnvironmentItem = { id, name, color: 'blue', variables: [] };
    this.environments.update((list) => [...list, created]);
    this.editingEnvId.set(id);
    void this.saveEnvironmentToDisk(created);
    this.execution.logEvent('Env', `Created environment "${created.name}"`);
  }

  deleteEditingEnvironment(): void {
    const current = this.editingEnv();
    if (!current || this.environments().length <= 1) {
      return;
    }
    const remaining = this.environments().filter((e) => e.id !== current.id);
    this.environments.set(remaining);
    const fallbackId = remaining[0].id;
    this.editingEnvId.set(fallbackId);
    if (this.activeEnvId() === current.id) {
      this.activeEnvId.set(fallbackId);
    }
    void this.api.deleteEnvironment(current.id);
    void this.syncDiskFingerprint();
    this.execution.logEvent('Env', `Deleted environment "${current.name}"`);
  }

  addPreset(): void {
    const id = this.newEntityId('preset');
    const name = `preset-${this.presets().length + 1}`;
    const created: PresetItem = {
      id,
      name,
      description: '',
      envOverride: '',
      variables: [],
    };
    this.presets.update((list) => [...list, created]);
    this.editingPresetId.set(id);
    void this.savePresetToDisk(created);
    this.execution.logEvent('Preset', `Created preset "${created.name}"`);
  }

  duplicatePreset(p: PresetItem): void {
    const id = this.newEntityId('preset');
    const copy: PresetItem = {
      id,
      name: `${p.name} (Copy)`,
      description: p.description,
      envOverride: p.envOverride,
      variables: p.variables.map((v) => ({
        ...v,
        id: this.nextId++,
        revealed: false,
      })),
    };
    this.presets.update((list) => [...list, copy]);
    this.editingPresetId.set(id);
    void this.savePresetToDisk(copy);
    this.execution.logEvent('Preset', `Duplicated preset "${p.name}"`);
  }

  deletePresetById(presetId: string): boolean {
    const remaining = this.presets().filter((p) => p.id !== presetId);
    this.presets.set(remaining);
    let becameEmpty = false;
    if (this.editingPresetId() === presetId) {
      this.editingPresetId.set(remaining[0]?.id ?? '');
      becameEmpty = remaining.length === 0;
    }
    if (this.activePreset() === presetId) {
      this.activePreset.set('none');
    }
    this.requestPresets.update((prev) => {
      const next: Record<string, string> = {};
      for (const [reqId, pId] of Object.entries(prev)) {
        if (pId !== presetId) {
          next[reqId] = pId;
        }
      }
      return next;
    });
    void this.api.deletePreset(presetId);
    void this.syncDiskFingerprint();
    this.execution.logEvent('Preset', `Deleted preset`);
    return becameEmpty;
  }

  markDirty(): void {
    this.dirty.set(true);
    this.varsVersion.update((n) => n + 1);
  }

  bumpVars(drawer: DrawerMode, envDrawerTab: 'environments' | 'globals'): void {
    this.varsVersion.update((n) => n + 1);
    this.schedulePersistVars(drawer, envDrawerTab);
  }

  schedulePersistVars(drawer: DrawerMode, envDrawerTab: 'environments' | 'globals'): void {
    if (this.locked()) {
      return;
    }
    if (this.saveTimer) {
      clearTimeout(this.saveTimer);
    }
    this.saveTimer = setTimeout(() => {
      void this.persistDrawerData(drawer, envDrawerTab);
    }, 250);
  }

  async persistDrawerData(
    mode: DrawerMode,
    envDrawerTab: 'environments' | 'globals',
  ): Promise<void> {
    if (this.locked()) {
      return;
    }
    if (mode === 'env') {
      if (envDrawerTab === 'environments') {
        const env = this.editingEnv();
        if (env) {
          await this.saveEnvironmentToDisk(env);
        }
      } else {
        await this.saveGlobalsToDisk();
      }
    } else if (mode === 'preset') {
      const p = this.editingPreset();
      if (p) {
        await this.savePresetToDisk(p);
      }
    } else if (mode === 'collection') {
      const col = this.editingCollection();
      if (col) {
        await this.saveCollectionToDisk(col);
      }
    }
  }

  private async saveCollectionToDisk(col: CollectionItem): Promise<void> {
    if (this.locked()) {
      return;
    }
    try {
      await this.api.saveCollection(
        new VaultCollection({
          id: col.id,
          name: col.name,
          variables: col.variables
            .filter((v) => v.key.trim() !== '' || v.value.trim() !== '')
            .map((v) => new VaultVariable({ key: v.key, value: v.value, secret: v.secret })),
          headers: col.headers
            .filter((h) => h.key.trim() !== '' || h.value.trim() !== '')
            .map((h) => new VaultKeyValue({ key: h.key, value: h.value, enabled: h.enabled })),
          auth: new AuthConfig(authStateToConfig(col.auth)),
          timeoutMs: Number(col.timeoutMs) > 0 ? Number(col.timeoutMs) : 0,
          tls: new TLSConfig({
            insecureSkipVerify: col.insecureSkipVerify,
            customCaPath: col.customCaPath.trim(),
          }),
          source: col.source ?? null,
        }),
      );
      void this.syncDiskFingerprint();
    } catch {
    }
  }

  private async saveEnvironmentToDisk(env: EnvironmentItem): Promise<void> {
    if (this.locked()) {
      return;
    }
    try {
      await this.api.saveEnvironment(
        new VaultEnvironment({
          id: env.id,
          name: env.name,
          color: env.color,
          variables: env.variables
            .filter((v) => v.key.trim() !== '' || v.value.trim() !== '')
            .map((v) => new VaultVariable({ key: v.key, value: v.value, secret: v.secret })),
        }),
      );
      void this.syncDiskFingerprint();
    } catch {
    }
  }

  private async saveGlobalsToDisk(): Promise<void> {
    if (this.locked()) {
      return;
    }
    try {
      await this.api.saveGlobals(
        this.globalVariables()
          .filter((v) => v.key.trim() !== '' || v.value.trim() !== '')
          .map((v) => new VaultVariable({ key: v.key, value: v.value, secret: v.secret })),
      );
      void this.syncDiskFingerprint();
    } catch {
    }
  }

  private async savePresetToDisk(p: PresetItem): Promise<void> {
    if (this.locked()) {
      return;
    }
    try {
      await this.api.savePreset(
        new VaultPreset({
          id: p.id,
          name: p.name,
          description: p.description,
          env: p.envOverride,
          variables: p.variables
            .filter((v) => v.key.trim() !== '' || v.value.trim() !== '')
            .map((v) => new VaultVariable({ key: v.key, value: v.value, secret: v.secret })),
        }),
      );
      void this.syncDiskFingerprint();
    } catch {
    }
  }

  setRequestName(name: string): void {
    this.activeRequestName.set(name);
    const id = this.activeRequestId();
    if (id) {
      this.requests.update((list) => list.map((r) => (r.id === id ? { ...r, name } : r)));
    }
    this.markDirty();
  }

  setMethod(value: unknown): void {
    if (typeof value === 'string' && HTTP_METHODS.includes(value as HttpMethod)) {
      this.method.set(value as HttpMethod);
      this.markDirty();
    }
  }

  setPreset(value: unknown): void {
    if (typeof value !== 'string') {
      return;
    }
    this.presetLoadGen++;
    this.activePreset.set(value);
    this.varsVersion.update((n) => n + 1);
    const reqId = this.activeRequestId();
    if (reqId) {
      this.requestPresets.update((prev) => {
        const next = { ...prev };
        if (!value || value === 'none') {
          delete next[reqId];
        } else {
          next[reqId] = value;
        }
        return next;
      });
      if (!this.locked()) {
        void this.api.setRequestPreset(reqId, value === 'none' ? '' : value);
      }
    }
  }

  setRequestCollection(value: unknown): void {
    if (typeof value !== 'string') {
      return;
    }
    this.activeCollectionId.set(value);
    const id = this.activeRequestId();
    if (id) {
      this.requests.update((list) =>
        list.map((r) => (r.id === id ? { ...r, collectionId: value } : r)),
      );
    }
    this.markDirty();
  }

  setEditingEnvColor(color: string): void {
    const env = this.editingEnv();
    if (!env) {
      return;
    }
    const updated: EnvironmentItem = { ...env, color };
    this.environments.update((list) => list.map((e) => (e.id === env.id ? updated : e)));
    void this.saveEnvironmentToDisk(updated);
  }

  setPresetEnvOverride(value: unknown): void {
    if (typeof value !== 'string') {
      return;
    }
    const p = this.editingPreset();
    if (!p) {
      return;
    }
    const updated: PresetItem = { ...p, envOverride: value };
    this.presets.update((list) => list.map((item) => (item.id === p.id ? updated : item)));
    void this.savePresetToDisk(updated);
  }

  setPathParamValue(key: string, value: string): void {
    this.pathParamValues.update((map) => ({ ...map, [key]: value }));
    this.markDirty();
  }

  setParams(rows: KvRow[]): void {
    this.params.set(this.toKeyValueRows(rows));
    this.markDirty();
  }

  setHeaders(rows: KvRow[]): void {
    this.headers.set(this.toKeyValueRows(rows));
    this.markDirty();
  }

  setEditingEnvVars(rows: KvRow[]): void {
    const env = this.editingEnv();
    if (!env) {
      return;
    }
    const updated: EnvironmentItem = { ...env, variables: this.toVarRows(rows) };
    this.environments.update((list) => list.map((e) => (e.id === env.id ? updated : e)));
    this.bumpVars('env', 'environments');
  }

  setGlobalVars(rows: KvRow[]): void {
    this.globalVariables.set(this.toVarRows(rows));
    this.bumpVars('env', 'globals');
  }

  setEditingPresetVars(rows: KvRow[]): void {
    const p = this.editingPreset();
    if (!p) {
      return;
    }
    const updated: PresetItem = { ...p, variables: this.toVarRows(rows) };
    this.presets.update((list) => list.map((item) => (item.id === p.id ? updated : item)));
    this.bumpVars('preset', 'environments');
  }

  setEditingCollectionVars(rows: KvRow[]): void {
    const col = this.editingCollection();
    if (!col) {
      return;
    }
    const updated: CollectionItem = { ...col, variables: this.toVarRows(rows) };
    this.collections.update((list) => list.map((c) => (c.id === col.id ? updated : c)));
    this.bumpVars('collection', 'environments');
  }

  setEditingCollectionHeaders(rows: KvRow[]): void {
    const col = this.editingCollection();
    if (!col) {
      return;
    }
    const updated: CollectionItem = { ...col, headers: this.toKeyValueRows(rows) };
    this.collections.update((list) => list.map((c) => (c.id === col.id ? updated : c)));
    this.bumpVars('collection', 'environments');
  }
}
