import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { vi } from 'vitest';
import { APP_ICONS } from '../../../shared/utils/icon.config';
import { ResponseTableComponent } from './response-table';

describe('ResponseTableComponent', () => {
  let fixture: ComponentFixture<ResponseTableComponent>;
  let component: ResponseTableComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ResponseTableComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(ResponseTableComponent);
    component = fixture.componentInstance;
  });

  it('shows fallback message state for non-JSON responses and emits switchFormat', () => {
    fixture.componentRef.setInput('rawBody', 'plain text response');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('Table view requires JSON');

    const switched: string[] = [];
    component.switchFormat.subscribe((f) => switched.push(f));

    const buttons = Array.from(fixture.nativeElement.querySelectorAll('button')) as HTMLButtonElement[];
    buttons.find((b) => b.textContent?.includes('Switch to Pretty'))?.click();
    buttons.find((b) => b.textContent?.includes('View Raw'))?.click();
    expect(switched).toEqual(['pretty', 'raw']);
  });

  it('renders nested JSON, expands/collapses, filters deep keys, and copies cell values', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText },
      configurable: true,
    });

    fixture.componentRef.setInput(
      'rawBody',
      JSON.stringify({
        ok: true,
        users: [{ id: 1, profile: { email: 'ada@example.com' } }],
      }),
    );
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('ok');
    expect(fixture.nativeElement.textContent).toContain('users');

    component.collapseAll();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).not.toContain('ada@example.com');

    component.expandAll();
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('ada@example.com');

    component.collapseAll();
    component.filterQuery.set('ada@example');
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('email');
    expect(fixture.nativeElement.textContent).toContain('ada@example.com');
    expect(component.matchCountLabel()).toBe('1 match');

    const emailNode = component.displayedRows().find((r) => r.node.key === 'email')!.node;
    await component.copyNodeValue(emailNode);
    expect(writeText).toHaveBeenCalledWith('ada@example.com');
    expect(component.copiedPath()).toBe('$.users[0].profile.email');
  });
});
