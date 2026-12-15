output "arn" {
  description = "ARN of the validated certificate. Only known once validation has finished."
  value       = aws_acm_certificate_validation.this.certificate_arn
}
