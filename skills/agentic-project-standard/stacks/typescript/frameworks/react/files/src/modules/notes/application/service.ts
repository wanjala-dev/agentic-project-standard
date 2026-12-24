/**
 * The notes module's use cases. Presentation calls these and nothing deeper. Every outcome a screen has to
 * show is a value in a result type, so no exception crosses into a component; the cause of an unexpected
 * failure goes to `report`.
 */
import { MAX_BODY_LENGTH, parseBody, type BodyProblem, type Note } from '../domain/note';

import type { NotesGateway } from './ports/notes';

// What presentation may name from the domain: it imports these from here, not from domain/.
export { MAX_BODY_LENGTH };
export type { Note };

export type NotesProblem = BodyProblem | 'unavailable';

type LoadResult =
  | { readonly ok: true; readonly notes: readonly Note[] }
  | { readonly ok: false; readonly problem: 'unavailable' };

type AddResult =
  { readonly ok: true; readonly note: Note } | { readonly ok: false; readonly problem: NotesProblem };

export interface NotesService {
  latest(): Promise<LoadResult>;
  add(input: string): Promise<AddResult>;
}

export function notesService(gateway: NotesGateway, report: (cause: unknown) => void): NotesService {
  return {
    async latest() {
      try {
        return { ok: true, notes: await gateway.latest() };
      } catch (cause) {
        report(cause);
        return { ok: false, problem: 'unavailable' };
      }
    },
    async add(input) {
      const parsed = parseBody(input);
      if (!parsed.ok) return parsed;
      try {
        return { ok: true, note: await gateway.add(parsed.body) };
      } catch (cause) {
        report(cause);
        return { ok: false, problem: 'unavailable' };
      }
    },
  };
}
