import { ChangeDetectionStrategy, Component, computed, inject, input, output, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
} from 'ngx-strata';
import { PendulumApi } from '../../../../core/api/pendulum-api';

@Component({
  selector: 'app-workspace-open-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
  ],
  templateUrl: './workspace-open-form.html',
  styleUrl: './workspace-open-form.css',
})
export class WorkspaceOpenFormComponent {
  readonly showSubmitButton = input<boolean>(false);
  readonly opened = output<void>();

  readonly openLocation = signal('');
  readonly busy = signal(false);
  readonly error = signal('');

  readonly submitDisabled = computed(() => this.busy() || this.openLocation().trim() === '');

  private readonly api = inject(PendulumApi);

  async browseOpenFolder(): Promise<void> {
    this.error.set('');
    try {
      const picked = await this.api.pickWorkspaceFolder(this.openLocation());
      if (picked) {
        this.openLocation.set(picked);
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  async submit(): Promise<void> {
    if (this.busy()) {
      return;
    }
    const loc = this.openLocation().trim();
    if (!loc) {
      this.error.set('Choose a workspace folder.');
      return;
    }
    this.busy.set(true);
    this.error.set('');
    try {
      await this.api.openWorkspaceAt(loc);
      this.opened.emit();
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.busy.set(false);
    }
  }
}
