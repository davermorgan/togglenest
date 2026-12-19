variable "name" {
  type = string
}

variable "api_hostname" {
  description = "The HTTP API's hostname, served on /api/*."
  type        = string
}

variable "aliases" {
  description = "The site's own hostnames, if it has a domain. Empty: CloudFront's *.cloudfront.net name only."
  type        = list(string)
  default     = []
}

variable "username" {
  description = "The username for password."
  type        = string
  default     = "togglenest"
}

variable "password" {
  description = "If set, the web app's pages ask for it (HTTP basic auth) before anything else, so the public can't see them (ADR 0019). Not the API. Null: no password."
  type        = string
  default     = null
  sensitive   = true

  validation {
    condition     = var.password == null || try(length(var.password) >= 12, false)
    error_message = "password needs at least 12 characters."
  }
}

variable "certificate_arn" {
  description = "A us-east-1 certificate for the aliases. Null without a domain."
  type        = string
  default     = null
}

variable "connect_origins" {
  description = "Origins the web app fetches from besides its own, for its content security policy: the OpenID Connect provider's issuer and token endpoint."
  type        = list(string)
  default     = []
}
