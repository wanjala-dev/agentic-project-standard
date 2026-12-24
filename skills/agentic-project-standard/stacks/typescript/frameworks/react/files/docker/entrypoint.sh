#!/bin/sh
# Process entry point (docs/runbooks/runtime.md):
#   /entrypoint.sh            serve the app on PORT (default 8080)
#   /entrypoint.sh migrate    a frontend has no schema: says so and exits 0, so one deploy pipeline fits
#                             every service
#
# Before serving it writes the app's runtime configuration from the environment to /tmp/runtime/config.json,
# which nginx serves at /config.json. One image runs in every environment.
#   API_BASE_URL   where the API is: a path on this origin (/api) or a full URL. Empty or unset: the app
#                  runs without an API, on its in-memory adapters, and says so on screen.
set -eu

log() { printf '{"time":"%s","level":"%s","msg":"%s"}\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1" "$2"; }

case "${1:-serve}" in
  serve) ;;
  migrate) log info "migrate: a frontend has nothing to migrate"; exit 0 ;;
  *) log error "unknown command (use: serve, migrate)"; exit 2 ;;
esac

port="${PORT:-8080}"
case "$port" in
  '' | *[!0-9]*) log error "PORT must be a number"; exit 2 ;;
esac

# The value goes into a JSON file as is, so it may only hold characters a URL can: no quote or backslash.
api="${API_BASE_URL:-}"
case "$api" in
  *[!A-Za-z0-9:/._~%@-]*) log error "API_BASE_URL may only contain URL characters (letters, digits and :/._~%@-)"; exit 2 ;;
esac

mkdir -p /tmp/runtime
printf '{"apiBaseUrl":"%s"}\n' "$api" > /tmp/runtime/config.json
printf 'listen %s;\n' "$port" > /tmp/runtime/listen.conf

log info "listening on 0.0.0.0:$port"
exec nginx -c /etc/nginx/nginx.conf -g 'daemon off;'
