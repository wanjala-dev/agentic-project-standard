---
paths:
  - "src/**"
  - "index.html"
  - "vite.config.ts"
  - "docker/**"
---

# React Rules (framework)

A single-page app: React, built with Vite, tested with Vitest and Testing Library, served by nginx.
It follows the same architecture as a backend built from this standard (architecture.md), with one
substitution: **the components are the driving adapter.** The map is in `docs/architecture/frontend.md`.

## Shape
1. **A module is a bounded context,** what frontend code often calls a feature:
   `src/modules/<module>/{domain, application, infrastructure, presentation}` with a public `index.ts`.
   `scripts/new-module.sh <name>` creates one that passes the architecture tests.
   - `domain/`: types and rules. Plain TypeScript: no React, no HTTP, no browser API.
   - `application/`: use cases (`service.ts`) and the ports they need (`ports/`). No React either: a use
     case runs in a unit test without a browser. `providers/` is the only place that may import
     `infrastructure/`.
   - `infrastructure/`: driven adapters that implement the ports: the HTTP client for this module's
     endpoints, browser storage, an in-memory version.
   - `presentation/`: components and hooks. They render state and pass what the person did to the
     application service. They import `../application` and nothing deeper.
2. **Presentation is thin.** No rule, no HTTP call and no storage access in a component or a hook: if a
   component needs to decide something about the business, that decision is a function in `domain/`
   called from a use case. The architecture tests check what presentation imports; a lint rule refuses
   `fetch`, `XMLHttpRequest`, `WebSocket`, `localStorage`, `sessionStorage`, `indexedDB` and
   `document.cookie` everywhere except `infrastructure/` and `shared_platform/`.
3. **What presentation needs from the domain, the application re-exports** (`export type { Note }` in
   `service.ts`). Presentation never imports `domain/` directly, so the domain can change shape behind
   the application's API.
4. **The shell composes.** `src/main.tsx` loads the configuration and renders; `src/app/composition.ts`
   decides which adapter implements which port; `src/app/App.tsx` lays out the screens. The shell
   imports a module only through its `index.ts`, and no module imports the shell.
5. **Modules talk through `index.ts`,** never each other's files, and there are no cycles (same tests
   as every TypeScript project here). Shared value types go in `src/modules/shared_kernel`; the HTTP
   client, configuration, error reporting and shared UI primitives go in `src/modules/shared_platform`.

## State and data
6. **Use cases return results, not exceptions.** Every outcome a screen has to show is a value in a
   result type (`{ ok: true, note } | { ok: false, problem }`). The cause of an unexpected failure goes
   to `reportError`; the screen gets `'unavailable'` and says so.
7. **State lives as low as it can.** Screen state in a hook beside the component (`useNotes`); state
   several screens share in a React context provided by the shell. Don't add a global store until two
   modules need the same state and a context has become awkward, and write the ADR when you do.
8. **Parse at the edge.** A response body is `unknown` until an infrastructure adapter has checked its
   shape and turned it into a domain value (`parseNote`). Nothing inside the module sees raw JSON.
   The same goes for `/config.json`, URL parameters and anything read from storage.
9. **One HTTP client** (`shared_platform/http/httpClient.ts`): every call has a timeout and an
   `X-Request-ID`, which the backend logs, so a failed call in the browser can be found in its logs.

## Configuration and secrets
10. **Runtime configuration, not build-time.** The app reads `/config.json` once at startup. The
    container writes it from its environment (`docker/entrypoint.sh`); in development Vite serves
    `public/config.json`. Don't read `import.meta.env.VITE_*` for anything that differs between
    environments: that bakes it into the build, and then one image no longer runs everywhere.
11. **A browser app has no secrets.** Anything shipped to it, its users can read. API keys stay on a
    server the app calls.

## Tests
12. **Unit tests enter through the use cases** with a fake for the port (the in-memory adapter is one).
    They run in Node, with no browser.
13. **Component tests drive the screen the way a person does:** find things by role and label, type and
    click with `userEvent`, assert on what is shown. A test file that renders starts with
    `// @vitest-environment jsdom` and imports `render`, `screen` and `userEvent` from `tests/dom`.
14. **No network in tests:** the setup file refuses `fetch`. An adapter test passes a fake `send`.

## Accessibility
15. Every input has a label, every control is a real `<button>` or `<a>`, errors are announced
    (`role="alert"`), and the page works with a keyboard alone. If a test can't find an element by its
    role or label, neither can a screen reader.

## Runtime
- The image is nginx (unprivileged, read-only root, user 101) serving the built files. It keeps the
  runtime contract (`docs/runbooks/runtime.md`): `/healthz` and `/readyz`, JSON request logs with a
  request ID and the route, a clean stop, and a `migrate` command that does nothing and exits 0, so the
  same deploy pipeline fits a frontend.
- The container reads `API_BASE_URL` (a path on this origin such as `/api`, or a full URL) and `PORT`.
  With `--deploy k8s`, set `API_BASE_URL` in the overlay's ConfigMap (`<name>-config`). Unset, the app
  runs without an API and says so on screen.
- A browser asking for a page gets `index.html` (client-side routes work on reload); any other request
  for something that isn't a file gets a 404.
- Files under `/assets/` carry a content hash and are cached for a year; `index.html` and
  `/config.json` are never cached, so a deploy takes effect on the next page load.
- The response headers (`docker/headers.conf`) include a Content-Security-Policy that allows scripts and
  styles from this origin only. Keep it that way: no inline scripts, no inline `style=` attributes.
