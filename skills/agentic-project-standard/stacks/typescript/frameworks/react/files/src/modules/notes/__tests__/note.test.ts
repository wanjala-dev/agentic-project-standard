import { describe, expect, it } from 'vitest';

import { MAX_BODY_LENGTH, parseBody } from '../domain/note';

describe('the text of a note', () => {
  it('is trimmed', () => {
    expect(parseBody('  buy milk \n')).toEqual({ ok: true, body: 'buy milk' });
  });

  it('cannot be empty', () => {
    expect(parseBody('   ')).toEqual({ ok: false, problem: 'empty' });
  });

  it('has a maximum length', () => {
    expect(parseBody('x'.repeat(MAX_BODY_LENGTH))).toMatchObject({ ok: true });
    expect(parseBody('x'.repeat(MAX_BODY_LENGTH + 1))).toEqual({ ok: false, problem: 'too_long' });
  });
});
