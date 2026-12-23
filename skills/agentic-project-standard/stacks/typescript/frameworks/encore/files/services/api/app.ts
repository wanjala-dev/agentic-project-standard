/**
 * Composition root for the api service: the Express app, its health checks, the API contract and each
 * module's routes. Runtime contract (docs/runbooks/runtime.md): /healthz answers while the process is
 * alive; /readyz once it can serve (the database answers). The public gateway exposes both, plus /api/*.
 *
 * openapi.json is the API contract. Every request is checked against it before a route sees it (a path
 * it doesn't list is a 404, a body it doesn't allow a 400), and the tests check every response against it
 * (createApp({ validateResponses: true })), so the contract and the code can't drift apart.
 */
import { Database } from '@encore.dev/sdk/storage/postgres';
import express, { type ErrorRequestHandler, type Express } from 'express';
import * as OpenApiValidator from 'express-openapi-validator';
import helmet from 'helmet';

import { apiDocsRouter } from './api-docs.ts';
import contract from './openapi.json' with { type: 'json' };
import { notesRouter } from './src/modules/notes/index.ts';

const db = new Database('api', { migrations: './migrations' });

export interface AppOptions {
  /** Check every response against the contract (tests). A mismatch becomes a 500 and is logged. */
  readonly validateResponses?: boolean;
}

const statusOf = (err: unknown): number =>
  typeof err === 'object' && err !== null && 'status' in err && typeof err.status === 'number'
    ? err.status
    : 500;

const CODES: Record<number, string> = {
  404: 'not_found',
  405: 'method_not_allowed',
  415: 'unsupported_media_type',
};

// Errors as JSON, in the contract's Error shape; details only for the caller's own mistakes (4xx).
const errors: ErrorRequestHandler = (err: unknown, _req, res, next) => {
  if (res.headersSent) {
    next(err); // too late to answer with JSON: Express closes the connection
    return;
  }
  const status = statusOf(err);
  if (status >= 500) {
    console.error(err);
    res.status(status).json({ error: 'internal_error' });
    return;
  }
  const message = err instanceof Error ? err.message : undefined;
  res.status(status).json({ error: CODES[status] ?? 'invalid_request', message });
};

export function createApp(options: AppOptions = {}): Express {
  const app = express();
  app.disable('x-powered-by');
  app.use(helmet());
  app.use(express.json({ limit: '100kb' }));
  app.use('/api', apiDocsRouter(contract));
  app.use(
    OpenApiValidator.middleware({
      apiSpec: structuredClone(contract) as unknown as Parameters<
        typeof OpenApiValidator.middleware
      >[0]['apiSpec'],
      validateRequests: true,
      validateResponses: options.validateResponses ?? false,
    }),
  );

  app.get('/healthz', (_req, res) => {
    res.type('text/plain').send('ok\n');
  });

  app.get('/readyz', async (_req, res) => {
    try {
      await db.queryRow`SELECT 1 AS ok`;
      res.type('text/plain').send('ok\n');
    } catch {
      res.status(503).type('text/plain').send('database unavailable\n');
    }
  });

  // Encore derives each service's database permissions from how resources are used, so pass a permissioned
  // handle (db.write(), db.read()) rather than the database itself.
  app.use('/api/notes', notesRouter(db.write()));
  app.use(errors);
  return app;
}

export const app: Express = createApp();
