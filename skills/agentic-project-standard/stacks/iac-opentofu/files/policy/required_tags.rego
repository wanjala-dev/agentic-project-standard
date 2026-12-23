# METADATA
# title: Required default tags
# description: >-
#   Every AWS provider configuration sets default_tags with the tags this repo requires, so every
#   resource can be traced to a project, an environment and an owner.
# scope: package
# related_resources:
#   - https://registry.terraform.io/providers/hashicorp/aws/latest/docs#default_tags-configuration-block
#   - https://docs.aws.amazon.com/whitepapers/latest/tagging-best-practices/tagging-best-practices.html
# custom:
#   id: APS-IAC-0002
#   avd_id: APS-IAC-0002
#   severity: HIGH
#   short_code: required-default-tags
#   recommended_actions: >-
#     Add the missing keys to the provider's default_tags. Take their values from locals in env.tf:
#     a value that depends on an input variable is unknown to the scanner and counts as missing.
#   input:
#     selector:
#       - type: cloud
package user.aps.required_tags

import rego.v1

# Change this set to fit your organisation's tagging policy.
required_tags := {"Project", "Environment", "Owner", "ManagedBy"}

deny contains res if {
	some p in input.aws.meta.tfproviders
	tags := object.get(object.get(p, "defaulttags", {}), "tags", {})
	present := {k | some k, v in object.get(tags, "value", {}); v != ""}
	missing := required_tags - present
	count(missing) > 0
	res := result.new(
		sprintf("aws provider default_tags is missing required tags: %v", [sort(missing)]),
		p,
	)
}
