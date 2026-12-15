output "state_bucket" {
  description = "Set as the TF_STATE_BUCKET repository variable."
  value       = aws_s3_bucket.state.bucket
}

output "deploy_role_arns" {
  description = "Set each as AWS_ROLE_ARN in its GitHub environment."
  value       = { for env, role in aws_iam_role.deploy : env => role.arn }
}
