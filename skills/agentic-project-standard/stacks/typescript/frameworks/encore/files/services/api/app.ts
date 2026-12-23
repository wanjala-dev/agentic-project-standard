/**
 * Composition root for the api service: the Express app, its health checks and each module's routes.
 * Runtime contract (docs/runbooks/runtime.md): /healthz answers while the process is alive; /readyz
 * once it can serve (the database answers). The public gateway exposes both, plus /api/*.
 */
import { Database } from '@encore.dev/sdk/storage/postgres';
import express, { type Express } from 'express';
import helmet from 'helmet';

import { notesRouter } from './src/modules/notes/index.ts';

const db = new Database('api', { migrations: './migrations' });

export const app: Express = express();
app.disable('x-powered-by');
app.use(helmet());
app.use(express.json({ limit: '100kb' }));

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
