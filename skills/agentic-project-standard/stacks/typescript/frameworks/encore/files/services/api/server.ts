// Process entry point: Encore serves the app, drains it on SIGTERM and closes its resources.
import { run } from '@encore.dev/sdk';

import { app } from './app.ts';

await run(app);
