/**
 * Composition root: reads configuration once, wires adapters to ports and runs the process.
 *
 * Runtime contract (docs/runbooks/runtime.md):
 *   node dist/main.js           serve HTTP on HOST:PORT (defaults 127.0.0.1:8080; the image sets HOST=0.0.0.0)
 *   node dist/main.js migrate   apply schema migrations, then exit (its own step or Job, never at startup)
 *
 * /healthz answers while the process is alive; /readyz once it can take traffic. On SIGTERM it stops
 * accepting work, finishes in-flight requests and exits 0. Logs are JSON lines on stdout; each request
 * gets an ID (X-Request-ID), every line logged while serving it carries the ID, and one line per request
 * names and costs it.
 */
import { AsyncLocalStorage } from 'node:async_hooks';
import { randomBytes } from 'node:crypto';
import { createServer, type Server } from 'node:http';

const HEALTH_PATHS = new Set(['/healthz', '/readyz']); // readiness: add dependency checks (database, queue) to /readyz
// An incoming ID is kept only when it is short and plain, so a caller can't inject text into the logs.
const VALID_REQUEST_ID = /^[A-Za-z0-9._:-]{1,128}$/;
const requestIds = new AsyncLocalStorage<string>();

type Level = 'debug' | 'info' | 'error';

/** One JSON line on stdout. Inside a request it carries request_id. Debug lines need LOG_LEVEL=debug. */
export function log(level: Level, msg: string, fields: Record<string, unknown> = {}): void {
  if (level === 'debug' && process.env['LOG_LEVEL'] !== 'debug') return;
  const requestId = requestIds.getStore();
  const line = {
    time: new Date().toISOString(),
    level,
    msg,
    ...(requestId === undefined ? {} : { request_id: requestId }),
    ...fields,
  };
  process.stdout.write(`${JSON.stringify(line)}\n`);
}

export function makeServer(): Server {
  const server = createServer((req, res) => {
    const began = performance.now();
    const incoming = req.headers['x-request-id'];
    const requestId =
      typeof incoming === 'string' && VALID_REQUEST_ID.test(incoming)
        ? incoming
        : randomBytes(16).toString('hex');
    requestIds.run(requestId, () => {
      const path = new URL(req.url ?? '/', 'http://localhost').pathname;
      const found = req.method === 'GET' && HEALTH_PATHS.has(path);
      res.once('finish', () => {
        // One line per request: the route, never the raw path, which can carry IDs or personal data.
        // Health probes log at debug: the platform sends one every few seconds.
        requestIds.run(requestId, () => {
          log(found ? 'debug' : 'info', 'request', {
            method: req.method,
            route: found ? path : 'unmatched',
            status: res.statusCode,
            duration_ms: Math.round((performance.now() - began) * 1000) / 1000,
          });
        });
      });
      res.writeHead(found ? 200 : 404, {
        'Content-Type': 'text/plain; charset=utf-8',
        'X-Request-ID': requestId,
      });
      res.end(found ? 'ok\n' : 'not found\n');
    });
  });
  server.requestTimeout = 30_000;
  server.headersTimeout = 5_000;
  return server;
}

export async function run(argv: readonly string[]): Promise<number> {
  const command = argv[0] ?? 'serve';
  if (command === 'migrate') {
    log('info', 'migrate: no migrations yet'); // wire your migration tool here
    return 0;
  }
  if (command !== 'serve') {
    log('error', `unknown command "${command}" (use: serve, migrate)`);
    return 2;
  }
  const server = makeServer();
  const host = process.env['HOST'] ?? '127.0.0.1';
  const port = Number(process.env['PORT'] ?? '8080');
  await new Promise<void>((resolve) => server.listen(port, host, resolve));
  log('info', `listening on ${host}:${String(port)}`);
  await new Promise<void>((resolve) => {
    const stop = (signal: NodeJS.Signals): void => {
      log('info', `shutting down (${signal})`);
      server.close(() => {
        resolve();
      }); // stops accepting; resolves once in-flight requests finish
      server.closeIdleConnections();
    };
    process.once('SIGTERM', stop);
    process.once('SIGINT', stop);
  });
  return 0;
}

if (import.meta.main) {
  process.exitCode = await run(process.argv.slice(2));
}
