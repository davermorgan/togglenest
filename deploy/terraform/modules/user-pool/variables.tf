variable "name" {
  type = string
}

variable "domain_prefix" {
  description = "Prefix for the managed sign-in pages, <prefix>.auth.<region>.amazoncognito.com. Unique per region across AWS."
  type        = string
}

variable "urls" {
  description = "The web app's addresses, each ending in /: where sign-in and sign-out return to."
  type        = list(string)
}

variable "deletion_protection" {
  description = "Stop Terraform deleting the pool, and everyone's sign-ins with it. On for prod."
  type        = bool
  default     = true
}

variable "email" {
  description = "Send sign-in emails through SES (ADR 0026): the identity's ARN and the From address. Null for Cognito's own sender."
  type = object({
    identity_arn = string
    from_address = string
  })
  default = null
}
