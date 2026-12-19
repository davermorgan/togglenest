output "endpoint" {
  description = "The API's own URL, e.g. https://abc123.execute-api.eu-west-2.amazonaws.com."
  value       = aws_apigatewayv2_api.this.api_endpoint
}

output "hostname" {
  description = "The endpoint's hostname, for CloudFront's origin."
  value       = replace(aws_apigatewayv2_api.this.api_endpoint, "https://", "")
}

output "id" {
  description = "The API's ID, for its CloudWatch metrics."
  value       = aws_apigatewayv2_api.this.id
}
