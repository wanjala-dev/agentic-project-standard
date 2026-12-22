# syntax=docker/dockerfile:1
# Multi-stage build: compile in the Rust image, run on distroless (glibc, no shell, no package
# manager) as non-root. Base images are pinned by tag AND digest; the update bot bumps both.
# Build: scripts/container.sh build
FROM rust:1.100.1-bookworm@sha256:ee8a3230f0354f37138a93947f3e75893448215e160623e125340aa2da114b1d AS build
WORKDIR /src
COPY . .
RUN cargo build --release --locked -p app && cp target/release/app /out-app

FROM gcr.io/distroless/cc-debian12:nonroot@sha256:9dac0a79194e45a7da0158a9c6da57b217585af0786db3845d1f0ec1a0dd182f
COPY --from=build /out-app /app
ENV HOST=0.0.0.0 PORT=8080
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/app"]
