import {
  ResolveContext,
  ResolvedToken,
  TOKEN_REGEX,
  resolveTemplateToken,
} from '../../utils/template-resolver';

export interface Segment {
  text: string;
  token: ResolvedToken | null;
}

export interface ActiveHover {
  token: ResolvedToken;
  leftPx: number;
  topPx: number;
}

export interface ActiveCompletion {
  kind: 'var' | 'helper';
  startIndex: number;
  endIndex: number;
  query: string;
  leftPx: number;
  topPx: number;
  minWidthPx: number;
}

export function buildTokenSegments(text: string, ctx: ResolveContext): Segment[] {
  const result: Segment[] = [];
  const regex = new RegExp(TOKEN_REGEX.source, 'g');
  let lastIndex = 0;
  let match: RegExpExecArray | null;

  while ((match = regex.exec(text)) !== null) {
    if (match.index > lastIndex) {
      result.push({ text: text.slice(lastIndex, match.index), token: null });
    }
    result.push({
      text: match[0],
      token: resolveTemplateToken(match[0], ctx),
    });
    lastIndex = regex.lastIndex;
  }

  if (lastIndex < text.length) {
    result.push({ text: text.slice(lastIndex), token: null });
  }
  return result;
}

export function detectCompletion(inputEl: HTMLInputElement): ActiveCompletion | null {
  const pos = inputEl.selectionStart ?? inputEl.value.length;
  const before = inputEl.value.slice(0, pos);
  const match = before.match(/(\{\{|\{\[)([a-zA-Z0-9_.-]*)$/);
  if (!match) {
    return null;
  }
  const opener = match[1];
  const query = match[2];
  const startIndex = pos - match[0].length;
  const rect = inputEl.getBoundingClientRect();

  return {
    kind: opener === '{[' ? 'helper' : 'var',
    startIndex,
    endIndex: pos,
    query,
    leftPx: rect.left,
    topPx: rect.bottom + 4,
    minWidthPx: Math.min(Math.max(rect.width, 220), 340),
  };
}
