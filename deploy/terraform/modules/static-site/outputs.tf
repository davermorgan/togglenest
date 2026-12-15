output "bucket" {
  description = "Where CI uploads the built web app."
  value       = aws_s3_bucket.this.bucket
}

output "distribution_id" {
  description = "For CI to invalidate after an upload."
  value       = aws_cloudfront_distribution.this.id
}

output "domain_name" {
  description = "CloudFront's own hostname, for DNS records or as the site's address without a domain."
  value       = aws_cloudfront_distribution.this.domain_name
}
