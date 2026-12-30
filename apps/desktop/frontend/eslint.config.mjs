import { existsSync } from 'node:fs';
import eslint from '@eslint/js';
import angular from 'angular-eslint';
import tseslint from 'typescript-eslint';

const pendulumPlugin = {
  rules: {
    'require-spec-file': {
      meta: {
        type: 'problem',
        docs: {
          description: 'Require a sibling .spec.ts file for every @Component and @Injectable file.',
        },
        schema: [],
      },
      create(context) {
        const filename = context.filename;
        if (!filename.endsWith('.ts') || filename.endsWith('.spec.ts')) {
          return {};
        }
        return {
          Decorator(node) {
            const expr = node.expression;
            if (
              expr?.type !== 'CallExpression' ||
              expr.callee?.type !== 'Identifier' ||
              (expr.callee.name !== 'Component' && expr.callee.name !== 'Injectable')
            ) {
              return;
            }
            const specPath = filename.replace(/\.ts$/, '.spec.ts');
            if (!existsSync(specPath)) {
              const specName = specPath.split('/').pop();
              context.report({
                node,
                message: `Missing sibling spec file for @${expr.callee.name}: expected ${specName}`,
              });
            }
          },
        };
      },
    },
  },
};

export default tseslint.config(
  {
    ignores: ['dist/**', '.angular/**', 'src/bindings/**'],
  },
  {
    files: ['src/app/**/*.ts'],
    plugins: {
      pendulum: pendulumPlugin,
    },
    extends: [
      eslint.configs.recommended,
      ...tseslint.configs.recommended,
      ...angular.configs.tsRecommended,
    ],
    rules: {
      'pendulum/require-spec-file': 'error',
      '@angular-eslint/component-max-inline-declarations': [
        'error',
        { template: 0, styles: 0, animations: 0 },
      ],
      '@angular-eslint/component-selector': [
        'error',
        { type: 'element', prefix: 'app', style: 'kebab-case' },
      ],
      '@angular-eslint/directive-selector': [
        'error',
        { type: 'attribute', prefix: 'app', style: 'camelCase' },
      ],
      '@angular-eslint/component-class-suffix': ['error', { suffixes: ['Component'] }],
      '@angular-eslint/prefer-on-push-component-change-detection': 'error',
      'no-empty': ['error', { allowEmptyCatch: true }],
    },
  },
  {
    files: ['src/app/app.ts'],
    rules: {
      '@angular-eslint/component-class-suffix': 'off',
    },
  },
  {
    files: [
      'src/app/app.ts',
      'src/app/features/**/*.ts',
      'src/app/modals/**/*.ts',
      'src/app/shared/ui/**/*.ts',
    ],
    ignores: ['**/*.spec.ts'],
    rules: {
      'max-lines': ['error', { max: 350, skipBlankLines: true, skipComments: true }],
    },
  },
  {
    files: ['**/*.spec.ts'],
    rules: {
      '@typescript-eslint/no-explicit-any': 'off',
      '@typescript-eslint/no-empty-function': 'off',
    },
  },
  {
    files: ['src/app/**/*.html'],
    extends: [...angular.configs.templateRecommended, ...angular.configs.templateAccessibility],
    rules: {},
  },
);
