/**
 * The API contract, served: the OpenAPI document at /api/schema and Swagger UI at /api/docs/. Swagger UI's
 * files come from the swagger-ui-dist package (kept out of the bundle, see encore.service.json), so the
 * page loads nothing from a CDN and works under helmet's Content-Security-Policy (no inline script).
 */
import { createRequire } from 'node:module';
import { dirname } from 'node:path';

import { Router } from 'express';

const ASSETS = new Set(['swagger-ui.css', 'swagger-ui-bundle.js', 'favicon-32x32.png']);
const DIST = dirname(createRequire(import.meta.url).resolve('swagger-ui-dist/package.json'));

const INITIALIZER = `window.addEventListener('load', function () {
  window.ui = SwaggerUIBundle({ url: '/api/schema', dom_id: '#swagger-ui', deepLinking: true, validatorUrl: null });
});
`;

const escapeHtml = (s: string): string => s.replace(/[&<>"']/g, (c) => `&#${String(c.charCodeAt(0))};`);

function page(title: string): string {
  return `<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>${escapeHtml(title)}</title>
    <link rel="stylesheet" href="/api/docs/swagger-ui.css">
    <link rel="icon" type="image/png" href="/api/docs/favicon-32x32.png">
  </head>
  <body>
    <div id="swagger-ui"></div>
    <script src="/api/docs/swagger-ui-bundle.js"></script>
    <script src="/api/docs/swagger-initializer.js"></script>
  </body>
</html>
`;
}

export function apiDocsRouter(contract: { readonly info: { readonly title: string } }): Router {
  const router = Router();
  const html = page(contract.info.title);

  router.get('/schema', (_req, res) => {
    res.json(contract);
  });
  // Express matches '/docs' with or without the trailing slash; the page wants it.
  router.get('/docs', (req, res) => {
    if (!req.path.endsWith('/')) {
      res.redirect(301, '/api/docs/');
      return;
    }
    res.type('html').send(html);
  });
  router.get('/docs/swagger-initializer.js', (_req, res) => {
    res.type('js').send(INITIALIZER);
  });
  router.get('/docs/:file', (req, res, next) => {
    if (!ASSETS.has(req.params.file)) {
      next();
      return;
    }
    res.sendFile(req.params.file, { root: DIST, maxAge: '1h' });
  });
  return router;
}
