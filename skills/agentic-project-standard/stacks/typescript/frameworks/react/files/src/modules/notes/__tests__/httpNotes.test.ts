// The HTTP adapter against a fake transport: what it sends, and how it reads what comes back.
import { describe, expect, it } from 'vitest';

import { createHttpClient, HttpError } from '../../shared_platform/http/httpClient';
import { httpNotes } from '../infrastructure/httpNotes';

interface Sent {
  url: string;
  method: string | undefined;
  body: unknown;
}

function gateway(answer: () => Response) {
  const sent: Sent[] = [];
  const http = createHttpClient({
    baseUrl: '/api',
    send: (url, init) => {
      const body: unknown = typeof init.body === 'string' ? JSON.parse(init.body) : undefined;
      sent.push({ url, method: init.method, body });
      return Promise.resolve(answer());
    },
  });
  return { notes: httpNotes(http), sent };
}

const wire = { id: 7, body: 'buy milk', createdAt: '2026-01-02T03:04:05.000Z' };

describe('notes over HTTP', () => {
  it('reads the latest notes into domain values', async () => {
    const { notes, sent } = gateway(() => Response.json([wire]));
    expect(await notes.latest()).toEqual([
      { id: '7', body: 'buy milk', createdAt: new Date('2026-01-02T03:04:05.000Z') },
    ]);
    expect(sent).toEqual([{ url: '/api/notes', method: 'GET', body: undefined }]);
  });

  it('posts a new note', async () => {
    const { notes, sent } = gateway(() => Response.json(wire, { status: 201 }));
    expect(await notes.add('buy milk')).toMatchObject({ id: '7', body: 'buy milk' });
    expect(sent).toEqual([{ url: '/api/notes', method: 'POST', body: { body: 'buy milk' } }]);
  });

  it.each([
    ['not a list', { notes: [] }],
    ['a note without its fields', [{ id: 1 }]],
    ['a field of the wrong type', [{ ...wire, body: 5 }]],
    ['a date that is not one', [{ ...wire, createdAt: 'yesterday' }]],
  ])('refuses %s', async (_name, payload) => {
    const { notes } = gateway(() => Response.json(payload));
    await expect(notes.latest()).rejects.toMatchObject({ kind: 'payload' });
    await expect(notes.latest()).rejects.toBeInstanceOf(HttpError);
  });
});
