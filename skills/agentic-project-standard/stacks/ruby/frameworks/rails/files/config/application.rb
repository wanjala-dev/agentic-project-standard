# frozen_string_literal: true

require_relative "boot"

require "rails"
# Only the frameworks this API uses; add one when a feature needs it, not before.
require "active_model/railtie"
require "active_job/railtie"
require "active_record/railtie"
require "action_controller/railtie"
require "rails/test_unit/railtie"

Bundler.require(*Rails.groups)

module __RUBY_APP__
  class Application < Rails::Application
    config.load_defaults 8.1
    config.api_only = true
    # lib/json_log_formatter.rb is required by config/environments/production.rb before autoloading starts.
    config.autoload_lib(ignore: %w[tasks json_log_formatter.rb])
    # Bounded contexts live in app/modules/<module>/ (architecture.md §3); Zeitwerk autoloads app/* as roots,
    # so app/modules/notes/domain/model/note.rb is Notes::Domain::Model::Note.
    config.time_zone = "UTC"
    config.active_record.default_timezone = :utc
    config.log_tags = [:request_id]
  end
end
