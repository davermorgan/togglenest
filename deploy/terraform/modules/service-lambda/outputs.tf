output "function_name" {
  value = aws_lambda_function.this.function_name
}

output "arn" {
  value = aws_lambda_function.this.arn
}

output "invoke_arn" {
  description = "For API Gateway's integration."
  value       = aws_lambda_function.this.invoke_arn
}

output "role_arn" {
  description = "The function's role, which is also its Atlas database user (ADR 0003)."
  value       = aws_iam_role.this.arn
}
