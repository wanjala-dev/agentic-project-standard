# syntax=docker/dockerfile:1
# Multi-stage build: compile TypeScript with the full dev toolchain, install production dependencies
# in a separate stage, and ship a runtime with neither the toolchain nor npm (npm's own bundled
# dependencies are the usual source of image-scan findings). Runs as the image's non-root `node` user
# (uid 1000; numeric so Kubernetes can verify runAsNonRoot).
# Base images are pinned by tag AND digest; the update bot bumps both. Build: scripts/container.sh build
FROM node:26.15.1-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214 AS build
WORKDIR /app
COPY package.json package-lock.json .npmrc ./
RUN npm ci --ignore-scripts --no-audit --no-fund
COPY tsconfig.json tsconfig.build.json ./
COPY src ./src
RUN npm run -s build

FROM node:26.15.1-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214 AS deps
WORKDIR /app
COPY package.json package-lock.json .npmrc ./
# mkdir first: with no runtime dependencies yet, npm creates no node_modules for the COPY below.
RUN mkdir node_modules && npm ci --omit=dev --ignore-scripts --no-audit --no-fund

FROM node:26.15.1-bookworm-slim@sha256:91800df00693b328158b9ed5ed77eb28d63afdba500fed37789eed57dc17e214
RUN rm -rf /usr/local/lib/node_modules /usr/local/bin/npm /usr/local/bin/npx /usr/local/bin/corepack
ENV NODE_ENV=production HOST=0.0.0.0 PORT=8080
WORKDIR /app
COPY package.json ./
COPY --from=deps /app/node_modules ./node_modules
COPY --from=build /app/dist ./dist
EXPOSE 8080
USER 1000:1000
ENTRYPOINT ["node", "dist/main.js"]
