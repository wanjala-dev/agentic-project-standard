import { defineConfig } from 'vitest/config';

// Vitest runs only the architecture tests here; each service's own tests run with `encore test`.
export default defineConfig({
  test: {
    include: ['tests/**/*.test.ts'],
    setupFiles: ['tests/setup.ts'],
    restoreMocks: true,
  },
});
