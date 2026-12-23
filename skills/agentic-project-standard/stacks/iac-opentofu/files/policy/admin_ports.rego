# METADATA
# title: No admin ports open to the internet
# description: >-
#   SSH (22) and RDP (3389) must not accept traffic from 0.0.0.0/0 or ::/0. trivy's built-in check covers
#   ingress blocks inside aws_security_group; this one covers the standalone rule resources.
# scope: package
# schemas:
#   - input: schema["terraform-raw"]
# related_resources:
#   - https://docs.aws.amazon.com/securityhub/latest/userguide/ec2-controls.html#ec2-13
#   - https://docs.aws.amazon.com/systems-manager/latest/userguide/session-manager.html
# custom:
#   id: APS-IAC-0003
#   avd_id: APS-IAC-0003
#   severity: CRITICAL
#   short_code: no-public-admin-ports
#   recommended_actions: >-
#     Reach instances through SSM Session Manager (no inbound port at all), or allow only a known CIDR
#     such as a VPN range.
#   input:
#     selector:
#       - type: terraform-raw
package user.aps.admin_ports

import rego.v1

admin_ports := {22, 3389}

world := {"0.0.0.0/0", "::/0"}

value(block, name) := block.attributes[name].value if block.attributes[name].known

# Every protocol means every port.
covers(block, _) if value(block, "ip_protocol") in {"-1", "all"}

covers(block, _) if value(block, "protocol") in {"-1", "all"}

covers(block, port) if {
	value(block, "from_port") <= port
	port <= value(block, "to_port")
}

# aws_vpc_security_group_ingress_rule: one CIDR per rule.
open_to_world(block) if {
	block.type == "aws_vpc_security_group_ingress_rule"
	some attr in ["cidr_ipv4", "cidr_ipv6"]
	value(block, attr) in world
}

# aws_security_group_rule: type = "ingress" with CIDR lists.
open_to_world(block) if {
	block.type == "aws_security_group_rule"
	value(block, "type") == "ingress"
	some attr in ["cidr_blocks", "ipv6_cidr_blocks"]
	some cidr in value(block, attr)
	cidr in world
}

deny contains res if {
	some m in input.modules
	some block in m.blocks
	block.kind == "resource"
	open_to_world(block)
	some port in admin_ports
	covers(block, port)
	res := result.new(sprintf("%s.%s opens port %d to the internet", [block.type, block.name, port]), block)
}
