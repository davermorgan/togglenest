output "identity_arn" {
  description = "For Cognito's source_arn."
  value       = aws_sesv2_email_identity.this.arn
}

output "from_address" {
  description = "Who sign-in emails come from."
  value       = "Togglenest <no-reply@${var.domain}>"
}
