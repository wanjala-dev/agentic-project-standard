terraform {
  required_version = "~> 1.13"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.75"
    }
  }

  # The state of bootstrap itself lives in the bucket it creates. The first apply runs on local state
  # and then moves it here (docs/runbooks/bootstrap.md). The bucket encrypts it at rest with the state
  # key (SSE-KMS); unlike live/, there is no client-side encryption, because the key doesn't exist yet
  # on the first run. This state holds no secrets: a bucket, a key, an OIDC provider and two roles.
  backend "s3" {
    bucket       = local.state_bucket
    key          = "bootstrap/terraform.tfstate"
    region       = local.region
    encrypt      = true
    kms_key_id   = local.state_kms_key
    use_lockfile = true
  }
}
