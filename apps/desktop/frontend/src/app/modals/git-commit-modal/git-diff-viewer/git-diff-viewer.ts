import { ChangeDetectionStrategy, Component, input, output } from '@angular/core';
import { StrataButtonDirective } from 'ngx-strata';

export function diffLineClass(line: string): string {
  if (
    line.startsWith('diff --git ') ||
    line.startsWith('index ') ||
    line.startsWith('--- ') ||
    line.startsWith('+++ ')
  ) {
    return 'diff-meta';
  }
  if (line.startsWith('@@')) {
    return 'diff-hunk';
  }
  if (line.startsWith('+')) {
    return 'diff-add';
  }
  if (line.startsWith('-')) {
    return 'diff-del';
  }
  return '';
}

@Component({
  selector: 'app-git-diff-viewer',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [StrataButtonDirective],
  templateUrl: './git-diff-viewer.html',
  styleUrl: './git-diff-viewer.css',
})
export class GitDiffViewerComponent {
  readonly filePath = input<string>('');
  readonly diffLines = input<string[]>([]);
  readonly loading = input<boolean>(false);
  readonly discarding = input<boolean>(false);
  readonly disabled = input<boolean>(false);

  readonly discard = output<void>();

  readonly lineClass = diffLineClass;
}
