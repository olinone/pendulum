export type ScopeKind =
  | 'preset'
  | 'collection'
  | 'env'
  | 'global'
  | 'helper'
  | 'external'
  | 'unresolved';

export interface ExternalHelperDef {
  name: string;
  pluginId: string;
  pluginName: string;
  enabled: boolean;
  argsHint?: string;
  requiresArgs?: boolean;
  description: string;
  external: boolean;
  secret: boolean;
  cacheTtlSeconds?: number;
}

export interface ResolvedToken {
  kind: 'var' | 'helper';
  scopeKind: ScopeKind;
  name: string;
  found: boolean;
  value: string;
  scope: string;
  secret: boolean;
  runtimeOnly?: boolean;
}

export interface VarEntry {
  key: string;
  value: string;
  secret: boolean;
}

export interface ResolveContext {
  envName: string;
  envVars: VarEntry[];
  collectionName?: string;
  collectionVars?: VarEntry[];
  presetName?: string;
  presetVars?: VarEntry[];
  globalVars: VarEntry[];
  externalHelpers?: readonly ExternalHelperDef[];
}

export interface CompletionCandidate {
  id: string;
  kind: 'var' | 'helper';
  scopeKind: ScopeKind;
  name: string;
  argsHint?: string;
  insertWithArgs?: boolean;
  scope: string;
  value: string;
}

export type HelperCategory = 'IDs & Random' | 'Dates & Times' | 'Encoding & Hashing';

export interface RuntimeHelperDef {
  name: string;
  category: HelperCategory;
  argsHint?: string;
  requiresArgs?: boolean;
  description: string;
  preview: () => string;
}

const OFFSET_REGEX = /^([+-]?)(\d+)([smhdw])$/;

function parseOffsetMs(raw: string): number | null {
  const m = OFFSET_REGEX.exec(raw.trim());
  if (!m) {
    return null;
  }
  const amount = Number(m[2]);
  if (!Number.isSafeInteger(amount)) {
    return null;
  }
  const unitMs: Record<string, number> = {
    s: 1_000,
    m: 60_000,
    h: 3_600_000,
    d: 86_400_000,
    w: 7 * 86_400_000,
  };
  const ms = amount * unitMs[m[3]];
  return m[1] === '-' ? -ms : ms;
}

function dateWithOffset(offsetMs = 0): Date {
  return new Date(Date.now() + offsetMs);
}

function formatUtcDate(offsetDays = 0): string {
  const d = new Date();
  if (offsetDays !== 0) {
    d.setUTCDate(d.getUTCDate() + offsetDays);
  }
  return d.toISOString().slice(0, 10);
}

function utf8ToBase64(text: string): string {
  const bytes = new TextEncoder().encode(text);
  let bin = '';
  for (const b of bytes) {
    bin += String.fromCharCode(b);
  }
  return btoa(bin);
}

export const RUNTIME_HELPERS: readonly RuntimeHelperDef[] = [
  {
    name: 'uuid',
    category: 'IDs & Random',
    description: 'Random UUID v4 identifier',
    preview: () => 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx',
  },
  {
    name: 'ulid',
    category: 'IDs & Random',
    description: 'Sortable 26-char ULID',
    preview: () => '26-char ULID (runtime)',
  },
  {
    name: 'nanoid',
    category: 'IDs & Random',
    argsHint: '[:length]',
    description: 'URL-safe NanoID (default 21 chars, 1–128)',
    preview: () => '21-char NanoID (runtime)',
  },
  {
    name: 'randomHex',
    category: 'IDs & Random',
    argsHint: '[:bytes]',
    description: 'Crypto-random hex string (default 16 bytes, 1–256)',
    preview: () => '32-char hex (runtime)',
  },
  {
    name: 'randomInt',
    category: 'IDs & Random',
    argsHint: '[:min:max]',
    description: 'Random integer (default 0–999,999, or :max / :min:max)',
    preview: () => '0–999999 (runtime)',
  },
  {
    name: 'randomBool',
    category: 'IDs & Random',
    description: 'Random boolean value',
    preview: () => 'true | false (runtime)',
  },
  {
    name: 'randomEmail',
    category: 'IDs & Random',
    description: 'Unique test email address',
    preview: () => 'test-xxxxxxxx@example.com',
  },
  {
    name: 'randomString',
    category: 'IDs & Random',
    argsHint: '[:length]',
    description: 'Random alphanumeric string (default 16 chars, 1–256)',
    preview: () => '16-char alphanum (runtime)',
  },
  {
    name: 'randomChoice',
    category: 'IDs & Random',
    argsHint: ':a,b,c',
    requiresArgs: true,
    description: 'Randomly picks one item from a comma-separated list',
    preview: () => 'picks one value (runtime)',
  },
  {
    name: 'timestamp',
    category: 'Dates & Times',
    argsHint: '[:±offset]',
    description: 'Unix timestamp in seconds (optional offset, e.g. +1h, -5m)',
    preview: () => String(Math.floor(Date.now() / 1000)),
  },
  {
    name: 'timestampMs',
    category: 'Dates & Times',
    argsHint: '[:±offset]',
    description: 'Unix timestamp in milliseconds (optional offset)',
    preview: () => String(Date.now()),
  },
  {
    name: 'isoTimestamp',
    category: 'Dates & Times',
    argsHint: '[:±offset]',
    description: 'UTC timestamp in RFC 3339 format (optional offset)',
    preview: () => new Date().toISOString().replace(/\.\d{3}Z$/, 'Z'),
  },
  {
    name: 'date',
    category: 'Dates & Times',
    argsHint: '[:±offset]',
    description: 'UTC date YYYY-MM-DD (optional offset, e.g. +7d, -1w)',
    preview: () => formatUtcDate(0),
  },
  {
    name: 'tomorrow',
    category: 'Dates & Times',
    description: "Tomorrow's UTC date (YYYY-MM-DD)",
    preview: () => formatUtcDate(1),
  },
  {
    name: 'yesterday',
    category: 'Dates & Times',
    description: "Yesterday's UTC date (YYYY-MM-DD)",
    preview: () => formatUtcDate(-1),
  },
  {
    name: 'time',
    category: 'Dates & Times',
    argsHint: '[:±offset]',
    description: 'UTC time HH:MM:SS (optional offset)',
    preview: () => new Date().toISOString().slice(11, 19),
  },
  {
    name: 'httpDate',
    category: 'Dates & Times',
    argsHint: '[:±offset]',
    description: 'UTC date in RFC 1123 HTTP format (optional offset)',
    preview: () => new Date().toUTCString(),
  },
  {
    name: 'base64',
    category: 'Encoding & Hashing',
    argsHint: ':<value>',
    requiresArgs: true,
    description: 'Standard Base64 encode (supports {{var}} inside value)',
    preview: () => 'aGVsbG8=',
  },
  {
    name: 'base64Url',
    category: 'Encoding & Hashing',
    argsHint: ':<value>',
    requiresArgs: true,
    description: 'Unpadded URL-safe Base64 encode',
    preview: () => 'aGVsbG8',
  },
  {
    name: 'urlEncode',
    category: 'Encoding & Hashing',
    argsHint: ':<value>',
    requiresArgs: true,
    description: 'URL query-encode value',
    preview: () => 'hello+world',
  },
  {
    name: 'sha256',
    category: 'Encoding & Hashing',
    argsHint: ':<value>',
    requiresArgs: true,
    description: 'Lowercase hex SHA-256 digest',
    preview: () => '64-char hex (runtime)',
  },
  {
    name: 'hmacSha256',
    category: 'Encoding & Hashing',
    argsHint: ':<secret>:<msg>',
    requiresArgs: true,
    description: 'Lowercase hex HMAC-SHA256 signature',
    preview: () => '64-char hex (runtime)',
  },
  {
    name: 'lower',
    category: 'Encoding & Hashing',
    argsHint: ':<value>',
    requiresArgs: true,
    description: 'Convert text to lowercase',
    preview: () => 'lowercase',
  },
  {
    name: 'upper',
    category: 'Encoding & Hashing',
    argsHint: ':<value>',
    requiresArgs: true,
    description: 'Convert text to uppercase',
    preview: () => 'UPPERCASE',
  },
];

export function listCompletionCandidates(
  kind: 'var' | 'helper',
  query: string,
  ctx: ResolveContext,
): CompletionCandidate[] {
  const q = query.trim().toLowerCase();

  if (kind === 'helper') {
    const out: CompletionCandidate[] = [];
    for (const h of RUNTIME_HELPERS) {
      if (q && !h.name.toLowerCase().includes(q)) {
        continue;
      }
      if (!h.requiresArgs) {
        out.push({
          id: `helper:${h.name}`,
          kind: 'helper',
          scopeKind: 'helper',
          name: h.name,
          insertWithArgs: false,
          scope: 'helper',
          value: h.preview(),
        });
      }
      if (h.argsHint) {
        const cleanHint = h.argsHint.replace(/^\[|\]$/g, '');
        out.push({
          id: `helper:${h.name}:args`,
          kind: 'helper',
          scopeKind: 'helper',
          name: h.name,
          argsHint: cleanHint,
          insertWithArgs: true,
          scope: 'helper',
          value: h.requiresArgs ? h.preview() : 'with arguments',
        });
      }
    }
    for (const ext of ctx.externalHelpers ?? []) {
      if (!ext.enabled) {
        continue;
      }
      if (q && !ext.name.toLowerCase().includes(q)) {
        continue;
      }
      const cleanHint = ext.argsHint?.replace(/^\[|\]$/g, '');
      out.push({
        id: `external:${ext.pluginId}:${ext.name}`,
        kind: 'helper',
        scopeKind: ext.external ? 'external' : 'helper',
        name: ext.name,
        argsHint: cleanHint,
        insertWithArgs: !!ext.requiresArgs || !!cleanHint,
        scope: `${ext.pluginName} · external`,
        value: ext.description,
      });
    }
    return out;
  }

  const seen = new Set<string>();
  const out: CompletionCandidate[] = [];

  const addLayer = (vars: VarEntry[] | undefined, scopeKind: ScopeKind, scope: string) => {
    if (!vars) {
      return;
    }
    for (const v of vars) {
      const name = v.key.trim();
      if (!name || seen.has(name)) {
        continue;
      }
      seen.add(name);
      if (!q || name.toLowerCase().includes(q)) {
        out.push({
          id: `var:${name}`,
          kind: 'var',
          scopeKind,
          name,
          scope,
          value: v.secret ? '••••••••' : v.value,
        });
      }
    }
  };

  addLayer(ctx.presetVars, 'preset', ctx.presetName ? `preset: ${ctx.presetName}` : 'preset');
  addLayer(
    ctx.collectionVars,
    'collection',
    ctx.collectionName ? `collection: ${ctx.collectionName}` : 'collection',
  );
  addLayer(ctx.envVars, 'env', `env: ${ctx.envName}`);
  addLayer(ctx.globalVars, 'global', 'global');

  return out;
}

export const TOKEN_REGEX = /(\{\{[a-zA-Z0-9_.-]+\}\}|\{\[[a-zA-Z0-9_.-]+(?::[^\]]*)?\]\})/g;

const INNER_VAR_REGEX = /\{\{([a-zA-Z0-9_.-]+)\}\}/g;

function resolveHelperToken(
  inner: string,
  ctx: ResolveContext,
  revealSecrets: boolean,
): ResolvedToken {
  const colonIdx = inner.indexOf(':');
  const hasArgs = colonIdx >= 0;
  const name = (hasArgs ? inner.slice(0, colonIdx) : inner).trim();
  const rawArgs = hasArgs ? inner.slice(colonIdx + 1) : '';

  const helper = RUNTIME_HELPERS.find((h) => h.name === name);
  if (!helper) {
    const ext = ctx.externalHelpers?.find((h) => h.name === name);
    if (ext) {
      if (!ext.enabled) {
        return {
          kind: 'helper',
          scopeKind: 'unresolved',
          name: inner,
          found: false,
          value: `Requires enabling the ${ext.pluginName} plugin in Settings → Plugins`,
          scope: 'unresolved',
          secret: false,
        };
      }
      if (ext.requiresArgs && (!hasArgs || rawArgs.trim() === '')) {
        return {
          kind: 'helper',
          scopeKind: 'unresolved',
          name: inner,
          found: false,
          value: `${name} requires ${ext.argsHint || ':<arg>'}`,
          scope: 'unresolved',
          secret: false,
        };
      }
      const ttl = ext.cacheTtlSeconds ?? 0;
      const cacheLabel = ttl > 0 ? `cached ${Math.round(ttl / 60)}m` : 'not cached';
      return {
        kind: 'helper',
        scopeKind: ext.external ? 'external' : 'helper',
        name: inner,
        found: true,
        value: `Fetched on send (${cacheLabel})`,
        scope: ext.secret ? `${ext.pluginName} · external · secret` : `${ext.pluginName} · external`,
        secret: ext.secret,
        runtimeOnly: true,
      };
    }
    return {
      kind: 'helper',
      scopeKind: 'unresolved',
      name,
      found: false,
      value: 'Unknown helper',
      scope: 'unresolved',
      secret: false,
    };
  }

  let argSecret = false;
  let missingVar: string | null = null;
  const resolvedArgs = hasArgs
    ? rawArgs.replace(INNER_VAR_REGEX, (vm) => {
        const res = resolveTemplateToken(vm, ctx, true);
        if (!res.found) {
          missingVar ??= vm;
          return vm;
        }
        if (res.secret) {
          argSecret = true;
        }
        return res.value;
      })
    : '';

  if (missingVar) {
    return {
      kind: 'helper',
      scopeKind: 'unresolved',
      name: inner,
      found: false,
      value: `Unresolved variable ${missingVar}`,
      scope: 'unresolved',
      secret: false,
    };
  }

  const invalid = (reason: string): ResolvedToken => ({
    kind: 'helper',
    scopeKind: 'unresolved',
    name: inner,
    found: false,
    value: reason,
    scope: 'unresolved',
    secret: false,
  });

  const valid = (preview: string, runtimeOnly = false): ResolvedToken => ({
    kind: 'helper',
    scopeKind: 'helper',
    name: inner,
    found: true,
    value: argSecret && !revealSecrets ? '••••••••' : preview,
    scope: argSecret ? 'helper · secret' : 'helper',
    secret: argSecret,
    runtimeOnly,
  });

  switch (name) {
    case 'uuid':
    case 'ulid':
    case 'randomBool':
    case 'randomEmail':
      if (hasArgs) {
        return invalid(`${name} does not accept arguments`);
      }
      return valid(helper.preview(), true);

    case 'tomorrow':
    case 'yesterday':
      if (hasArgs) {
        return invalid(`${name} does not accept arguments`);
      }
      return valid(helper.preview());

    case 'nanoid': {
      if (!hasArgs) {
        return valid(helper.preview(), true);
      }
      const len = Number(resolvedArgs.trim());
      if (!Number.isInteger(len) || len < 1 || len > 128) {
        return invalid('nanoid length must be 1–128');
      }
      return valid(`${len}-char NanoID (runtime)`, true);
    }

    case 'randomHex': {
      if (!hasArgs) {
        return valid(helper.preview(), true);
      }
      const bytes = Number(resolvedArgs.trim());
      if (!Number.isInteger(bytes) || bytes < 1 || bytes > 256) {
        return invalid('randomHex bytes must be 1–256');
      }
      return valid(`${bytes * 2}-char hex (runtime)`, true);
    }

    case 'randomString': {
      if (!hasArgs) {
        return valid(helper.preview(), true);
      }
      const len = Number(resolvedArgs.trim());
      if (!Number.isInteger(len) || len < 1 || len > 256) {
        return invalid('randomString length must be 1–256');
      }
      return valid(`${len}-char alphanum (runtime)`, true);
    }

    case 'randomInt': {
      if (!hasArgs) {
        return valid(helper.preview(), true);
      }
      const parts = resolvedArgs.split(':');
      if (parts.length === 1) {
        const max = Number(parts[0].trim());
        if (!Number.isInteger(max) || max < 0) {
          return invalid('randomInt max must be >= 0');
        }
        return valid(`0–${max} (runtime)`, true);
      }
      if (parts.length === 2) {
        const min = Number(parts[0].trim());
        const max = Number(parts[1].trim());
        if (!Number.isInteger(min) || !Number.isInteger(max) || min > max) {
          return invalid('randomInt requires integer min <= max');
        }
        return valid(`${min}–${max} (runtime)`, true);
      }
      return invalid('randomInt accepts :max or :min:max');
    }

    case 'randomChoice': {
      if (!hasArgs) {
        return invalid('randomChoice requires :a,b,c');
      }
      const choices = resolvedArgs
        .split(',')
        .map((c) => c.trim())
        .filter((c) => c !== '');
      if (choices.length === 0) {
        return invalid('randomChoice requires at least one value');
      }
      return valid(`one of: ${choices.join(', ')}`, true);
    }

    case 'timestamp':
    case 'timestampMs':
    case 'isoTimestamp':
    case 'date':
    case 'time':
    case 'httpDate': {
      let offsetMs = 0;
      if (hasArgs) {
        const parsed = parseOffsetMs(resolvedArgs);
        if (parsed === null) {
          return invalid('Invalid offset (use e.g. +7d, -1h, +30m)');
        }
        offsetMs = parsed;
      }
      const d = dateWithOffset(offsetMs);
      if (name === 'timestamp') {
        return valid(String(Math.floor(d.getTime() / 1000)));
      }
      if (name === 'timestampMs') {
        return valid(String(d.getTime()));
      }
      if (name === 'isoTimestamp') {
        return valid(d.toISOString().replace(/\.\d{3}Z$/, 'Z'));
      }
      if (name === 'date') {
        return valid(d.toISOString().slice(0, 10));
      }
      if (name === 'time') {
        return valid(d.toISOString().slice(11, 19));
      }
      return valid(d.toUTCString());
    }

    case 'base64':
      if (!hasArgs) {
        return invalid('base64 requires :<value>');
      }
      return valid(utf8ToBase64(resolvedArgs));

    case 'base64Url':
      if (!hasArgs) {
        return invalid('base64Url requires :<value>');
      }
      return valid(utf8ToBase64(resolvedArgs).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''));

    case 'urlEncode':
      if (!hasArgs) {
        return invalid('urlEncode requires :<value>');
      }
      return valid(encodeURIComponent(resolvedArgs).replace(/%20/g, '+'));

    case 'sha256':
      if (!hasArgs) {
        return invalid('sha256 requires :<value>');
      }
      return valid('64-char SHA-256 hex (runtime)', true);

    case 'hmacSha256':
      if (!hasArgs || !resolvedArgs.includes(':')) {
        return invalid('hmacSha256 requires :<secret>:<message>');
      }
      return valid('64-char HMAC-SHA256 hex (runtime)', true);

    case 'lower':
      if (!hasArgs) {
        return invalid('lower requires :<value>');
      }
      return valid(resolvedArgs.toLowerCase());

    case 'upper':
      if (!hasArgs) {
        return invalid('upper requires :<value>');
      }
      return valid(resolvedArgs.toUpperCase());

    default:
      return valid(helper.preview());
  }
}

export function resolveTemplateToken(
  rawToken: string,
  ctx: ResolveContext,
  revealSecrets = false,
): ResolvedToken {
  if (rawToken.startsWith('{[') && rawToken.endsWith(']}')) {
    return resolveHelperToken(rawToken.slice(2, -2), ctx, revealSecrets);
  }

  const name = rawToken.slice(2, -2).trim();

  // Precedence: preset > collection > env > global
  if (ctx.presetVars) {
    const match = ctx.presetVars.find((v) => v.key === name);
    if (match) {
      return {
        kind: 'var',
        scopeKind: 'preset',
        name,
        found: true,
        value: match.secret && !revealSecrets ? '••••••••' : match.value,
        scope: `preset: ${ctx.presetName}`,
        secret: match.secret,
      };
    }
  }

  if (ctx.collectionVars) {
    const match = ctx.collectionVars.find((v) => v.key === name);
    if (match) {
      return {
        kind: 'var',
        scopeKind: 'collection',
        name,
        found: true,
        value: match.secret && !revealSecrets ? '••••••••' : match.value,
        scope: ctx.collectionName ? `collection: ${ctx.collectionName}` : 'collection',
        secret: match.secret,
      };
    }
  }

  const envMatch = ctx.envVars.find((v) => v.key === name);
  if (envMatch) {
    return {
      kind: 'var',
      scopeKind: 'env',
      name,
      found: true,
      value: envMatch.secret && !revealSecrets ? '••••••••' : envMatch.value,
      scope: `env: ${ctx.envName}`,
      secret: envMatch.secret,
    };
  }

  const globalMatch = ctx.globalVars.find((v) => v.key === name);
  if (globalMatch) {
    return {
      kind: 'var',
      scopeKind: 'global',
      name,
      found: true,
      value: globalMatch.secret && !revealSecrets ? '••••••••' : globalMatch.value,
      scope: 'global',
      secret: globalMatch.secret,
    };
  }

  return {
    kind: 'var',
    scopeKind: 'unresolved',
    name,
    found: false,
    value: 'Unresolved variable',
    scope: 'unresolved',
    secret: false,
  };
}

const URL_AUTHORITY_REGEX = /^[a-zA-Z][a-zA-Z0-9+.-]*:\/\/[^/]*/;
// Alternation skips {{var}} and {[helper]} tokens while capturing /:param or single-brace {param}.
const PATH_TOKEN_REGEX =
  /\{\{[^}]*\}\}|\{\[[^\]]*\]\}|\/:([a-zA-Z_][a-zA-Z0-9_-]*)|\{([a-zA-Z_][a-zA-Z0-9_-]*)\}/g;

/**
 * Extracts unique path parameter names (`:name` or single-brace `{name}`) in order of appearance
 * from the path portion of a URL. Ignores scheme/authority ports, query strings, `{{var}}`, and `{[helper]}`.
 */
export function extractPathParamNames(rawUrl: string): string[] {
  if (!rawUrl) {
    return [];
  }
  const qIdx = rawUrl.indexOf('?');
  const base = qIdx >= 0 ? rawUrl.slice(0, qIdx) : rawUrl;
  const authMatch = URL_AUTHORITY_REGEX.exec(base);
  const path = authMatch ? base.slice(authMatch[0].length) : base;

  const seen = new Set<string>();
  const out: string[] = [];
  const regex = new RegExp(PATH_TOKEN_REGEX.source, 'g');
  let match: RegExpExecArray | null;
  while ((match = regex.exec(path)) !== null) {
    const name = match[1] || match[2];
    if (name && !seen.has(name)) {
      seen.add(name);
      out.push(name);
    }
  }
  return out;
}

/**
 * Substitutes `:name` and single-brace `{name}` placeholders in the path portion of a URL
 * with `encodeURIComponent(value)` whenever a non-empty value is supplied.
 */
export function applyPathParams(resolvedUrl: string, values: Record<string, string>): string {
  if (!resolvedUrl || Object.keys(values).length === 0) {
    return resolvedUrl;
  }
  const qIdx = resolvedUrl.indexOf('?');
  const base = qIdx >= 0 ? resolvedUrl.slice(0, qIdx) : resolvedUrl;
  const query = qIdx >= 0 ? resolvedUrl.slice(qIdx) : '';
  const authMatch = URL_AUTHORITY_REGEX.exec(base);
  const authority = authMatch ? authMatch[0] : '';
  const path = authMatch ? base.slice(authMatch[0].length) : base;

  const replaced = path.replace(new RegExp(PATH_TOKEN_REGEX.source, 'g'), (match, colonName, braceName) => {
    if (colonName) {
      const val = values[colonName];
      return val ? `/${encodeURIComponent(val)}` : match;
    }
    if (braceName) {
      const val = values[braceName];
      return val ? encodeURIComponent(val) : match;
    }
    return match;
  });

  return `${authority}${replaced}${query}`;
}
