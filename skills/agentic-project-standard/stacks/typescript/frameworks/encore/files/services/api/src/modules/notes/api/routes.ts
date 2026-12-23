/** HTTP adapter: parse the request, call the use case, map the result. No storage or business rules. */
import type { DatabaseRef } from '@encore.dev/sdk/storage/postgres';
import { Router } from 'express';

import { notes } from '../application/providers/index.ts';
import { notesService } from '../application/service.ts';

export function notesRouter(db: DatabaseRef): Router {
  const service = notesService(notes(db));
  const router = Router();

  router.get('/', async (_req, res) => {
    res.json(await service.latest());
  });

  router.post('/', async (req, res) => {
    const result = await service.add((req.body as { body?: unknown } | undefined)?.body);
    if (!result.ok) {
      res.status(400).json({ error: result.error });
      return;
    }
    res.status(201).json(result.note);
  });

  return router;
}
