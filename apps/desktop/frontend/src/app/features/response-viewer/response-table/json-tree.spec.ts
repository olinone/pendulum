import {
  collectAllExpandablePaths,
  defaultExpandedPaths,
  flattenVisibleNodes,
  parseJsonTree,
} from './json-tree';

describe('json-tree', () => {
  it('classifies empty, invalid JSON, and primitive payloads', () => {
    expect(parseJsonTree('   ')).toEqual({ kind: 'empty', totalNodes: 0 });
    expect(parseJsonTree('<html>hi</html>')).toEqual({ kind: 'not-json', totalNodes: 0 });
    expect(parseJsonTree('"hello"')).toEqual({
      kind: 'primitive',
      primitiveDisplay: '"hello"',
      totalNodes: 1,
    });
    expect(parseJsonTree('42')).toEqual({
      kind: 'primitive',
      primitiveDisplay: '42',
      totalNodes: 1,
    });
  });

  it('builds nested object and array tree nodes with collapsed summaries', () => {
    const parsed = parseJsonTree(
      JSON.stringify({
        ok: true,
        count: 2,
        emptyObj: {},
        missing: null,
        users: [{ id: 1, profile: { name: 'Ada' } }],
      }),
    );
    expect(parsed.kind).toBe('tree');
    const children = parsed.root!.children;
    expect(children.map((c) => c.key)).toEqual(['ok', 'count', 'emptyObj', 'missing', 'users']);
    expect(children[0]).toMatchObject({ valueType: 'boolean', displayValue: 'true', depth: 0 });
    expect(children[1]).toMatchObject({ valueType: 'number', displayValue: '2', depth: 0 });
    expect(children[2]).toMatchObject({ valueType: 'object', displayValue: '{}', expandable: false });
    expect(children[3]).toMatchObject({ valueType: 'null', displayValue: 'null', expandable: false });
    expect(children[4]).toMatchObject({
      valueType: 'array',
      displayValue: '[1 item]',
      expandable: true,
    });
    expect(children[4].children[0].children[1].children[0]).toMatchObject({
      key: 'name',
      displayValue: 'Ada',
      depth: 3,
      path: '$.users[0].profile.name',
    });
  });

  it('respects expanded paths and auto-expands ancestors when filtering deep keys', () => {
    const parsed = parseJsonTree(
      JSON.stringify({
        meta: { page: 1 },
        users: [{ id: 1, profile: { email: 'ada@example.com' } }],
      }),
    );
    const root = parsed.root!;

    const collapsed = flattenVisibleNodes(root, new Set([root.path]), '');
    expect(collapsed.map((r) => r.node.key)).toEqual(['meta', 'users']);

    const defaults = defaultExpandedPaths(root);
    const initial = flattenVisibleNodes(root, defaults, '');
    expect(initial.map((r) => r.node.key)).toContain('page');
    expect(initial.map((r) => r.node.key)).toContain('[0]');
    expect(initial.map((r) => r.node.key)).not.toContain('email');

    const all = collectAllExpandablePaths(root);
    expect(flattenVisibleNodes(root, all, '').map((r) => r.node.key)).toContain('email');

    const filtered = flattenVisibleNodes(root, new Set([root.path]), 'ada@example');
    expect(filtered.map((r) => r.node.key)).toEqual(['users', '[0]', 'profile', 'email']);
    expect(filtered[filtered.length - 1].matched).toBe(true);
    expect(filtered[0].expanded).toBe(true);
  });
});
