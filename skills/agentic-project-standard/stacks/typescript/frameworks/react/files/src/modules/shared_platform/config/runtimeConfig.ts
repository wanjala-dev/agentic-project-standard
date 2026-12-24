/**
 * Runtime configuration, read once at startup from /config.json. The container writes that file from its
 * environment (docker/entrypoint.sh); in development Vite serves public/config.json. So one build runs in
 * every environment, and nothing about an environment is baked in at build time.
 */
export interface RuntimeConfig {
  /**
   * Where the API is: a path on this origin ("/api") or a full URL, without a trailing slash. Empty means
   * there is no API, and modules run on their in-memory adapters.
   */
  readonly apiBaseUrl: string;
}

export class ConfigError extends Error {
  override readonly name = 'ConfigError';
}

/** Untrusted JSON in, a typed configuration out. Anything else is an error at startup, not a surprise later. */
export function parseRuntimeConfig(payload: unknown): RuntimeConfig {
  if (typeof payload !== 'object' || payload === null || !('apiBaseUrl' in payload)) {
    throw new ConfigError('config.json: expected an object with apiBaseUrl');
  }
  if (typeof payload.apiBaseUrl !== 'string')
    throw new ConfigError('config.json: apiBaseUrl must be a string');
  return { apiBaseUrl: payload.apiBaseUrl.replace(/\/+$/, '') };
}

type Fetch = (input: string, init: RequestInit) => Promise<Response>;

export async function loadRuntimeConfig(
  send: Fetch = (input, init) => fetch(input, init),
): Promise<RuntimeConfig> {
  const response = await send('/config.json', { cache: 'no-store', signal: AbortSignal.timeout(5_000) });
  if (!response.ok) throw new ConfigError(`config.json: HTTP ${String(response.status)}`);
  return parseRuntimeConfig(await response.json());
}
