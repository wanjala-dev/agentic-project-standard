// The service end to end against Encore's test Postgres: health checks, the notes routes and the API
// contract. The app under test checks every response against openapi.json, so a response that drifts
// from the contract fails here as a 500.
import '@encore.dev/sdk/testing/node';

import assert from 'node:assert/strict';
import { once } from 'node:events';
import type { AddressInfo } from 'node:net';
import { test, type TestContext } from 'node:test';

import { createApp } from './app.ts';

async function start(t: TestContext): Promise<string> {
  const server = createApp({ validateResponses: true }).listen(0, '127.0.0.1');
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
  const blank = await post({ body: '' });
  assert.equal(blank.status, 400);
  assert.equal(((await blank.json()) as { error: string }).error, 'invalid_body');
  const list = await fetch(`${base}/api/notes`);
  assert.equal(list.status, 200);
  assert.ok(((await list.json()) as { body: string }[]).some((n) => n.body === 'first note'));
  const res = await fetch(`${base}/healthz`);
  assert.equal(res.headers.get('x-content-type-options'), 'nosniff');
  assert.equal(res.headers.has('x-powered-by'), false);
});

test('the contract is enforced on requests: undocumented paths and shapes are refused', async (t) => {
  const base = await start(t);
  const missing = await fetch(`${base}/api/notes`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({ text: 'wrong field' }),
  });
  assert.equal(missing.status, 400);
  assert.equal(((await missing.json()) as { error: string }).error, 'invalid_request');
  assert.equal((await fetch(`${base}/api/nope`)).status, 404);
});

test('the OpenAPI 3 contract is served, named after the project', async (t) => {
  const base = await start(t);
  const res = await fetch(`${base}/api/schema`);
  assert.equal(res.status, 200);
  const schema = (await res.json()) as { openapi: string; info: { title: string } };
  assert.match(schema.openapi, /^3\./);
  assert.equal(schema.info.title, '__PROJECT_NAME__ API');
});

test('Swagger UI loads its assets from the app, not a CDN', async (t) => {
  const base = await start(t);
  const res = await fetch(`${base}/api/docs/`);
  assert.equal(res.status, 200);
  const html = await res.text();
  assert.ok(!/https?:\/\//.test(html), 'the page references no other origin');
  const scripts = [...html.matchAll(/(?:src|href)="([^"]+)"/g)].map((m) => m[1] ?? '');
  assert.ok(scripts.includes('/api/docs/swagger-ui-bundle.js'));
  for (const asset of scripts) {
    const got = await fetch(`${base}${asset}`);
    assert.equal(got.status, 200, asset);
    assert.ok((await got.arrayBuffer()).byteLength > 0, asset);
  }
  const redirect = await fetch(`${base}/api/docs`, { redirect: 'manual' });
  assert.equal(redirect.headers.get('location'), '/api/docs/');
  assert.equal((await fetch(`${base}/api/docs/package.json`)).status, 404);
});
