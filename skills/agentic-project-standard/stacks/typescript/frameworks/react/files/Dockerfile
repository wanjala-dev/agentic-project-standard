# syntax=docker/dockerfile:1
# Multi-stage build: build the app with the full toolchain, then ship only the built files in an nginx image
# that runs as a non-root, numeric user (101) on a read-only root filesystem. There is no Node, no npm and no
# source in the runtime image. Base images are pinned by tag AND digest; the update bot bumps both.
# Build: scripts/container.sh build
FROM node:26.15.1-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214 AS build
WORKDIR /app
COPY package.json package-lock.json .npmrc ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY index.html tsconfig.json vite.config.ts ./
COPY public ./public
COPY src ./src
RUN npm run -s build

# The official image, on nginx's stable branch. It starts as root by default; this one never does: it runs
# as the image's nginx user with docker/nginx.conf, which writes only to /tmp and listens on a high port.
FROM nginx:1.30.9-alpine-slim@sha256:2192246648c6f5e77d39051cc572201eca0eb006a4bad0347eeab4768415b682
# The digest fixes nginx; Alpine publishes security fixes for the packages under it between nginx releases.
# Apply the ones published since this digest was built (the gate's image scan fails on a fixable HIGH or
# CRITICAL finding), then remove what the base image serves and runs by default.
RUN apk upgrade --no-cache \
    && rm -rf /usr/share/nginx/html/* /etc/nginx/conf.d /docker-entrypoint.d /docker-entrypoint.sh
COPY docker/nginx.conf /etc/nginx/nginx.conf
COPY docker/headers.conf /etc/nginx/headers.conf
COPY --chmod=0555 docker/entrypoint.sh /entrypoint.sh
COPY --from=build /app/dist /usr/share/nginx/html
ENV PORT=8080
EXPOSE 8080
# nginx finishes in-flight requests on SIGQUIT. Docker and Kubernetes send the image's stop signal.
STOPSIGNAL SIGQUIT
USER 101:101
ENTRYPOINT ["/entrypoint.sh"]
