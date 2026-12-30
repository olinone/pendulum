import { ChangeDetectionStrategy, Component, inject, input, output, signal } from '@angular/core';
import {
  StrataActionMenuComponent,
  StrataActionMenuItemComponent,
  StrataButtonDirective,
  StrataIconComponent,
  StrataSegmentedControlComponent,
  StrataSegmentedControlItemComponent,
  StrataSidemenuComponent,
  StrataSidemenuItemDirective,
  StrataSidemenuItemGroupComponent,
  StrataSidemenuSectionComponent,
  StrataSplitButtonComponent,
} from 'ngx-strata';
import type { Request as VaultRequest } from '../../../bindings/github.com/olinone/pendulum/internal/vault/models';
import { DrawerMode, PresetItem, methodColor } from '../../core/state/models';
import { WorkspaceStore } from '../../core/state/workspace-store';

@Component({
  selector: 'app-sidebar',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    StrataActionMenuComponent,
    StrataActionMenuItemComponent,
    StrataButtonDirective,
    StrataIconComponent,
    StrataSegmentedControlComponent,
    StrataSegmentedControlItemComponent,
    StrataSidemenuComponent,
    StrataSidemenuSectionComponent,
    StrataSidemenuItemGroupComponent,
    StrataSidemenuItemDirective,
    StrataSplitButtonComponent,
  ],
  templateUrl: './sidebar.html',
  styleUrl: './sidebar.css',
})
export class SidebarComponent {
  readonly workspace = inject(WorkspaceStore);

  readonly drawer = input<DrawerMode>(null);

  readonly openCollection = output<string>();
  readonly addCollection = output<void>();
  readonly openPreset = output<string>();
  readonly addPreset = output<void>();
  readonly deletePreset = output<PresetItem>();
  readonly deleteRequest = output<VaultRequest>();
  readonly importCurl = output<void>();
  readonly importOpenAPI = output<void>();

  readonly sidebarTab = signal<'requests' | 'presets'>('requests');

  readonly methodColor = methodColor;

  onCollectionGroupClick(event: MouseEvent, collectionId: string): void {
    const target = event.target as HTMLElement | null;
    if (!target || target.closest('.st-sidemenu-item-group-content') || target.closest('button')) {
      return;
    }
    event.preventDefault();
    this.openCollection.emit(collectionId);
  }
}
