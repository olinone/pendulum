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

const HELPERS: readonly { name: string; preview: () => string }[] = [
  { name: 'uuid', preview: () => 'UUID v4 (runtime)' },
  { name: 'timestamp', preview: () => String(Math.floor(Date.now() / 1000)) },
  { name: 'timestampMs', preview: () => String(Date.now()) },
  { name: 'isoTimestamp', preview: () => new Date().toISOString() },
];

export function listCompletionCandidates(
  kind: 'var' | 'helper',
  query: string,
  ctx: ResolveContext,
): CompletionCandidate[] {
  const q = query.trim().toLowerCase();

  if (kind === 'helper') {
    return HELPERS.filter((h) => !q || h.name.toLowerCase().includes(q)).map((h) => ({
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
    switch (name) {
      case 'uuid':
        return {
          kind: 'helper',
          scopeKind: 'helper',
          name,
          found: true,
          value: 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx (runtime)',
          scope: 'helper',
          secret: false,
        };
      case 'timestamp':
        return {
          kind: 'helper',
          scopeKind: 'helper',
          name,
          found: true,
          value: String(Math.floor(Date.now() / 1000)),
          scope: 'helper',
          secret: false,
        };
      case 'timestampMs':
        return {
          kind: 'helper',
          scopeKind: 'helper',
          name,
          found: true,
          value: String(Date.now()),
          scope: 'helper',
          secret: false,
        };
      case 'isoTimestamp':
        return {
          kind: 'helper',
          scopeKind: 'helper',
          name,
          found: true,
          value: new Date().toISOString(),
          scope: 'helper',
          secret: false,
        };
      default:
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
