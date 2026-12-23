/** Composition root: the only place in application/ that may import infrastructure. */
import type { DatabaseRef } from '@encore.dev/sdk/storage/postgres';

import { PostgresNotes } from '../../infrastructure/repositories/notes.ts';
import type { Notes } from '../ports/notes.ts';

export function notes(db: DatabaseRef): Notes {
  return new PostgresNotes(db);
}
