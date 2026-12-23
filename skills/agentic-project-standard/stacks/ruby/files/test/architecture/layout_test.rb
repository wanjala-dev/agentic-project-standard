# frozen_string_literal: true

# The module layout of docs/architecture/architecture.md §3: which layers a module may have, and what each
# layer may contain. A module's tests live in test/modules/<module>/{unit,integration}/, where Rails runs them.
require "minitest/autorun"
require_relative "scan"

class LayoutTest < Minitest::Test
  include ArchitectureScan

  ALLOWED = %w[api mappers cli workers application domain infrastructure].freeze
  INSIDE = {
    "application" => %w[service.rb commands.rb queries.rb events.rb use_cases ports handlers providers],
    "domain" => %w[model events.rb services.rb policies.rb errors.rb],
    "infrastructure" => %w[repositories adapters outbox]
  }.freeze
  REQUIRED = %w[application].freeze
  TEST_KINDS = %w[unit integration].freeze

  def assert_none(violations, rule)
    assert_empty violations, "#{violations.size} violation(s) of: #{rule}\n  #{violations.join("\n  ")}"
  end

  def entries(*path) = Dir.children(File.join(MODULES_DIR, *path)).reject { it.start_with?(".") }

  def test_every_module_has_a_public_file_and_the_required_layers
    missing = modules.reject do |m|
      File.file?(File.join(MODULES_DIR, "#{m}.rb")) && REQUIRED.all? { File.directory?(File.join(MODULES_DIR, m, it)) }
    end

    assert_none missing, "a module needs app/modules/<module>.rb and #{REQUIRED.join(', ')}/"
  end

  def test_modules_contain_only_section_3_layers
    unknown = modules.flat_map { |m| (entries(m) - ALLOWED).map { "#{m}/#{it}" } }

    assert_none unknown, "a module's top level is limited to #{ALLOWED.join(', ')} (architecture.md §3)"
  end

  def unknown_in(mod, layer)
    return [] unless File.directory?(File.join(MODULES_DIR, mod, layer))

    (entries(mod, layer) - INSIDE.fetch(layer)).map { "#{mod}/#{layer}/#{it}" }
  end

  def test_layers_contain_only_section_3_names
    unknown = modules.flat_map { |m| INSIDE.keys.flat_map { unknown_in(m, it) } }

    assert_none unknown, "names inside a layer follow architecture.md §3"
  end

  def test_module_tests_are_unit_or_integration
    dir = File.join(ROOT, "test", "modules")
    kinds = Dir.glob(File.join(dir, "*", "*")).map { it.delete_prefix("#{dir}/") }
    bad = kinds.reject { TEST_KINDS.include?(it.split("/").last) }

    assert_none bad, "test/modules/<module>/ holds unit/ (no database) and integration/ (real infrastructure)"
  end
end
