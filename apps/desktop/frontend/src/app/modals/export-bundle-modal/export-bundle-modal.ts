import { ChangeDetectionStrategy, Component, OnInit, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataButtonGroupComponent,
  StrataDividerComponent,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
  StrataNativeInputRefDirective,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
  StrataSelectItemComponent,
  StrataSingleSelectComponent,
  StrataTagComponent,
  StrataThemeDirective,
} from 'ngx-strata';
import { PendulumApi } from '../../core/api/pendulum-api';

export interface ExportBundleModalResult {
  savedPath?: string;
}

type ExportMode = 'placeholders' | 'raw' | 'encrypted';

@Component({
  selector: 'app-export-bundle-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonDirective,
    StrataButtonGroupComponent,
    StrataDividerComponent,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    StrataSingleSelectComponent,
    StrataSelectItemComponent,
    StrataTagComponent,
    StrataThemeDirective,
  ],
  templateUrl: './export-bundle-modal.html',
  styleUrl: './export-bundle-modal.css',
})
export class ExportBundleModalComponent implements OnInit {
  readonly collections = input<{ id: string; name: string }[]>([]);
  readonly defaultCollectionId = input<string>('');

  private readonly api = inject(PendulumApi);
  private readonly modalRef = inject(StrataModalRef);

  readonly collectionId = signal('');
  readonly mode = signal<ExportMode>('placeholders');
  readonly customPassphrase = signal('');
  readonly exporting = signal(false);
  readonly error = signal('');
  readonly savedPath = signal('');
  readonly generatedPassphrase = signal('');
  readonly copied = signal(false);

  ngOnInit(): void {
    this.collectionId.set(this.defaultCollectionId());
  }

  setCollection(value: unknown): void {
    if (typeof value === 'string') {
      this.collectionId.set(value);
    }
  }

  async exportToFile(): Promise<void> {
    this.error.set('');
    this.savedPath.set('');
    this.generatedPassphrase.set('');
    this.exporting.set(true);
    try {
      const res = await this.api.exportBundle(
        this.collectionId(),
        this.mode(),
        this.mode() === 'encrypted' ? this.customPassphrase().trim() : '',
      );
      if (!res) {
        return;
      }
      const path = await this.api.saveResponseFile(res.filename, res.content);
      if (!path) {
        return;
      }
      this.savedPath.set(path);
      if (res.generatedPassphrase && res.passphrase) {
        this.generatedPassphrase.set(res.passphrase);
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.exporting.set(false);
    }
  }

  async copyPassphrase(): Promise<void> {
    const pw = this.generatedPassphrase();
    if (!pw) {
      return;
    }
    try {
      await navigator.clipboard.writeText(pw);
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 1500);
    } catch {
    }
  }

  close(): void {
    this.modalRef.close({ savedPath: this.savedPath() || undefined } satisfies ExportBundleModalResult);
  }
}
