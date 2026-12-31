export type ScopeKind = 'preset' | 'collection' | 'env' | 'global' | 'helper' | 'unresolved';

export interface ResolvedToken {
  kind: 'var' | 'helper';
  scopeKind: ScopeKind;
  name: string;
  found: boolean;
  value: string;
  scope: string;
  secret: boolean;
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
}

export interface CompletionCandidate {
  kind: 'var' | 'helper';
  scopeKind: ScopeKind;
  name: string;
  scope: string;
  value: string;
}

export interface RuntimeHelperDef {
  name: string;
  category: 'IDs & Random' | 'Dates & Times';
  description: string;
  preview: () => string;
}

function formatUtcDate(offsetDays = 0): string {
  const d = new Date();
  if (offsetDays !== 0) {
    d.setUTCDate(d.getUTCDate() + offsetDays);
  }
  return d.toISOString().slice(0, 10);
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
    description: 'URL-safe 21-char NanoID',
    preview: () => '21-char NanoID (runtime)',
  },
  {
    name: 'randomHex',
    category: 'IDs & Random',
    description: '32-char crypto-random hex string',
    preview: () => '32-char hex (runtime)',
  },
  {
    name: 'randomInt',
    category: 'IDs & Random',
    description: 'Random integer from 0 to 999,999',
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
    name: 'timestamp',
    category: 'Dates & Times',
    description: 'Current Unix timestamp (seconds)',
    preview: () => String(Math.floor(Date.now() / 1000)),
  },
  {
    name: 'timestampMs',
    category: 'Dates & Times',
    description: 'Current Unix timestamp (milliseconds)',
    preview: () => String(Date.now()),
  },
  {
    name: 'isoTimestamp',
    category: 'Dates & Times',
    description: 'Current UTC timestamp (RFC 3339)',
    preview: () => new Date().toISOString().replace(/\.\d{3}Z$/, 'Z'),
  },
  {
    name: 'date',
    category: 'Dates & Times',
    description: "Today's UTC date (YYYY-MM-DD)",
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
    description: 'Current UTC time (HH:MM:SS)',
    preview: () => new Date().toISOString().slice(11, 19),
  },
  {
    name: 'httpDate',
    category: 'Dates & Times',
    description: 'Current UTC date (RFC 1123 HTTP format)',
    preview: () => new Date().toUTCString(),
  },
];

export function listCompletionCandidates(
  kind: 'var' | 'helper',
  query: string,
  ctx: ResolveContext,
): CompletionCandidate[] {
  const q = query.trim().toLowerCase();

  if (kind === 'helper') {
    return RUNTIME_HELPERS.filter((h) => !q || h.name.toLowerCase().includes(q)).map((h) => ({
      kind: 'helper',
      scopeKind: 'helper',
      name: h.name,
      scope: 'helper',
      value: h.preview(),
    }));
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

export const TOKEN_REGEX = /(\{\{[a-zA-Z0-9_.-]+\}\}|\{\[[a-zA-Z0-9_.-]+\]\})/g;

export function resolveTemplateToken(
  rawToken: string,
  ctx: ResolveContext,
  revealSecrets = false,
): ResolvedToken {
  if (rawToken.startsWith('{[') && rawToken.endsWith(']}')) {
    const name = rawToken.slice(2, -2).trim();
    const helper = RUNTIME_HELPERS.find((h) => h.name === name);
    if (helper) {
      return {
        kind: 'helper',
        scopeKind: 'helper',
        name,
        found: true,
        value: helper.preview(),
        scope: 'helper',
        secret: false,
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
