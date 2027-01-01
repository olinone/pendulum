import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  computed,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
} from 'ngx-strata';
import {
  CompletionCandidate,
  ResolveContext,
  listCompletionCandidates,
} from '../../utils/template-resolver';
import {
  ActiveCompletion,
  ActiveHover,
  Segment,
  buildTokenSegments,
  detectCompletion,
} from './var-input-helpers';

@Component({
  selector: 'app-var-input',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataButtonDirective,
    StrataIconComponent,
  ],
  templateUrl: './var-input.html',
  styleUrl: './var-input.css',
})
export class VarInputComponent {
  readonly value = input<string>('');
  readonly placeholder = input<string>('');
  readonly label = input<string | undefined>(undefined);
  readonly ariaLabel = input<string>('');
  readonly size = input<'sm' | 'md' | 'lg'>('md');
  readonly secret = input<boolean>(false);
  readonly readonly = input<boolean>(false);
  readonly resolveContext = input.required<ResolveContext>();
  readonly valueChange = output<string>();
  readonly blurred = output<void>();

  readonly revealed = signal(false);
  readonly isMasked = computed(() => this.secret() && !this.revealed());
  readonly hovered = signal<ActiveHover | null>(null);
  readonly completion = signal<ActiveCompletion | null>(null);
  readonly activeCompletionIndex = signal(0);

  private readonly nativeInput = viewChild<ElementRef<HTMLInputElement>>('nativeInput');
  private readonly highlightLayer = viewChild<ElementRef<HTMLDivElement>>('highlightLayer');
  private readonly completionMenu = viewChild<ElementRef<HTMLDivElement>>('completionMenu');

  readonly completionItems = computed<CompletionCandidate[]>(() => {
    const comp = this.completion();
    if (!comp) {
      return [];
    }
    return listCompletionCandidates(comp.kind, comp.query, this.resolveContext());
  });

  readonly segments = computed<Segment[]>(() =>
    buildTokenSegments(this.value(), this.resolveContext()),
  );

  onValueChange(next: string): void {
    if (this.readonly()) {
      return;
    }
    this.valueChange.emit(next);
  }

  onInputActivity(event: Event): void {
    this.syncScroll(event);
    if (this.readonly()) {
      return;
    }
    this.updateCompletion(event.target as HTMLInputElement);
  }

  onKeyUp(event: KeyboardEvent): void {
    if (this.readonly()) {
      return;
    }
    if (
      event.key === 'ArrowDown' ||
      event.key === 'ArrowUp' ||
      event.key === 'Enter' ||
      event.key === 'Escape' ||
      event.key === 'Tab'
    ) {
      return;
    }
    this.updateCompletion(event.target as HTMLInputElement);
  }

  onKeyDown(event: KeyboardEvent): void {
    const items = this.completionItems();
    if (!this.completion() || items.length === 0) {
      return;
    }
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      const next = (this.activeCompletionIndex() + 1) % items.length;
      this.activeCompletionIndex.set(next);
      this.scrollCompletionItemIntoView(next);
    } else if (event.key === 'ArrowUp') {
      event.preventDefault();
      const next = (this.activeCompletionIndex() - 1 + items.length) % items.length;
      this.activeCompletionIndex.set(next);
      this.scrollCompletionItemIntoView(next);
    } else if (event.key === 'Enter' || event.key === 'Tab') {
      event.preventDefault();
      event.stopPropagation();
      const chosen = items[this.activeCompletionIndex()] ?? items[0];
      if (chosen) {
        this.applyCompletion(chosen);
      }
    } else if (event.key === 'Escape') {
      event.preventDefault();
      this.completion.set(null);
    }
  }

  onBlur(): void {
    this.completion.set(null);
    this.blurred.emit();
  }

  applyCompletion(item: CompletionCandidate): void {
    const comp = this.completion();
    const inputEl = this.nativeInput()?.nativeElement;
    if (!comp || !inputEl) {
      return;
    }
    const text = inputEl.value;
    const isRequiredArgsHelper = item.kind === 'helper' && !!item.requiresArgs;
    const token =
      item.kind === 'helper'
        ? isRequiredArgsHelper
          ? `{[${item.name}:]}`
          : `{[${item.name}]}`
        : `{{${item.name}}}`;
    const closing = item.kind === 'helper' ? ']}' : '}}';

    // Avoid duplicating closing braces if already present right after cursor.
    let end = comp.endIndex;
    if (text.slice(end, end + 2) === closing) {
      end += 2;
    }

    const updated = text.slice(0, comp.startIndex) + token + text.slice(end);
    const nextCursor = isRequiredArgsHelper
      ? comp.startIndex + token.length - 2
      : comp.startIndex + token.length;

    this.completion.set(null);
    this.valueChange.emit(updated);

    queueMicrotask(() => {
      inputEl.focus();
      inputEl.setSelectionRange(nextCursor, nextCursor);
    });
  }

  private scrollCompletionItemIntoView(index: number): void {
    const menuEl = this.completionMenu()?.nativeElement;
    if (!menuEl) {
      return;
    }
    const items = menuEl.querySelectorAll<HTMLElement>('.completion-item');
    items[index]?.scrollIntoView?.({ block: 'nearest' });
  }

  private updateCompletion(inputEl: HTMLInputElement): void {
    if (this.isMasked()) {
      this.completion.set(null);
      return;
    }
    this.completion.set(detectCompletion(inputEl));
    this.activeCompletionIndex.set(0);
  }

  syncScroll(event: Event): void {
    const inputEl = event.target as HTMLInputElement;
    const layerEl = this.highlightLayer()?.nativeElement;
    if (layerEl) {
      layerEl.scrollLeft = inputEl.scrollLeft;
    }
  }

  onMouseMove(event: MouseEvent): void {
    if (this.isMasked()) {
      this.hovered.set(null);
      return;
    }
    const layerEl = this.highlightLayer()?.nativeElement;
    if (!layerEl) {
      return;
    }
    const tokenEls = layerEl.querySelectorAll<HTMLElement>('.var-token');

    for (const el of Array.from(tokenEls)) {
      const rect = el.getBoundingClientRect();
      if (event.clientX >= rect.left && event.clientX <= rect.right) {
        const idx = Number(el.dataset['segIndex']);
        const seg = this.segments()[idx];
        if (seg?.token) {
          this.hovered.set({
            token: seg.token,
            leftPx: rect.left + rect.width / 2,
            topPx: rect.bottom + 6,
          });
          return;
        }
      }
    }
    this.hovered.set(null);
  }
}
