/**
 * Composition root: the one place that decides which adapter implements which port, from the runtime
 * configuration. It reaches a module only through its index.ts.
 */
import { provideNotes, type NotesService } from '../modules/notes';
import type { RuntimeConfig } from '../modules/shared_platform/config/runtimeConfig';
import { createHttpClient } from '../modules/shared_platform/http/httpClient';
import { reportError } from '../modules/shared_platform/telemetry/reportError';

export interface Services {
  readonly notes: NotesService;
}

export function compose(config: RuntimeConfig): Services {
  const http = createHttpClient({ baseUrl: config.apiBaseUrl });
  // No API configured: modules run on their in-memory adapters, and the app says so (App's demo banner).
  return { notes: provideNotes({ http, inMemory: config.apiBaseUrl === '', report: reportError }) };
}
