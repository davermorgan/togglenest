variable "aws_region" {
  type    = string
  default = "eu-west-2"
}

variable "name_prefix" {
  type    = string
  default = "togglenest"
}

variable "github_repository" {
  description = "The repository that deploys, as owner/name."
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
