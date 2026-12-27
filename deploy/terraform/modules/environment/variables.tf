variable "name" {
  description = "Prefix for everything in the environment, e.g. togglenest-dev."
  type        = string
}

variable "lambda_dir" {
  description = "Where .github/scripts/build-lambdas.sh put the services' binaries."
  type        = string
}

variable "atlas_org_id" {
  description = "Atlas organisation ID (24 hex characters)."
  type        = string
}

variable "atlas_region" {
  description = "Atlas region for the cluster: one with M0, near the AWS region."
  type        = string
  default     = "EU_WEST_1"
}

variable "domain" {
  description = "The web app's hostname, optionally the API's own (ADR 0015), and the Cloudflare zone they're in. Null: CloudFront's own address, no Cloudflare needed."
  type = object({
    name               = string
    api_name           = optional(string)
    cloudflare_zone_id = string
  })
  default = null
}

variable "site_password" {
  description = "If set, the web app's pages ask for it before anything else (ADR 0019). Not the API. Null: the pages are public."
  type        = string
  default     = null
  sensitive   = true
}

variable "sign_up" {
  description = "Who may join: invite (with an invite code, for the beta) or open (ADR 0006)."
  type        = string
  default     = "invite"

  validation {
    condition     = contains(["invite", "open"], var.sign_up)
    error_message = "sign_up is invite or open."
  }
}

variable "limits" {
  description = "What each organisation can have (ADR 0032): projects, flags and SDK keys in each project, and evaluation requests a second with each SDK key, for each running copy of flags. Keep ten times that rate within the whole API's burst (modules/http-api)."
  type = object({
    projects            = number
    flags               = number
    sdk_keys            = number
    requests_per_second = number
  })
  default = { projects = 10, flags = 200, sdk_keys = 10, requests_per_second = 10 }
}

variable "max_members" {
  description = "How many people an organisation can have, counting invites waiting: 1 to 100 (ADR 0028)."
  type        = number
  default     = 100

  validation {
    condition     = var.max_members >= 1 && var.max_members <= 100
    error_message = "max_members is from 1 to 100."
  }
}

variable "operator_acr" {
  description = "The acr values a sign-in needs for operator operations (ADR 0029). Empty for any sign-in."
  type        = list(string)
  default     = []
}

variable "operators" {
  description = "Subs of the people who run the deployment: they join without a code and make invite codes."
  type        = list(string)
  default     = []
}

variable "cors_origins" {
  description = "Origins browsers may evaluate flags from over OFREP (ADR 0007). [\"*\"] lets any site with an SDK key."
  type        = list(string)
  default     = ["*"]
}

variable "deletion_protection" {
  description = "Protect the user pool and the database cluster from deletion. On for prod."
  type        = bool
  default     = true
}

variable "alert_email" {
  description = "Where the environment's alarms send email (ADR 0023). Null for none."
  type        = string
  sensitive   = true
  default     = null
}

variable "ses_email" {
  description = "Send sign-in emails through SES from the domain (ADR 0026). Needs a domain, and the account's SES production access."
  type        = bool
  default     = false

  validation {
    condition     = !var.ses_email || var.domain != null
    error_message = "ses_email needs a domain."
  }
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

variable "environment" {
  description = "Which environment this is: dev or prod."
  type        = string
}
