// @vitest-environment jsdom
// The screen, driven the way a person drives it, on the in-memory adapter.
import { describe, expect, it } from 'vitest';

import { render, screen, userEvent } from '../../../../tests/dom';
import type { NotesGateway } from '../application/ports/notes';
import { notesService } from '../application/service';
import { memoryNotes } from '../infrastructure/memoryNotes';
import { NotesPage } from '../presentation/NotesPage';

function show(gateway: NotesGateway = memoryNotes()) {
  render(<NotesPage service={notesService(gateway, () => undefined)} />);
  return userEvent.setup();
}

describe('the notes page', () => {
  it('starts empty, then shows the note that was added and clears the field', async () => {
    const user = show();
    expect(await screen.findByText('No notes yet.')).toBeDefined();
    await user.type(screen.getByLabelText('New note'), 'buy milk');
    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect((await screen.findByRole('listitem')).textContent).toContain('buy milk');
    expect(screen.getByLabelText<HTMLInputElement>('New note').value).toBe('');
    expect(screen.queryByText('No notes yet.')).toBeNull();
  });

  it('says what is wrong with an empty note, and keeps what was typed', async () => {
    const user = show();
    await user.type(screen.getByLabelText('New note'), '   ');
    await user.click(screen.getByRole('button', { name: 'Add' }));
    expect((await screen.findByRole('alert')).textContent).toBe('Write something first.');
    expect(screen.getByLabelText<HTMLInputElement>('New note').value).toBe('   ');
  });

  it('says when notes are unavailable', async () => {
    const down = () => Promise.reject(new Error('the store is down'));
    show({ latest: down, add: down });
    expect((await screen.findByRole('alert')).textContent).toContain('unavailable');
  });
});
