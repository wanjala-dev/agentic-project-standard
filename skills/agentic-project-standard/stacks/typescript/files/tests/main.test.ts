// The composition root keeps the runtime contract: health endpoints, commands, clean shutdown.
import { request } from 'node:http';
import type { AddressInfo } from 'node:net';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { makeServer, run } from '../src/main.js';

function get(port: number, path: string): Promise<number> {
  return new Promise((resolve, reject) => {
    const req = request({ host: '127.0.0.1', port, path, method: 'GET' }, (res) => {
      res.resume();
      resolve(res.statusCode ?? 0);
    });
    req.on('error', reject);
    req.end();
  });
}

describe('main', () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it('answers the health endpoints and 404s anything else', async () => {
    const server = makeServer();
    await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
    const { port } = server.address() as AddressInfo;
    try {
      expect(await get(port, '/healthz')).toBe(200);
      expect(await get(port, '/readyz')).toBe(200);
      expect(await get(port, '/nope')).toBe(404);
    } finally {
      await new Promise<void>((resolve) =>
        server.close(() => {
          resolve();
        }),
      );
    }
  });

  it('runs migrate and rejects unknown commands', async () => {
    vi.spyOn(process.stdout, 'write').mockReturnValue(true);
    expect(await run(['migrate'])).toBe(0);
    expect(await run(['nope'])).toBe(2);
  });

  it('serves until SIGTERM, then exits 0', async () => {
    vi.spyOn(process.stdout, 'write').mockReturnValue(true);
    vi.stubEnv('PORT', '0');
    const done = run(['serve']);
    await new Promise((resolve) => setTimeout(resolve, 50));
    process.emit('SIGTERM', 'SIGTERM');
    expect(await done).toBe(0);
  });
});
