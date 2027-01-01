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
    position: 'relative',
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
  '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, &.cm-focused .cm-selectionBackground': {
    backgroundColor: 'var(--cm-selection-bg) !important',
  },
  '.cm-selectionBackground': {
    backgroundColor: 'var(--cm-selection-bg-unfocused)',
  },
  '.cm-content ::selection, .cm-line::selection, .cm-line ::selection': {
    backgroundColor: 'var(--cm-selection-bg) !important',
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
    position: 'relative !important',
    zIndex: '1',
    backgroundColor: 'var(--st-color-bg-subtle)',
    color: 'var(--st-color-text-primary)',
  },
  '.cm-panels.cm-panels-top': {
    position: 'relative !important',
    top: 'auto !important',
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
  '.cm-panel.cm-search': {
    position: 'relative',
    display: 'flex',
    flexDirection: 'column',
    gap: '6px',
    padding: '6px 8px',
    fontSize: 'var(--st-font-xs)',
  },
  '.cm-search-row': {
    display: 'flex',
    alignItems: 'center',
    flexWrap: 'wrap',
    gap: '6px',
  },
  '.cm-search-main-row': {
    flexWrap: 'nowrap',
  },
  '.cm-search-options-row': {
    gap: '6px',
  },
  '.cm-search-input-wrap': {
    position: 'relative',
    display: 'inline-flex',
    alignItems: 'center',
    flex: '1 1 140px',
    minWidth: '0',
  },
  '.cm-panel.cm-search input.cm-textfield': {
    width: '100%',
    margin: '0',
    padding: '4px 8px',
    height: '28px',
    boxSizing: 'border-box',
    fontFamily: 'var(--st-font-mono)',
    fontSize: 'var(--st-font-xs)',
    outline: 'none',
  },
  '.cm-panel.cm-search .cm-search-input-wrap input[name="search"]': {
    paddingRight: '78px',
  },
  '.cm-panel.cm-search input.cm-textfield:focus': {
    borderColor: 'var(--st-color-accent-default)',
  },
  '.cm-panel.cm-search button.cm-button': {
    margin: '0',
    padding: '0 8px',
    height: '28px',
    fontSize: 'var(--st-font-xs)',
    cursor: 'pointer',
  },
  '.cm-panel.cm-search button.cm-search-nav': {
    width: '28px',
    padding: '0',
    fontSize: '14px',
    lineHeight: '1',
  },
  '.cm-search-chip': {
    position: 'relative',
    margin: '0',
    height: '22px',
    boxSizing: 'border-box',
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    padding: '0 8px',
    border: '1px solid var(--st-color-border-default)',
    borderRadius: 'var(--st-border-radius-sm)',
    fontFamily: 'inherit',
    fontSize: 'var(--st-font-xs)',
    color: 'var(--st-color-text-secondary)',
    cursor: 'pointer',
    userSelect: 'none',
    whiteSpace: 'nowrap',
  },
  '.cm-search-chip input': {
    position: 'absolute',
    opacity: '0',
    width: '100%',
    height: '100%',
    margin: '0',
    cursor: 'pointer',
  },
  '.cm-search-chip:has(input:checked)': {
    backgroundColor: 'var(--st-color-accent-subtle)',
    borderColor: 'var(--st-color-accent-default)',
    color: 'var(--st-color-accent-text)',
  },
  '.cm-search-chip:has(input:focus-visible)': {
    outline: '2px solid var(--st-color-accent-default)',
    outlineOffset: '1px',
  },
  '.cm-panel.cm-search button.cm-search-close[name="close"]': {
    position: 'static',
    width: '28px',
    height: '28px',
    padding: '0',
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    border: 'none',
    borderRadius: 'var(--st-border-radius-sm)',
    backgroundColor: 'transparent',
    color: 'var(--st-color-text-secondary)',
    fontSize: '18px',
    lineHeight: '1',
    cursor: 'pointer',
    flexShrink: '0',
  },
  '.cm-panel.cm-search button.cm-search-close[name="close"]:hover': {
    backgroundColor: 'var(--st-color-control-bg-hover)',
    color: 'var(--st-color-text-primary)',
  },
  '.cm-search-count': {
    position: 'absolute',
    right: '8px',
    top: '50%',
    transform: 'translateY(-50%)',
    pointerEvents: 'none',
    fontFamily: 'var(--st-font-mono)',
    fontVariantNumeric: 'tabular-nums',
    fontSize: 'var(--st-font-xs)',
    color: 'var(--st-color-text-secondary)',
    whiteSpace: 'nowrap',
  },
  '.cm-search-count.is-empty': {
    color: 'var(--st-color-feedback-error-text)',
  },
  '.cm-search-scrollbar-markers': {
    position: 'absolute',
    right: '2px',
    bottom: '4px',
    width: '6px',
    pointerEvents: 'none',
    zIndex: '4',
  },
  '.cm-search-marker': {
    position: 'absolute',
    left: '0',
    right: '0',
    height: '3px',
    borderRadius: '1px',
    backgroundColor: '#eab308',
    opacity: '0.85',
  },
  '.cm-search-marker.is-active': {
    height: '4px',
    backgroundColor: 'var(--st-color-accent-default)',
    opacity: '1',
    zIndex: '1',
  },
  ...Object.fromEntries(
    (
      [
        ['preset', '#eab308'],
        ['collection', '#06b6d4'],
        ['env', '#3b82f6'],
        ['global', '#ec4899'],
        ['helper', '#22c55e'],
        ['external', '#a855f7'],
        ['unresolved', '#ef4444'],
      ] as const
    ).map(([name, color]) => [
      `.cm-scope-${name}, .cm-scope-${name} *`,
      {
        color: `${color} !important`,
        backgroundColor: `color-mix(in srgb, ${color} 16%, transparent)`,
        borderRadius: 'var(--st-border-radius-xs)',
      },
    ]),
  ),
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
