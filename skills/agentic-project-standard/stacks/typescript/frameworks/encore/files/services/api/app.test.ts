// The service end to end against Encore's test Postgres: health checks and the notes routes.
import '@encore.dev/sdk/testing/node';

import assert from 'node:assert/strict';
import { once } from 'node:events';
import type { AddressInfo } from 'node:net';
import { test, type TestContext } from 'node:test';

import { app } from './app.ts';

async function start(t: TestContext): Promise<string> {
  const server = app.listen(0, '127.0.0.1');
  t.after(() => server.close());
  await once(server, 'listening');
  return `http://127.0.0.1:${String((server.address() as AddressInfo).port)}`;
}

test('health checks answer', async (t) => {
  const base = await start(t);
  assert.equal((await fetch(`${base}/healthz`)).status, 200);
  assert.equal((await fetch(`${base}/readyz`)).status, 200);
});

test('notes: create, list, reject invalid input', async (t) => {
  const base = await start(t);
  const post = (body: unknown) =>
    fetch(`${base}/api/notes`, {
      method: 'POST',
      headers: { 'content-type': 'application/json' },
      body: JSON.stringify(body),
    });
  const created = await post({ body: 'first note' });
  assert.equal(created.status, 201);
  assert.equal(((await created.json()) as { body: string }).body, 'first note');
  assert.equal((await post({ body: '' })).status, 400);
  const list = (await (await fetch(`${base}/api/notes`)).json()) as { body: string }[];
  assert.ok(list.some((n) => n.body === 'first note'));
  const res = await fetch(`${base}/healthz`);
  assert.equal(res.headers.get('x-content-type-options'), 'nosniff');
  assert.equal(res.headers.has('x-powered-by'), false);
});
