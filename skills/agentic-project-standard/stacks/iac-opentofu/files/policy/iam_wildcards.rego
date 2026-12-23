# METADATA
# title: No IAM policy that allows every action
# description: >-
#   An Allow statement with Action "*" (or "*:*") grants full administrator rights on whatever it
#   names. Grant the actions a role needs, on the resources it needs.
# scope: package
# related_resources:
#   - https://docs.aws.amazon.com/IAM/latest/UserGuide/best-practices.html#grant-least-privilege
# custom:
#   id: APS-IAC-0004
#   avd_id: APS-IAC-0004
#   severity: CRITICAL
#   short_code: no-iam-full-wildcard
#   recommended_actions: >-
#     List the service actions instead (for example s3:GetObject), and scope Resource to ARNs. For
#     broad read access, attach the AWS managed ReadOnlyAccess policy.
#   input:
#     selector:
#       - type: cloud
package user.aps.iam_wildcards

import rego.v1

full_wildcard := {"*", "*:*"}

as_list(x) := x if is_array(x)

as_list(x) := [x] if is_string(x)

# Managed policies, and the inline policies of roles, users and groups.
policies contains p if some p in object.get(input.aws.iam, "policies", [])

policies contains p if {
	some kind in ["roles", "users", "groups"]
	some owner in object.get(input.aws.iam, kind, [])
	some p in object.get(owner, "policies", [])
}

deny contains res if {
	some p in policies
	doc := json.unmarshal(p.document.value)
	some st in as_list(doc.Statement)
	object.get(st, "Effect", "Allow") == "Allow"
	some action in as_list(object.get(st, "Action", []))
	action in full_wildcard
	res := result.new(sprintf("IAM policy %q allows every action (%q)", [object.get(object.get(p, "name", {}), "value", ""), action]), p.document)
}
