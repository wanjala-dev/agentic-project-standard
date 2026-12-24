// Unit tests enter through the use cases, with a fake for the port. No browser, no network.
import { describe, expect, it, vi } from 'vitest';

import type { NotesGateway } from '../application/ports/notes';
import { notesService } from '../application/service';
import { memoryNotes } from '../infrastructure/memoryNotes';

const down: NotesGateway = {
  latest: () => Promise.reject(new Error('the store is down')),
  add: () => Promise.reject(new Error('the store is down')),
};

describe('notes', () => {
  it('adds a note and lists the newest first', async () => {
    const service = notesService(memoryNotes(), vi.fn());
    await service.add('first');
    const added = await service.add('  second ');
    expect(added).toMatchObject({ ok: true, note: { body: 'second' } });
    const latest = await service.latest();
    expect(latest.ok && latest.notes.map((note) => note.body)).toEqual(['second', 'first']);
  });

  it('refuses a note the rule does not allow, without calling the store', async () => {
    const report = vi.fn();
    expect(await notesService(down, report).add('   ')).toEqual({ ok: false, problem: 'empty' });
    expect(report).not.toHaveBeenCalled();
  });

  it('turns a store failure into a result, and reports the cause', async () => {
    const report = vi.fn();
    const service = notesService(down, report);
    expect(await service.latest()).toEqual({ ok: false, problem: 'unavailable' });
    expect(await service.add('hello')).toEqual({ ok: false, problem: 'unavailable' });
    expect(report).toHaveBeenCalledTimes(2);
  });
});
