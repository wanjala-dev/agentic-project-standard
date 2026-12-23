# Set these as repository variables (settings > secrets and variables > actions > variables):
#   AWS_PLAN_ROLE_ARN, AWS_APPLY_ROLE_ARN, AWS_REGION. They are identifiers, not secrets.
output "plan_role_arn" {
  description = "Repository variable AWS_PLAN_ROLE_ARN."
  value       = aws_iam_role.plan.arn
}

output "apply_role_arn" {
  description = "Repository variable AWS_APPLY_ROLE_ARN."
  value       = aws_iam_role.apply.arn
}

output "state_bucket" {
  description = "The state bucket (live/<env>/env.tf: state_bucket)."
  value       = module.state_bucket.id
}

output "state_kms_key_alias" {
  description = "The state key's alias (live/<env>/env.tf: state_kms_key)."
  value       = aws_kms_alias.state.name
}
