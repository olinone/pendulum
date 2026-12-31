import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { StrataModalRef, provideIcons, provideStrata } from 'ngx-strata';
import { APP_ICONS } from '../../shared/utils/icon.config';
import { RUNTIME_HELPERS } from '../../shared/utils/template-resolver';
import { TemplateHelpModalComponent } from './template-help-modal';

describe('TemplateHelpModalComponent', () => {
  let fixture: ComponentFixture<TemplateHelpModalComponent>;
  let closeSpy: ReturnType<typeof vi.fn>;

  beforeEach(async () => {
    closeSpy = vi.fn();
    await TestBed.configureTestingModule({
      imports: [TemplateHelpModalComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
        { provide: StrataModalRef, useValue: { close: closeSpy } },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(TemplateHelpModalComponent);
    fixture.detectChanges();
  });

  it('renders precedence info and all runtime helpers', () => {
    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('CLI override > Preset > Collection > Env > Global');
    for (const h of RUNTIME_HELPERS) {
      expect(text).toContain(`{[${h.name}]}`);
    }
  });

  it('copies a helper token to the clipboard and closes on Done', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });

    const copyBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Copy {[ulid]}"]',
    ) as HTMLButtonElement;
    expect(copyBtn).toBeTruthy();
    copyBtn.click();
    await Promise.resolve();
    expect(writeText).toHaveBeenCalledWith('{[ulid]}');

    const doneBtn = Array.from(fixture.nativeElement.querySelectorAll('button')).find((b) =>
      (b as HTMLButtonElement).textContent?.includes('Done'),
    ) as HTMLButtonElement;
    doneBtn.click();
    expect(closeSpy).toHaveBeenCalledTimes(1);
  });
});
