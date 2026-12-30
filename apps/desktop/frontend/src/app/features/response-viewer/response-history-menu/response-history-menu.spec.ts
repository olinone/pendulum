import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { Entry as HistoryEntry } from '../../../../bindings/github.com/olinone/pendulum/internal/history/models';
import { APP_ICONS } from '../../../shared/utils/icon.config';
import { ResponseHistoryMenuComponent } from './response-history-menu';

describe('ResponseHistoryMenuComponent', () => {
  let fixture: ComponentFixture<ResponseHistoryMenuComponent>;
  let component: ResponseHistoryMenuComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [ResponseHistoryMenuComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(ResponseHistoryMenuComponent);
    component = fixture.componentInstance;
  });

  it('shows empty, sending, and active-run trigger states', () => {
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('No response yet');
    expect((fixture.nativeElement.querySelector('button') as HTMLButtonElement).disabled).toBe(true);

    fixture.componentRef.setInput('sending', true);
    fixture.componentRef.setInput('formattedElapsed', '1.2 s');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('st-spinner')).toBeTruthy();
    expect(fixture.nativeElement.textContent).toContain('Sending…');
    expect(fixture.nativeElement.textContent).toContain('1.2 s');

    const nowTs = new Date().toISOString();
    const entry = new HistoryEntry({
      id: 'h-1',
      status: 200,
      durationMs: 34,
      sizeBytes: 1024,
      timestamp: nowTs,
    });
    fixture.componentRef.setInput('sending', false);
    fixture.componentRef.setInput('entries', [entry]);
    fixture.componentRef.setInput('activeHistoryId', 'h-1');
    fixture.componentRef.setInput('activeEntry', entry);
    fixture.componentRef.setInput('responseStatus', '200 OK');
    fixture.componentRef.setInput('responseStatusTheme', 'success');
    fixture.componentRef.setInput('responseTiming', '34 ms');
    fixture.componentRef.setInput('responseSize', '1.0 KB');
    fixture.detectChanges();

    expect(fixture.nativeElement.textContent).toContain('200 OK');
    expect(fixture.nativeElement.textContent).toContain('34 ms');
    expect(fixture.nativeElement.textContent).toContain('1.0 KB');
  });

  it('opens date-grouped action menu, marks active run, and emits selectEntry', () => {
    const today = new Date().toISOString();
    const old = new Date(2025, 0, 10, 9, 0, 0).toISOString();
    const e1 = new HistoryEntry({
      id: 'h-1',
      status: 200,
      durationMs: 34,
      sizeBytes: 512,
      timestamp: today,
    });
    const e2 = new HistoryEntry({
      id: 'h-2',
      status: 404,
      durationMs: 120,
      sizeBytes: 128,
      timestamp: old,
    });

    fixture.componentRef.setInput('entries', [e1, e2]);
    fixture.componentRef.setInput('activeHistoryId', 'h-1');
    fixture.componentRef.setInput('activeEntry', e1);
    fixture.componentRef.setInput('responseStatus', '200 OK');
    fixture.detectChanges();

    const selected: HistoryEntry[] = [];
    component.selectEntry.subscribe((e) => selected.push(e));

    const trigger = fixture.nativeElement.querySelector('button.history-trigger-btn') as HTMLButtonElement;
    trigger.click();
    fixture.detectChanges();

    const menuText = document.body.textContent ?? '';
    expect(menuText).toContain('Today');
    expect(menuText).toContain('Older');

    const items = Array.from(document.querySelectorAll('button[role="menuitemradio"]'));
    expect(items).toHaveLength(2);
    expect(items[0].classList.contains('is-active')).toBe(true);
    expect(items[0].getAttribute('aria-checked')).toBe('true');
    expect(items[0].querySelector('st-icon[name="check"]')).toBeTruthy();
    expect(items[1].querySelector('st-icon[name="check"]')).toBeNull();

    (items[1] as HTMLButtonElement).click();
    fixture.detectChanges();
    expect(selected).toEqual([e2]);
    expect(component.menuOpen()).toBe(false);
  });
});
