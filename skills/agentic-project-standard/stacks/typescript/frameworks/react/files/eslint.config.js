// @ts-check
import js from '@eslint/js';
import reactHooks from 'eslint-plugin-react-hooks';
import globals from 'globals';
import tseslint from 'typescript-eslint';

// Browser APIs that reach outside the page: the network and storage. Only driven adapters (a module's
// infrastructure/) and the shared platform use them; everything else goes through a port, so a component or a
// use case can be tested without a browser or a server (docs/architecture/frontend.md).
const IO_GLOBALS = [
  'fetch',
  'XMLHttpRequest',
  'WebSocket',
  'EventSource',
  'localStorage',
  'sessionStorage',
  'indexedDB',
];
const behindAPort = 'reach the network and storage through a port, implemented in infrastructure/';
const noNodeInTheBrowser = { name: 'process', message: 'this code runs in a browser: there is no process' };

export default tseslint.config(
  { ignores: ['node_modules', 'dist', 'coverage', '.dependency-cruiser.cjs'] },
  js.configs.recommended,
  ...tseslint.configs.strictTypeChecked,
  ...tseslint.configs.stylisticTypeChecked,
  reactHooks.configs.flat.recommended,
  {
    languageOptions: {
      globals: globals.node, // tooling and tests; src/ gets browser globals below
      parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname },
    },
    rules: {
      // Fail loud: no swallowed errors, no floating promises.
      'no-empty': ['error', { allowEmptyCatch: false }],
      '@typescript-eslint/no-explicit-any': 'error',
      '@typescript-eslint/consistent-type-imports': 'error',
    },
  },
  {
    files: ['src/**/*.{ts,tsx}'],
    languageOptions: { globals: globals.browser },
    rules: {
      'no-restricted-globals': ['error', noNodeInTheBrowser],
      'no-restricted-imports': [
        'error',
        { patterns: [{ group: ['node:*'], message: 'this code runs in a browser: no Node built-ins' }] },
      ],
    },
  },
  {
    // The inner layers, the components and the composition root: no network, no storage.
    files: ['src/modules/*/{domain,application,presentation}/**/*.{ts,tsx}', 'src/app/**/*.{ts,tsx}'],
    ignores: ['src/modules/shared_kernel/**', 'src/modules/shared_platform/**'],
    rules: {
      'no-restricted-globals': [
        'error',
        noNodeInTheBrowser,
        ...IO_GLOBALS.map((name) => ({ name, message: behindAPort })),
      ],
      'no-restricted-properties': [
        'error',
        ...['window', 'globalThis', 'self'].flatMap((object) =>
          IO_GLOBALS.map((property) => ({ object, property, message: behindAPort })),
        ),
        { object: 'document', property: 'cookie', message: behindAPort },
      ],
    },
  },
  { files: ['eslint.config.js'], ...tseslint.configs.disableTypeChecked },
);
