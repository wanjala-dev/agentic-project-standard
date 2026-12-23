# A module states the oldest versions it works with (>=); the root that calls it pins the exact range
# (~>) and the lock file. A module never configures a provider: the caller passes it in.
terraform {
  required_version = ">= 1.8.0"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = ">= 6.0"
    }
  }
}
