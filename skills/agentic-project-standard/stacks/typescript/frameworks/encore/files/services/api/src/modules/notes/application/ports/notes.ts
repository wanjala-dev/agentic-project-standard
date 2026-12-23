import type { Note } from '../../domain/model/note.ts';

/** Where notes are stored. The application depends on this, never on the database. */
export interface Notes {
  add(body: string): Promise<Note>;
  latest(limit: number): Promise<Note[]>;
}
