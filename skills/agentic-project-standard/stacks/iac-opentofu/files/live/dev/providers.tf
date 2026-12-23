# Provider configuration lives only in roots; modules inherit it.
provider "aws" {
  region = local.region

  # Refuse to run against any other account: a wrong profile or role fails before anything changes.
  allowed_account_ids = [local.account_id]

  # Every resource gets these tags. policy/required_tags.rego fails the gate if one is missing.
  default_tags {
    tags = {
      Project     = local.project
      Environment = local.environment
      Owner       = local.owner
      ManagedBy   = "opentofu"
    }
  }
}
