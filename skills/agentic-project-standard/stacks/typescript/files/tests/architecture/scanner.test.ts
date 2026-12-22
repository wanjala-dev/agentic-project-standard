/**
 * The tests that guard the guards. Every other test here asserts an ABSENCE; a scanner that
 * silently stopped finding imports would make them all pass. These assert a PRESENCE.
 */
import { describe, expect, it } from 'vitest';

import { importsInSource, MODULES_DIR, target } from './scan.js';

describe('the import scanner', () => {
  it('finds every import form', () => {
    const src = [
      "import { a } from 'pkg-a';",
      "import type {\n  B,\n} from './b.js';",
      "import * as c from '@/modules/c/index.js';",
      "import 'side-effect';",
      "export { d } from '../d.js';",
      "const e = await import('pkg-e');",
      "const f = require('pkg-f');",
    ].join('\n');
    const found = importsInSource(src).map((f) => f.specifier);
    expect(found).toEqual(
      expect.arrayContaining([
        'pkg-a',
        './b.js',
        '@/modules/c/index.js',
        'side-effect',
        '../d.js',
        'pkg-e',
        'pkg-f',
      ]),
    );
  });

  it('ignores comments but not strings that look like comments', () => {
    const src =
      "// import x from 'nope-1';\n/* import y from 'nope-2'; */\nconst url = 'http://x';\nimport z from 'yes';";
    const found = importsInSource(src).map((f) => f.specifier);
    expect(found).toEqual(['yes']);
  });

  it('resolves relative and aliased specifiers into src/modules', () => {
    const from = `${MODULES_DIR}/billing/application/service.ts`;
    expect(target(from, '../domain/invoice.js')).toEqual(['billing', 'domain', 'invoice']);
    expect(target(from, '@/modules/identity/index.js')).toEqual(['identity', 'index']);
    expect(target(from, 'zod')).toBeNull();
  });
});
