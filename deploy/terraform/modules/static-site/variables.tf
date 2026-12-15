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

variable "certificate_arn" {
  description = "A us-east-1 certificate for the aliases. Null without a domain."
  type        = string
  default     = null
}
