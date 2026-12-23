# Roots pin OpenTofu and providers to a compatible range (~>) and commit .terraform.lock.hcl with the
# hashes for every platform the team and CI run on (scripts/check.sh lockfile).
terraform {
  required_version = "~> 1.13"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.75"
    }
  }

  # One state per environment, in the bucket bootstrap/ created. use_lockfile: S3-native locking (no
  # DynamoDB table). The bucket also encrypts at rest with the same KMS key.
  backend "s3" {
    bucket       = local.state_bucket
    key          = "live/${local.environment}/terraform.tfstate"
    region       = local.region
    encrypt      = true
    kms_key_id   = local.state_kms_key
    use_lockfile = true
  }

  # OpenTofu encrypts the state and saved plan files itself before they leave this machine, with a data
  # key from KMS. enforced = true: it refuses to write either one unencrypted.
  encryption {
    key_provider "aws_kms" "state" {
      kms_key_id = local.state_kms_key
      region     = local.region
      key_spec   = "AES_256"
    }

    method "aes_gcm" "state" {
      keys = key_provider.aws_kms.state
    }

    state {
      method   = method.aes_gcm.state
      enforced = true
    }

    plan {
      method   = method.aes_gcm.state
      enforced = true
    }
  }
}
