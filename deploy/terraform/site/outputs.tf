output "url" {
  value = "https://${var.domain_name}"
}

output "bucket" {
  description = "Where CI uploads the built site."
  value       = aws_s3_bucket.this.bucket
}

output "distribution_id" {
  description = "For CI to invalidate after an upload."
  value       = aws_cloudfront_distribution.this.id
}
