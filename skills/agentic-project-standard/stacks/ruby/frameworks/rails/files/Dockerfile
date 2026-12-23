# syntax=docker/dockerfile:1
# Multi-stage build: install gems with build tools, run on the slim image without them, as a non-root user.
# Base images are pinned by tag AND digest; the update bot bumps both. Build: scripts/container.sh build
FROM ruby:4.0.10-slim-trixie@sha256:eaecebca63205af55a09292294e4d2421c20b07ae5ee7192ae6a9c3f7aff07f5 AS base
WORKDIR /app
ENV RAILS_ENV=production BUNDLE_DEPLOYMENT=1 BUNDLE_WITHOUT="development:test" BUNDLE_PATH=/usr/local/bundle

# Swagger UI's files (swagger-ui-dist), fetched and verified against the pin in scripts/swagger_ui.rb.
# Fetched here so the runtime image carries the files and nothing that fetched them.
FROM base AS swagger-ui
COPY scripts/swagger_ui.rb /tmp/swagger_ui.rb
RUN ruby /tmp/swagger_ui.rb /out/swagger-ui

FROM base AS build
RUN apt-get update && apt-get install -y --no-install-recommends build-essential libpq-dev libyaml-dev \
    && rm -rf /var/lib/apt/lists/*
COPY Gemfile Gemfile.lock ./
RUN bundle install && rm -rf "$BUNDLE_PATH"/ruby/*/cache "$BUNDLE_PATH"/ruby/*/bundler/gems/*/.git
COPY . .
RUN bundle exec bootsnap precompile --gemfile app/ lib/ config/

FROM base
RUN apt-get update && apt-get install -y --no-install-recommends libpq5 libyaml-0-2 \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 app && useradd --system --uid 10001 --gid app --no-create-home app
COPY --from=build "$BUNDLE_PATH" "$BUNDLE_PATH"
COPY --from=build --chown=root:root /app /app
COPY --from=swagger-ui --chown=root:root /out/swagger-ui /app/vendor/swagger-ui
# Read-only at runtime: bootsnap reads its precompiled cache and writes nothing.
ENV HOST=0.0.0.0 PORT=8080 BOOTSNAP_READONLY=1 BUNDLE_USER_HOME=/tmp/bundler
EXPOSE 8080
USER 10001:10001
ENTRYPOINT ["bin/docker-entrypoint"]
CMD ["web"]
