/**
 * The application shell (src/app and src/main.tsx) composes the modules. It reaches a module only through
 * its index.ts, and no module reaches back into the shell (docs/architecture/frontend.md).
 */
import { dirname, join, resolve, sep } from 'node:path';

import { describe, expect, it } from 'vitest';

import { describeViolations, importsIn, MODULES_DIR, rel, sourceFiles, target } from './scan.js';

const SRC = resolve(MODULES_DIR, '..');
const SHELL = [join(SRC, 'app') + sep, join(SRC, 'main')];
const SHARED = new Set(['shared_kernel', 'shared_platform']);

describe('application shell', () => {
  it('imports a module only through its index.ts', () => {
    const violations = [...sourceFiles(join(SRC, 'app')), join(SRC, 'main.tsx')].flatMap((file) =>
      importsIn(file)
        .filter(({ specifier }) => {
          const t = target(file, specifier);
          if (t === null || SHARED.has(t[0] ?? '')) return false;
          return !(t.length === 1 || (t.length === 2 && t[1] === 'index'));
        })
        .map((f) => `${rel(file)}:${String(f.line)} imports ${f.specifier}`),
    );
    expect(
      violations,
      describeViolations(violations, 'src/app and src/main.tsx import a module only via its index.ts'),
    ).toEqual([]);
  });

  it('is imported by no module', () => {
    const violations = sourceFiles(MODULES_DIR).flatMap((file) =>
      importsIn(file)
        .filter(({ specifier }) => {
          if (!specifier.startsWith('.')) return false;
          const to = resolve(dirname(file), specifier);
          return SHELL.some((path) => to.startsWith(path));
        })
        .map((f) => `${rel(file)}:${String(f.line)} imports ${f.specifier}`),
    );
    expect(
      violations,
      describeViolations(
        violations,
        'modules do not import src/app or src/main.tsx: the shell composes them',
      ),
    ).toEqual([]);
  });
});
