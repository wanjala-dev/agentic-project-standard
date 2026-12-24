/** The notes screen. A driving adapter: it renders state and passes what the person did to the service. */
import { useState } from 'react';

import { MAX_BODY_LENGTH, type NotesProblem, type NotesService } from '../application/service';

import { useNotes } from './useNotes';

const MESSAGES: Record<NotesProblem, string> = {
  empty: 'Write something first.',
  too_long: `A note can be at most ${String(MAX_BODY_LENGTH)} characters.`,
  unavailable: 'Notes are unavailable right now. Try again in a moment.',
};

export function NotesPage({ service }: { readonly service: NotesService }) {
  const { notes, loading, problem, add } = useNotes(service);
  const [draft, setDraft] = useState('');

  async function submit(): Promise<void> {
    if (await add(draft)) setDraft('');
  }

  return (
    <section aria-labelledby="notes-heading">
      <h2 id="notes-heading">Latest notes</h2>
      <form
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <div>
          <label htmlFor="note-body">New note</label>
          <input
            id="note-body"
            value={draft}
            onChange={(event) => {
              setDraft(event.target.value);
            }}
          />
        </div>
        <button type="submit">Add</button>
      </form>
      {problem !== null && <p role="alert">{MESSAGES[problem]}</p>}
      {loading && <p>Loading…</p>}
      {!loading && notes.length === 0 && <p>No notes yet.</p>}
      <ul>
        {notes.map((note) => (
          <li key={note.id}>
            {note.body}
            <time dateTime={note.createdAt.toISOString()}>{note.createdAt.toLocaleString()}</time>
          </li>
        ))}
      </ul>
    </section>
  );
}
