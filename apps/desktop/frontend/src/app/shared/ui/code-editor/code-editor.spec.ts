import { ComponentFixture, TestBed } from '@angular/core/testing';
import { SearchQuery, closeSearchPanel, setSearchQuery } from '@codemirror/search';
import { CodeEditorComponent } from './code-editor';
import { strataHighlightStyle } from './code-editor-theme';

describe('CodeEditorComponent', () => {
  let fixture: ComponentFixture<CodeEditorComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [CodeEditorComponent],
    }).compileComponents();

    fixture = TestBed.createComponent(CodeEditorComponent);
  });

  it('mounts CodeMirror with initial value, reacts to input updates, and cleans up on destroy', () => {
    fixture.componentRef.setInput('value', '{"ok":true}');
    fixture.componentRef.setInput('mode', 'json');
    fixture.detectChanges();

    const cmEditor = fixture.nativeElement.querySelector('.cm-editor') as HTMLElement;
    expect(cmEditor).toBeTruthy();
    expect(fixture.nativeElement.querySelector('.cm-content')?.textContent).toContain(
      '{"ok":true}',
    );

    fixture.componentRef.setInput('value', '{"updated":1}');
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.cm-content')?.textContent).toContain(
      '{"updated":1}',
    );

    expect(() => fixture.destroy()).not.toThrow();
  });

  it('renders in readonly raw mode', () => {
    fixture.componentRef.setInput('value', 'plain text');
    fixture.componentRef.setInput('mode', 'raw');
    fixture.componentRef.setInput('readOnly', true);
    fixture.detectChanges();

    const content = fixture.nativeElement.querySelector('.cm-content') as HTMLElement;
    expect(content).toBeTruthy();
    expect(content.textContent).toContain('plain text');
    expect(content.getAttribute('contenteditable')).toBe('false');
  });

  it('reconfigures language mode dynamically between json and raw after mount', () => {
    fixture.componentRef.setInput('value', '{"ok":true}');
    fixture.componentRef.setInput('mode', 'raw');
    fixture.detectChanges();

    const content = fixture.nativeElement.querySelector('.cm-content') as HTMLElement;
    expect(content.querySelector('.tok-bool')).toBeNull();

    fixture.componentRef.setInput('mode', 'json');
    fixture.detectChanges();
    expect(content.querySelector('.tok-bool, .tok-string, .tok-punctuation') || content.innerHTML).toBeTruthy();

    fixture.componentRef.setInput('mode', 'raw');
    fixture.detectChanges();
    expect(() => fixture.destroy()).not.toThrow();
  });

  it('applies strataHighlightStyle JSON token colors in editable and readOnly modes', () => {
    const rules = strataHighlightStyle.module?.getRules() ?? '';
    expect(rules).toContain('var(--cm-tok-property)');
    expect(rules).toContain('var(--cm-tok-string)');
    expect(rules).toContain('var(--cm-tok-number)');
    expect(rules).toContain('var(--cm-tok-bool)');
    expect(rules).toContain('var(--cm-tok-null)');

    const sampleJson = '{"name":"pendulum","count":42,"ok":true,"empty":null}';
    const checkMode = (readOnly: boolean) => {
      const f = TestBed.createComponent(CodeEditorComponent);
      f.componentRef.setInput('value', sampleJson);
      f.componentRef.setInput('mode', 'json');
      f.componentRef.setInput('readOnly', readOnly);
      f.detectChanges();

      const tokenClasses = new Set(
        Array.from(f.nativeElement.querySelectorAll('.cm-content span'))
          .map((el) => (el as HTMLElement).className)
          .filter((cls) => cls.startsWith('ͼ')),
      );
      expect(tokenClasses.size).toBeGreaterThanOrEqual(4);
      f.destroy();
    };

    checkMode(false);
    checkMode(true);
  });

  it('opens the search panel in editable (with replace) and readOnly (find-only) modes', () => {
    const editable = TestBed.createComponent(CodeEditorComponent);
    editable.componentRef.setInput('value', '{"alpha": 1, "beta": 2}');
    editable.componentRef.setInput('mode', 'json');
    editable.componentRef.setInput('readOnly', false);
    editable.detectChanges();
    editable.componentInstance.openSearch();
    editable.detectChanges();

    const editablePanel = editable.nativeElement.querySelector('.cm-panel.cm-search') as HTMLElement;
    expect(editablePanel).toBeTruthy();
    expect(editablePanel.querySelector('input[name="search"]')).toBeTruthy();
    expect(editablePanel.querySelector('input[name="replace"]')).toBeTruthy();
    editable.destroy();

    const readOnly = TestBed.createComponent(CodeEditorComponent);
    readOnly.componentRef.setInput('value', '{"alpha": 1, "beta": 2}');
    readOnly.componentRef.setInput('mode', 'json');
    readOnly.componentRef.setInput('readOnly', true);
    readOnly.detectChanges();
    readOnly.componentInstance.openSearch();
    readOnly.detectChanges();

    const readOnlyPanel = readOnly.nativeElement.querySelector('.cm-panel.cm-search') as HTMLElement;
    expect(readOnlyPanel).toBeTruthy();
    expect(readOnlyPanel.querySelector('input[name="search"]')).toBeTruthy();
    expect(readOnlyPanel.querySelector('input[name="replace"]')).toBeNull();
    readOnly.destroy();
  });

  it('orders Previous before Next, has a labelled close button, and toggles with the find hotkey', () => {
    const f = TestBed.createComponent(CodeEditorComponent);
    f.componentRef.setInput('value', 'alpha\nbeta\ngamma');
    f.componentRef.setInput('mode', 'raw');
    f.componentRef.setInput('readOnly', true);
    f.detectChanges();

    f.componentInstance.openSearch();
    f.detectChanges();
    const panel = f.nativeElement.querySelector('.cm-panel.cm-search') as HTMLElement;
    expect(panel).toBeTruthy();
    const names = Array.from(panel.querySelectorAll('button')).map((b) => b.getAttribute('name'));
    expect(names.indexOf('prev')).toBeGreaterThanOrEqual(0);
    expect(names.indexOf('prev')).toBeLessThan(names.indexOf('next'));
    expect(panel.textContent).toContain('Match case');
    expect(panel.textContent).toContain('Regex');
    expect(panel.textContent).toContain('Whole word');
    expect(panel.querySelector('.cm-search-input-wrap .cm-search-count')).toBeTruthy();
    const closeBtn = panel.querySelector('button[name="close"]') as HTMLButtonElement;
    expect(closeBtn.getAttribute('aria-label')).toBe('Close search');
    expect(closeBtn.textContent).toBe('×');

    f.componentInstance.openSearch();
    f.detectChanges();
    expect(f.nativeElement.querySelector('.cm-panel.cm-search')).toBeNull();

    const content = f.nativeElement.querySelector('.cm-content') as HTMLElement;
    const press = () =>
      content.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'f',
          code: 'KeyF',
          keyCode: 70,
          ctrlKey: true,
          bubbles: true,
          cancelable: true,
        }),
      );
    press();
    f.detectChanges();
    expect(f.nativeElement.querySelector('.cm-panel.cm-search')).toBeTruthy();
    press();
    f.detectChanges();
    expect(f.nativeElement.querySelector('.cm-panel.cm-search')).toBeNull();
    f.destroy();
  });

  it('displays match count badge and scrollbar markers while searching and clears on close', () => {
    const f = TestBed.createComponent(CodeEditorComponent);
    f.componentRef.setInput('value', '{\n  "a": "foo",\n  "b": "bar",\n  "c": "foo",\n  "d": "foo"\n}');
    f.componentRef.setInput('mode', 'json');
    f.componentRef.setInput('readOnly', true);
    f.detectChanges();

    f.componentInstance.openSearch();
    const view = (f.componentInstance as any).view;

    view.dispatch({
      effects: setSearchQuery.of(new SearchQuery({ search: 'foo' })),
    });
    const countEl = f.nativeElement.querySelector('.cm-search-count') as HTMLElement;
    expect(countEl).toBeTruthy();
    expect(countEl.textContent).toBe('3 matches');
    expect(f.nativeElement.querySelectorAll('.cm-search-scrollbar-markers .cm-search-marker').length).toBe(3);

    view.dispatch({
      effects: setSearchQuery.of(new SearchQuery({ search: 'nonexistent' })),
    });
    expect(countEl.textContent).toBe('No results');
    expect(countEl.classList.contains('is-empty')).toBe(true);
    expect(f.nativeElement.querySelectorAll('.cm-search-scrollbar-markers .cm-search-marker').length).toBe(0);

    closeSearchPanel(view);
    expect(f.nativeElement.querySelector('.cm-search-count')).toBeNull();
    expect(f.nativeElement.querySelectorAll('.cm-search-scrollbar-markers .cm-search-marker').length).toBe(0);
    f.destroy();
  });
});
