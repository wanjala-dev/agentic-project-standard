/** A note, and the rule about its text. Pure: no React, no HTTP, no browser API. */
import type { Brand } from '../../shared_kernel';

export type NoteId = Brand<string, 'NoteId'>;

export interface Note {
  readonly id: NoteId;
  readonly body: string;
  readonly createdAt: Date;
}

export const MAX_BODY_LENGTH = 2000;

export type BodyProblem = 'empty' | 'too_long';

export type ParsedBody =
  { readonly ok: true; readonly body: string } | { readonly ok: false; readonly problem: BodyProblem };

/** A note's text is trimmed, not empty, and at most MAX_BODY_LENGTH characters. */
export function parseBody(input: string): ParsedBody {
  const body = input.trim();
  if (body === '') return { ok: false, problem: 'empty' };
  if (body.length > MAX_BODY_LENGTH) return { ok: false, problem: 'too_long' };
  return { ok: true, body };
}
