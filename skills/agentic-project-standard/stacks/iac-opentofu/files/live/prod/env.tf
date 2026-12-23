# This environment's settings, in one place. A literal AWS account ID anywhere except an env.tf fails
# the gate (scripts/check.sh policy), so this file is where you look to see which account a root targets.
# Locals, not variables: OpenTofu evaluates them early, so the backend and encryption blocks can use them,
# and the policy checks see real values instead of unknowns.
locals {
  project     = "__PROJECT_NAME__"
  environment = "prod"
  owner       = "platform-team" # who to ask about these resources (the Owner tag)

  account_id = "111111111111" # PLACEHOLDER: the AWS account this environment lives in
  region     = "us-east-1"

  # Created by bootstrap/ (docs/runbooks/bootstrap.md). Names must match bootstrap/env.tf.
  state_bucket  = "${local.project}-tofu-state-${local.account_id}"
  state_kms_key = "alias/${local.project}-tofu-state"
}
