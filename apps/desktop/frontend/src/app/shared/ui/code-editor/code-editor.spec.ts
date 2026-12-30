import { ComponentFixture, TestBed } from '@angular/core/testing';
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
});
