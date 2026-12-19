variable "aws_region" {
  type    = string
  default = "eu-west-2"
}

variable "name_prefix" {
  type    = string
  default = "togglenest"
}

variable "github_repository" {
  description = "The repository that deploys, as the start of the sub in its OIDC tokens after repo: (owner/name, or owner@id/name@id for repositories made since July 2026). See docs/development/infrastructure.md."
  type        = string
}

variable "environments" {
  description = "GitHub environments that deploy, each with its own role."
  type        = list(string)
  default     = ["dev", "prod"]
}

variable "create_github_oidc_provider" {
  description = "Make the account's GitHub OIDC provider. False if it already has one."
  type        = bool
  default     = true
}

variable "budget_email" {
  description = "Where budget alerts go (ADR 0023). Null for no budget."
  type        = string
  default     = null
}

variable "monthly_budget_usd" {
  description = "The account's monthly budget, in US dollars."
  type        = number
  default     = 10
}
