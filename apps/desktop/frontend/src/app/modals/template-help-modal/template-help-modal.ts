import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import {
  StrataButtonDirective,
  StrataDividerComponent,
  StrataIconComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
} from 'ngx-strata';
import { PluginStore } from '../../core/state/plugin-store';
import { HelperCategory, RUNTIME_HELPERS } from '../../shared/utils/template-resolver';

interface HelperGroupView {
  category: HelperCategory | 'Plugin Helpers';
  items: {
    name: string;
    argsHint?: string;
    description: string;
    preview: string;
    external?: boolean;
  }[];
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
    label: 'External Plugin',
    dotClass: 'dot-external',
    description: 'Fetched on send by an enabled plugin (e.g. 1Password)',
  },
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
  private readonly plugins = inject(PluginStore);

  readonly scopes = SCOPE_INFO;
  readonly copiedHelper = signal('');
  readonly helperGroups = computed<readonly HelperGroupView[]>(() => {
    const groups: HelperGroupView[] = (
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
    const ext = this.plugins.enabledExternalHelpers();
    if (ext.length > 0) {
      groups.push({
        category: 'Plugin Helpers',
        items: ext.map((h) => ({
          name: h.name,
          argsHint: h.argsHint,
          description: h.description,
          preview: `${h.pluginName} (external${h.secret ? ' · secret' : ''})`,
          external: h.external,
        })),
      });
    }
    return groups;
  });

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
