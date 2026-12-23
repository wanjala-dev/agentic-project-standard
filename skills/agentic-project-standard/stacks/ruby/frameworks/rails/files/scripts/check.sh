#!/usr/bin/env bash
# The single quality gate: git hooks, agents and CI all run this. See scripts/_check_lib.sh for usage.
# The test and schema steps need Postgres: `docker compose up -d --wait` (TEST_DATABASE_URL, .env.example).
. "$(dirname "$0")/_check_lib.sh"
export BUNDLE_FROZEN=true   # install exactly Gemfile.lock; fail if the Gemfile changed without it

step_install()  { bundle install --quiet && ruby scripts/swagger_ui.rb; }   # + Swagger UI's files, verified
step_format()   { bundle exec rubocop --format quiet --only Layout; }
step_lint()     { bundle exec rubocop --format quiet; }   # includes RuboCop's Security cops
# Every file defines the constant its path names: production eager-loads, and a misnamed file fails there.
step_autoload() { bin/rails zeitwerk:check >/dev/null; }
step_arch() {
  [ -d test/architecture ] || return 0
  bundle exec ruby -Itest -e 'Dir.glob("test/architecture/*_test.rb").each { require File.expand_path(it) }'
}
step_test() {   # floor: minimum_coverage in test/test_helper.rb
  RAILS_ENV=test bin/rails db:create >/dev/null 2>&1 || true   # idempotent; the next line reports real errors
  COVERAGE=1 bin/rails test
}
# db/schema.rb must be what the migrations produce: rebuild a scratch database from them and compare.
step_schema() {
  RAILS_ENV=test bin/rails db:drop db:create db:migrate >/dev/null || return 1
  git diff --quiet -- db/schema.rb || { echo "    db/schema.rb doesn't match the migrations:"; git --no-pager diff --stat -- db/schema.rb; return 1; }
}
step_security() { scripts/security.sh; }
step_iac()      { scripts/container.sh lint; }   # Dockerfile, compose and Kubernetes misconfigurations (trivy)
step_image()    { scripts/container.sh scan; }   # build the image; fail on fixable HIGH/CRITICAL CVEs (trivy)

run_steps install format lint autoload arch test schema security iac image -- "$@"
