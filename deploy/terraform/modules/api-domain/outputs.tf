output "domain_name" {
  description = "CloudFront's own hostname, for the DNS record."
  value       = aws_cloudfront_distribution.this.domain_name
}
