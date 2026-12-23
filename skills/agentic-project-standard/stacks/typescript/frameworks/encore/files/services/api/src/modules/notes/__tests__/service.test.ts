// Use cases with a fake for the port: no database.
import assert from 'node:assert/strict';
import { test } from 'node:test';

import { notesService } from '../application/service.ts';
import type { Notes } from '../application/ports/notes.ts';
import type { Note } from '../domain/model/note.ts';

function fakeNotes(): Notes {
  const saved: Note[] = [];
  return {
    add: (body) => {
      const note = { id: saved.length + 1, body, createdAt: new Date(0) };
      saved.push(note);
      return Promise.resolve(note);
    },
    latest: (limit) => Promise.resolve(saved.slice(-limit).reverse()),
  };
}

test('adds a note with a trimmed body', async () => {
  const result = await notesService(fakeNotes()).add('  hello  ');
  assert.deepEqual(result.ok && result.note.body, 'hello');
});

test('rejects empty, oversized and non-string bodies', async () => {
  const service = notesService(fakeNotes());
  for (const bad of ['', '   ', 'x'.repeat(2001), 42, undefined]) {
    assert.deepEqual(await service.add(bad), { ok: false, error: 'invalid_body' });
  }
});

test('clamps the page size', async () => {
  const service = notesService(fakeNotes());
  for (let i = 0; i < 3; i++) await service.add(`n${String(i)}`);
  assert.equal((await service.latest(0)).length, 1);
  assert.equal((await service.latest(2)).length, 2);
});
