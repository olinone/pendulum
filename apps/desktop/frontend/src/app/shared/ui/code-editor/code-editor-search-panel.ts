import {
  SearchQuery,
  closeSearchPanel,
  findNext,
  findPrevious,
  getSearchQuery,
  openSearchPanel,
  replaceAll,
  replaceNext,
  search,
  searchPanelOpen,
  setSearchQuery,
} from '@codemirror/search';
import { Extension, Prec } from '@codemirror/state';
import { EditorView, Panel, ViewUpdate, keymap, runScopeHandlers } from '@codemirror/view';

type El = HTMLElement;

function el<K extends keyof HTMLElementTagNameMap>(
  tag: K,
  attrs: Record<string, string> = {},
  children: (El | string)[] = [],
): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    node.setAttribute(k, v);
  }
  for (const c of children) {
    node.append(c);
  }
  return node;
}

export function toggleSearchPanel(view: EditorView): boolean {
  if (searchPanelOpen(view.state)) {
    closeSearchPanel(view);
    view.focus();
    return true;
  }
  return openSearchPanel(view);
}

function createPanel(view: EditorView, readOnly: boolean): Panel {
  let query = getSearchQuery(view.state);

  const searchField = el('input', {
    class: 'cm-textfield',
    name: 'search',
    placeholder: 'Find',
    'aria-label': 'Find',
    'main-field': 'true',
  });
  searchField.value = query.search;
  const searchCount = el('span', { class: 'cm-search-count', 'aria-live': 'polite' });
  const searchWrap = el('div', { class: 'cm-search-input-wrap' }, [searchField, searchCount]);

  const replaceField = el('input', {
    class: 'cm-textfield',
    name: 'replace',
    placeholder: 'Replace',
    'aria-label': 'Replace',
  });
  replaceField.value = query.replace;

  const chip = (name: string, label: string, title: string, checked: boolean) => {
    const input = el('input', { type: 'checkbox', name, form: '' });
    input.checked = checked;
    const wrap = el('label', { class: 'cm-search-chip', title }, [input, el('span', {}, [label])]);
    return { input, wrap };
  };
  const caseChip = chip('case', 'Match case', 'Match case', query.caseSensitive);
  const reChip = chip('re', 'Regex', 'Use regular expression', query.regexp);
  const wordChip = chip('word', 'Whole word', 'Match whole word', query.wholeWord);

  const commit = () => {
    const next = new SearchQuery({
      search: searchField.value,
      caseSensitive: caseChip.input.checked,
      regexp: reChip.input.checked,
      wholeWord: wordChip.input.checked,
      replace: replaceField.value,
    });
    if (!next.eq(query)) {
      query = next;
      view.dispatch({ effects: setSearchQuery.of(next) });
    }
  };
  for (const node of [searchField, replaceField]) {
    node.addEventListener('input', commit);
    node.addEventListener('keyup', commit);
  }
  for (const c of [caseChip, reChip, wordChip]) {
    c.input.addEventListener('change', commit);
  }

  const button = (name: string, label: string, aria: string, title: string, onClick: () => void) => {
    const b = el('button', { class: 'cm-button', name, type: 'button', 'aria-label': aria, title }, [
      label,
    ]);
    b.addEventListener('click', onClick);
    return b;
  };

  const prev = button('prev', '↑', 'Previous match', 'Previous (⇧↵)', () => findPrevious(view));
  const next = button('next', '↓', 'Next match', 'Next (↵)', () => findNext(view));
  prev.classList.add('cm-search-nav');
  next.classList.add('cm-search-nav');

  const closeBtn = el('button', {
    class: 'cm-search-close',
    name: 'close',
    type: 'button',
    'aria-label': 'Close search',
    title: 'Close (Esc)',
  }, ['×']);
  closeBtn.addEventListener('click', () => {
    closeSearchPanel(view);
    view.focus();
  });

  const row1 = el('div', { class: 'cm-search-row cm-search-main-row' }, [
    searchWrap,
    prev,
    next,
    closeBtn,
  ]);
  const optionsRow = el('div', { class: 'cm-search-row cm-search-options-row' }, [
    caseChip.wrap,
    reChip.wrap,
    wordChip.wrap,
  ]);
  const rows: El[] = [row1, optionsRow];
  if (!readOnly) {
    rows.push(
      el('div', { class: 'cm-search-row cm-search-replace-row' }, [
        el('div', { class: 'cm-search-input-wrap' }, [replaceField]),
        button('replace', 'Replace', 'Replace', 'Replace', () => replaceNext(view)),
        button('replaceAll', 'Replace all', 'Replace all', 'Replace all', () => replaceAll(view)),
      ]),
    );
  }

  const dom = el('div', { class: 'cm-search' }, rows);
  dom.addEventListener('keydown', (e: KeyboardEvent) => {
    if (runScopeHandlers(view, e, 'search-panel')) {
      e.preventDefault();
    } else if (e.key === 'Enter' && e.target === searchField) {
      e.preventDefault();
      (e.shiftKey ? findPrevious : findNext)(view);
    } else if (e.key === 'Enter' && e.target === replaceField) {
      e.preventDefault();
      replaceNext(view);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      closeSearchPanel(view);
      view.focus();
    }
  });

  return {
    dom,
    top: true,
    mount() {
      searchField.select();
    },
    update(update: ViewUpdate) {
      for (const tr of update.transactions) {
        for (const effect of tr.effects) {
          if (effect.is(setSearchQuery) && !effect.value.eq(query)) {
            query = effect.value;
            searchField.value = query.search;
            replaceField.value = query.replace;
            caseChip.input.checked = query.caseSensitive;
            reChip.input.checked = query.regexp;
            wordChip.input.checked = query.wholeWord;
          }
        }
      }
    },
  };
}

export function strataSearchPanel(readOnly: boolean): Extension {
  return [
    search({ top: true, createPanel: (view) => createPanel(view, readOnly) }),
    Prec.highest(
      keymap.of([
        {
          key: 'Mod-f',
          scope: 'editor search-panel',
          preventDefault: true,
          run: toggleSearchPanel,
        },
      ]),
    ),
  ];
}
