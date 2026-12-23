/**
 * Static import scanner for the architecture tests. Reads files as text and imports no
 * application code, so a module with side effects at load time can never break these tests.
 */
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { builtinModules } from 'node:module';
import { dirname, join, relative, resolve, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');
// Where the modules live. Default src/modules; a multi-service app (Encore) runs the tests once per service
// with ARCH_MODULES_DIR=services/<service>/src/modules.
export const MODULES_DIR = resolve(ROOT, process.env['ARCH_MODULES_DIR'] ?? join('src', 'modules'));
const SHARED = new Set(['shared_kernel', 'shared_platform']);
const SKIP = new Set(['node_modules', 'dist', 'coverage', '.git']);

export interface Found {
  file: string;
  line: number;
  specifier: string;
}

/** Remove comments without touching string contents, so commented-out imports are ignored. */
function stripComments(src: string): string {
  let out = '';
  let i = 0;
  let quote: string | null = null;
  while (i < src.length) {
    const ch = src[i] ?? '';
    const next = src[i + 1] ?? '';
    if (quote) {
      out += ch;
      if (ch === '\\') {
        out += next;
        i += 2;
        continue;
      }
      if (ch === quote) quote = null;
      i += 1;
    } else if (ch === '"' || ch === "'" || ch === '`') {
      quote = ch;
      out += ch;
      i += 1;
    } else if (ch === '/' && next === '/') {
      while (i < src.length && src[i] !== '\n') i += 1;
    } else if (ch === '/' && next === '*') {
      const end = src.indexOf('*/', i + 2);
      const stop = end === -1 ? src.length : end + 2;
      out += src.slice(i, stop).replace(/[^\n]/g, ' ');
      i = stop;
    } else {
      out += ch;
      i += 1;
    }
  }
  return out;
}

const PATTERNS = [
  /\bimport\s+(?:type\s+)?[^'";]*?\bfrom\s*['"]([^'"]+)['"]/g,
  /\bexport\s+(?:type\s+)?[^'";]*?\bfrom\s*['"]([^'"]+)['"]/g,
  /\bimport\s*['"]([^'"]+)['"]/g,
  /\bimport\s*\(\s*['"]([^'"]+)['"]\s*\)/g,
  /\brequire\s*\(\s*['"]([^'"]+)['"]\s*\)/g,
];

/** Every module specifier in the source, with its line number. */
export function importsInSource(src: string, file = '<source>'): Found[] {
  const clean = stripComments(src);
  const found: Found[] = [];
  for (const pattern of PATTERNS) {
    for (const m of clean.matchAll(pattern)) {
      const specifier = m[1];
      if (specifier === undefined) continue;
      const line = clean.slice(0, m.index).split('\n').length;
      found.push({ file, line, specifier });
    }
  }
  return found;
}

export function sourceFiles(dir: string): string[] {
  if (!existsSync(dir)) return [];
  const out: string[] = [];
  for (const name of readdirSync(dir)) {
    if (SKIP.has(name)) continue;
    const full = join(dir, name);
    if (statSync(full).isDirectory()) out.push(...sourceFiles(full));
    else if (/\.(ts|tsx|mts|cts)$/.test(name) && !name.endsWith('.d.ts')) out.push(full);
  }
  return out.sort();
}

export function importsIn(file: string): Found[] {
  return importsInSource(readFileSync(file, 'utf8'), file);
}

export function modules(): string[] {
  if (!existsSync(MODULES_DIR)) return [];
  return readdirSync(MODULES_DIR)
    .filter((n) => statSync(join(MODULES_DIR, n)).isDirectory() && !SHARED.has(n) && !n.startsWith('.'))
    .sort();
}

export function isBuiltin(specifier: string): boolean {
  return specifier.startsWith('node:') || builtinModules.includes(specifier.split('/')[0] ?? '');
}

/** Resolve a specifier to a path under src/modules, as [module, ...rest], or null if external. */
export function target(fromFile: string, specifier: string): string[] | null {
  let abs: string;
  if (specifier.startsWith('.')) abs = resolve(dirname(fromFile), specifier);
  else if (specifier.startsWith('@/'))
    abs = join(MODULES_DIR, '..', specifier.slice(2)); // '@/' is the source root above modules/
  else return null;
  const rel = relative(MODULES_DIR, abs);
  if (rel.startsWith('..')) return null;
  return rel.replace(/\.(js|ts|mjs|cjs)$/, '').split(sep);
}

/** Where a file lives: [module, layer] (layer is '' for files at the module root). */
export function locate(file: string): [string, string] {
  const parts = relative(MODULES_DIR, file).split(sep);
  return [parts[0] ?? '', parts.length > 2 ? (parts[1] ?? '') : ''];
}

export const rel = (file: string): string => relative(ROOT, file);

export function describeViolations(violations: string[], rule: string): string {
  return `${String(violations.length)} violation(s) of: ${rule}\n  ${violations.join('\n  ')}`;
}
