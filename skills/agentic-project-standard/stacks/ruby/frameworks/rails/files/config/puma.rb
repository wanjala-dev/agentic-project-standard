# frozen_string_literal: true

require "json"
require "time"

# Puma: the runtime contract (docs/runbooks/runtime.md). Port 8080 on all interfaces in a container;
# SIGTERM stops accepting connections and finishes in-flight requests before exiting.
threads_count = Integer(ENV.fetch("RAILS_MAX_THREADS", 3))
threads threads_count, threads_count
bind "tcp://#{ENV.fetch('HOST', '127.0.0.1')}:#{ENV.fetch('PORT', 8080)}"
workers Integer(ENV.fetch("WEB_CONCURRENCY", 0))
worker_shutdown_timeout Integer(ENV.fetch("SHUTDOWN_TIMEOUT", 25))
persistent_timeout 75 # longer than typical load-balancer idle timeouts, so they close first
pidfile ENV["PIDFILE"] if ENV["PIDFILE"]
raise_exception_on_sigterm false # a drained shutdown exits 0, not 143

# Puma's own lines (boot, shutdown) as JSON too, like the app's (docs/runbooks/runtime.md).
log_formatter do |message|
  JSON.generate(time: Time.now.utc.iso8601(3), level: "info", logger: "puma", message: message.to_s.strip)
end
