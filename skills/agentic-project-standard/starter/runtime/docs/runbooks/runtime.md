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
| Shutdown | On SIGTERM: stop accepting, finish in-flight work, exit 0 within 20 s. | Rolling deploys and node drains don't drop requests. |
| Migrations | `<entrypoint> migrate`, run as its own step (a Kubernetes Job), never at web startup. | Several replicas starting at once would race to migrate. |
| User | Non-root, numeric UID in the image (`USER 65532:65532`, or `1000:1000` for Node). | Kubernetes can only verify `runAsNonRoot` against a numeric user. |
| Filesystem | Read-only root filesystem; write only to `/tmp`. | A compromised process can't modify the app. |
| Images | Multi-stage, base images pinned by tag and digest, no build tools in the runtime image. | Reproducible builds and a small attack surface; the update bot proposes bumps. |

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
