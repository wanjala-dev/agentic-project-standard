import type { DatabaseRef } from '@encore.dev/sdk/storage/postgres';

import type { Notes } from '../../application/ports/notes.ts';
import type { Note } from '../../domain/model/note.ts';

interface Row {
  id: string; // BIGSERIAL arrives as a string
  body: string;
  created_at: Date;
}

const toNote = (r: Row): Note => ({ id: Number(r.id), body: r.body, createdAt: r.created_at });

/** The Notes port on Encore's Postgres: maps rows to domain values at the boundary. */
export class PostgresNotes implements Notes {
  readonly #db: DatabaseRef;

  constructor(db: DatabaseRef) {
    this.#db = db;
  }

  async add(body: string): Promise<Note> {
    const row = await this.#db.queryRow<Row>`
      INSERT INTO notes (body) VALUES (${body}) RETURNING id, body, created_at`;
    if (row === null) throw new Error('insert returned no row');
    return toNote(row);
  }

  async latest(limit: number): Promise<Note[]> {
    const notes: Note[] = [];
    for await (const row of this.#db.query<Row>`
      SELECT id, body, created_at FROM notes ORDER BY id DESC LIMIT ${limit}`) {
      notes.push(toNote(row));
    }
    return notes;
  }
}
