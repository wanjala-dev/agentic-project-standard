import type { Note } from '../../domain/note';

/**
 * Where notes are kept. Implemented in infrastructure/ (over HTTP, in memory) and faked in tests. A call
 * rejects when the store can't be reached or answers with something unexpected.
 */
export interface NotesGateway {
  latest(): Promise<readonly Note[]>;
  add(body: string): Promise<Note>;
}
