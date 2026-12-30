import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideStrata } from 'ngx-strata';
import { GitDiffViewerComponent, diffLineClass } from './git-diff-viewer';

describe('GitDiffViewerComponent', () => {
  let fixture: ComponentFixture<GitDiffViewerComponent>;
  let component: GitDiffViewerComponent;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [GitDiffViewerComponent],
      providers: [provideStrata()],
    }).compileComponents();

    fixture = TestBed.createComponent(GitDiffViewerComponent);
    component = fixture.componentInstance;
  });

  it('classifies unified diff lines accurately', () => {
    expect(diffLineClass('diff --git a/x b/x')).toBe('diff-meta');
    expect(diffLineClass('index 123..456 100644')).toBe('diff-meta');
    expect(diffLineClass('--- a/x')).toBe('diff-meta');
    expect(diffLineClass('+++ b/x')).toBe('diff-meta');
    expect(diffLineClass('@@ -1 +1 @@')).toBe('diff-hunk');
    expect(diffLineClass('+added')).toBe('diff-add');
    expect(diffLineClass('-removed')).toBe('diff-del');
    expect(diffLineClass(' context')).toBe('');
  });

  it('renders loading, empty, and diff states and emits discard', () => {
    fixture.componentRef.setInput('loading', true);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('Loading diff…');

    fixture.componentRef.setInput('loading', false);
    fixture.componentRef.setInput('diffLines', []);
    fixture.detectChanges();
    expect(fixture.nativeElement.textContent).toContain('No textual diff to display.');

    fixture.componentRef.setInput('filePath', 'requests/a.json');
    fixture.componentRef.setInput('diffLines', ['@@ -1 +1 @@', '-old', '+new']);
    fixture.detectChanges();

    expect(fixture.nativeElement.querySelector('.diff-hunk')?.textContent).toContain('@@ -1 +1 @@');
    expect(fixture.nativeElement.querySelector('.diff-del')?.textContent).toContain('-old');
    expect(fixture.nativeElement.querySelector('.diff-add')?.textContent).toContain('+new');

    let discarded = 0;
    component.discard.subscribe(() => discarded++);
    const discardBtn = fixture.nativeElement.querySelector('button') as HTMLButtonElement;
    discardBtn.click();
    expect(discarded).toBe(1);
  });
});
