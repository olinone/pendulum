import { getSearchQuery, searchPanelOpen } from '@codemirror/search';
import { Extension } from '@codemirror/state';
import { EditorView, ViewPlugin, ViewUpdate } from '@codemirror/view';

const MAX_MATCHES = 10_000;

interface MatchSummary {
  total: number;
  capped: boolean;
  activeIndex: number;
  positions: number[];
  activePos: number | null;
}

function collectMatches(view: EditorView): MatchSummary | null {
  const { state } = view;
  if (!searchPanelOpen(state)) {
    return null;
  }
  const query = getSearchQuery(state);
  if (!query.valid || query.search === '') {
    return null;
  }

  const sel = state.selection.main;
  const totalLines = Math.max(1, state.doc.lines);
  const buckets = new Set<number>();
  const positions: number[] = [];

  let total = 0;
  let capped = false;
  let activeIndex = 0;
  let activePos: number | null = null;

  const cursor = query.getCursor(state.doc);
  let step = cursor.next();
  while (!step.done) {
    total++;
    const { from, to } = step.value;
    const lineNum = state.doc.lineAt(from).number;
    const rawPct = totalLines <= 1 ? 0 : ((lineNum - 1) / (totalLines - 1)) * 100;
    const bucket = Math.round(rawPct * 2) / 2;

    if (!buckets.has(bucket)) {
      buckets.add(bucket);
      positions.push(bucket);
    }

    if (
      activeIndex === 0 &&
      ((from === sel.from && to === sel.to) || (sel.from >= from && sel.from <= to))
    ) {
      activeIndex = total;
      activePos = rawPct;
    }

    if (total >= MAX_MATCHES) {
      capped = true;
      break;
    }
    step = cursor.next();
  }

  return { total, capped, activeIndex, positions, activePos };
}

export function searchMatchIndicator(): Extension {
  return ViewPlugin.fromClass(
    class {
      private readonly markersEl: HTMLDivElement;

      constructor(private readonly view: EditorView) {
        this.markersEl = document.createElement('div');
        this.markersEl.className = 'cm-search-scrollbar-markers';
        this.markersEl.setAttribute('aria-hidden', 'true');
        this.view.dom.appendChild(this.markersEl);
        this.refresh();
      }

      update(update: ViewUpdate): void {
        const panelChanged =
          searchPanelOpen(update.startState) !== searchPanelOpen(update.state);
        const queryChanged =
          !getSearchQuery(update.startState).eq(getSearchQuery(update.state));
        if (
          panelChanged ||
          queryChanged ||
          update.docChanged ||
          update.selectionSet ||
          update.viewportChanged ||
          update.geometryChanged
        ) {
          this.refresh();
        }
      }

      private refresh(): void {
        const summary = collectMatches(this.view);
        this.updateCountBadge(summary);
        this.updateScrollbarMarkers(summary);
      }

      private updateCountBadge(summary: MatchSummary | null): void {
        const countEl = this.view.dom.querySelector('.cm-panel.cm-search .cm-search-count');
        if (!countEl) {
          return;
        }
        if (!summary) {
          countEl.textContent = '';
          countEl.classList.remove('is-empty');
          return;
        }

        const suffix = summary.capped ? '+' : '';
        if (summary.total === 0) {
          countEl.textContent = 'No results';
          countEl.classList.add('is-empty');
        } else if (summary.activeIndex > 0) {
          countEl.textContent = `${summary.activeIndex} / ${summary.total}${suffix}`;
          countEl.classList.remove('is-empty');
        } else {
          countEl.textContent = `${summary.total}${suffix} ${summary.total === 1 ? 'match' : 'matches'}`;
          countEl.classList.remove('is-empty');
        }
      }

      private updateScrollbarMarkers(summary: MatchSummary | null): void {
        this.markersEl.textContent = '';
        if (!summary || summary.total === 0) {
          return;
        }

        this.markersEl.style.top = `${this.view.scrollDOM.offsetTop}px`;
        const frag = document.createDocumentFragment();
        for (const pct of summary.positions) {
          const tick = document.createElement('span');
          tick.className = 'cm-search-marker';
          tick.style.top = `${pct}%`;
          frag.appendChild(tick);
        }
        if (summary.activePos !== null) {
          const activeTick = document.createElement('span');
          activeTick.className = 'cm-search-marker is-active';
          activeTick.style.top = `${summary.activePos}%`;
          frag.appendChild(activeTick);
        }
        this.markersEl.appendChild(frag);
      }

      destroy(): void {
        this.markersEl.remove();
      }
    },
  );
}
