/**
 * Public API of the notes module. Other modules, and src/app, import only from this file.
 */
export { provideNotes } from './application/providers';
export type { NotesService } from './application/service';
export { NotesPage } from './presentation/NotesPage';
