/**
 * Composition root: reads configuration once, wires adapters to ports and runs the process.
 *
 * Runtime contract (docs/runbooks/runtime.md):
 *   node dist/main.js           serve HTTP on HOST:PORT (defaults 127.0.0.1:8080; the image sets HOST=0.0.0.0)
 *   node dist/main.js migrate   apply schema migrations, then exit (its own step or Job, never at startup)
 *
 * /healthz answers while the process is alive; /readyz once it can take traffic. On SIGTERM it stops
 * accepting work, finishes in-flight requests and exits 0. Logs are JSON lines on stdout.
 */
import { createServer, type Server } from 'node:http';

const HEALTH_PATHS = new Set(['/healthz', '/readyz']); // readiness: add dependency checks (database, queue) to /readyz

export function log(level: 'info' | 'error', msg: string): void {
  process.stdout.write(`${JSON.stringify({ time: new Date().toISOString(), level, msg })}\n`);
}

export function makeServer(): Server {
  const server = createServer((req, res) => {
    const found = req.method === 'GET' && HEALTH_PATHS.has(req.url ?? '');
    res.writeHead(found ? 200 : 404, { 'Content-Type': 'text/plain; charset=utf-8' });
    res.end(found ? 'ok\n' : 'not found\n');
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
