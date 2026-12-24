import { describe, expect, it } from 'vitest';

import { ConfigError, loadRuntimeConfig, parseRuntimeConfig } from '../config/runtimeConfig';

describe('runtime configuration', () => {
  it('is read from /config.json, never cached', async () => {
    const asked: string[] = [];
    const config = await loadRuntimeConfig((input, init) => {
      asked.push(`${input} ${init.cache ?? ''}`);
      return Promise.resolve(Response.json({ apiBaseUrl: '/api/' }));
    });
    expect(config).toEqual({ apiBaseUrl: '/api' });
    expect(asked).toEqual(['/config.json no-store']);
  });

  it('accepts an empty API address: the app then runs without one', () => {
    expect(parseRuntimeConfig({ apiBaseUrl: '' })).toEqual({ apiBaseUrl: '' });
  });

  it.each([[null], ['/api'], [{}], [{ apiBaseUrl: 5 }]])('refuses %j', (payload) => {
    expect(() => parseRuntimeConfig(payload)).toThrow(ConfigError);
  });

  it('fails when the file cannot be fetched', async () => {
    const missing = () => Promise.resolve(new Response('', { status: 404 }));
    await expect(loadRuntimeConfig(missing)).rejects.toThrow('HTTP 404');
    await expect(loadRuntimeConfig()).rejects.toThrow(/refused/); // the default is fetch, which tests refuse
  });
});
