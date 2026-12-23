# syntax=docker/dockerfile:1
# The migrations image: golang-migrate (MIT) with only the Postgres driver and file source, plus every
# database's migrations. Encore's self-hosted image doesn't run migrations; a Kubernetes Job runs this
# image before each rollout. The migrations come from `encore build docker --metadata-out`
# (.encore/build/meta/migrations/<database>/), so the build context needs that build first:
# scripts/container.sh build does both. Base images are pinned by tag and digest.
FROM golang:1.27.5-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50 AS build
RUN CGO_ENABLED=0 go install -trimpath -ldflags="-s -w" -tags 'postgres file' \
    github.com/golang-migrate/migrate/v4/cmd/migrate@v4.20.1
COPY tools/migrate-wait /src/migrate-wait
# One standard-library file, deliberately not a Go module: Encore would treat a go.mod as part of the app.
RUN cd /src/migrate-wait && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /go/bin/migrate-wait main.go

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5
COPY --from=build /go/bin/migrate /go/bin/migrate-wait /
COPY .encore/build/meta/migrations /migrations
USER 65532:65532
# Waits for the database (tools/migrate-wait), then runs golang-migrate with the same arguments.
ENTRYPOINT ["/migrate-wait"]
