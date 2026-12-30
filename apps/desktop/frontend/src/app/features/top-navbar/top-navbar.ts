import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import {
  StrataActionMenuComponent,
  StrataActionMenuItemComponent,
  StrataActionMenuTriggerDirective,
  StrataButtonDirective,
  StrataIconComponent,
  StrataSelectItemComponent,
  StrataSelectTriggerDirective,
  StrataSingleSelectComponent,
} from 'ngx-strata';
import type { WorkspaceEntry } from '../../../bindings/github.com/olinone/pendulum/internal/registry/models';
import type { GitStatus } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { EnvironmentItem, envTextColor } from '../../core/state/models';

@Component({
  selector: 'app-top-navbar',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataActionMenuComponent,
    StrataActionMenuItemComponent,
    StrataActionMenuTriggerDirective,
    StrataButtonDirective,
    StrataIconComponent,
    StrataSingleSelectComponent,
    StrataSelectItemComponent,
    StrataSelectTriggerDirective,
  ],
  templateUrl: './top-navbar.html',
  styleUrl: './top-navbar.css',
})
export class TopNavbarComponent {
  readonly workspaces = input<WorkspaceEntry[]>([]);
  readonly activeWorkspacePath = input<string>('');
  readonly workspaceName = input<string>('');
  readonly externalChanges = input<boolean>(false);
  readonly gitStatus = input<GitStatus | null>(null);
  readonly gitBusy = input<boolean>(false);
  readonly locked = input<boolean>(false);
  readonly environments = input<EnvironmentItem[]>([]);
  readonly activeEnvId = input<string>('');
  readonly activeEnv = input<EnvironmentItem | null>(null);

  readonly workspaceSelected = output<unknown>();
  readonly newWorkspace = output<void>();
  readonly reloadWorkspace = output<void>();
  readonly revealFolder = output<void>();
  readonly exportBundle = output<void>();
  readonly workspaceSettings = output<void>();
  readonly gitCommit = output<void>();
  readonly gitPush = output<void>();
  readonly gitPull = output<void>();
  readonly gitFetch = output<void>();
  readonly gitSwitchBranch = output<string>();
  readonly gitNewBranch = output<void>();
  readonly gitDeleteBranch = output<string>();
  readonly gitPruneBranches = output<void>();
  readonly toggleLock = output<void>();
  readonly envSelected = output<unknown>();
  readonly editEnvironments = output<void>();

  readonly envTextColor = envTextColor;

  readonly activeWorkspaceLabel = computed(
    () =>
      this.workspaceName() ||
      this.workspaces().find((w) => w.path === this.activeWorkspacePath())?.name ||
      'Workspace',
  );

  readonly deletableBranches = computed(() => {
    const git = this.gitStatus();
    return (git?.localBranches ?? []).filter(
      (b) => b !== git?.branch && b !== 'main' && b !== 'master',
    );
  });

  readonly prunableBranches = computed(() => this.gitStatus()?.prunableBranches ?? []);

  gitTooltip(): string {
    const st = this.gitStatus();
    if (!st?.isRepo) {
      return 'Git';
    }
    const details: string[] = [];
    const changes = st.changes?.length ?? 0;
    if (changes > 0) {
      details.push(`${changes} uncommitted file${changes === 1 ? '' : 's'}`);
    }
    if (st.ahead > 0) {
      details.push(`${st.ahead} commit${st.ahead === 1 ? '' : 's'} to push`);
    }
    if (st.behind > 0) {
      details.push(`${st.behind} commit${st.behind === 1 ? '' : 's'} to pull`);
    }
    if (details.length === 0) {
      return 'Git (up to date)';
    }
    return `Git — ${details.join(', ')}`;
  }
}
