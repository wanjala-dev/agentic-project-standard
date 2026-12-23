provider "aws" {
  region              = local.region
  allowed_account_ids = [local.account_id]

  default_tags {
    tags = {
      Project     = local.project
      Environment = "shared"
      Owner       = local.owner
      ManagedBy   = "opentofu"
    }
  }
}
