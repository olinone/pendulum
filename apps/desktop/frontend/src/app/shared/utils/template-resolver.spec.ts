import {
  ResolveContext,
  applyPathParams,
  extractPathParamNames,
  listCompletionCandidates,
  resolveTemplateToken,
} from './template-resolver';

function createContext(overrides: Partial<ResolveContext> = {}): ResolveContext {
  return {
    envName: 'dev',
    envVars: [
      { key: 'baseUrl', value: 'https://env.example.com', secret: false },
      { key: 'token', value: 'env-secret', secret: true },
      { key: 'shared', value: 'from-env', secret: false },
    ],
    collectionName: 'Billing',
    collectionVars: [
      { key: 'shared', value: 'from-collection', secret: false },
      { key: 'colOnly', value: 'col-val', secret: false },
    ],
    presetName: 'Negative Balance',
    presetVars: [{ key: 'shared', value: 'from-preset', secret: false }],
    globalVars: [
      { key: 'shared', value: 'from-global', secret: false },
      { key: 'globalOnly', value: 'g-val', secret: false },
      { key: 'globalSecret', value: 'super-secret', secret: true },
    ],
    ...overrides,
  };
}

describe('template-resolver', () => {
  describe('resolveTemplateToken', () => {
    it('resolves built-in helpers and rejects unknown helpers', () => {
      const ctx = createContext();

      const uuid = resolveTemplateToken('{[uuid]}', ctx);
      expect(uuid.found).toBe(true);
      expect(uuid.kind).toBe('helper');
      expect(uuid.scopeKind).toBe('helper');

      const ts = resolveTemplateToken('{[timestamp]}', ctx);
      expect(ts.found).toBe(true);
      expect(Number(ts.value)).toBeGreaterThan(0);

      const tsMs = resolveTemplateToken('{[timestampMs]}', ctx);
      expect(tsMs.found).toBe(true);
      expect(Number(tsMs.value)).toBeGreaterThan(1_000_000_000_000);

      const iso = resolveTemplateToken('{[isoTimestamp]}', ctx);
      expect(iso.found).toBe(true);
      expect(iso.value).toContain('T');

      const ulid = resolveTemplateToken('{[ulid]}', ctx);
      expect(ulid.found).toBe(true);
      expect(ulid.scopeKind).toBe('helper');

      const date = resolveTemplateToken('{[date]}', ctx);
      expect(date.found).toBe(true);
      expect(date.value).toMatch(/^\d{4}-\d{2}-\d{2}$/);

      const email = resolveTemplateToken('{[randomEmail]}', ctx);
      expect(email.found).toBe(true);
      expect(email.value).toContain('@example.com');

      const httpDate = resolveTemplateToken('{[httpDate]}', ctx);
      expect(httpDate.found).toBe(true);
      expect(httpDate.value).toContain('GMT');

      const unknown = resolveTemplateToken('{[nope]}', ctx);
      expect(unknown.found).toBe(false);
      expect(unknown.scopeKind).toBe('unresolved');
      expect(unknown.value).toBe('Unknown helper');
    });

    it('applies precedence: preset > collection > env > global', () => {
      expect(resolveTemplateToken('{{shared}}', createContext()).scopeKind).toBe('preset');
      expect(resolveTemplateToken('{{shared}}', createContext()).value).toBe('from-preset');

      expect(
        resolveTemplateToken('{{shared}}', createContext({ presetVars: [] })).scopeKind,
      ).toBe('collection');
      expect(resolveTemplateToken('{{shared}}', createContext({ presetVars: [] })).value).toBe(
        'from-collection',
      );

      expect(
        resolveTemplateToken('{{shared}}', createContext({ presetVars: [], collectionVars: [] }))
          .scopeKind,
      ).toBe('env');
      expect(
        resolveTemplateToken('{{shared}}', createContext({ presetVars: [], collectionVars: [] }))
          .value,
      ).toBe('from-env');

      expect(
        resolveTemplateToken(
          '{{shared}}',
          createContext({ presetVars: [], collectionVars: [], envVars: [] }),
        ).scopeKind,
      ).toBe('global');
      expect(
        resolveTemplateToken(
          '{{shared}}',
          createContext({ presetVars: [], collectionVars: [], envVars: [] }),
        ).value,
      ).toBe('from-global');
    });

    it('masks secret variable values and marks unresolved variables', () => {
      const ctx = createContext();

      const secret = resolveTemplateToken('{{token}}', ctx);
      expect(secret.found).toBe(true);
      expect(secret.secret).toBe(true);
      expect(secret.value).toBe('••••••••');

      const missing = resolveTemplateToken('{{doesNotExist}}', ctx);
      expect(missing.found).toBe(false);
      expect(missing.scopeKind).toBe('unresolved');
      expect(missing.value).toBe('Unresolved variable');
    });
  });

  describe('listCompletionCandidates', () => {
    it('filters helper candidates by query', () => {
      const ctx = createContext();
      const all = listCompletionCandidates('helper', '', ctx);
      expect(all.map((c) => c.name)).toEqual([
        'uuid',
        'ulid',
        'nanoid',
        'randomHex',
        'randomInt',
        'randomBool',
        'randomEmail',
        'timestamp',
        'timestampMs',
        'isoTimestamp',
        'date',
        'tomorrow',
        'yesterday',
        'time',
        'httpDate',
      ]);

      const filtered = listCompletionCandidates('helper', 'time', ctx);
      expect(filtered.map((c) => c.name)).toEqual([
        'timestamp',
        'timestampMs',
        'isoTimestamp',
        'time',
      ]);
    });

    it('deduplicates variables by highest-precedence scope and masks secrets', () => {
      const items = listCompletionCandidates('var', '', createContext());
      const shared = items.find((i) => i.name === 'shared');
      expect(shared?.scopeKind).toBe('preset');
      expect(shared?.value).toBe('from-preset');
      expect(items.filter((i) => i.name === 'shared')).toHaveLength(1);

      const secret = items.find((i) => i.name === 'globalSecret');
      expect(secret?.value).toBe('••••••••');

      const queried = listCompletionCandidates('var', 'col', createContext());
      expect(queried.map((i) => i.name)).toEqual(['colOnly']);
    });
  });

  describe('extractPathParamNames', () => {
    it('extracts unique :param and {param} names in order of appearance', () => {
      expect(extractPathParamNames('https://api.example.com/users/:id/orders/{orderId}/:id')).toEqual(
        ['id', 'orderId'],
      );
    });

    it('ignores ports, query strings, {{var}}, and {[helper]} tokens', () => {
      expect(
        extractPathParamNames(
          'http://localhost:8080/{{apiVersion}}/items/{itemId}/{[uuid]}?filter=:ignored&x={alsoIgnored}',
        ),
      ).toEqual(['itemId']);
    });

    it('returns an empty array for empty URLs', () => {
      expect(extractPathParamNames('')).toEqual([]);
    });
  });

  describe('applyPathParams', () => {
    it('substitutes and URL-encodes values while preserving unresolved tokens and query strings', () => {
      const result = applyPathParams(
        'http://localhost:8080/{{ver}}/users/:userId/items/{itemId}/{missing}/{[uuid]}?a=1',
        { userId: 'alice smith', itemId: 'a/b' },
      );
      expect(result).toBe(
        'http://localhost:8080/{{ver}}/users/alice%20smith/items/a%2Fb/{missing}/{[uuid]}?a=1',
      );
    });

    it('returns the URL unchanged when no values are provided', () => {
      const url = 'https://api.example.com/users/:id';
      expect(applyPathParams(url, {})).toBe(url);
    });
  });
});
