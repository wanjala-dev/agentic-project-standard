output "id" {
  description = "The bucket name."
  value       = aws_s3_bucket.this.id
}

output "arn" {
  description = "The bucket ARN, for IAM policies."
  value       = aws_s3_bucket.this.arn
}
