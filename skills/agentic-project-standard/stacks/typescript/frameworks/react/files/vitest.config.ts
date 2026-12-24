import { defineConfig, mergeConfig } from 'vitest/config';

import viteConfig from './vite.config.js';

// Tests run in Node. A test that renders components starts with `// @vitest-environment jsdom`.
export default mergeConfig(
  viteConfig,
  defineConfig({
    test: {
      include: ['src/**/*.test.{ts,tsx}', 'tests/**/*.test.ts'],
      setupFiles: ['tests/setup.ts'],
      restoreMocks: true,
      coverage: {
        provider: 'v8',
        include: ['src/**/*.{ts,tsx}'],
        // main.tsx is the bootstrap: it touches the real document and network, and is covered by running the app.
        exclude: ['src/**/*.test.{ts,tsx}', 'src/**/index.ts', 'src/main.tsx'],
        // The floor. Raise it as the codebase grows; never lower it to get a change through.
        thresholds: { lines: 80, functions: 80, statements: 80, branches: 75 },
      },
    },
  }),
);
