output "site_url" {
  description = "Where the web app is."
  value       = local.site_url
}

output "api_endpoint" {
  description = "API Gateway's own address. Apps use sdk_base_url."
  value       = module.api.endpoint
}

output "sdk_base_url" {
  description = "The base URL for OFREP providers (ADR 0015)."
  value       = local.sdk_base_url
}

output "web_bucket" {
  value = module.site.bucket
}

output "distribution_id" {
  value = module.site.distribution_id
}

output "oidc_authority" {
  description = "VITE_OIDC_AUTHORITY for the web app's build."
  value       = module.users.issuer
}

output "oidc_client_id" {
  description = "VITE_OIDC_CLIENT_ID for the web app's build."
  value       = module.users.client_id
}
