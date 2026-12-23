# What this environment is made of: modules from ../../modules, wired together. Keep resources here to
# the glue a module can't own (like the key below, shared by everything in the environment).

resource "aws_kms_key" "data" {
  description             = "${local.project} ${local.environment}: data at rest"
  enable_key_rotation     = true
  deletion_window_in_days = 30
}

resource "aws_kms_alias" "data" {
  name          = "alias/${local.project}-${local.environment}-data"
  target_key_id = aws_kms_key.data.key_id
}

module "artifacts" {
  source = "../../modules/s3-bucket"

  name        = "${local.project}-${local.environment}-artifacts-${local.account_id}"
  kms_key_arn = aws_kms_key.data.arn
}
