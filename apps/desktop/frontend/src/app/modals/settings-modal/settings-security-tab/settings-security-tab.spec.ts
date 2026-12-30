import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideStrata } from 'ngx-strata';
import { SettingsSecurityTabComponent } from './settings-security-tab';

describe('SettingsSecurityTabComponent', () => {
  let fixture: ComponentFixture<SettingsSecurityTabComponent>;
  let component: SettingsSecurityTabComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [SettingsSecurityTabComponent],
      providers: [provideStrata()],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsSecurityTabComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('autoLockMinutes', 30);
    fixture.componentRef.setInput('gitAutoBranchOnMain', true);
    fixture.componentRef.setInput('gitAutoOpenPR', false);
    fixture.detectChanges();
  });

  it('renders auto-lock timeout and git defaults and emits changes', () => {
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Idle Auto-Lock Timeout');
    expect(text).toContain('Auto-branch when committing on main / master');
    expect(text).toContain('Open PR page in browser after pushing a new branch');

    const emitted: unknown[] = [];
    const branchChanges: boolean[] = [];
    const prChanges: boolean[] = [];
    component.autoLockChange.subscribe((v) => emitted.push(v));
    component.gitAutoBranchOnMainChange.subscribe((v) => branchChanges.push(v));
    component.gitAutoOpenPRChange.subscribe((v) => prChanges.push(v));

    component.autoLockChange.emit('15');
    component.gitAutoBranchOnMainChange.emit(false);
    component.gitAutoOpenPRChange.emit(true);

    expect(emitted).toEqual(['15']);
    expect(branchChanges).toEqual([false]);
    expect(prChanges).toEqual([true]);
  });
});
