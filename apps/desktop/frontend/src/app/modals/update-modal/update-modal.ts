import {
  ChangeDetectionStrategy,
  Component,
  OnDestroy,
  OnInit,
  computed,
  inject,
  signal,
} from '@angular/core';
import {
  StrataButtonDirective,
  StrataIconComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
  StrataTagComponent,
  StrataThemeDirective,
} from 'ngx-strata';
import { PendulumApi, UpdateProgress } from '../../core/api/pendulum-api';
import { UpdateStore } from '../../core/state/update-store';

@Component({
  selector: 'app-update-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonDirective,
    StrataIconComponent,
    StrataTagComponent,
    StrataThemeDirective,
  ],
  templateUrl: './update-modal.html',
  styleUrl: './update-modal.css',
})
export class UpdateModalComponent implements OnInit, OnDestroy {
  private readonly api = inject(PendulumApi);
  readonly updates = inject(UpdateStore);
  private readonly modalRef = inject(StrataModalRef);

  readonly updating = signal(false);
  readonly updateProgress = signal<UpdateProgress | null>(null);
  readonly updateError = signal('');

  readonly currentVersion = computed(
    () => this.updates.result()?.currentVersion || this.updates.currentVersion,
  );
  readonly latestVersion = computed(() => this.updates.result()?.latestVersion || '');
  readonly updateAvailable = computed(() => !!this.updates.result()?.updateAvailable);

  private offUpdateProgress: (() => void) | undefined;

  ngOnInit(): void {
    this.offUpdateProgress = this.api.onEventWithData<UpdateProgress>('update:progress', (p) => {
      if (p) {
        this.updateProgress.set(p);
      }
    });
    if (!this.updates.result()) {
      void this.updates.check(false);
    }
  }

  ngOnDestroy(): void {
    this.offUpdateProgress?.();
  }

  async checkForUpdates(): Promise<void> {
    this.updateError.set('');
    await this.updates.check(false);
  }

  async installUpdate(): Promise<void> {
    this.updateError.set('');
    this.updating.set(true);
    this.updateProgress.set({
      stage: 'downloading',
      bytesDownloaded: 0,
      totalBytes: 0,
      percent: 0,
      message: 'Preparing update…',
    });
    try {
      await this.api.installUpdate();
    } catch (err) {
      this.updating.set(false);
      this.updateError.set(err instanceof Error ? err.message : String(err));
    }
  }

  async downloadUpdate(): Promise<void> {
    const res = this.updates.result();
    const url = res?.downloadUrl || res?.releaseUrl;
    if (!url) {
      return;
    }
    try {
      await this.api.openExternalURL(url);
    } catch {
    }
  }

  async openReleaseNotes(): Promise<void> {
    const url = this.updates.result()?.releaseUrl;
    if (!url) {
      return;
    }
    try {
      await this.api.openExternalURL(url);
    } catch {
    }
  }

  close(): void {
    if (this.updating()) {
      return;
    }
    this.modalRef.close();
  }
}
