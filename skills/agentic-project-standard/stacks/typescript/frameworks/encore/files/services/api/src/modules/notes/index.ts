/**
 * Public API of the notes module. Other modules import only from this file.
 */
export { notesRouter } from './api/routes.ts';
export type { Note } from './domain/model/note.ts';
