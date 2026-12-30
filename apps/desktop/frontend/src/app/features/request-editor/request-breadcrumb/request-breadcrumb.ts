import {
  ChangeDetectionStrategy,
  Component,
  DestroyRef,
  ElementRef,
  computed,
  effect,
  inject,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataDividerComponent,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataOverlayDirective,
  StrataTagComponent,
  StrataThemeDirective,
} from 'ngx-strata';
import { WorkspaceStore } from '../../../core/state/workspace-store';

@Component({
  selector: 'app-request-breadcrumb',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataDividerComponent,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataOverlayDirective,
    StrataTagComponent,
    StrataThemeDirective,
  ],
  templateUrl: './request-breadcrumb.html',
  styleUrl: './request-breadcrumb.css',
})
export class RequestBreadcrumbComponent {
  readonly workspace = inject(WorkspaceStore);
  private readonly hostEl = inject(ElementRef<HTMLElement>);
  private readonly destroyRef = inject(DestroyRef);

  private readonly overlay = viewChild(StrataOverlayDirective);
  private readonly nameInput = viewChild<ElementRef<HTMLInputElement>>('nameInput');

  readonly editCollection = output<string>();
  readonly createCollection = output<void>();

  readonly menuOpen = signal(false);
  readonly editingName = signal(false);
  readonly nameDraft = signal('');

  readonly activeCollectionLabel = computed(
    () => this.workspace.activeCollection()?.name || 'Ungrouped',
  );
  readonly displayRequestName = computed(
    () => this.workspace.activeRequestName().trim() || 'Untitled Request',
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

    effect(() => {
      // Reset transient states whenever the active request changes.
      this.workspace.activeRequestId();
      this.editingName.set(false);
      this.menuOpen.set(false);
    });

    effect(() => {
      if (!this.editingName()) {
        return;
      }
      queueMicrotask(() => {
        const el = this.nameInput()?.nativeElement;
        if (el) {
          el.focus();
          el.select();
        }
      });
    });

    this.destroyRef.onDestroy(() => {
      this.menuOpen.set(false);
    });
  }

  toggleMenu(): void {
    this.editingName.set(false);
    this.menuOpen.update((open) => !open);
  }

  selectCollection(collectionId: string): void {
    if (collectionId !== this.workspace.activeCollectionId()) {
      this.workspace.setRequestCollection(collectionId);
    }
    this.menuOpen.set(false);
  }

  onEditCollection(): void {
    const colId = this.workspace.activeCollectionId();
    this.menuOpen.set(false);
    if (colId) {
      this.editCollection.emit(colId);
    }
  }

  onCreateCollection(): void {
    this.menuOpen.set(false);
    this.createCollection.emit();
  }

  startEditName(): void {
    this.menuOpen.set(false);
    this.nameDraft.set(this.workspace.activeRequestName());
    this.editingName.set(true);
  }

  commitName(): void {
    if (!this.editingName()) {
      return;
    }
    this.editingName.set(false);
    if (this.nameDraft() !== this.workspace.activeRequestName()) {
      this.workspace.setRequestName(this.nameDraft());
    }
  }

  cancelEditName(): void {
    this.editingName.set(false);
  }

  onNameKeydown(event: KeyboardEvent): void {
    if (event.key === 'Enter') {
      event.preventDefault();
      this.commitName();
    } else if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      this.cancelEditName();
    }
  }
}
