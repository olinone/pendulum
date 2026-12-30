import { Injectable, computed, inject, signal } from '@angular/core';
import type { Theme } from 'ngx-strata';
import type { Entry as HistoryEntry } from '../../../bindings/github.com/olinone/pendulum/internal/history/models';
import { SentRequestInfo } from '../../../bindings/github.com/olinone/pendulum/internal/runner/models';
import type { Request as VaultRequest } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import {
  ResolveContext,
  TOKEN_REGEX,
  applyPathParams,
  resolveTemplateToken,
} from '../../shared/utils/template-resolver';
import { PendulumApi } from '../api/pendulum-api';
import {
  AuthState,
  ConsoleEvent,
  ConsoleEventCategory,
  ConsoleFilter,
  ConsoleItem,
  InheritedHeaderRow,
  KeyValueRow,
  ResponseTab,
  formatBytes,
  formatTime,
} from './models';

export interface CopyAsCurlOptions {
  mask: boolean;
  method: string;
  url: string;
  resolvedUrl: string;
  resolveContext: ResolveContext;
  pathParams?: { key: string; value: string }[];
  params?: KeyValueRow[];
  inheritedHeaders: InheritedHeaderRow[];
  headers: KeyValueRow[];
  bearerToken?: string;
  auth?: AuthState;
  bodyEnabled: boolean;
  bodyText: string;
}

export type ResponseFormat = 'pretty' | 'raw' | 'table';

@Injectable({ providedIn: 'root' })
export class ExecutionStore {
  private readonly api = inject(PendulumApi);
  private nextEventSeq = 1;
  private elapsedTimer: ReturnType<typeof setInterval> | null = null;

  readonly sending = signal(false);
  readonly sendingElapsedMs = signal<number>(0);
  readonly sendingMethod = signal<string>('');
  readonly sendingUrl = signal<string>('');
  readonly canceling = signal(false);
  readonly historyEntries = signal<HistoryEntry[]>([]);
  readonly activeHistoryId = signal<string>('');

  readonly responseTab = signal<ResponseTab>('body');
  readonly responseFormat = signal<ResponseFormat>('pretty');

  readonly formattedElapsed = computed(() => {
    const ms = this.sendingElapsedMs();
    return ms < 1000 ? `${ms} ms` : `${(ms / 1000).toFixed(1)} s`;
  });
  readonly responseStatusCode = signal<number | null>(null);
  readonly responseStatus = signal<string>('—');
  readonly responseTiming = signal<string>('—');
  readonly responseSize = signal<string>('—');
  readonly responseRawBody = signal<string>('');
  readonly responsePrettyBody = signal<string>('');
  readonly responseHeaders = signal<{ key: string; value: string }[]>([]);
  readonly sentRequest = signal<SentRequestInfo | null>(null);
  readonly curlCopied = signal(false);

  readonly consoleOpen = signal(false);
  readonly consoleHeight = signal(240);
  readonly consoleFilter = signal<ConsoleFilter>('all');
  readonly consoleSearch = signal('');
  readonly expandedConsoleId = signal<string>('');
  readonly consoleEvents = signal<ConsoleEvent[]>([]);

  readonly responseCookies = computed<{ name: string; value: string; attrs: string }[]>(() => {
    const setCookie = this.responseHeaders().find((h) => h.key.toLowerCase() === 'set-cookie');
    if (!setCookie?.value) {
      return [];
    }
    return setCookie.value
      .split(/,(?=\s*[^;=]+=)/)
      .map((raw) => {
        const parts = raw.split(';').map((p) => p.trim());
        const [first, ...rest] = parts;
        const eq = first.indexOf('=');
        return {
          name: eq >= 0 ? first.slice(0, eq) : first,
          value: eq >= 0 ? first.slice(eq + 1) : '',
          attrs: rest.join('; '),
        };
      })
      .filter((c) => c.name);
  });

  readonly responseStatusTheme = computed<Theme | undefined>(() => {
    const code = this.responseStatusCode();
    if (code === null) {
      return this.responseStatus() === 'Error' ? 'danger' : undefined;
    }
    if (code >= 200 && code < 300) {
      return 'success';
    }
    if (code >= 300 && code < 400) {
      return 'info';
    }
    if (code >= 400 && code < 500) {
      return 'warning';
    }
    if (code >= 500) {
      return 'danger';
    }
    return undefined;
  });

  readonly sentRequestHeaders = computed(() => {
    const hdrs = this.sentRequest()?.headers ?? {};
    return Object.entries(hdrs)
      .sort(([a], [b]) => a.localeCompare(b))
      .map(([key, value]) => ({ key, value: value ?? '' }));
  });

  readonly responseDisplayBody = computed(() =>
    this.responseFormat() === 'pretty' ? this.responsePrettyBody() : this.responseRawBody(),
  );

  readonly consoleItems = computed<ConsoleItem[]>(() => {
    const filter = this.consoleFilter();
    const q = this.consoleSearch().trim().toLowerCase();
    const items: ConsoleItem[] = [];

    if (filter === 'all' || filter === 'requests') {
      for (const e of this.historyEntries()) {
        const ts = e.timestamp ? Date.parse(String(e.timestamp)) : 0;
        if (
          q &&
          !e.url.toLowerCase().includes(q) &&
          !e.method.toLowerCase().includes(q) &&
          !(e.requestName || '').toLowerCase().includes(q) &&
          !String(e.status).includes(q) &&
          !(e.error || '').toLowerCase().includes(q)
        ) {
          continue;
        }
        items.push({
          id: e.id,
          kind: 'request',
          timestampMs: Number.isNaN(ts) ? 0 : ts,
          timeLabel: formatTime(ts),
          entry: e,
        });
      }
    }

    if (filter === 'all' || filter === 'events') {
      for (const ev of this.consoleEvents()) {
        if (
          q &&
          !ev.message.toLowerCase().includes(q) &&
          !ev.category.toLowerCase().includes(q)
        ) {
          continue;
        }
        items.push({
          id: ev.id,
          kind: 'event',
          timestampMs: ev.timestampMs,
          timeLabel: ev.timeLabel,
          event: ev,
        });
      }
    }

    return items.sort((a, b) => b.timestampMs - a.timestampMs);
  });

  historyForRequest(requestId: string): HistoryEntry[] {
    if (!requestId) {
      return [];
    }
    return this.historyEntries().filter((e) => e.requestId === requestId);
  }

  async refreshHistory(
    locked: boolean,
    activeRequestId = '',
    autoSelect = false,
  ): Promise<void> {
    if (locked) {
      return;
    }
    try {
      const entries = await this.api.listHistory();
      this.historyEntries.set(entries ?? []);
      if (autoSelect && activeRequestId && !this.activeHistoryId()) {
        const latest = this.historyForRequest(activeRequestId)[0];
        if (latest) {
          this.selectHistoryEntry(latest);
        }
      }
    } catch {
    }
  }

  clearResponseDisplay(): void {
    this.activeHistoryId.set('');
    this.responseStatusCode.set(null);
    this.responseStatus.set('—');
    this.responseTiming.set('—');
    this.responseSize.set('—');
    this.responseRawBody.set('');
    this.responsePrettyBody.set('');
    this.responseHeaders.set([]);
    this.sentRequest.set(null);
  }

  clearHistoryState(): void {
    this.historyEntries.set([]);
    this.activeHistoryId.set('');
  }

  selectHistoryEntry(entry: HistoryEntry): void {
    this.activeHistoryId.set(entry.id);
    if (entry.error) {
      this.responseStatusCode.set(null);
      this.responseStatus.set('Error');
      this.responseTiming.set(`${entry.durationMs} ms`);
      this.responseSize.set('—');
      this.responseRawBody.set(entry.error);
      this.responsePrettyBody.set(entry.error);
      this.responseHeaders.set([]);
    } else {
      this.responseStatusCode.set(entry.status);
      this.responseStatus.set(entry.statusText || String(entry.status));
      this.responseTiming.set(`${entry.durationMs} ms`);
      this.responseSize.set(formatBytes(entry.sizeBytes));
      this.responseRawBody.set(entry.body || '');
      try {
        const parsed = JSON.parse(entry.body || '');
        this.responsePrettyBody.set(JSON.stringify(parsed, null, 2));
      } catch {
        this.responsePrettyBody.set(entry.body || '');
      }
      const hdrs = Object.entries(entry.headers ?? {})
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([key, value]) => ({ key, value: value ?? '' }));
      this.responseHeaders.set(hdrs);
    }

    if (entry.sentHeaders || entry.sentBody || entry.url) {
      this.sentRequest.set(
        new SentRequestInfo({
          method: entry.method,
          url: entry.url,
          headers: entry.sentHeaders ?? {},
          body: entry.sentBody ?? '',
        }),
      );
    } else {
      this.sentRequest.set(null);
    }
  }

  async executeRequest(
    req: VaultRequest,
    activeEnvId: string,
    activePresetId: string,
    locked: boolean,
    displayUrl?: string,
  ): Promise<void> {
    if (this.sending() || locked) {
      return;
    }
    this.sending.set(true);
    this.canceling.set(false);
    this.sendingMethod.set(req.method || 'GET');
    this.sendingUrl.set(displayUrl || req.url || '');
    this.sendingElapsedMs.set(0);
    this.responseStatus.set('Sending...');
    const startedAt = Date.now();
    this.stopElapsedTimer();
    this.elapsedTimer = setInterval(() => {
      this.sendingElapsedMs.set(Math.max(0, Date.now() - startedAt));
    }, 50);
    try {
      const resp = await this.api.executeRequest(req, activeEnvId, activePresetId);
      if (resp) {
        this.responseStatusCode.set(resp.status);
        this.responseStatus.set(resp.statusText || String(resp.status));
        this.responseTiming.set(`${resp.durationMs} ms`);
        this.responseSize.set(formatBytes(resp.sizeBytes));
        this.responseRawBody.set(resp.body);
        try {
          const parsed = JSON.parse(resp.body);
          this.responsePrettyBody.set(JSON.stringify(parsed, null, 2));
        } catch {
          this.responsePrettyBody.set(resp.body);
        }
        const hdrs = Object.entries(resp.headers ?? {})
          .sort(([a], [b]) => a.localeCompare(b))
          .map(([key, value]) => ({ key, value: value ?? '' }));
        this.responseHeaders.set(hdrs);
        this.sentRequest.set(resp.sentRequest ?? null);
        this.activeHistoryId.set('');
        await this.refreshHistory(locked, req.id);
        const newest = this.historyForRequest(req.id)[0];
        if (newest) {
          this.activeHistoryId.set(newest.id);
        }
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      const isCanceled =
        this.canceling() ||
        msg.toLowerCase().includes('context canceled') ||
        msg.toLowerCase().includes('request canceled');
      this.sendingElapsedMs.set(Math.max(0, Date.now() - startedAt));
      if (isCanceled) {
        this.responseStatusCode.set(null);
        this.responseStatus.set('Canceled');
        this.responseTiming.set(this.formattedElapsed());
        this.responseSize.set('—');
        this.responseRawBody.set('');
        this.responsePrettyBody.set('');
        this.responseHeaders.set([]);
        this.sentRequest.set(null);
        this.activeHistoryId.set('');
        this.logEvent('Request', `${req.method} ${req.url} canceled`);
      } else {
        this.responseStatusCode.set(null);
        this.responseStatus.set('Error');
        this.responseTiming.set('—');
        this.responseSize.set('—');
        this.responseRawBody.set(msg);
        this.responsePrettyBody.set(msg);
        this.responseHeaders.set([]);
        this.sentRequest.set(null);
        this.logEvent('Request', `${req.method} ${req.url} failed: ${msg}`, 'error');
        this.activeHistoryId.set('');
        await this.refreshHistory(locked, req.id);
        const newest = this.historyForRequest(req.id)[0];
        if (newest) {
          this.activeHistoryId.set(newest.id);
        }
      }
    } finally {
      this.stopElapsedTimer();
      this.sending.set(false);
      this.canceling.set(false);
    }
  }

  async cancelActiveRequest(): Promise<void> {
    if (!this.sending() || this.canceling()) {
      return;
    }
    this.canceling.set(true);
    try {
      await this.api.cancelRequest();
    } catch {
      this.canceling.set(false);
    }
  }

  private stopElapsedTimer(): void {
    if (this.elapsedTimer !== null) {
      clearInterval(this.elapsedTimer);
      this.elapsedTimer = null;
    }
  }

  async clearPersistedHistory(): Promise<void> {
    await this.api.clearHistory();
    this.historyEntries.set([]);
    this.activeHistoryId.set('');
  }

  async saveResponseToFile(): Promise<void> {
    const body = this.responseDisplayBody();
    if (!body) {
      return;
    }
    const trimmed = body.trim();
    const isJson = trimmed.startsWith('{') || trimmed.startsWith('[');
    const defaultName = isJson ? 'response.json' : 'response.txt';
    try {
      const savedPath = await this.api.saveResponseFile(defaultName, body);
      if (savedPath) {
        this.logEvent('Request', `Saved response to ${savedPath}`);
      }
    } catch {
      // Fallback for browser preview outside Wails.
      const blob = new Blob([body], {
        type: isJson ? 'application/json;charset=utf-8' : 'text/plain;charset=utf-8',
      });
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = defaultName;
      a.click();
      URL.revokeObjectURL(url);
    }
  }

  async copyResponseBody(): Promise<void> {
    const body = this.responseDisplayBody();
    if (!body) {
      return;
    }
    try {
      await navigator.clipboard.writeText(body);
      this.logEvent('Request', 'Copied response body to clipboard');
    } catch {
    }
  }

  async copyAsCurl(opts: CopyAsCurlOptions): Promise<void> {
    const mask = opts.mask;
    const sent = this.sentRequest();
    const method = sent?.method || opts.method;
    const ctx = opts.resolveContext;
    const resolveStr = (input: string) =>
      input.replace(new RegExp(TOKEN_REGEX.source, 'g'), (match) => {
        const res = resolveTemplateToken(match, ctx, !mask);
        return res.found ? res.value : match;
      });

    const isTemplate = (s: string) => s.includes('{{') || s.includes('{[');
    let targetUrl: string;
    const rawBase = opts.url || sent?.url || '';
    if (mask) {
      let base = rawBase;
      if (opts.pathParams?.length && base) {
        const qIdx = base.indexOf('?');
        const pathPart = qIdx >= 0 ? base.slice(0, qIdx) : base;
        const queryPart = qIdx >= 0 ? base.slice(qIdx) : '';
        const ppMap = new Map(
          opts.pathParams.filter((pp) => pp.value).map((pp) => [pp.key, pp.value]),
        );
        const replaced = pathPart.replace(
          /\{\{[^}]*\}\}|\{\[[^\]]*\]\}|\/:([a-zA-Z_][a-zA-Z0-9_-]*)|\{([a-zA-Z_][a-zA-Z0-9_-]*)\}/g,
          (match, colonName, braceName) => {
            if (colonName && ppMap.has(colonName)) {
              const val = ppMap.get(colonName)!;
              return `/${isTemplate(val) ? val : encodeURIComponent(val)}`;
            }
            if (braceName && ppMap.has(braceName)) {
              const val = ppMap.get(braceName)!;
              return isTemplate(val) ? val : encodeURIComponent(val);
            }
            return match;
          },
        );
        base = `${replaced}${queryPart}`;
      }
      const activeParams = (opts.params ?? []).filter((p) => p.enabled && p.key.trim() !== '');
      if (activeParams.length > 0) {
        const qs = activeParams
          .map((p) => {
            const k = isTemplate(p.key) ? p.key : encodeURIComponent(p.key);
            const v = isTemplate(p.value) ? p.value : encodeURIComponent(p.value);
            return `${k}=${v}`;
          })
          .join('&');
        const sep = base.includes('?') ? '&' : '?';
        base = `${base}${sep}${qs}`;
      }
      targetUrl = base;
    } else if (opts.url) {
      const ppValues: Record<string, string> = {};
      for (const pp of opts.pathParams ?? []) {
        const val = resolveStr(pp.value);
        if (val) {
          ppValues[pp.key] = val;
        }
      }
      let base = applyPathParams(resolveStr(opts.url), ppValues);
      const activeParams = (opts.params ?? []).filter((p) => p.enabled && p.key.trim() !== '');
      if (activeParams.length > 0) {
        const qs = activeParams
          .map(
            (p) =>
              `${encodeURIComponent(resolveStr(p.key))}=${encodeURIComponent(resolveStr(p.value))}`,
          )
          .join('&');
        const sep = base.includes('?') ? '&' : '?';
        base = `${base}${sep}${qs}`;
      }
      targetUrl = base;
    } else {
      targetUrl = opts.resolvedUrl || sent?.url || '';
    }
    const auth = opts.auth;
    const parts: string[] = [`curl -X ${method} '${targetUrl.replace(/'/g, "'\\''")}'`];

    const hdrs: Record<string, string> = {};
    for (const h of opts.inheritedHeaders) {
      if (!h.overridden) {
        hdrs[mask ? h.key : resolveStr(h.key)] = mask ? h.value : resolveStr(h.value);
      }
    }
    for (const h of opts.headers) {
      if (h.enabled && h.key.trim()) {
        hdrs[mask ? h.key : resolveStr(h.key)] = mask ? h.value : resolveStr(h.value);
      }
    }
    const effectiveBearer =
      auth?.type === 'bearer' ? auth.bearerToken : !auth ? opts.bearerToken || '' : '';
    if (effectiveBearer) {
      if (mask) {
        hdrs['Authorization'] = effectiveBearer.includes('{{')
          ? `Bearer ${effectiveBearer}`
          : 'Bearer <REDACTED>';
      } else {
        hdrs['Authorization'] = `Bearer ${resolveStr(effectiveBearer)}`;
      }
    } else if (auth?.type === 'basic' && (auth.basicUsername || auth.basicPassword)) {
      const u = mask ? auth.basicUsername : resolveStr(auth.basicUsername);
      const p = mask
        ? auth.basicPassword.includes('{{')
          ? auth.basicPassword
          : '<REDACTED>'
        : resolveStr(auth.basicPassword);
      const creds = `${u}:${p}`;
      parts.push(`-u '${creds.replace(/'/g, "'\\''")}'`);
    }

    for (const [k, v] of Object.entries(hdrs)) {
      const lk = k.toLowerCase();
      const val =
        mask && (lk === 'authorization' || lk === 'cookie') && !v.includes('{{')
          ? '<REDACTED>'
          : v;
      parts.push(`-H '${k}: ${val.replace(/'/g, "'\\''")}'`);
    }

    if (opts.bodyEnabled && opts.bodyText) {
      const bodyOut = mask ? opts.bodyText : resolveStr(opts.bodyText);
      parts.push(`--data-raw '${bodyOut.replace(/'/g, "'\\''")}'`);
    }
    try {
      await navigator.clipboard.writeText(parts.join(' \\\n  '));
      this.curlCopied.set(true);
      this.logEvent('Request', `Copied cURL (${mask ? 'masked' : 'resolved'})`);
      setTimeout(() => this.curlCopied.set(false), 1500);
    } catch {
    }
  }

  logEvent(
    category: ConsoleEventCategory,
    message: string,
    level: 'info' | 'error' = 'info',
  ): void {
    const now = Date.now();
    const id =
      typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function'
        ? `ev-${crypto.randomUUID().slice(0, 8)}`
        : `ev-${now.toString(36)}-${this.nextEventSeq++}`;
    const ev: ConsoleEvent = {
      id,
      timestampMs: now,
      timeLabel: formatTime(now),
      category,
      level,
      message,
    };
    this.consoleEvents.update((list) => [ev, ...list].slice(0, 200));
  }

  clearConsoleEvents(): void {
    this.consoleEvents.set([]);
  }

  toggleConsole(locked: boolean): void {
    this.consoleOpen.update((open) => !open);
    if (this.consoleOpen()) {
      void this.refreshHistory(locked);
    }
  }

  toggleConsoleRow(id: string): void {
    this.expandedConsoleId.update((cur) => (cur === id ? '' : id));
  }
}
