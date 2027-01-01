import {
  ChangeDetectionStrategy,
  Component,
  OnInit,
  computed,
  inject,
  output,
  signal,
} from '@angular/core';
import {
  StrataButtonDirective,
  StrataCardComponent,
  StrataDividerComponent,
  StrataIconComponent,
  StrataStepComponent,
  StrataStepperComponent,
  StrataTagComponent,
  StrataThemeDirective,
  StrataToggleComponent,
} from 'ngx-strata';
import type { Status as CLIStatus } from '../../../bindings/github.com/olinone/pendulum/internal/cliinstall/models';
import type { PluginInfo } from '../../../bindings/github.com/olinone/pendulum/internal/plugins/models';
import { WorkspaceSnapshot } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { PendulumApi } from '../../core/api/pendulum-api';
import { PluginStore } from '../../core/state/plugin-store';
import {
  EmptyRepoClonedEvent,
  WorkspaceCloneFormComponent,
} from '../../shared/ui/workspace-forms/workspace-clone-form/workspace-clone-form';
import { WorkspaceCreateFormComponent } from '../../shared/ui/workspace-forms/workspace-create-form/workspace-create-form';
import { WorkspaceImportBundleFormComponent } from '../../shared/ui/workspace-forms/workspace-import-bundle-form/workspace-import-bundle-form';

export type OnboardingStep = 'choose' | 'create' | 'clone' | 'import' | 'cli' | 'plugins';

@Component({
  selector: 'app-onboarding',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataButtonDirective,
    StrataCardComponent,
    StrataDividerComponent,
    StrataIconComponent,
    StrataStepComponent,
    StrataStepperComponent,
    StrataTagComponent,
    StrataThemeDirective,
    StrataToggleComponent,
    WorkspaceCreateFormComponent,
    WorkspaceCloneFormComponent,
    WorkspaceImportBundleFormComponent,
  ],
  templateUrl: './onboarding.html',
  styleUrl: './onboarding.css',
})
export class OnboardingComponent implements OnInit {
  readonly unlocked = output<WorkspaceSnapshot>();
  readonly workspaceOpened = output<void>();

  private readonly api = inject(PendulumApi);
  private readonly pluginStore = inject(PluginStore);

  readonly step = signal<OnboardingStep>('choose');
  readonly cliStatus = signal<CLIStatus | null>(null);
  readonly showCliStep = computed(
    () => !!this.cliStatus()?.canInstall && !this.cliStatus()?.installed,
  );
  readonly builtinPlugins = computed<PluginInfo[]>(() =>
    this.pluginStore.plugins().filter((p) => p.manifest.builtin),
  );
  readonly showPluginsStep = computed(() => this.builtinPlugins().length > 0);
  readonly anyPluginEnabled = computed(() => this.builtinPlugins().some((p) => p.enabled));
  readonly stepperIndex = computed(() => {
    const s = this.step();
    if (s === 'choose') {
      return 0;
    }
    if (s === 'cli') {
      return 2;
    }
    if (s === 'plugins') {
      return this.showCliStep() ? 3 : 2;
    }
    return 1;
  });

  readonly prefilledName = signal('My Workspace');
  readonly prefilledLocation = signal('');
  readonly clonedNotice = signal('');

  readonly cliBusy = signal(false);
  readonly cliInstalled = signal(false);
  readonly cliMessage = signal('');
  readonly cliError = signal('');
  readonly pluginBusyId = signal('');
  readonly pluginError = signal('');

  readonly pendingSnapshot = signal<WorkspaceSnapshot | null>(null);
  readonly pendingOpened = signal(false);
  readonly error = signal('');

  async ngOnInit(): Promise<void> {
    void this.pluginStore.load();
    try {
      const cli = await this.api.cliStatus();
      if (cli) {
        this.cliStatus.set(cli);
      }
    } catch {
    }
  }

  enterCreate(): void {
    this.error.set('');
    this.prefilledName.set('My Workspace');
    this.prefilledLocation.set('');
    this.clonedNotice.set('');
    this.step.set('create');
  }

  enterClone(): void {
    this.error.set('');
    this.step.set('clone');
  }

  enterImport(): void {
    this.error.set('');
    this.step.set('import');
  }

  goBack(): void {
    this.step.set('choose');
    this.error.set('');
    this.clonedNotice.set('');
  }

  onEmptyRepoCloned(event: EmptyRepoClonedEvent): void {
    this.prefilledName.set(event.repoName);
    this.prefilledLocation.set(event.dir);
    this.clonedNotice.set(
      `Cloned to ${event.dir}. No Pendulum workspace was found — initialize one here.`,
    );
    this.step.set('create');
  }

  async openExistingFolder(): Promise<void> {
    this.error.set('');
    try {
      const next = await this.api.openExistingWorkspace();
      if (next && next.path) {
        this.onWorkspaceOpened();
      }
    } catch (err) {
      this.error.set(err instanceof Error ? err.message : String(err));
    }
  }

  onWorkspaceCreated(snap: WorkspaceSnapshot): void {
    this.finishOrShowCli(snap, false);
  }

  onWorkspaceOpened(): void {
    this.finishOrShowCli(null, true);
  }

  private finishOrShowCli(snap: WorkspaceSnapshot | null, opened: boolean): void {
    if (this.showCliStep()) {
      this.pendingSnapshot.set(snap);
      this.pendingOpened.set(opened);
      this.step.set('cli');
      return;
    }
    if (this.showPluginsStep()) {
      this.pendingSnapshot.set(snap);
      this.pendingOpened.set(opened);
      this.step.set('plugins');
      return;
    }
    if (snap) {
      this.unlocked.emit(snap);
    } else if (opened) {
      this.workspaceOpened.emit();
    }
  }

  continueFromCli(): void {
    if (this.showPluginsStep()) {
      this.step.set('plugins');
      return;
    }
    this.completeOnboarding();
  }

  async togglePlugin(plugin: PluginInfo, enabled: boolean): Promise<void> {
    this.pluginError.set('');
    this.pluginBusyId.set(plugin.manifest.id);
    try {
      await this.pluginStore.updateConfig(plugin.manifest.id, enabled, { ...(plugin.config ?? {}) });
    } catch (err) {
      this.pluginError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.pluginBusyId.set('');
    }
  }

  async installCLI(): Promise<void> {
    this.cliError.set('');
    this.cliBusy.set(true);
    try {
      const res = await this.api.installCLI();
      if (res) {
        this.cliStatus.set(res);
        this.cliInstalled.set(!!res.installed);
        this.cliMessage.set(res.message || 'pendulum CLI installed.');
      }
    } catch (err) {
      this.cliError.set(err instanceof Error ? err.message : String(err));
    } finally {
      this.cliBusy.set(false);
    }
  }

  completeOnboarding(): void {
    const snap = this.pendingSnapshot();
    const opened = this.pendingOpened();
    this.pendingSnapshot.set(null);
    this.pendingOpened.set(false);
    if (snap) {
      this.unlocked.emit(snap);
    } else if (opened) {
      this.workspaceOpened.emit();
    }
  }
}
