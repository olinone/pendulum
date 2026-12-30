import { ChangeDetectionStrategy, Component, OnInit, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataButtonGroupComponent,
  StrataDividerComponent,
  StrataInputFieldComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
  StrataNativeInputRefDirective,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
  StrataTagComponent,
  StrataThemeDirective,
} from 'ngx-strata';
import {
  DiffItem,
  ImportResult,
} from '../../../bindings/github.com/olinone/pendulum/internal/openapi/models';
import { PendulumApi } from '../../core/api/pendulum-api';

export interface ImportOpenAPIModalResult {
  imported?: boolean;
  collectionId?: string;
}

@Component({
  selector: 'app-import-openapi-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonDirective,
    StrataButtonGroupComponent,
    StrataDividerComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    StrataTagComponent,
    StrataThemeDirective,
  ],
  templateUrl: './import-openapi-modal.html',
  styleUrl: './import-openapi-modal.css',
})
export class ImportOpenAPIModalComponent implements OnInit {
  readonly collectionId = input<string>('');
  readonly defaultSource = input<string>('');

  private readonly api = inject(PendulumApi);
  private readonly modalRef = inject(StrataModalRef);

  readonly inputMode = signal<'source' | 'paste'>('source');
  readonly source = signal('');
  readonly rawSpec = signal('');
  readonly authHeader = signal('');
  readonly loading = signal(false);
  readonly error = signal('');
  readonly preview = signal<ImportResult | null>(null);

  ngOnInit(): void {
    if (this.defaultSource()) {
      this.source.set(this.defaultSource());
    } else if (this.collectionId()) {
      this.inputMode.set('paste');
    }
  }

  setInputMode(mode: unknown): void {
    if (mode === 'source' || mode === 'paste') {
      this.inputMode.set(mode);
      this.error.set('');
      this.preview.set(null);
    }
  }

  hasActiveInput(): boolean {
    return this.inputMode() === 'paste'
      ? this.rawSpec().trim().length > 0
      : this.source().trim().length > 0;
  }

  totalChanges(a?: DiffItem[], u?: DiffItem[], l?: DiffItem[]): number {
    return (a?.length || 0) + (u?.length || 0) + (l?.length || 0);
  }

  private buildHeaders(): Record<string, string> {
    const auth = this.authHeader().trim();
    if (!auth) {
      return {};
    }
    return { Authorization: auth };
  }

  async browseFile(): Promise<void> {
    try {
      const path = await this.api.pickOpenAPIFile();
      if (path) {
        this.source.set(path);
        this.error.set('');
        this.preview.set(null);
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  async previewDiff(): Promise<void> {
    this.error.set('');
    this.loading.set(true);
    try {
      const isPaste = this.inputMode() === 'paste';
      const res = await this.api.previewOpenAPIImport(
        isPaste ? '' : this.source().trim(),
        isPaste ? this.rawSpec() : '',
        this.collectionId(),
        isPaste ? {} : this.buildHeaders(),
      );
      if (res) {
        this.preview.set(res);
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.loading.set(false);
    }
  }

  async apply(): Promise<void> {
    this.error.set('');
    this.loading.set(true);
    try {
      const isPaste = this.inputMode() === 'paste';
      const res = await this.api.applyOpenAPIImport(
        isPaste ? '' : this.source().trim(),
        isPaste ? this.rawSpec() : '',
        this.collectionId(),
        isPaste ? {} : this.buildHeaders(),
      );
      this.modalRef.close({
        imported: true,
        collectionId: res?.collectionId || this.collectionId(),
      } satisfies ImportOpenAPIModalResult);
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.loading.set(false);
    }
  }

  cancel(): void {
    this.modalRef.close();
  }
}
