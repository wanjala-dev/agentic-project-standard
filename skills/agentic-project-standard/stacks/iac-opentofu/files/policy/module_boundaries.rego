# METADATA
# title: Module boundaries
# description: >-
#   Modules are self-contained: no provider configuration of their own, and no calls into another
#   module's directory. Roots compose modules by their top-level directory only.
# scope: package
# schemas:
#   - input: schema["terraform-raw"]
# related_resources:
#   - https://opentofu.org/docs/language/modules/develop/providers/
#   - https://docs.aws.amazon.com/prescriptive-guidance/latest/terraform-aws-provider-best-practices/structure.html
# custom:
#   id: APS-IAC-0001
#   avd_id: APS-IAC-0001
#   severity: HIGH
#   short_code: module-boundaries
#   recommended_actions: >-
#     Move provider blocks to the root (live/<env>/providers.tf) and pass providers in. Call modules
#     from roots as ../../modules/<name>, never a path inside a module or a sibling module.
#   input:
#     selector:
#       - type: terraform-raw
package user.aps.module_boundaries

import rego.v1

in_module(block) if startswith(block.__defsec_metadata.filepath, "modules/")

# The module directory a file belongs to: modules/<name>/...
module_dir(block) := concat("/", array.slice(split(block.__defsec_metadata.filepath, "/"), 0, 2))

local_source(block) := block.attributes.source.value if {
	block.attributes.source.known
	startswith(block.attributes.source.value, ".")
}

deny contains res if {
	some m in input.modules
	some block in m.blocks
	block.kind == "provider"
	in_module(block)
	res := result.new(
		sprintf("%s configures provider %q; only roots configure providers (the module inherits the caller's)", [module_dir(block), block.name]),
		block,
	)
}

# A module calling a sibling by relative path couples the two; compose them in a root instead.
deny contains res if {
	some m in input.modules
	some block in m.blocks
	block.kind == "module"
	in_module(block)
	src := local_source(block)
	startswith(src, "../")
	res := result.new(
		sprintf("%s calls %q outside its own directory; compose modules in a root, not inside a module", [module_dir(block), src]),
		block,
	)
}

# A root may use a module only through its top-level directory (its variables and outputs), never a
# subdirectory of it.
deny contains res if {
	some m in input.modules
	some block in m.blocks
	block.kind == "module"
	not in_module(block)
	src := local_source(block)
	parts := split(src, "/")
	some i
	parts[i] == "modules"
	count(parts) > i + 2
	res := result.new(
		sprintf("module %q reaches inside a module (%s); use the module's top-level directory", [block.name, src]),
		block,
	)
}
