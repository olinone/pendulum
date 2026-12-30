import { ChangeDetectionStrategy, Component, OnInit, inject, input, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataButtonGroupComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
  StrataSelectItemComponent,
  StrataSingleSelectComponent,
} from 'ngx-strata';
import { Request as VaultRequest } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';

export interface ImportCurlModalResult {
  request?: VaultRequest;
}

@Component({
  selector: 'app-import-curl-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonDirective,
    StrataButtonGroupComponent,
    StrataSingleSelectComponent,
    StrataSelectItemComponent,
  ],
  templateUrl: './import-curl-modal.html',
  styleUrl: './import-curl-modal.css',
})
export class ImportCurlModalComponent implements OnInit {
  readonly collections = input<{ id: string; name: string }[]>([]);
  readonly defaultCollectionId = input<string>('');

  private readonly api = inject(PendulumApi);
  private readonly modalRef = inject(StrataModalRef);

  readonly curlCommand = signal('');
  readonly collectionId = signal('');
  readonly error = signal('');
  readonly importing = signal(false);

  ngOnInit(): void {
    this.collectionId.set(this.defaultCollectionId());
  }

  setCollection(value: unknown): void {
    if (typeof value === 'string') {
      this.collectionId.set(value);
    }
  }

  async submit(): Promise<void> {
    if (!this.curlCommand().trim()) {
      return;
    }
    this.error.set('');
    this.importing.set(true);
    try {
      const req = await this.api.importCurl(this.curlCommand(), this.collectionId());
      if (req) {
        this.modalRef.close({ request: req } satisfies ImportCurlModalResult);
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.importing.set(false);
    }
  }

  cancel(): void {
    this.modalRef.close();
  }
}
