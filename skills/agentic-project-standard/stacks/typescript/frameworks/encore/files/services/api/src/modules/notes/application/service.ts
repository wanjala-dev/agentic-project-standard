import { validBody } from '../domain/model/note.ts';
import type { Note } from '../domain/model/note.ts';
import type { Notes } from './ports/notes.ts';

export type AddNoteResult = { ok: true; note: Note } | { ok: false; error: 'invalid_body' };

/** The notes module's use cases. Adapters (HTTP, workers) call these; they never touch storage. */
export function notesService(notes: Notes) {
  return {
    async add(input: unknown): Promise<AddNoteResult> {
      const body = validBody(input);
      if (body === null) return { ok: false, error: 'invalid_body' };
      return { ok: true, note: await notes.add(body) };
    },
    latest(limit = 50): Promise<Note[]> {
      return notes.latest(Math.min(Math.max(limit, 1), 100));
    },
  };
}
