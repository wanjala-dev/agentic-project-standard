variable "apply_policy_arns" {
  description = <<-EOT
    Managed policies for the apply role. PowerUserAccess manages everything except IAM and
    Organizations; add a narrower policy of your own when the live roots need to manage IAM.
  EOT
  type        = list(string)
  default     = ["arn:aws:iam::aws:policy/PowerUserAccess"]
}

variable "apply_environments" {
  description = "GitHub environments whose jobs may assume the apply role (each with required reviewers)."
  type        = list(string)
  default     = ["dev", "prod"]
}
