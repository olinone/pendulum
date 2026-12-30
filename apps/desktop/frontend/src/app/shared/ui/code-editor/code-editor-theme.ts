import { HighlightStyle, syntaxHighlighting } from '@codemirror/language';
import { EditorView } from '@codemirror/view';
import { tags } from '@lezer/highlight';

export const strataHighlightStyle = HighlightStyle.define([
  { tag: tags.propertyName, color: 'var(--cm-tok-property)' },
  { tag: [tags.string, tags.special(tags.string)], color: 'var(--cm-tok-string)' },
  { tag: [tags.number, tags.integer, tags.float], color: 'var(--cm-tok-number)' },
  { tag: [tags.bool, tags.keyword, tags.atom], color: 'var(--cm-tok-bool)' },
  { tag: tags.null, color: 'var(--cm-tok-null)', fontStyle: 'italic' },
  {
    tag: [tags.punctuation, tags.separator, tags.bracket, tags.squareBracket, tags.brace],
    color: 'var(--cm-tok-punctuation)',
  },
  { tag: tags.comment, color: 'var(--cm-tok-comment)', fontStyle: 'italic' },
  { tag: tags.invalid, color: 'var(--cm-tok-invalid)', textDecoration: 'underline wavy' },
]);

export const strataSyntaxHighlighting = syntaxHighlighting(strataHighlightStyle);

export const strataEditorTheme = EditorView.theme({
  '&': {
    backgroundColor: 'var(--st-color-bg-raised)',
    color: 'var(--st-color-text-primary)',
    height: '100%',
    fontSize: 'var(--st-font-sm)',
    fontFamily: 'var(--st-font-mono)',
  },
  '.cm-scroller': {
    overflow: 'auto',
  },
  '.cm-content': {
    caretColor: 'var(--st-color-text-primary)',
    fontFamily: 'var(--st-font-mono)',
    userSelect: 'text',
    WebkitUserSelect: 'text',
  },
  '.cm-cursor, .cm-dropCursor': {
    borderLeftColor: 'var(--st-color-text-primary)',
    borderLeftWidth: '2px',
  },
  '.cm-line': {
    userSelect: 'text',
    WebkitUserSelect: 'text',
  },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
    backgroundColor: 'var(--st-color-accent-subtle)',
  },
  '.cm-gutters': {
    backgroundColor: 'var(--st-color-bg-default)',
    color: 'var(--st-color-text-tertiary)',
    borderRight: '1px solid var(--st-color-border-subtle)',
    userSelect: 'none',
  },
  '.cm-activeLine, .cm-activeLineGutter': {
    backgroundColor: 'var(--st-color-bg-subtle)',
  },
  '&.cm-focused .cm-matchingBracket': {
    backgroundColor: 'var(--st-color-accent-subtle)',
    outline: '1px solid var(--st-color-accent-default)',
    borderRadius: '2px',
  },
  '&.cm-focused .cm-nonmatchingBracket': {
    backgroundColor: 'color-mix(in srgb, #ef4444 24%, transparent)',
    outline: '1px solid #ef4444',
    borderRadius: '2px',
  },
  '.cm-selectionMatch': {
    backgroundColor: 'color-mix(in srgb, var(--st-color-accent-default) 18%, transparent)',
    outline: '1px solid color-mix(in srgb, var(--st-color-accent-default) 35%, transparent)',
    borderRadius: '2px',
  },
  '.cm-searchMatch': {
    backgroundColor: 'color-mix(in srgb, #eab308 28%, transparent)',
    outline: '1px solid color-mix(in srgb, #eab308 60%, transparent)',
  },
  '.cm-searchMatch.cm-searchMatch-selected': {
    backgroundColor: 'color-mix(in srgb, #eab308 48%, transparent)',
  },
  '.cm-foldPlaceholder': {
    backgroundColor: 'var(--st-color-control-bg)',
    border: '1px solid var(--st-color-border-default)',
    color: 'var(--st-color-text-secondary)',
    borderRadius: 'var(--st-border-radius-sm)',
    padding: '0 4px',
  },
  '.cm-panels': {
    backgroundColor: 'var(--st-color-bg-subtle)',
    color: 'var(--st-color-text-primary)',
  },
  '.cm-panels.cm-panels-top': {
    borderBottom: '1px solid var(--st-color-border-subtle)',
  },
  '.cm-panels.cm-panels-bottom': {
    borderTop: '1px solid var(--st-color-border-subtle)',
  },
  '.cm-textfield': {
    backgroundColor: 'var(--st-color-input-default)',
    color: 'var(--st-color-text-primary)',
    border: '1px solid var(--st-color-border-default)',
    borderRadius: 'var(--st-border-radius-sm)',
  },
  '.cm-button': {
    backgroundImage: 'none',
    backgroundColor: 'var(--st-color-control-bg)',
    color: 'var(--st-color-control-text)',
    border: '1px solid var(--st-color-border-default)',
    borderRadius: 'var(--st-border-radius-sm)',
  },
  '.cm-button:hover': {
    backgroundColor: 'var(--st-color-control-bg-hover)',
  },
  '.cm-scope-preset, .cm-scope-preset *': {
    color: '#eab308 !important',
    backgroundColor: 'color-mix(in srgb, #eab308 16%, transparent)',
    borderRadius: 'var(--st-border-radius-xs)',
  },
  '.cm-scope-collection, .cm-scope-collection *': {
    color: '#06b6d4 !important',
    backgroundColor: 'color-mix(in srgb, #06b6d4 16%, transparent)',
    borderRadius: 'var(--st-border-radius-xs)',
  },
  '.cm-scope-env, .cm-scope-env *': {
    color: '#3b82f6 !important',
    backgroundColor: 'color-mix(in srgb, #3b82f6 16%, transparent)',
    borderRadius: 'var(--st-border-radius-xs)',
  },
  '.cm-scope-global, .cm-scope-global *': {
    color: '#ec4899 !important',
    backgroundColor: 'color-mix(in srgb, #ec4899 16%, transparent)',
    borderRadius: 'var(--st-border-radius-xs)',
  },
  '.cm-scope-helper, .cm-scope-helper *': {
    color: '#22c55e !important',
    backgroundColor: 'color-mix(in srgb, #22c55e 16%, transparent)',
    borderRadius: 'var(--st-border-radius-xs)',
  },
  '.cm-scope-unresolved, .cm-scope-unresolved *': {
    color: '#ef4444 !important',
    backgroundColor: 'color-mix(in srgb, #ef4444 16%, transparent)',
    borderRadius: 'var(--st-border-radius-xs)',
  },
  '.cm-tooltip': {
    backgroundColor: 'var(--st-color-bg-inverse)',
    color: 'var(--st-color-text-inverse)',
    border: 'none',
    borderRadius: 'var(--st-border-radius-sm)',
    boxShadow: 'var(--st-shadow-2)',
    overflow: 'hidden',
  },
  '.cm-pendulum-tooltip': {
    padding: '4px 8px',
    fontFamily: 'inherit',
    fontSize: 'var(--st-font-sm)',
  },
  '.cm-pendulum-tooltip-scope': {
    opacity: '0.72',
    fontSize: 'var(--st-font-xs)',
    marginBottom: '2px',
  },
  '.cm-pendulum-tooltip-value': {
    fontFamily: 'var(--st-font-mono)',
    wordBreak: 'break-all',
  },
  '.cm-tooltip.cm-tooltip-autocomplete': {
    backgroundColor: 'var(--st-color-bg-overlay)',
    color: 'var(--st-color-text-primary)',
    border: '1px solid var(--st-color-border-default)',
    borderRadius: 'var(--st-border-radius-lg)',
    boxShadow: 'var(--st-shadow-3)',
    padding: '4px',
  },
  '.cm-tooltip-autocomplete > ul > li': {
    padding: '6px 8px',
    borderRadius: 'var(--st-border-radius-sm)',
    fontFamily: 'var(--st-font-mono)',
    fontSize: 'var(--st-font-sm)',
  },
  '.cm-tooltip-autocomplete > ul > li[aria-selected]': {
    backgroundColor: 'var(--st-color-accent-subtle)',
    color: 'var(--st-color-text-primary)',
  },
  '.cm-completionDetail': {
    marginLeft: '12px',
    fontFamily: 'inherit',
    fontSize: 'var(--st-font-xs)',
    color: 'var(--st-color-text-secondary)',
    fontStyle: 'normal',
  },
});
