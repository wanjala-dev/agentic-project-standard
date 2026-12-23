# frozen_string_literal: true

Rails.application.configure do
  # Fail at boot, not on the first request, when the environment lacks what production needs.
  %w[DATABASE_URL SECRET_KEY_BASE ALLOWED_HOSTS].each { |key| ENV.fetch(key) }
  health_check = ->(request) { %w[/healthz /readyz].include?(request.path) }

  config.enable_reloading = false
  config.eager_load = true
  config.consider_all_requests_local = false

  # TLS ends at the load balancer or ingress; trust it, redirect plain HTTP, send HSTS.
  config.assume_ssl = true
  config.force_ssl = true
  # Probes call the pod over plain HTTP by IP: no HTTPS redirect and no host check for health checks.
  config.ssl_options = { redirect: { exclude: health_check } }
  config.hosts = ENV.fetch("ALLOWED_HOSTS").split(",").map(&:strip)
  config.host_authorization = { exclude: health_check }

  require_relative "../../lib/json_log_formatter"
  config.logger = ActiveSupport::TaggedLogging.new(ActiveSupport::Logger.new($stdout, formatter: JsonLogFormatter.new))
  config.log_level = ENV.fetch("RAILS_LOG_LEVEL", "info")
  config.silence_healthcheck_path = "/healthz"
  config.active_support.report_deprecations = false
  config.i18n.fallbacks = true
  config.active_record.dump_schema_after_migration = false
  config.active_record.attributes_for_inspect = [:id]
end
