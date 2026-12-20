variable "domain" {
  description = "The domain mail comes from, e.g. app.togglenest.com."
  type        = string
}

variable "cloudflare_zone_id" {
  type = string
}
