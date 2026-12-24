/**
 * The one HTTP client. Every call has a timeout, carries a request ID the backend logs (X-Request-ID), and
 * fails with a typed error. A module's infrastructure adapters use it; nothing else calls fetch (lint rule).
 */
export type HttpFailure = 'network' | 'timeout' | 'status' | 'payload';

export class HttpError extends Error {
  override readonly name = 'HttpError';
  readonly kind: HttpFailure;
  readonly status: number | undefined;

  constructor(kind: HttpFailure, message: string, detail: { status?: number; cause?: unknown } = {}) {
    super(message, { cause: detail.cause });
    this.kind = kind;
    this.status = detail.status;
  }
}

/** Turns a response body into a typed value, and throws when it has the wrong shape. */
type Parse<T> = (payload: unknown) => T;

export interface HttpClient {
  get<T>(path: string, parse: Parse<T>): Promise<T>;
  post<T>(path: string, body: unknown, parse: Parse<T>): Promise<T>;
}

export interface HttpClientOptions {
  /** Prefix of every path: "/api" or "https://api.example.com". */
  readonly baseUrl: string;
  readonly timeoutMs?: number;
  /** Tests pass a fake. The default is the browser's fetch. */
  readonly send?: (input: string, init: RequestInit) => Promise<Response>;
}

/** 32 hex characters, like the IDs the backend makes. Works on plain HTTP too, where randomUUID doesn't exist. */
function requestId(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), (byte) =>
    byte.toString(16).padStart(2, '0'),
  ).join('');
}

export function createHttpClient(options: HttpClientOptions): HttpClient {
  const send = options.send ?? ((input: string, init: RequestInit) => fetch(input, init));
  const timeoutMs = options.timeoutMs ?? 10_000;

  async function request<T>(
    method: 'GET' | 'POST',
    path: string,
    body: unknown,
    parse: Parse<T>,
  ): Promise<T> {
    const sending = body !== undefined;
    let response: Response;
    try {
      response = await send(`${options.baseUrl}${path}`, {
        method,
        headers: {
          Accept: 'application/json',
          'X-Request-ID': requestId(),
          ...(sending ? { 'Content-Type': 'application/json' } : {}),
        },
        ...(sending ? { body: JSON.stringify(body) } : {}),
        signal: AbortSignal.timeout(timeoutMs),
      });
    } catch (cause) {
      const timedOut = cause instanceof DOMException && cause.name === 'TimeoutError';
      throw new HttpError(timedOut ? 'timeout' : 'network', `${method} ${path} failed`, { cause });
    }
    if (!response.ok) {
      throw new HttpError('status', `${method} ${path}: HTTP ${String(response.status)}`, {
        status: response.status,
      });
    }
    try {
      return parse(await response.json());
    } catch (cause) {
      throw new HttpError('payload', `${method} ${path}: the response was not what was expected`, { cause });
    }
  }

  return {
    get: (path, parse) => request('GET', path, undefined, parse),
    post: (path, body, parse) => request('POST', path, body, parse),
  };
}
