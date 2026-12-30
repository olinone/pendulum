export type JsonValueType = 'object' | 'array' | 'string' | 'number' | 'boolean' | 'null';

export interface JsonTreeNode {
  path: string;
  key: string;
  depth: number;
  valueType: JsonValueType;
  displayValue: string;
  copyValue: string;
  expandable: boolean;
  childCount: number;
  children: JsonTreeNode[];
}

export interface ParsedJsonTree {
  kind: 'empty' | 'not-json' | 'primitive' | 'tree';
  root?: JsonTreeNode;
  primitiveDisplay?: string;
  totalNodes: number;
}

export interface VisibleTreeRow {
  node: JsonTreeNode;
  expanded: boolean;
  matched: boolean;
}

function summarizeObject(count: number): string {
  if (count === 0) {
    return '{}';
  }
  return count === 1 ? '{1 key}' : `{${count} keys}`;
}

function summarizeArray(count: number): string {
  if (count === 0) {
    return '[]';
  }
  return count === 1 ? '[1 item]' : `[${count} items]`;
}

function buildNode(
  key: string,
  value: unknown,
  path: string,
  depth: number,
  counter: { count: number },
): JsonTreeNode {
  counter.count++;
  if (value === null) {
    return {
      path,
      key,
      depth,
      valueType: 'null',
      displayValue: 'null',
      copyValue: 'null',
      expandable: false,
      childCount: 0,
      children: [],
    };
  }
  if (Array.isArray(value)) {
    const children = value.map((item, idx) =>
      buildNode(`[${idx}]`, item, `${path}[${idx}]`, depth + 1, counter),
    );
    return {
      path,
      key,
      depth,
      valueType: 'array',
      displayValue: summarizeArray(value.length),
      copyValue: JSON.stringify(value, null, 2),
      expandable: value.length > 0,
      childCount: value.length,
      children,
    };
  }
  if (typeof value === 'object') {
    const entries = Object.entries(value as Record<string, unknown>);
    const children = entries.map(([k, v]) =>
      buildNode(k, v, `${path}.${k}`, depth + 1, counter),
    );
    return {
      path,
      key,
      depth,
      valueType: 'object',
      displayValue: summarizeObject(entries.length),
      copyValue: JSON.stringify(value, null, 2),
      expandable: entries.length > 0,
      childCount: entries.length,
      children,
    };
  }
  if (typeof value === 'string') {
    return {
      path,
      key,
      depth,
      valueType: 'string',
      displayValue: value,
      copyValue: value,
      expandable: false,
      childCount: 0,
      children: [],
    };
  }
  if (typeof value === 'boolean') {
    const text = value ? 'true' : 'false';
    return {
      path,
      key,
      depth,
      valueType: 'boolean',
      displayValue: text,
      copyValue: text,
      expandable: false,
      childCount: 0,
      children: [],
    };
  }
  const text = String(value);
  return {
    path,
    key,
    depth,
    valueType: 'number',
    displayValue: text,
    copyValue: text,
    expandable: false,
    childCount: 0,
    children: [],
  };
}

export function parseJsonTree(rawBody: string): ParsedJsonTree {
  const trimmed = rawBody.trim();
  if (!trimmed) {
    return { kind: 'empty', totalNodes: 0 };
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(trimmed);
  } catch {
    return { kind: 'not-json', totalNodes: 0 };
  }
  if (parsed === null || typeof parsed !== 'object') {
    return {
      kind: 'primitive',
      primitiveDisplay: JSON.stringify(parsed),
      totalNodes: 1,
    };
  }
  const counter = { count: 0 };
  const root = buildNode('$', parsed, '$', -1, counter);
  return {
    kind: 'tree',
    root,
    totalNodes: Math.max(0, counter.count - 1),
  };
}

export function defaultExpandedPaths(root: JsonTreeNode): Set<string> {
  const set = new Set<string>([root.path]);
  let expandedCount = 0;
  for (const child of root.children) {
    if (child.expandable && expandedCount < 10) {
      set.add(child.path);
      expandedCount++;
    }
  }
  return set;
}

export function collectAllExpandablePaths(root: JsonTreeNode, maxNodes = 2000): Set<string> {
  const set = new Set<string>();
  const stack: JsonTreeNode[] = [root];
  while (stack.length > 0 && set.size < maxNodes) {
    const node = stack.pop()!;
    if (node.expandable) {
      set.add(node.path);
      for (let i = node.children.length - 1; i >= 0; i--) {
        stack.push(node.children[i]);
      }
    }
  }
  return set;
}

export function flattenVisibleNodes(
  root: JsonTreeNode,
  expandedPaths: Set<string>,
  filterQuery: string,
): VisibleTreeRow[] {
  const q = filterQuery.trim().toLowerCase();
  const rows: VisibleTreeRow[] = [];

  if (!q) {
    const visit = (node: JsonTreeNode) => {
      const expanded = node.expandable && expandedPaths.has(node.path);
      rows.push({ node, expanded, matched: false });
      if (expanded) {
        for (const child of node.children) {
          visit(child);
        }
      }
    };
    for (const child of root.children) {
      visit(child);
    }
    return rows;
  }

  const visitFiltered = (node: JsonTreeNode): VisibleTreeRow[] => {
    const keyHit = node.key.toLowerCase().includes(q);
    const valHit = !node.expandable && node.displayValue.toLowerCase().includes(q);
    const selfMatched = keyHit || valHit;

    const childRows: VisibleTreeRow[] = [];
    for (const child of node.children) {
      childRows.push(...visitFiltered(child));
    }

    if (selfMatched || childRows.length > 0) {
      return [
        { node, expanded: node.expandable && childRows.length > 0, matched: selfMatched },
        ...childRows,
      ];
    }
    return [];
  };

  for (const child of root.children) {
    rows.push(...visitFiltered(child));
  }
  return rows;
}
