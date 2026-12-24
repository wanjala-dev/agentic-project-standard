/** Notes kept in memory: what the app runs on when no API is configured, and a ready-made fake for tests. */
import type { NotesGateway } from '../application/ports/notes';
import type { Note, NoteId } from '../domain/note';

export function memoryNotes(): NotesGateway {
  let notes: readonly Note[] = [];
  return {
    latest: () => Promise.resolve(notes),
    add(body) {
      // IDs are made here because this adapter is the store.
      const note: Note = { id: String(notes.length + 1) as NoteId, body, createdAt: new Date() };
      notes = [note, ...notes];
      return Promise.resolve(note);
    },
  };
}
