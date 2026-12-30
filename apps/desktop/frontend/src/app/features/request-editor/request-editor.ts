import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { StrataTabItemComponent, StrataTabsComponent } from 'ngx-strata';
import { RequestTab } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';
import { AuthTabComponent } from './auth-tab';
import { BodyTabComponent } from './body-tab';
import { HeadersTabComponent } from './headers-tab';
import { OptionsTabComponent } from './options-tab';
import { ParamsTabComponent } from './params-tab';

@Component({
  selector: 'app-request-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataTabsComponent,
    StrataTabItemComponent,
    ParamsTabComponent,
    HeadersTabComponent,
    AuthTabComponent,
    BodyTabComponent,
    OptionsTabComponent,
  ],
  templateUrl: './request-editor.html',
  styleUrl: './request-editor.css',
})
export class RequestEditorComponent {
  readonly workspace = inject(WorkspaceStore);
  readonly activeTab = signal<RequestTab>('body');
}
