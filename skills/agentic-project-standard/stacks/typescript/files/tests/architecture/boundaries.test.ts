/**
 * Architecture rules (docs/architecture/architecture.md §1-3), enforced statically.
 * A module's public API is its `index.ts`; everything else in the module is private.
 */
import { existsSync, readdirSync, statSync } from 'node:fs';
import { join } from 'node:path';

import { describe, expect, it } from 'vitest';

import {
  describeViolations,
  importsIn,
  isBuiltin,
  locate,
  MODULES_DIR,
  modules,
  rel,
  sourceFiles,
  target,
} from './scan.js';

// `presentation` is a frontend's driving adapter: components and hooks (--framework react).
const ALLOWED_LAYERS = new Set([
  'api',
  'application',
  'domain',
  'infrastructure',
  'presentation',
  'workers',
  '__tests__',
]);
// IO and UI packages: the application layer stays free of both (a use case runs without a server or a screen).
const IO_PACKAGES =
  /^(express|fastify|hono|@nestjs|@prisma|prisma|pg|mysql2|redis|ioredis|axios|@aws-sdk|stripe|openai|@anthropic-ai|react|react-dom)(\/|$)/;
// Driving adapters call into the module (HTTP handlers, scheduled and queue entry points, and in a frontend
// the components and hooks). The web or UI framework is their own tool; a database driver or an API client is not.
const DRIVING_LAYERS = ['api', 'workers', 'presentation'];
const STORAGE_AND_CLIENT_PACKAGES =
  /^(@prisma|prisma|pg|mysql2|redis|ioredis|axios|@aws-sdk|stripe|openai|@anthropic-ai)(\/|$)/;

function filesIn(module: string, layer: string): string[] {
  return sourceFiles(join(MODULES_DIR, module, layer));
}

describe('module layout', () => {
  it('src/modules exists', () => {
    expect(existsSync(MODULES_DIR)).toBe(true);
  });

  it('every module has a public index.ts and an application/ layer', () => {
    const missing = modules().filter(
      (m) =>
        !existsSync(join(MODULES_DIR, m, 'index.ts')) || !existsSync(join(MODULES_DIR, m, 'application')),
    );
    expect(missing, describeViolations(missing, 'modules need index.ts + application/')).toEqual([]);
  });

  it('modules contain only known layers', () => {
    const unknown = modules().flatMap((m) =>
      readdirSync(join(MODULES_DIR, m))
        .filter((n) => statSync(join(MODULES_DIR, m, n)).isDirectory() && !ALLOWED_LAYERS.has(n))
        .map((n) => `${m}/${n}`),
    );
    expect(
      unknown,
      describeViolations(unknown, `layers are limited to ${[...ALLOWED_LAYERS].join(', ')}`),
    ).toEqual([]);
  });
});

describe('dependency rule', () => {
  it('domain imports only node builtins, the shared kernel and its own domain', () => {
    const violations = modules().flatMap((m) =>
      filesIn(m, 'domain').flatMap((file) =>
        importsIn(file)
          .filter(({ specifier }) => {
            if (isBuiltin(specifier)) return false;
            const t = target(file, specifier);
            if (t === null) return !specifier.startsWith('.') && !specifier.startsWith('@/');
            return !(t[0] === 'shared_kernel' || (t[0] === m && t[1] === 'domain'));
          })
          .map((f) => `${rel(file)}:${String(f.line)} imports ${f.specifier}`),
      ),
    );
    expect(violations, describeViolations(violations, 'domain is pure')).toEqual([]);
  });

  it('application depends on domain and ports, not infrastructure, IO or UI packages (providers excepted)', () => {
    const violations = modules().flatMap((m) =>
      filesIn(m, 'application')
        .filter((file) => !file.includes('/providers/'))
        .flatMap((file) =>
          importsIn(file)
            .filter(({ specifier }) => {
              if (IO_PACKAGES.test(specifier)) return true;
              const t = target(file, specifier);
              return t?.[0] === m && (t[1] === 'infrastructure' || t[1] === 'api');
            })
            .map((f) => `${rel(file)}:${String(f.line)} imports ${f.specifier}`),
        ),
    );
    expect(violations, describeViolations(violations, 'wire adapters in application/providers/')).toEqual([]);
  });

  it('driving adapters (api, workers, presentation) are thin: only their application layer, no storage or network client', () => {
    const violations = modules().flatMap((m) =>
      DRIVING_LAYERS.flatMap((layer) => filesIn(m, layer)).flatMap((file) =>
        importsIn(file)
          .filter(({ specifier }) => {
            if (STORAGE_AND_CLIENT_PACKAGES.test(specifier)) return true;
            const t = target(file, specifier);
            return t?.[0] === m && t[1] !== 'application' && !DRIVING_LAYERS.includes(t[1] ?? '');
          })
          .map((f) => `${rel(file)}:${String(f.line)} imports ${f.specifier}`),
      ),
    );
    expect(
      violations,
      describeViolations(
        violations,
        'driving adapters parse the input, call ../application and map the result: no domain, infrastructure, database driver or API client',
      ),
    ).toEqual([]);
  });
});

describe('module boundaries', () => {
  const crossImports = () =>
    modules().flatMap((m) =>
      sourceFiles(join(MODULES_DIR, m)).flatMap((file) =>
        importsIn(file).flatMap((f) => {
          const t = target(file, f.specifier);
          return t !== null && t[0] !== m && t[0] !== 'shared_kernel' && t[0] !== 'shared_platform'
            ? [{ from: m, to: t, file, line: f.line, specifier: f.specifier }]
            : [];
        }),
      ),
    );

  it('modules talk only through each other’s index.ts', () => {
    const violations = crossImports()
      .filter(({ to }) => !(to.length === 1 || (to.length === 2 && to[1] === 'index')))
      .map((c) => `${rel(c.file)}:${String(c.line)} imports ${c.specifier}`);
    expect(violations, describeViolations(violations, 'import another module only via its index.ts')).toEqual(
      [],
    );
  });

  it('modules form a DAG (no cycles)', () => {
    const graph = new Map<string, Set<string>>(modules().map((m) => [m, new Set<string>()]));
    for (const c of crossImports()) {
      if (c.file.includes('__tests__') || c.file.endsWith('.test.ts')) continue;
      const to = c.to[0];
      if (to !== undefined && graph.has(to)) graph.get(c.from)?.add(to);
    }
    const state = new Map<string, 'open' | 'done'>();
    const stack: string[] = [];
    const visit = (n: string): string[] | null => {
      state.set(n, 'open');
      stack.push(n);
      for (const next of [...(graph.get(n) ?? [])].sort()) {
        if (state.get(next) === 'open') return [...stack.slice(stack.indexOf(next)), next];
        if (!state.has(next)) {
          const found = visit(next);
          if (found) return found;
        }
      }
      stack.pop();
      state.set(n, 'done');
      return null;
    };
    let cycle: string[] | null = null;
    for (const n of [...graph.keys()].sort()) if (!state.has(n) && cycle === null) cycle = visit(n);
    expect(cycle, `module import cycle: ${(cycle ?? []).join(' -> ')}`).toBeNull();
  });

  it('the shared kernel imports no module', () => {
    const violations = sourceFiles(join(MODULES_DIR, 'shared_kernel')).flatMap((file) =>
      importsIn(file)
        .filter((f) => {
          const t = target(file, f.specifier);
          return t !== null && t[0] !== 'shared_kernel';
        })
        .map((f) => `${rel(file)}:${String(f.line)} imports ${f.specifier}`),
    );
    expect(violations, describeViolations(violations, 'shared_kernel is innermost')).toEqual([]);
  });

  it('locate() reports module and layer', () => {
    expect(locate(join(MODULES_DIR, 'billing', 'domain', 'invoice.ts'))).toEqual(['billing', 'domain']);
  });
});
