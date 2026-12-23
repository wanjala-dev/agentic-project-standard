/**
 * Encore services are separately deployed: a service never imports another service's files. Calls between
 * services go over HTTP (or Pub/Sub), through the generated client of the callee's API.
 */
import { readdirSync, statSync } from 'node:fs';
import { join, relative, resolve, sep } from 'node:path';

import { describe, expect, it } from 'vitest';

import { describeViolations, importsIn, sourceFiles } from './scan.js';

const ROOT = resolve(import.meta.dirname, '..', '..');
const SERVICES = join(ROOT, 'services');

export function serviceOf(file: string): string | null {
  const parts = relative(SERVICES, file).split(sep);
  return parts.length > 1 && parts[0] !== '..' ? (parts[0] ?? null) : null;
}

describe('services', () => {
  it('no service imports another service’s files', () => {
    const services = readdirSync(SERVICES).filter((s) => statSync(join(SERVICES, s)).isDirectory());
    const violations = services.flatMap((s) =>
      sourceFiles(join(SERVICES, s)).flatMap((file) =>
        importsIn(file)
          .filter(({ specifier }) => specifier.startsWith('.'))
          .filter(({ specifier }) => {
            const owner = serviceOf(resolve(file, '..', specifier));
            return owner !== s;
          })
          .map((f) => `${relative(ROOT, file)}:${String(f.line)} imports ${f.specifier}`),
      ),
    );
    expect(
      violations,
      describeViolations(violations, 'call other services over their API, not by import'),
    ).toEqual([]);
  });

  it('guard: the checker knows which service a file belongs to', () => {
    expect(serviceOf(join(SERVICES, 'api', 'app.ts'))).toBe('api');
    expect(serviceOf(join(SERVICES, 'billing', 'src', 'x.ts'))).toBe('billing');
    expect(serviceOf(join(ROOT, 'tests', 'x.ts'))).toBeNull();
  });
});
