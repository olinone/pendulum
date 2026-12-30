import {
  ChangeDetectionStrategy,
  Component,
  OnInit,
  computed,
  inject,
  input,
  signal,
  viewChild,
} from '@angular/core';
import {
  StrataButtonDirective,
  StrataButtonGroupComponent,
  StrataModalBodyComponent,
  StrataModalFooterComponent,
  StrataModalRef,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
} from 'ngx-strata';
import { WorkspaceSnapshot } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import {
  EmptyRepoClonedEvent,
  WorkspaceCloneFormComponent,
} from '../../shared/ui/workspace-forms/workspace-clone-form/workspace-clone-form';
import { WorkspaceCreateFormComponent } from '../../shared/ui/workspace-forms/workspace-create-form/workspace-create-form';
import { WorkspaceImportBundleFormComponent } from '../../shared/ui/workspace-forms/workspace-import-bundle-form/workspace-import-bundle-form';
import { WorkspaceOpenFormComponent } from '../../shared/ui/workspace-forms/workspace-open-form/workspace-open-form';

export type AddWorkspaceMode = 'new' | 'open' | 'clone' | 'import';

export interface AddWorkspaceModalResult {
  snapshot?: WorkspaceSnapshot;
  workspaceSwitched?: boolean;
}

@Component({
  selector: 'app-add-workspace-modal',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataModalBodyComponent,
    StrataModalFooterComponent,
    StrataButtonGroupComponent,
    StrataButtonDirective,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    WorkspaceCreateFormComponent,
    WorkspaceOpenFormComponent,
    WorkspaceCloneFormComponent,
    WorkspaceImportBundleFormComponent,
  ],
  templateUrl: './add-workspace-modal.html',
  styleUrl: './add-workspace-modal.css',
})
export class AddWorkspaceModalComponent implements OnInit {
  readonly initialMode = input<AddWorkspaceMode>('new');

  readonly mode = signal<AddWorkspaceMode>('new');
  readonly prefilledName = signal('My Workspace');
  readonly prefilledLocation = signal('');
  readonly clonedNotice = signal('');

  private readonly createForm = viewChild(WorkspaceCreateFormComponent);
  private readonly openForm = viewChild(WorkspaceOpenFormComponent);
  private readonly cloneForm = viewChild(WorkspaceCloneFormComponent);
  private readonly importForm = viewChild(WorkspaceImportBundleFormComponent);

  private readonly modalRef = inject(StrataModalRef);

  readonly submitDisabled = computed(() => {
    switch (this.mode()) {
      case 'new':
        return this.createForm()?.submitDisabled() ?? true;
      case 'open':
        return this.openForm()?.submitDisabled() ?? true;
      case 'clone':
        return this.cloneForm()?.submitDisabled() ?? true;
      case 'import':
        return this.importForm()?.submitDisabled() ?? true;
    }
  });

  readonly submitLabel = computed(() => {
    switch (this.mode()) {
      case 'new':
        return this.createForm()?.busy() ? 'Creating…' : 'Create Workspace';
      case 'open':
        return this.openForm()?.busy() ? 'Opening…' : 'Open Workspace';
      case 'clone':
        return this.cloneForm()?.submitLabel() ?? 'Clone & Open';
      case 'import':
        return this.importForm()?.busy() ? 'Importing…' : 'Import Workspace';
    }
  });

  ngOnInit(): void {
    this.mode.set(this.initialMode());
  }

  onModeChange(value: unknown): void {
    if (value !== 'new' && value !== 'open' && value !== 'clone' && value !== 'import') {
      return;
    }
    this.mode.set(value);
    this.clonedNotice.set('');
  }

  onEmptyRepoCloned(event: EmptyRepoClonedEvent): void {
    this.prefilledName.set(event.repoName);
    this.prefilledLocation.set(event.dir);
    this.clonedNotice.set(
      `Cloned to ${event.dir}. No Pendulum workspace was found — initialize one here (or append a subfolder).`,
    );
    this.mode.set('new');
  }

  onWorkspaceCreated(snapshot: WorkspaceSnapshot): void {
    this.modalRef.close({ snapshot } satisfies AddWorkspaceModalResult);
  }

  onWorkspaceOpened(): void {
    this.modalRef.close({ workspaceSwitched: true } satisfies AddWorkspaceModalResult);
  }

  cancel(): void {
    this.modalRef.close();
  }

  submit(): void {
    switch (this.mode()) {
      case 'new':
        void this.createForm()?.submit();
        break;
      case 'open':
        void this.openForm()?.submit();
        break;
      case 'clone':
        void this.cloneForm()?.submit();
        break;
      case 'import':
        void this.importForm()?.submit();
        break;
    }
  }
}
