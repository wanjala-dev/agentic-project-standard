// The composition root keeps the runtime contract: health endpoints, commands, clean shutdown.
import { request } from 'node:http';
import type { AddressInfo } from 'node:net';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { log, makeServer, run } from '../src/main.js';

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

function requestId(port: number, path: string, id: string): Promise<string> {
  return new Promise((resolve, reject) => {
    const req = request(
      { host: '127.0.0.1', port, path, method: 'GET', headers: { 'X-Request-ID': id } },
      (res) => {
        res.resume();
        res.on('end', () => {
          resolve(String(res.headers['x-request-id']));
        });
      },
    );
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

  it('gives each request an ID and logs one line that names and costs it', async () => {
    const lines: Record<string, unknown>[] = [];
    vi.spyOn(process.stdout, 'write').mockImplementation((chunk) => {
      lines.push(JSON.parse(String(chunk)) as Record<string, unknown>);
      return true;
    });
    vi.stubEnv('LOG_LEVEL', 'debug');
    const server = makeServer();
    await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
    const { port } = server.address() as AddressInfo;
    try {
      expect(await requestId(port, '/healthz', 'edge-1')).toBe('edge-1');
      expect(await requestId(port, '/u/someone@example.com', 'a b')).toMatch(/^[0-9a-f]{32}$/); // replaced
    } finally {
      await new Promise<void>((resolve) =>
        server.close(() => {
          resolve();
        }),
      );
    }
    const requests = lines.filter((l) => l['msg'] === 'request');
    expect(requests[0]).toMatchObject({
      level: 'debug',
      route: '/healthz',
      status: 200,
      request_id: 'edge-1',
    });
    expect(requests[1]).toMatchObject({ level: 'info', route: 'unmatched', status: 404, method: 'GET' });
    expect(typeof requests[1]?.['duration_ms']).toBe('number');
  });

  it('logs health probes only at LOG_LEVEL=debug', () => {
    const write = vi.spyOn(process.stdout, 'write').mockReturnValue(true);
    log('debug', 'quiet');
    expect(write).not.toHaveBeenCalled();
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
