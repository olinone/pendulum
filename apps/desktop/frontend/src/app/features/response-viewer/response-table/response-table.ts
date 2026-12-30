import {
  ChangeDetectionStrategy,
  Component,
  computed,
  effect,
  input,
  output,
  signal,
  untracked,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataMessageStateComponent,
  StrataNativeInputRefDirective,
} from 'ngx-strata';
import {
  JsonTreeNode,
  collectAllExpandablePaths,
  defaultExpandedPaths,
  flattenVisibleNodes,
  parseJsonTree,
} from './json-tree';

const INITIAL_ROW_LIMIT = 300;

@Component({
  selector: 'app-response-table',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataMessageStateComponent,
    StrataNativeInputRefDirective,
  ],
  templateUrl: './response-table.html',
  styleUrl: './response-table.css',
})
export class ResponseTableComponent {
  readonly rawBody = input<string>('');
  readonly switchFormat = output<'pretty' | 'raw'>();

  readonly filterQuery = signal('');
  readonly expandedPaths = signal<Set<string>>(new Set());
  readonly visibleLimit = signal(INITIAL_ROW_LIMIT);
  readonly copiedPath = signal('');

  readonly parsed = computed(() => parseJsonTree(this.rawBody()));

  readonly visibleRows = computed(() => {
    const p = this.parsed();
    if (p.kind !== 'tree' || !p.root) {
      return [];
    }
    return flattenVisibleNodes(p.root, this.expandedPaths(), this.filterQuery());
  });

  readonly displayedRows = computed(() => this.visibleRows().slice(0, this.visibleLimit()));

  readonly hasMoreRows = computed(() => this.visibleRows().length > this.visibleLimit());

  readonly matchCountLabel = computed(() => {
    const p = this.parsed();
    if (p.kind !== 'tree') {
      return '';
    }
    if (this.filterQuery().trim()) {
      const matched = this.visibleRows().filter((r) => r.matched).length;
      return matched === 1 ? '1 match' : `${matched} matches`;
    }
    return p.totalNodes === 1 ? '1 field' : `${p.totalNodes} fields`;
  });

  readonly fallbackSubtitle = computed(() => {
    const p = this.parsed();
    if (p.kind === 'empty') {
      return 'This response has an empty body.';
    }
    if (p.kind === 'primitive') {
      return `Scalar JSON value: ${p.primitiveDisplay}`;
    }
    return 'Switch to Pretty or Raw to inspect non-JSON responses.';
  });

  constructor() {
    effect(() => {
      const p = this.parsed();
      untracked(() => {
        this.expandedPaths.set(p.kind === 'tree' && p.root ? defaultExpandedPaths(p.root) : new Set());
        this.visibleLimit.set(INITIAL_ROW_LIMIT);
        this.copiedPath.set('');
      });
    });
  }

  toggleNode(path: string): void {
    this.expandedPaths.update((prev) => {
      const next = new Set(prev);
      if (next.has(path)) {
        next.delete(path);
      } else {
        next.add(path);
      }
      return next;
    });
  }

  expandAll(): void {
    const root = this.parsed().root;
    if (root) {
      this.expandedPaths.set(collectAllExpandablePaths(root));
    }
  }

  collapseAll(): void {
    const root = this.parsed().root;
    this.expandedPaths.set(root ? new Set([root.path]) : new Set());
  }

  showMore(): void {
    this.visibleLimit.update((n) => n + INITIAL_ROW_LIMIT);
  }

  async copyNodeValue(node: JsonTreeNode): Promise<void> {
    try {
      await navigator.clipboard.writeText(node.copyValue);
    } catch {
      return;
    }
    this.copiedPath.set(node.path);
    setTimeout(() => {
      if (this.copiedPath() === node.path) {
        this.copiedPath.set('');
      }
    }, 1500);
  }
}
