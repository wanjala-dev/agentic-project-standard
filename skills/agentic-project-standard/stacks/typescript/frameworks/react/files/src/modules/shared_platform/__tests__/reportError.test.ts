import { expect, it, vi } from 'vitest';

import { reportError } from '../telemetry/reportError';

it('keeps the cause of a failure', () => {
  const logged = vi.spyOn(console, 'error').mockImplementation(() => undefined);
  const cause = new Error('boom');
  reportError(cause);
  expect(logged).toHaveBeenCalledWith(cause);
});
