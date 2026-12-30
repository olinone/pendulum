import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideStrata } from 'ngx-strata';
import { Status as CLIStatus } from '../../../../bindings/github.com/olinone/pendulum/internal/cliinstall/models';
import { SettingsGeneralTabComponent } from './settings-general-tab';

describe('SettingsGeneralTabComponent', () => {
  beforeAll(() => {
    if (typeof globalThis.ResizeObserver === 'undefined') {
      globalThis.ResizeObserver = class ResizeObserver {
        observe(): void {}
        unobserve(): void {}
        disconnect(): void {}
      };
    }
  });

  let fixture: ComponentFixture<SettingsGeneralTabComponent>;
  let component: SettingsGeneralTabComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [SettingsGeneralTabComponent],
      providers: [provideStrata()],
    }).compileComponents();

    fixture = TestBed.createComponent(SettingsGeneralTabComponent);
    component = fixture.componentInstance;
  });

  it('shows Install CLI when not installed and emits installCLI', () => {
    fixture.componentRef.setInput(
      'cliStatus',
      new CLIStatus({ installed: false, canInstall: true, message: 'Not installed' }),
    );
    fixture.detectChanges();

    let installs = 0;
    component.installCLI.subscribe(() => installs++);

    const btn = Array.from(fixture.nativeElement.querySelectorAll('button')).find((b) =>
      (b as HTMLButtonElement).textContent?.includes('Install CLI'),
    ) as HTMLButtonElement;
    expect(btn).toBeTruthy();
    btn.click();
    expect(installs).toBe(1);
  });

  it('shows Uninstall CLI when installed and emits uninstallCLI and resetApp', () => {
    fixture.componentRef.setInput(
      'cliStatus',
      new CLIStatus({ installed: true, managedByOs: false, message: 'Installed' }),
    );
    fixture.detectChanges();

    let uninstalls = 0;
    let resets = 0;
    component.uninstallCLI.subscribe(() => uninstalls++);
    component.resetApp.subscribe(() => resets++);

    const buttons = Array.from(fixture.nativeElement.querySelectorAll('button')) as HTMLButtonElement[];
    buttons.find((b) => b.textContent?.includes('Uninstall CLI'))?.click();
    buttons.find((b) => b.textContent?.includes('Reset App…'))?.click();

    expect(uninstalls).toBe(1);
    expect(resets).toBe(1);
  });
});
