import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import {
  StrataButtonDirective,
  StrataDividerComponent,
  StrataIconComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
} from 'ngx-strata';
import { HelperCategory, RUNTIME_HELPERS } from '../../shared/utils/template-resolver';

interface HelperGroupView {
  category: HelperCategory;
  items: { name: string; argsHint?: string; description: string; preview: string }[];
}

interface ScopeInfo {
  label: string;
  dotClass: string;
  description: string;
}

const SCOPE_INFO: readonly ScopeInfo[] = [
  { label: 'Preset', dotClass: 'dot-preset', description: 'Active preset variable bundle' },
  {
    label: 'Collection',
    dotClass: 'dot-collection',
    description: 'Shared variables on the parent collection',
  },
  { label: 'Env', dotClass: 'dot-env', description: 'Active environment variables' },
  { label: 'Global', dotClass: 'dot-global', description: 'Workspace-wide fallback variables' },
  { label: 'Helper', dotClass: 'dot-helper', description: 'Generated dynamically on send' },
  {
    label: 'Unresolved',
    dotClass: 'dot-unresolved',
    description: 'Missing variable or unknown helper (blocks send)',
  },
];

@Component({
  selector: 'app-template-help-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonDirective,
    StrataDividerComponent,
    StrataIconComponent,
  ],
  templateUrl: './template-help-modal.html',
  styleUrl: './template-help-modal.css',
})
export class TemplateHelpModalComponent {
  private readonly modalRef = inject(StrataModalRef);

  readonly scopes = SCOPE_INFO;
  readonly copiedHelper = signal('');
  readonly helperGroups: readonly HelperGroupView[] = (
    ['IDs & Random', 'Dates & Times', 'Encoding & Hashing'] as const
  ).map((category) => ({
    category,
    items: RUNTIME_HELPERS.filter((h) => h.category === category).map((h) => ({
      name: h.name,
      argsHint: h.argsHint,
      description: h.description,
      preview: h.preview(),
    })),
  }));

  private copyTimer: ReturnType<typeof setTimeout> | null = null;

  async copyHelper(name: string): Promise<void> {
    const token = `{[${name}]}`;
    try {
      await navigator.clipboard.writeText(token);
      this.copiedHelper.set(name);
      if (this.copyTimer) {
        clearTimeout(this.copyTimer);
      }
      this.copyTimer = setTimeout(() => {
        this.copiedHelper.set('');
      }, 1500);
    } catch {
      // Clipboard may be unavailable in restricted contexts.
    }
  }

  close(): void {
    this.modalRef.close();
  }
}
