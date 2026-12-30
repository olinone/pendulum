import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  computed,
  effect,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import {
  StrataButtonDirective,
  StrataDividerComponent,
  StrataIconComponent,
  StrataOverlayDirective,
  StrataSpinnerComponent,
  StrataTagComponent,
  StrataThemeDirective,
  Theme,
} from 'ngx-strata';
import type { Entry as HistoryEntry } from '../../../../bindings/github.com/olinone/pendulum/internal/history/models';
import { formatBytes, statusThemeForCode } from '../../../core/state/models';
import { classifyHistoryBucket, formatEntryTime, groupHistoryByDate } from './history-groups';

@Component({
  selector: 'app-response-history-menu',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataButtonDirective,
    StrataDividerComponent,
    StrataIconComponent,
    StrataOverlayDirective,
    StrataSpinnerComponent,
    StrataTagComponent,
    StrataThemeDirective,
  ],
  templateUrl: './response-history-menu.html',
  styleUrl: './response-history-menu.css',
})
export class ResponseHistoryMenuComponent {
  readonly entries = input<HistoryEntry[]>([]);
  readonly activeHistoryId = input<string>('');
  readonly sending = input<boolean>(false);
  readonly formattedElapsed = input<string>('0 ms');
  readonly responseStatus = input<string>('—');
  readonly responseStatusTheme = input<Theme | undefined>(undefined);
  readonly responseTiming = input<string>('—');
  readonly responseSize = input<string>('—');
  readonly activeEntry = input<HistoryEntry | null>(null);

  readonly selectEntry = output<HistoryEntry>();

  readonly menuOpen = signal(false);

  private readonly hostEl = inject(ElementRef<HTMLElement>);
  private readonly destroyRef = inject(DestroyRef);
  private readonly overlay = viewChild(StrataOverlayDirective);

  readonly formatBytes = formatBytes;
  readonly statusThemeForCode = statusThemeForCode;
  readonly formatEntryTime = formatEntryTime;

  readonly groups = computed(() => groupHistoryByDate(this.entries()));

  readonly activeTimestampLabel = computed(() => {
    const entry = this.activeEntry();
    if (!entry?.timestamp) {
      return '';
    }
    return formatEntryTime(entry.timestamp, classifyHistoryBucket(entry.timestamp));
  });

  readonly showEmptyPlaceholder = computed(
    () => !this.sending() && this.entries().length === 0 && this.responseStatus() === '—',
  );

  constructor() {
    effect((onCleanup) => {
      if (!this.menuOpen()) {
        return;
      }
      const onPointerDown = (event: MouseEvent) => {
        const target = event.target as Node | null;
        if (!target) {
          return;
        }
        const insideHost = this.hostEl.nativeElement.contains(target);
        const insideOverlay = this.overlay()?.getOverlayElement()?.contains(target) ?? false;
        if (!insideHost && !insideOverlay) {
          this.menuOpen.set(false);
        }
      };
      const onKeyDown = (event: KeyboardEvent) => {
        if (event.key === 'Escape') {
          this.menuOpen.set(false);
        }
      };
      document.addEventListener('mousedown', onPointerDown);
      document.addEventListener('keydown', onKeyDown);
      onCleanup(() => {
        document.removeEventListener('mousedown', onPointerDown);
        document.removeEventListener('keydown', onKeyDown);
      });
    });

    this.destroyRef.onDestroy(() => {
      this.menuOpen.set(false);
    });
  }

  toggleMenu(): void {
    if (this.sending() || this.entries().length === 0) {
      return;
    }
    this.menuOpen.update((open) => !open);
  }

  closeMenu(): void {
    this.menuOpen.set(false);
  }

  onSelect(entry: HistoryEntry): void {
    this.selectEntry.emit(entry);
    this.menuOpen.set(false);
  }
}
