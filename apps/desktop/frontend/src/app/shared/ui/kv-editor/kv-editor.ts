import { ChangeDetectionStrategy, Component, computed, input, output, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import {
  StrataButtonDirective,
  StrataCheckboxComponent,
  StrataIconComponent,
  StrataInputFieldComponent,
  StrataNativeInputRefDirective,
  StrataToggleComponent,
} from 'ngx-strata';
import { ResolveContext } from '../../utils/template-resolver';
import { VarInputComponent } from '../var-input/var-input';

export interface KvRow {
  id?: string | number;
  key: string;
  value: string;
  enabled?: boolean;
  secret?: boolean;
}

@Component({
  selector: 'app-kv-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    StrataButtonDirective,
    StrataCheckboxComponent,
    StrataIconComponent,
    StrataInputFieldComponent,
    StrataNativeInputRefDirective,
    StrataToggleComponent,
    VarInputComponent,
  ],
  templateUrl: './kv-editor.html',
  styleUrl: './kv-editor.css',
})
export class KvEditorComponent {
  readonly rows = input.required<KvRow[]>();
  readonly showEnabled = input<boolean>(true);
  readonly showSecret = input<boolean>(false);
  readonly showHeader = input<boolean>(false);
  readonly keyVarInput = input<boolean>(false);
  readonly keyPlaceholder = input<string>('Key');
  readonly valuePlaceholder = input<string>('Value');
  readonly resolveContext = input<ResolveContext | null>(null);
  readonly readonly = input<boolean>(false);

  readonly rowsChange = output<KvRow[]>();

  readonly draftKey = signal('');
  readonly draftValue = signal('');
  readonly draftEnabled = signal(true);
  readonly draftSecret = signal(false);

  readonly hasDraftContent = computed(
    () => this.draftKey().trim().length > 0 || this.draftValue().trim().length > 0,
  );

  readonly gridColumns = computed(() => {
    if (this.readonly()) {
      return '1fr 1fr';
    }
    const cols: string[] = [];
    if (this.showEnabled()) {
      cols.push('auto');
    }
    if (this.showSecret()) {
      cols.push('minmax(0, 1fr)', 'minmax(0, 1.4fr)', 'auto');
    } else {
      cols.push('1fr', '1fr');
    }
    cols.push('32px');
    return cols.join(' ');
  });

  trackRow(index: number, row: KvRow): string | number {
    return row.id ?? index;
  }

  updateRow(index: number, patch: Partial<KvRow>): void {
    if (this.readonly()) {
      return;
    }
    const next = this.rows().map((row, i) => (i === index ? { ...row, ...patch } : row));
    this.rowsChange.emit(next);
  }

  removeRow(index: number): void {
    if (this.readonly()) {
      return;
    }
    const next = this.rows().filter((_, i) => i !== index);
    this.rowsChange.emit(next);
  }

  onDraftFocusOut(event: FocusEvent): void {
    if (this.readonly()) {
      return;
    }
    const container = event.currentTarget as HTMLElement | null;
    const nextTarget = event.relatedTarget as Node | null;
    if (container && nextTarget && container.contains(nextTarget)) {
      return;
    }
    this.commitDraft();
  }

  commitDraft(): void {
    if (this.readonly() || !this.hasDraftContent()) {
      return;
    }
    const newRow: KvRow = {
      key: this.draftKey(),
      value: this.draftValue(),
    };
    if (this.showEnabled()) {
      newRow.enabled = this.draftEnabled();
    }
    if (this.showSecret()) {
      newRow.secret = this.draftSecret();
    }
    this.rowsChange.emit([...this.rows(), newRow]);
    this.draftKey.set('');
    this.draftValue.set('');
    this.draftEnabled.set(true);
    this.draftSecret.set(false);
  }
}
