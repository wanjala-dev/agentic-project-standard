/** A note as the rest of the system sees it: plain data, no database or framework types. */
export interface Note {
  readonly id: number;
  readonly body: string;
  readonly createdAt: Date;
}

export const MAX_BODY_LENGTH = 2000;

/** Business rule: a note's body is 1..2000 characters after trimming. Returns the clean body, or null. */
export function validBody(input: unknown): string | null {
  if (typeof input !== 'string') return null;
  const body = input.trim();
  return body.length >= 1 && body.length <= MAX_BODY_LENGTH ? body : null;
}
