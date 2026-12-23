# The account that holds the state, and the repository allowed to plan and apply. One of the two kinds
# of place a literal account ID may appear (the other is live/<env>/env.tf).
locals {
  project = "__PROJECT_NAME__"
  owner   = "platform-team"

  account_id = "111111111111" # PLACEHOLDER: the AWS account that holds the state
  region     = "us-east-1"

  # owner/repo on GitHub: only its workflows can assume the plan and apply roles.
  github_repository = "example-org/__PROJECT_NAME__"

  state_bucket  = "${local.project}-tofu-state-${local.account_id}"
  state_kms_key = "alias/${local.project}-tofu-state"
}
