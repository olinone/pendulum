import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { PendulumApi } from '../../../core/api/pendulum-api';
import { createMockPendulumApi } from '../../../core/api/pendulum-api.mock';
import { PresetItem } from '../../../core/state/models';
import { WorkspaceStore } from '../../../core/state/workspace-store';
import { APP_ICONS } from '../../../shared/utils/icon.config';
import { PresetDrawerComponent } from './preset-drawer';

describe('PresetDrawerComponent', () => {
  let fixture: ComponentFixture<PresetDrawerComponent>;
  let component: PresetDrawerComponent;
  let workspace: WorkspaceStore;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [PresetDrawerComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: PendulumApi, useValue: createMockPendulumApi() },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(PresetDrawerComponent);
    component = fixture.componentInstance;
    workspace = TestBed.inject(WorkspaceStore);
    workspace.locked.set(false);
    workspace.presets.set([
      {
        id: 'pre-1',
        name: 'Negative Balance',
        description: 'Customer with negative balance',
        envOverride: '',
        variables: [{ id: 1, key: 'customerId', value: 'cust_neg', secret: false, revealed: false }],
      },
    ]);
    workspace.editingPresetId.set('pre-1');
    fixture.detectChanges();
  });

  it('renders preset name, multiline description with encryption note, and no switcher', () => {
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Description');
    expect(text).toContain('Stored in plaintext in Git');
    expect(text).toContain('Variables');
    expect(fixture.nativeElement.querySelector('textarea')).toBeTruthy();
    expect(fixture.nativeElement.querySelector('button[aria-label="New preset"]')).toBeNull();

    workspace.encryptPresetDescriptions.set(true);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Encrypted in Git (Workspace Settings).');
  });

  it('emits deletePreset when delete button is clicked', () => {
    const deleted: PresetItem[] = [];
    component.deletePreset.subscribe((p) => deleted.push(p));

    (
      fixture.nativeElement.querySelector('button[aria-label="Delete preset"]') as HTMLButtonElement
    ).click();
    expect(deleted).toHaveLength(1);
    expect(deleted[0].id).toBe('pre-1');
  });
});
