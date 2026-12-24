/**
 * Notes over HTTP: GET /notes and POST /notes. The wire format is parsed here, once, so nothing inside the
 * module ever sees raw JSON.
 */
import type { HttpClient } from '../../shared_platform/http/httpClient';
import type { NotesGateway } from '../application/ports/notes';
import type { Note, NoteId } from '../domain/note';

function parseNote(payload: unknown): Note {
  if (
    typeof payload !== 'object' ||
    payload === null ||
    !('id' in payload) ||
    !('body' in payload) ||
    !('createdAt' in payload)
  ) {
    throw new TypeError('note: expected id, body and createdAt');
  }
  const { id, body, createdAt } = payload;
  if (
    (typeof id !== 'string' && typeof id !== 'number') ||
    typeof body !== 'string' ||
    typeof createdAt !== 'string'
  ) {
    throw new TypeError('note: a field has the wrong type');
  }
  const created = new Date(createdAt);
  if (Number.isNaN(created.getTime())) throw new TypeError('note: createdAt is not a date');
  // The one place a NoteId is made from outside data: the brand says "this came from the API".
  return { id: String(id) as NoteId, body, createdAt: created };
}

function parseNotes(payload: unknown): readonly Note[] {
  if (!Array.isArray(payload)) throw new TypeError('notes: expected a list');
  return payload.map(parseNote);
}

export function httpNotes(http: HttpClient): NotesGateway {
  return {
    latest: () => http.get('/notes', parseNotes),
    add: (body) => http.post('/notes', { body }, parseNote),
  };
}
