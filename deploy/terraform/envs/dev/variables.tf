# Set in CI from the GitHub environment's variables, as TF_VAR_<name>.

variable "aws_region" {
  type    = string
  default = "eu-west-2"
}

variable "name_prefix" {
  description = "Prefix for every resource name. Change it if you run your own copy in an account that already has a togglenest."
  type        = string
  default     = "togglenest"
}

variable "atlas_org_id" {
  type = string
}

variable "atlas_region" {
  type    = string
  default = "EU_WEST_1"
}

variable "domain_name" {
  description = "The web app's hostname, e.g. app.example.com. Empty: CloudFront's own address."
  type        = string
  default     = ""
}

variable "api_domain_name" {
  description = "The API's own hostname for apps, e.g. api.example.com, in the same zone (ADR 0015). Empty: /api on the web app's. Needs domain_name."
  type        = string
  default     = ""

  validation {
    condition     = var.api_domain_name == "" || var.domain_name != ""
    error_message = "api_domain_name needs domain_name."
  }
}

variable "cloudflare_zone_id" {
  description = "The Cloudflare zone of domain_name. Only with a domain."
  type        = string
  default     = ""
}

variable "site_password" {
  description = "The password dev's pages ask for, with the username togglenest, so the public never sees them (ADR 0019). From the dev environment's SITE_PASSWORD secret. Required: dev is never public."
  type        = string
  sensitive   = true

  validation {
    condition     = length(var.site_password) >= 12
    error_message = "Set the dev environment's SITE_PASSWORD secret (at least 12 characters): dev is never public (ADR 0019)."
  }
}

variable "sign_up" {
  type    = string
  default = "invite"
}

variable "max_members" {
  description = "How many people an organisation can have, counting invites waiting (ADR 0028)."
  type        = number
  default     = 100
}

variable "operators" {
  description = "Subs of the deployment's operators."
  type        = list(string)
  default     = []
}

variable "operator_acr" {
  description = "The acr values a sign-in needs for operator operations (ADR 0029). Empty for any sign-in."
  type        = list(string)
  default     = []
}

variable "alert_email" {
  description = "Where alarms send email (ADR 0023). Empty for none."
  type        = string
  sensitive   = true
  default     = ""
}

variable "ses_email" {
  description = "Send sign-in emails through SES (ADR 0026)."
  type        = bool
  default     = false
}

variable "app_version" {
  description = "The version being deployed, such as v1.2.0, for operators to see (ADR 0034)."
  type        = string
  default     = ""
}

variable "app_commit" {
  description = "The commit being deployed."
  type        = string
  default     = ""
}

variable "repository" {
  description = "The GitHub repository that deploys this, as owner/name, for the console's links. Empty for none."
  type        = string
  default     = ""
}

variable "console_links" {
  description = "More links for the admin console, one a line: a name and then a URL."
  type        = string
  default     = ""
}
