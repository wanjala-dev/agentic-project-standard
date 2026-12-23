# The remote state: one KMS key for encryption at rest and for OpenTofu's own state and plan
# encryption, and one bucket for every root's state (one key per root).

resource "aws_kms_key" "state" {
  description             = "${local.project}: OpenTofu state and plan encryption"
  enable_key_rotation     = true
  deletion_window_in_days = 30
}

resource "aws_kms_alias" "state" {
  name          = local.state_kms_key
  target_key_id = aws_kms_key.state.key_id
}

module "state_bucket" {
  source = "../modules/s3-bucket"

  name        = local.state_bucket
  kms_key_arn = aws_kms_key.state.arn

  # Old state versions are the undo button: keep them for a year.
  noncurrent_version_days = 365
}
