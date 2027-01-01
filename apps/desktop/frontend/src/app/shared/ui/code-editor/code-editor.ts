import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  OnDestroy,
  effect,
  input,
  output,
  viewChild,
} from '@angular/core';
import { CompletionContext, CompletionResult, autocompletion } from '@codemirror/autocomplete';
import { json } from '@codemirror/lang-json';
import { bracketMatching, foldGutter, foldKeymap } from '@codemirror/language';
import { highlightSelectionMatches, searchKeymap } from '@codemirror/search';
import { Compartment, EditorState, Extension } from '@codemirror/state';
import {
  Decoration,
  DecorationSet,
  EditorView,
  MatchDecorator,
  ViewPlugin,
  ViewUpdate,
  hoverTooltip,
  keymap,
  lineNumbers,
} from '@codemirror/view';
import { basicSetup } from 'codemirror';
import {
  ResolveContext,
  TOKEN_REGEX,
  listCompletionCandidates,
  resolveTemplateToken,
} from '../../utils/template-resolver';
import { strataSearchPanel, toggleSearchPanel } from './code-editor-search-panel';
import { searchMatchIndicator } from './code-editor-search-ui';
import { strataEditorTheme, strataSyntaxHighlighting } from './code-editor-theme';

function createTokenHighlightExtension(getCtx: () => ResolveContext | null): Extension {
  const decorator = new MatchDecorator({
    regexp: new RegExp(TOKEN_REGEX.source, 'g'),
    decoration: (match) => {
      const raw = match[0];
      const ctx = getCtx();
      if (!ctx) {
        return Decoration.mark({ class: raw.startsWith('{[') ? 'cm-scope-helper' : 'cm-scope-env' });
      }
      const res = resolveTemplateToken(raw, ctx);
      return Decoration.mark({ class: `cm-scope-${res.scopeKind}` });
    },
  });

  const plugin = ViewPlugin.fromClass(
    class {
      decorations: DecorationSet;
      constructor(view: EditorView) {
        this.decorations = decorator.createDeco(view);
      }
      update(update: ViewUpdate) {
        this.decorations = decorator.updateDeco(update, this.decorations);
      }
    },
    { decorations: (v) => v.decorations },
  );

  const tooltip = hoverTooltip((view, pos) => {
    const ctx = getCtx();
    if (!ctx) {
      return null;
    }
    const line = view.state.doc.lineAt(pos);
    const offset = pos - line.from;
    const regex = new RegExp(TOKEN_REGEX.source, 'g');
    let match: RegExpExecArray | null;
    while ((match = regex.exec(line.text)) !== null) {
      const start = match.index;
      const end = start + match[0].length;
      if (offset >= start && offset <= end) {
        const resolved = resolveTemplateToken(match[0], ctx);
        return {
          pos: line.from + start,
          end: line.from + end,
          above: true,
          create() {
            const dom = document.createElement('div');
            dom.className = 'cm-pendulum-tooltip';
            const scopeEl = document.createElement('div');
            scopeEl.className = 'cm-pendulum-tooltip-scope';
            scopeEl.textContent = resolved.scope;
            const valEl = document.createElement('div');
            valEl.className = 'cm-pendulum-tooltip-value';
            valEl.textContent = resolved.value;
            dom.append(scopeEl, valEl);
            return { dom };
          },
        };
      }
    }
    return null;
  });

  const completionSource = (context: CompletionContext): CompletionResult | null => {
    const ctx = getCtx();
    if (!ctx) {
      return null;
    }
    const match = context.matchBefore(/(\{\{|\{\[)[a-zA-Z0-9_.-]*/);
    if (!match) {
      return null;
    }
    const isHelper = match.text.startsWith('{[');
    const query = match.text.slice(2);
    const items = listCompletionCandidates(isHelper ? 'helper' : 'var', query, ctx);
    if (items.length === 0) {
      return null;
    }
    const closing = isHelper ? ']}' : '}}';
    const nextTwo = context.state.sliceDoc(context.pos, context.pos + 2);
    const to = nextTwo === closing ? context.pos + 2 : context.pos;
    return {
      from: match.from,
      to,
      options: items.map((item) => ({
        label: item.argsHint ? `${item.name}${item.argsHint}` : item.name,
        detail: [item.scope, item.value].filter(Boolean).join(' · '),
        apply: (view, _completion, from, replaceTo) => {
          const withArgs = item.kind === 'helper' && !!item.insertWithArgs;
          const insert =
            item.kind === 'helper'
              ? withArgs
                ? `{[${item.name}:]}`
                : `{[${item.name}]}`
              : `{{${item.name}}}`;
          const anchor = withArgs ? from + insert.length - 2 : from + insert.length;
          view.dispatch({
            changes: { from, to: replaceTo, insert },
            selection: { anchor },
          });
        },
      })),
      filter: false,
    };
  };

  return [
    plugin,
    tooltip,
    autocompletion({
      override: [completionSource],
      activateOnTyping: true,
    }),
  ];
}

@Component({
  selector: 'app-code-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './code-editor.html',
  styleUrl: './code-editor.css',
})
export class CodeEditorComponent implements AfterViewInit, OnDestroy {
  readonly value = input<string>('');
  readonly mode = input<'json' | 'raw'>('json');
  readonly readOnly = input<boolean>(false);
  readonly resolveContext = input<ResolveContext | null>(null);
  readonly valueChange = output<string>();

  private readonly host = viewChild.required<ElementRef<HTMLDivElement>>('host');
  private readonly tokenCompartment = new Compartment();
  private readonly langCompartment = new Compartment();
  private view: EditorView | null = null;

  constructor() {
    effect(() => {
      const next = this.value();
      if (!this.view) {
        return;
      }
      const current = this.view.state.doc.toString();
      if (current !== next) {
        this.view.dispatch({
          changes: { from: 0, to: current.length, insert: next },
        });
      }
    });

    effect(() => {
      this.resolveContext();
      if (!this.view) {
        return;
      }
      this.view.dispatch({
        effects: this.tokenCompartment.reconfigure(
          createTokenHighlightExtension(() => this.resolveContext()),
        ),
      });
    });

    effect(() => {
      const mode = this.mode();
      if (!this.view) {
        return;
      }
      this.view.dispatch({
        effects: this.langCompartment.reconfigure(mode === 'json' ? json() : []),
      });
    });
  }

  ngAfterViewInit(): void {
    const baseExtensions: Extension[] = this.readOnly()
      ? [
          lineNumbers(),
          foldGutter(),
          bracketMatching(),
          highlightSelectionMatches(),
          keymap.of([...foldKeymap, ...searchKeymap]),
          EditorView.contentAttributes.of({ tabindex: '0' }),
          EditorState.readOnly.of(true),
          EditorView.editable.of(false),
        ]
      : [
          basicSetup,
          EditorView.updateListener.of((update) => {
            if (update.docChanged) {
              this.valueChange.emit(update.state.doc.toString());
            }
          }),
        ];

    const extensions: Extension[] = [
      ...baseExtensions,
      strataSearchPanel(this.readOnly()),
      strataEditorTheme,
      strataSyntaxHighlighting,
      searchMatchIndicator(),
      this.tokenCompartment.of(createTokenHighlightExtension(() => this.resolveContext())),
      this.langCompartment.of(this.mode() === 'json' ? json() : []),
    ];

    this.view = new EditorView({
      parent: this.host().nativeElement,
      state: EditorState.create({
        doc: this.value(),
        extensions,
      }),
    });
  }

  openSearch(): void {
    if (!this.view) {
      return;
    }
    this.view.focus();
    toggleSearchPanel(this.view);
  }

  ngOnDestroy(): void {
    this.view?.destroy();
    this.view = null;
  }
}
