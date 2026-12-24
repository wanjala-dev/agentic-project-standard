import { describe, expect, it } from 'vitest';

import { createHttpClient, HttpError } from '../http/httpClient';

const asIs = (payload: unknown) => payload;

function client(send: (input: string, init: RequestInit) => Promise<Response>) {
  return createHttpClient({ baseUrl: 'https://api.example.com', send, timeoutMs: 50 });
}

describe('the HTTP client', () => {
  it('names every request, so the backend log line can be found', async () => {
    const seen: RequestInit[] = [];
    const http = client((_input, init) => {
      seen.push(init);
      return Promise.resolve(Response.json({ ok: true }));
    });
    expect(await http.get('/things', asIs)).toEqual({ ok: true });
    await http.post('/things', { name: 'x' }, asIs);
    const [get, post] = seen.map((init) => new Headers(init.headers));
    expect(get?.get('X-Request-ID')).toMatch(/^[0-9a-f]{32}$/);
    expect(post?.get('X-Request-ID')).not.toBe(get?.get('X-Request-ID'));
    expect(get?.has('Content-Type')).toBe(false);
    expect(post?.get('Content-Type')).toBe('application/json');
    expect(seen.every((init) => init.signal instanceof AbortSignal)).toBe(true);
  });

  it('reports an error status with its code', async () => {
    const http = client(() => Promise.resolve(new Response('nope', { status: 503 })));
    await expect(http.get('/things', asIs)).rejects.toMatchObject({ kind: 'status', status: 503 });
  });

  it('tells a timeout from a network failure', async () => {
    const timeout = client(() => Promise.reject(new DOMException('too slow', 'TimeoutError')));
    await expect(timeout.get('/things', asIs)).rejects.toMatchObject({ kind: 'timeout' });
    const offline = client(() => Promise.reject(new TypeError('failed to fetch')));
    await expect(offline.get('/things', asIs)).rejects.toMatchObject({ kind: 'network' });
  });

  it('reports a body it cannot read or does not recognise', async () => {
    const notJson = client(() => Promise.resolve(new Response('<html>')));
    await expect(notJson.get('/things', asIs)).rejects.toMatchObject({ kind: 'payload' });
    const wrongShape = client(() => Promise.resolve(Response.json({})));
    const refuse = () => {
      throw new TypeError('wrong shape');
    };
    await expect(wrongShape.get('/things', refuse)).rejects.toBeInstanceOf(HttpError);
  });

  it('uses fetch by default (which the test suite refuses)', async () => {
    const http = createHttpClient({ baseUrl: '' });
    await expect(http.get('/things', asIs)).rejects.toMatchObject({ kind: 'network' });
  });
});
