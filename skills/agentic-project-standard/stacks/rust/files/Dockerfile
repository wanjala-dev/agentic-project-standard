# syntax=docker/dockerfile:1
# Multi-stage build: compile in the Rust image, run on distroless (glibc, no shell, no package
# manager) as non-root. Build and runtime share a Debian release (13), so glibc matches. Base images are pinned by tag AND digest; the update bot bumps both.
# Build: scripts/container.sh build
FROM rust:1.100.1-trixie@sha256:d8efef4176c256ac3b3a94cb964ce570e37906df5a818b4e8a0993a886b5932f AS build
WORKDIR /src
COPY . .
RUN cargo build --release --locked -p app && cp target/release/app /out-app

FROM gcr.io/distroless/cc-debian13:nonroot@sha256:147226966a55b5d45e282d5c504872f2b0abcc2ef2a3a7eba44f8e175f872bdd
COPY --from=build /out-app /app
ENV HOST=0.0.0.0 PORT=8080
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/app"]
