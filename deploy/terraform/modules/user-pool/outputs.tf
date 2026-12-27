data "aws_region" "current" {}

output "id" {
  value = aws_cognito_user_pool.this.id
}

output "issuer" {
  description = "The pool's OpenID Connect issuer, for the API's authorizer and the web app."
  value       = "https://cognito-idp.${data.aws_region.current.region}.amazonaws.com/${aws_cognito_user_pool.this.id}"
}

output "sign_in_origin" {
  description = "Where the managed login pages and the token endpoint are, for the web app's content security policy."
  value       = "https://${aws_cognito_user_pool_domain.this.domain}.auth.${data.aws_region.current.region}.amazoncognito.com"
}

output "client_id" {
  description = "The web app's client ID: VITE_OIDC_CLIENT_ID, and the API's accepted audience."
  value       = aws_cognito_user_pool_client.web.id
}
