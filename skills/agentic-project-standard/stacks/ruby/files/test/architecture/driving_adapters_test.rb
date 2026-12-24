# frozen_string_literal: true

# Driving adapters stay thin (docs/architecture/architecture.md §2): parse the input, call the module's
# application layer, map the result. A driving adapter is what calls INTO a module: api/ (controllers),
# workers/ (jobs and consumers), cli/ (tasks) and mappers/ (wire formats). "Thin" is checked by what such a
# file can name: from its own module only Application (and other driving-adapter code), and no storage or
# network client. A controller that can reach the record ends up holding the rule that belongs in the use
# case, where every other caller would have got it too.
require "minitest/autorun"
require_relative "scan"

class DrivingAdaptersTest < Minitest::Test
  include ArchitectureScan

  DRIVING_LAYERS = %w[api workers cli mappers].freeze
  # The web framework and the job framework are the adapter's own tools. Reading rows and calling other
  # systems is a driven adapter's job, behind a port, in infrastructure/.
  STORAGE_AND_CLIENT_ROOTS = %w[ActiveRecord ApplicationRecord ActiveStorage PG Net Faraday Redis Aws Stripe].freeze
  Ref = Struct.new(:name, :resolved)

  def refs_in(mod, layer) = ruby_files(File.join(MODULES_DIR, mod, layer)).flat_map { references(it) }

  def storage_or_client?(name) = STORAGE_AND_CLIENT_ROOTS.include?(name.delete_prefix("::").split("::").first)

  # The layer of module `own` ("Billing") that a resolved constant is in, when a driving adapter may not name it.
  def inner_layer(resolved, own)
    scope, layer = resolved.split("::")
    layer if scope == own && layer && layer != "Application" && !DRIVING_LAYERS.include?(layer.downcase)
  end

  # Why a driving adapter of module `own` may not name ref, or nil if it may.
  def thin_violation(ref, own)
    return ("a storage or network client" if storage_or_client?(ref.name)) unless ref.resolved

    layer = inner_layer(ref.resolved, own)
    "its own #{layer.downcase}: call Application instead" if layer
  end

  def violations_in(mod)
    DRIVING_LAYERS.flat_map { refs_in(mod, it) }.filter_map do |ref|
      why = thin_violation(ref, camelize(mod))
      "#{ref.file.delete_prefix("#{ROOT}/")}:#{ref.line} names #{ref.name} (#{why})" if why
    end
  end

  def test_driving_adapters_name_only_their_application_layer_and_no_storage_or_client
    violations = modules.flat_map { violations_in(it) }

    assert_empty violations, "#{violations.size} violation(s) of: driving adapters parse the input, call " \
                             "Application and map the result\n  #{violations.join("\n  ")}"
  end

  # Guard: the checker itself must tell the cases apart, or the rule above is silently wrong.
  def test_guard_allows_the_adapters_own_tools_and_the_application_layer
    allowed = [["ApplicationController", nil], ["ActiveJob::Base", nil], %w[Billing Billing], %w[Notes Notes],
               ["Application::Service", "Billing::Application::Service"],
               ["Mappers::InvoiceJson", "Billing::Mappers::InvoiceJson"]]

    assert_empty(allowed.filter_map { thin_violation(Ref.new(*it), "Billing") })
  end

  def test_guard_refuses_inner_layers_and_storage
    banned = [["ActiveRecord::Base", nil], ["::Faraday", nil],
              ["Domain::Model::Invoice", "Billing::Domain::Model::Invoice"],
              ["Infrastructure::Repositories::InvoiceRecord", "Billing::Infrastructure::Repositories::InvoiceRecord"]]

    expected = ["a storage or network client", "a storage or network client",
                "its own domain: call Application instead", "its own infrastructure: call Application instead"]

    assert_equal(expected, banned.map { thin_violation(Ref.new(*it), "Billing") })
  end
end
