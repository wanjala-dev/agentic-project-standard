/** Wiring for the notes module: the only file in application/ that may import infrastructure. */
import type { HttpClient } from '../../../shared_platform/http/httpClient';
import { httpNotes } from '../../infrastructure/httpNotes';
import { memoryNotes } from '../../infrastructure/memoryNotes';
import { notesService, type NotesService } from '../service';

export interface NotesDependencies {
  readonly http: HttpClient;
  /** True when there is no API to call: notes then live in memory, for demos and local work. */
  readonly inMemory: boolean;
  readonly report: (cause: unknown) => void;
}

export function provideNotes({ http, inMemory, report }: NotesDependencies): NotesService {
  return notesService(inMemory ? memoryNotes() : httpNotes(http), report);
}
