# frozen_string_literal: true

# Architecture rules (docs/architecture/architecture.md §1-3), enforced statically. A module's public API is
# app/modules/<module>.rb; everything under app/modules/<module>/ is private to it.
require "minitest/autorun"
require "tmpdir"
require_relative "scan"

class BoundariesTest < Minitest::Test
  include ArchitectureScan

  # Frameworks and IO the domain must not name (and application/, outside providers/).
  IO_ROOTS = %w[ActiveRecord ActiveJob ActionController ActionDispatch ActionMailer ActiveStorage Rails
                ApplicationRecord ApplicationController ApplicationJob PG Net Faraday Redis Aws Stripe].freeze
  SHARED_ROOTS = %w[SharedKernel SharedPlatform].freeze

  def known = ArchitectureScan.known_constants

  def refs_in(mod, layer) = ruby_files(File.join(MODULES_DIR, mod, layer)).flat_map { references(it) }

  def where(ref) = "#{ref.file.delete_prefix("#{ROOT}/")}:#{ref.line} names #{ref.name}"

  def assert_none(violations, rule)
    assert_empty violations, "#{violations.size} violation(s) of: #{rule}\n  #{violations.join("\n  ")}"
  end

  def io?(ref) = IO_ROOTS.include?(ref.name.delete_prefix("::").split("::").first)

  def domain_violation?(ref, own)
    return io?(ref) unless ref.resolved

    root = ref.resolved.split("::").first
    !(ref.resolved == own || ref.resolved.start_with?("#{own}::") || SHARED_ROOTS.include?(root))
  end

  def test_domain_names_only_its_own_domain_the_shared_kernel_and_no_frameworks
    violations = modules.flat_map do |m|
      own = "#{camelize(m)}::Domain"
      refs_in(m, "domain").select { domain_violation?(it, own) }.map { where(it) }
    end

    assert_none violations, "domain is pure"
  end

  def test_application_names_no_infrastructure_api_or_io_outside_providers
    violations = modules.flat_map do |m|
      adapters = ["#{camelize(m)}::Infrastructure", "#{camelize(m)}::Api"]
      refs = refs_in(m, "application").reject { it.file.include?("/providers/") }
      refs.select { it.resolved ? it.resolved.start_with?(*adapters) : io?(it) }.map { where(it) }
    end

    assert_none violations, "wire adapters in application/providers/"
  end

  def module_files(mod)
    (ruby_files(File.join(MODULES_DIR, mod)) + [File.join(MODULES_DIR, "#{mod}.rb")]).select { File.file?(it) }
  end

  # Every reference from one module into another: [module, target module constant, reference].
  def cross_refs
    names = modules.map { camelize(it) }
    modules.flat_map do |m|
      module_files(m).flat_map { references(it) }.filter_map do |r|
        target = r.resolved&.split("::")&.first
        [m, target, r] if names.include?(target) && target != camelize(m)
      end
    end
  end

  # Constants a module's public file defines directly: the only ones other modules may name.
  def public_constants(mod)
    file = File.join(MODULES_DIR, "#{mod}.rb")
    names = Set[camelize(mod)]
    Definitions.new(names).visit(Prism.parse_file(file).value) if File.file?(file)
    names
  end

  def test_modules_talk_only_through_each_others_public_file
    publics = modules.to_h { [camelize(it), public_constants(it)] }
    violations = cross_refs.reject { |_, target, r| publics.fetch(target).include?(r.resolved) }.map { where(it[2]) }

    assert_none violations, "name another module only through app/modules/<module>.rb"
  end

  # Depth-first search; returns the first cycle found from node, as a path, or nil.
  def cycle_from(node, graph, state, path = [])
    return path + [node] if state[node] == :open
    return nil if state[node] == :done

    state[node] = :open
    cycle = graph.fetch(node).lazy.filter_map { cycle_from(it, graph, state, path + [node]) }.first
    state[node] = :done
    cycle
  end

  def test_modules_form_a_dag
    graph = modules.to_h { [camelize(it), Set.new] }
    cross_refs.each { |m, target, _| graph[camelize(m)] << target }
    state = {}
    cycles = graph.keys.filter_map { cycle_from(it, graph, state) }.map { it.join(" -> ") }

    assert_none cycles, "modules form a DAG"
  end

  # Guards: the scanner itself must resolve the way Ruby does, or every rule above is silently wrong.
  def test_guard_resolves_lexically
    known = Set["Billing", "Billing::Domain", "Billing::Domain::Invoice", "Billing::Infrastructure"]
    cases = {
      ["Domain::Invoice", %w[Billing Application]] => "Billing::Domain::Invoice",
      ["Infrastructure", %w[Billing Domain Model]] => "Billing::Infrastructure",
      ["ActiveRecord::Base", %w[Billing Domain]] => nil,
      ["::Billing", []] => "Billing"
    }

    assert_equal(cases.values, cases.keys.map { |name, nesting| resolve(name, nesting, known) })
  end

  def test_guard_finds_constant_references
    Dir.mktmpdir do |dir|
      file = File.join(dir, "x.rb")
      File.write(file, <<~RUBY)
        module Billing
          module Domain
            class X < ActiveRecord::Base
              Infrastructure::Y
            end
          end
        end
      RUBY
      names = references(file, Set["Billing", "Billing::Domain", "Billing::Infrastructure", "Billing::Infrastructure::Y"])

      assert_equal({ "ActiveRecord::Base" => nil, "Infrastructure::Y" => "Billing::Infrastructure::Y" },
                   names.to_h { [it.name, it.resolved] }.except("Billing", "Domain", "X"))
    end
  end
end
