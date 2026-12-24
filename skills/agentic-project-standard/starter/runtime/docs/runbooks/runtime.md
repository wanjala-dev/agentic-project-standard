# Runtime contract

Every process this repo ships follows the same contract, so it runs the same way on a laptop, in
`docker run`, and on Kubernetes. The starter's composition root already does all of this; keep it true
when you add a framework.

| | The rule | Why |
|---|---|---|
| Config | Read from environment variables once at startup. `.env.example` lists every key. | One image runs in every environment; secrets never enter the image. |
| Listen | `HOST` and `PORT` (defaults `127.0.0.1:8080`; the image sets `HOST=0.0.0.0`). | Safe default on a laptop; reachable inside a container. |
| Health | `GET /healthz`: the process is alive. `GET /readyz`: it can take traffic now (check the database, queue, etc. here). | Liveness restarts a stuck process; readiness keeps traffic away until it can be served. Don't put dependency checks in liveness: a database blip would restart every pod. |
| Logs | JSON lines on stdout. No files, no PII, no secrets. | The platform collects stdout; files in a container are lost. |
| Requests | Each request has an ID: a valid incoming `X-Request-ID` (1 to 128 of `A-Za-z0-9._:-`) is kept, anything else is replaced by a new one, and the response returns it. Every line logged while serving the request carries `request_id`. When it ends, one `request` line gives `method`, `route`, `status` and `duration_ms`; health probes log at debug. | Any line traces back to its request, and every request is named and costed. `route` is the matched pattern (`/api/notes/<int:id>`), never the raw path, which can carry IDs or personal data. |
| Shutdown | On SIGTERM: stop accepting, finish in-flight work, exit 0 within 20 s. | Rolling deploys and node drains don't drop requests. |
| Migrations | `<entrypoint> migrate`, run as its own step (a Kubernetes Job), never at web startup. | Several replicas starting at once would race to migrate. |
| User | Non-root, numeric UID in the image (`USER 65532:65532`, or `1000:1000` for Node). | Kubernetes can only verify `runAsNonRoot` against a numeric user. |
| Filesystem | Read-only root filesystem; write only to `/tmp`. | A compromised process can't modify the app. |
| Images | Multi-stage, base images pinned by tag and digest, no build tools in the runtime image. | Reproducible builds and a small attack surface; the update bot proposes bumps. |

Where a stack differs: **Encore**'s runtime wraps each request in a trace span and propagates W3C
`traceparent`, and its logger (`@encore.dev/sdk/log`) stamps each line with the trace ID, which serves as
the request ID. **Rails** keeps and returns `X-Request-ID` (`ActionDispatch::RequestId`) and tags every
line with it, and logs each request as Rails' own Started/Completed lines. **Django**: a Celery task queued
while serving a request runs under that request's ID (`config/celery.py`); other tasks get their own.
**React**: the process is nginx serving built files (`docker/nginx.conf`). It listens on `PORT` on every
interface, `/readyz` answers as soon as nginx does (there is no dependency to wait for), and `migrate`
does nothing and exits 0. Configuration reaches the app as `/config.json`, which the entrypoint writes
from the environment at startup. The stop signal is SIGQUIT (set in the image), on which nginx finishes
in-flight requests. Its own warnings and errors, if any, are nginx's plain-text lines.

## Commands

```bash
scripts/container.sh build          # build the image (tag: <name>:dev)
docker run --rm -p 8080:8080 <name>:dev
curl localhost:8080/healthz
scripts/container.sh scan           # build + trivy image scan (also a gate step: scripts/check.sh image)
scripts/container.sh lint           # trivy config scan of Dockerfile, compose and Kubernetes manifests
```

Exceptions to a scan finding go in `.trivyignore`, one ID per line with a comment giving the reason and
an expiry date. Rebuilding on a newer base digest fixes most findings: let the update bot do it.
