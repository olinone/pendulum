import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideStrata } from 'ngx-strata';
import { ResolveContext } from '../../utils/template-resolver';
import { KvEditorComponent, KvRow } from './kv-editor';

const testCtx: ResolveContext = {
  envName: 'dev',
  envVars: [{ key: 'baseUrl', value: 'https://api.example.com', secret: false }],
  globalVars: [],
};

describe('KvEditorComponent', () => {
  let fixture: ComponentFixture<KvEditorComponent>;
  let component: KvEditorComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [KvEditorComponent],
      providers: [provideStrata()],
    }).compileComponents();

    fixture = TestBed.createComponent(KvEditorComponent);
    component = fixture.componentInstance;
  });

  it('renders existing rows plus one trailing draft row', () => {
    const rows: KvRow[] = [
      { id: '1', key: 'Accept', value: 'application/json', enabled: true },
      { id: '2', key: 'X-Test', value: '1', enabled: false },
    ];
    fixture.componentRef.setInput('rows', rows);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelectorAll('[data-testid="kv-row"]')).toHaveLength(2);
    expect(fixture.nativeElement.querySelector('[data-testid="kv-draft-row"]')).toBeTruthy();
  });

  it('promotes the draft row on focusout outside the row, but not when moving focus inside the row', () => {
    const emitted: KvRow[][] = [];
    component.rowsChange.subscribe((next) => emitted.push(next));

    fixture.componentRef.setInput('rows', [{ id: '1', key: 'A', value: '1', enabled: true }]);
    fixture.detectChanges();

    const draftRow = fixture.nativeElement.querySelector(
      '[data-testid="kv-draft-row"]',
    ) as HTMLElement;
    const inputs = Array.from(draftRow.querySelectorAll('input')) as HTMLInputElement[];
    const keyInput = inputs.find((i) => i.placeholder === 'Key')!;
    const valueInput = inputs.find((i) => i.placeholder === 'Value')!;

    keyInput.value = 'B';
    keyInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    // Moving focus from key -> value inside the same draft row must NOT promote yet.
    keyInput.dispatchEvent(new FocusEvent('focusout', { bubbles: true, relatedTarget: valueInput }));
    fixture.detectChanges();
    expect(emitted).toHaveLength(0);

    valueInput.value = '2';
    valueInput.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    // Leaving the draft row promotes it and clears draft fields.
    valueInput.dispatchEvent(
      new FocusEvent('focusout', { bubbles: true, relatedTarget: document.body }),
    );
    fixture.detectChanges();

    expect(emitted).toHaveLength(1);
    expect(emitted[0]).toEqual([
      { id: '1', key: 'A', value: '1', enabled: true },
      { key: 'B', value: '2', enabled: true },
    ]);
    expect(component.draftKey()).toBe('');
    expect(component.draftValue()).toBe('');
  });

  it('emits immutable updates when editing, toggling enabled/secret, and deleting rows', () => {
    const emitted: KvRow[][] = [];
    component.rowsChange.subscribe((next) => emitted.push(next));

    const initial: KvRow[] = [
      { id: '1', key: 'token', value: 'abc', enabled: true, secret: false },
    ];
    fixture.componentRef.setInput('rows', initial);
    fixture.componentRef.setInput('showSecret', true);
    fixture.componentRef.setInput('showHeader', true);
    fixture.componentRef.setInput('keyPlaceholder', 'Name');
    fixture.detectChanges();

    const headerRow = fixture.nativeElement.querySelector('[data-testid="kv-header-row"]');
    expect(headerRow?.textContent).toContain('Name');
    expect(headerRow?.textContent).toContain('Value');
    expect(headerRow?.textContent).toContain('Secret');
    expect(fixture.nativeElement.querySelector('st-toggle')).toBeTruthy();

    component.updateRow(0, { enabled: false });
    expect(emitted.at(-1)?.[0].enabled).toBe(false);
    expect(initial[0].enabled).toBe(true);

    component.updateRow(0, { secret: true });
    expect(emitted.at(-1)?.[0].secret).toBe(true);

    const deleteBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Delete token"]',
    ) as HTMLButtonElement;
    deleteBtn.click();
    expect(emitted.at(-1)).toEqual([]);
  });

  it('renders app-var-input for key cells when keyVarInput is enabled with resolveContext', () => {
    fixture.componentRef.setInput('rows', [{ id: '1', key: '{{baseUrl}}', value: '1', enabled: true }]);
    fixture.componentRef.setInput('keyVarInput', true);
    fixture.componentRef.setInput('resolveContext', testCtx);
    fixture.detectChanges();

    const row = fixture.nativeElement.querySelector('[data-testid="kv-row"]') as HTMLElement;
    expect(row.querySelectorAll('app-var-input')).toHaveLength(2);
  });

  it('renders flat readonly rows without draft row, checkboxes, toggles, or delete buttons', () => {
    fixture.componentRef.setInput('rows', [
      { id: '1', key: 'Authorization', value: 'Bearer {{baseUrl}}', enabled: true },
      { id: '2', key: 'ApiKey', value: 'hidden', secret: true },
    ]);
    fixture.componentRef.setInput('readonly', true);
    fixture.componentRef.setInput('showHeader', true);
    fixture.componentRef.setInput('resolveContext', testCtx);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('[data-testid="kv-header-row"]')).toBeNull();
    expect(fixture.nativeElement.querySelector('[data-testid="kv-draft-row"]')).toBeNull();
    expect(fixture.nativeElement.querySelector('input')).toBeNull();
    expect(fixture.nativeElement.querySelector('button')).toBeNull();
    expect(fixture.nativeElement.querySelector('st-checkbox')).toBeNull();
    expect(fixture.nativeElement.querySelector('st-toggle')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Authorization');
    expect(fixture.nativeElement.textContent).toContain('••••••••');
  });
});
