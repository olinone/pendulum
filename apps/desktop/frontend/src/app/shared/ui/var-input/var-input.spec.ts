import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideIcons, provideStrata } from 'ngx-strata';
import { APP_ICONS } from '../../utils/icon.config';
import { ResolveContext } from '../../utils/template-resolver';
import { VarInputComponent } from './var-input';

const testCtx: ResolveContext = {
  envName: 'dev',
  envVars: [
    { key: 'baseUrl', value: 'https://api.example.com', secret: false },
    { key: 'apiToken', value: 'secret-token', secret: true },
  ],
  presetName: 'smoke',
  presetVars: [{ key: 'userId', value: 'u_123', secret: false }],
  globalVars: [{ key: 'org', value: 'acme', secret: false }],
};

describe('VarInputComponent', () => {
  let fixture: ComponentFixture<VarInputComponent>;
  let component: VarInputComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [VarInputComponent],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideStrata(),
        provideIcons(APP_ICONS),
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(VarInputComponent);
    component = fixture.componentInstance;
    fixture.componentRef.setInput('resolveContext', testCtx);
    fixture.detectChanges();
  });

  it('renders an editable input and emits valueChange on edit', () => {
    const emitted: string[] = [];
    component.valueChange.subscribe((v) => emitted.push(v));

    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    expect(input).toBeTruthy();
    expect(input.type).toBe('text');

    input.value = 'hello';
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    expect(emitted).toEqual(['hello']);
  });

  it('highlights {{var}} and {[helper]} tokens with scope classes', () => {
    fixture.componentRef.setInput(
      'value',
      '{{baseUrl}}/{{userId}}/{{org}}/{[uuid]}/{{missing}}',
    );
    fixture.detectChanges();

    const tokens = Array.from(
      fixture.nativeElement.querySelectorAll('.var-token'),
    ) as HTMLElement[];

    expect(tokens.map((el) => el.textContent)).toEqual([
      '{{baseUrl}}',
      '{{userId}}',
      '{{org}}',
      '{[uuid]}',
      '{{missing}}',
    ]);
    expect(tokens.map((el) => el.classList.contains('var-token'))).toEqual([
      true,
      true,
      true,
      true,
      true,
    ]);
    expect(
      ['scope-env', 'scope-preset', 'scope-global', 'scope-helper', 'scope-unresolved'].every(
        (cls, i) => tokens[i].classList.contains(cls),
      ),
    ).toBe(true);
  });

  it('masks secret inputs by default and toggles visibility', () => {
    fixture.componentRef.setInput('secret', true);
    fixture.componentRef.setInput('value', 'top-secret');
    fixture.detectChanges();

    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    expect(input.type).toBe('password');

    const toggleBtn = fixture.nativeElement.querySelector(
      'button[aria-label="Show secret value"]',
    ) as HTMLButtonElement;
    expect(toggleBtn).toBeTruthy();
    toggleBtn.click();
    fixture.detectChanges();

    expect(input.type).toBe('text');
    expect(
      fixture.nativeElement.querySelector('button[aria-label="Hide secret value"]'),
    ).toBeTruthy();
  });

  it('renders flat readonly display without an input when readonly is true', () => {
    fixture.componentRef.setInput('readonly', true);
    fixture.componentRef.setInput('value', 'Bearer {{apiToken}}');
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('input')).toBeNull();
    const display = fixture.nativeElement.querySelector('.var-readonly-display') as HTMLElement;
    expect(display).toBeTruthy();
    expect(display.textContent).toContain('Bearer {{apiToken}}');
  });

  it('opens autocomplete for {{ and {[ and inserts the selected candidate', async () => {
    const emitted: string[] = [];
    component.valueChange.subscribe((v) => emitted.push(v));

    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    input.value = 'https://{{ba';
    input.setSelectionRange(input.value.length, input.value.length);
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    let options = Array.from(
      fixture.nativeElement.querySelectorAll('.completion-item'),
    ) as HTMLButtonElement[];
    expect(options).toHaveLength(1);
    expect(options[0].textContent).toContain('baseUrl');

    options[0].dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }));
    fixture.detectChanges();

    expect(emitted.at(-1)).toBe('https://{{baseUrl}}');
    expect(component.completion()).toBeNull();

    // Helper autocomplete trigger
    input.value = '{[uu';
    input.setSelectionRange(input.value.length, input.value.length);
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    options = Array.from(
      fixture.nativeElement.querySelectorAll('.completion-item'),
    ) as HTMLButtonElement[];
    expect(options).toHaveLength(1);
    expect(options[0].textContent).toContain('uuid');

    options[0].dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }));
    fixture.detectChanges();

    expect(emitted.at(-1)).toBe('{[uuid]}');
  });

  it('inserts argumentless helper with cursor after ]} and argument helper with cursor after :', async () => {
    const emitted: string[] = [];
    component.valueChange.subscribe((v) => emitted.push(v));

    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    input.value = '{[randomInt';
    input.setSelectionRange(input.value.length, input.value.length);
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const options = Array.from(
      fixture.nativeElement.querySelectorAll('.completion-item'),
    ) as HTMLButtonElement[];
    expect(options).toHaveLength(2);
    expect(options[0].textContent).toContain('randomInt');
    expect(options[1].textContent).toContain(':min:max');

    // Pick argument variant -> inserts {[randomInt:]} with cursor right after ':'
    options[1].dispatchEvent(new MouseEvent('mousedown', { bubbles: true, cancelable: true }));
    fixture.componentRef.setInput('value', emitted.at(-1)!);
    fixture.detectChanges();
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(emitted.at(-1)).toBe('{[randomInt:]}');
    expect(input.selectionStart).toBe('{[randomInt:'.length);
  });

  it('scrolls the active helper autocomplete item into view on arrow key navigation', () => {
    const input = fixture.nativeElement.querySelector('input') as HTMLInputElement;
    input.value = '{[';
    input.setSelectionRange(input.value.length, input.value.length);
    input.dispatchEvent(new Event('input'));
    fixture.detectChanges();

    const options = Array.from(
      fixture.nativeElement.querySelectorAll('.completion-item'),
    ) as HTMLButtonElement[];
    expect(options.length).toBeGreaterThan(2);

    const spies = options.map((opt) => {
      const fn = vi.fn();
      opt.scrollIntoView = fn;
      return fn;
    });

    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', cancelable: true }));
    fixture.detectChanges();
    expect(component.activeCompletionIndex()).toBe(1);
    expect(spies[1]).toHaveBeenCalledWith({ block: 'nearest' });

    // ArrowUp back to index 0, then wrap to last item
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', cancelable: true }));
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp', cancelable: true }));
    fixture.detectChanges();
    const lastIdx = options.length - 1;
    expect(component.activeCompletionIndex()).toBe(lastIdx);
    expect(spies[0]).toHaveBeenCalledWith({ block: 'nearest' });
    expect(spies[lastIdx]).toHaveBeenCalledWith({ block: 'nearest' });

    // Mouse hover updates active index without forcing scroll
    spies[2].mockClear();
    options[2].dispatchEvent(new MouseEvent('mouseenter'));
    fixture.detectChanges();
    expect(component.activeCompletionIndex()).toBe(2);
    expect(spies[2]).not.toHaveBeenCalled();
  });
});
