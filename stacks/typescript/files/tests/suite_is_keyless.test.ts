import { describe, expect, it } from 'vitest';

import { LIVE_CREDENTIAL_PREFIXES } from './setup.js';

describe('the test suite', () => {
  it('cannot see live credentials', () => {
    const leaked = Object.keys(process.env).filter((key) =>
      LIVE_CREDENTIAL_PREFIXES.some((prefix) => key.startsWith(prefix)),
    );
    expect(leaked).toEqual([]);
  });

  it('cannot make live network calls', async () => {
    await expect(fetch('https://example.com')).rejects.toThrow(/refused/);
  });
});
