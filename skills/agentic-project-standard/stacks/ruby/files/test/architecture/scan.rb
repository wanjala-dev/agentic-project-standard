# frozen_string_literal: true

# Static constant-reference scanner for the architecture tests. Parses files with Prism (Ruby's own parser)
# and loads no application code, so a file with side effects at load time can never break these tests.
#
# Ruby has no imports: code reaches other code by naming constants. A reference is resolved the way Ruby
# does it, innermost lexical scope first, against the constants app/modules defines (Zeitwerk: one file per
# constant, path = name). A reference that resolves to nothing there is external (core, a gem, Rails).
require "prism"

module ArchitectureScan
  ROOT = File.expand_path("../..", __dir__)
  MODULES_DIR = File.join(ROOT, "app", "modules")
  Ref = Data.define(:file, :line, :name, :resolved)

  module_function

  def camelize(segment) = segment.split("_").map(&:capitalize).join

  def constant_for(path)
    File.join(File.dirname(path), File.basename(path, ".rb")).delete_prefix("#{MODULES_DIR}/")
        .split("/").map { camelize(it) }.join("::")
  end

  SHARED = %w[shared_kernel shared_platform].freeze

  # The bounded contexts: every directory in app/modules except the shared kernel and platform.
  def modules
    Dir.children(MODULES_DIR).select { File.directory?(File.join(MODULES_DIR, it)) && !SHARED.include?(it) }.sort
  end

  def ruby_files(dir) = Dir.glob(File.join(dir, "**", "*.rb"))

  # Every constant app/modules defines: each file's own constant, its directories' namespaces, and
  # constants assigned or defined inside files (Note = Data.define(...), nested classes).
  def known_constants
    @known_constants ||= ruby_files(MODULES_DIR).each_with_object(Set.new) do |file, known|
      parts = constant_for(file).split("::")
      parts.size.times { known << parts[0..it].join("::") }
      Definitions.new(known).visit(Prism.parse_file(file).value)
    end
  end

  def references(file, known = known_constants)
    collector = References.new(file, known)
    collector.visit(Prism.parse_file(file).value)
    collector.refs
  end

  def resolve(name, nesting, known)
    if name.start_with?("::")
      absolute = name.delete_prefix("::")
      return known.include?(absolute.split("::").first) ? absolute : nil
    end

    nesting.size.downto(0) do |depth|
      candidate = (nesting.first(depth) + [name]).join("::")
      return candidate if known.include?(candidate)
    end
    nil
  end

  def full_name(node)
    case node
    when Prism::ConstantReadNode then node.name.to_s
    when Prism::ConstantPathNode
      node.parent.nil? ? "::#{node.name}" : "#{full_name(node.parent)}::#{node.name}"
    end
  end

  # Records definitions so constants defined inside files count as known.
  class Definitions < Prism::Visitor
    def initialize(known)
      @known = known
      @nesting = []
      super()
    end

    def visit_module_node(node) = nest(node) { super }
    def visit_class_node(node) = nest(node) { super }

    def visit_constant_write_node(node)
      @known << (@nesting + [node.name.to_s]).join("::")
      super
    end

    private

    def nest(node)
      name = ArchitectureScan.full_name(node.constant_path).delete_prefix("::")
      @nesting.concat(name.split("::"))
      @known << @nesting.join("::")
      yield
    ensure
      @nesting.pop(name.split("::").size)
    end
  end

  # Collects every constant reference in a file with its resolution.
  class References < Prism::Visitor
    attr_reader :refs

    def initialize(file, known)
      @file = file
      @known = known
      @nesting = []
      @refs = []
      super()
    end

    def visit_module_node(node) = nest(node) { visit(node.body) }

    def visit_class_node(node)
      visit(node.superclass) # `class A < B`: B resolves in the enclosing scope, not inside A
      nest(node) { visit(node.body) }
    end

    def visit_constant_read_node(node) = record(node)
    # The whole path is one reference; its parts are not visited again.
    def visit_constant_path_node(node) = record(node)

    private

    def record(node)
      name = ArchitectureScan.full_name(node)
      @refs << Ref.new(file: @file, line: node.location.start_line, name:,
                       resolved: ArchitectureScan.resolve(name, @nesting, @known))
    end

    def nest(node)
      parts = ArchitectureScan.full_name(node.constant_path).delete_prefix("::").split("::")
      @nesting.concat(parts)
      yield
    ensure
      @nesting.pop(parts.size)
    end
  end
end
