/**
 * Screen state for the notes page: what is loaded, and what went wrong. It calls the application service and
 * holds no rule of its own.
 */
import { useCallback, useEffect, useState } from 'react';

import type { Note, NotesProblem, NotesService } from '../application/service';

export interface NotesView {
  readonly notes: readonly Note[];
  readonly loading: boolean;
  readonly problem: NotesProblem | null;
  /** Resolves to true when the note was added. */
  readonly add: (input: string) => Promise<boolean>;
}

export function useNotes(service: NotesService): NotesView {
  const [notes, setNotes] = useState<readonly Note[]>([]);
  const [loading, setLoading] = useState(true);
  const [problem, setProblem] = useState<NotesProblem | null>(null);

  useEffect(() => {
    let current = true; // a slow answer must not land on a screen that has moved on
    void service.latest().then((result) => {
      if (!current) return;
      if (result.ok) setNotes(result.notes);
      else setProblem(result.problem);
      setLoading(false);
    });
    return () => {
      current = false;
    };
  }, [service]);

  const add = useCallback(
    async (input: string) => {
      const result = await service.add(input);
      if (result.ok) {
        setNotes((existing) => [result.note, ...existing]);
        setProblem(null);
      } else {
        setProblem(result.problem);
      }
      return result.ok;
    },
    [service],
  );

  return { notes, loading, problem, add };
}
