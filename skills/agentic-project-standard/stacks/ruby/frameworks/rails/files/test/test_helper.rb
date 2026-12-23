# frozen_string_literal: true

ENV["RAILS_ENV"] ||= "test"
if ENV["COVERAGE"]
  require "simplecov"
  SimpleCov.start "rails" do
    enable_coverage :branch
    skip %w[/test/ /config/ /db/]
    # The floor. Raise it as the codebase grows; never lower it to get a change through.
    minimum_coverage line: 80
  end
end
require_relative "../config/environment"
require "rails/test_help"

module ActiveSupport
  class TestCase
    parallelize(workers: :number_of_processors)
  end
end
