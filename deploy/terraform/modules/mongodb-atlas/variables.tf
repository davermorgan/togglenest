variable "name" {
  description = "Name of the Atlas project and of its cluster."
  type        = string
}

variable "org_id" {
  description = "Atlas organisation ID (24 hex characters), from the ATLAS_ORG_ID repository variable."
  type        = string

  validation {
    condition     = can(regex("^[0-9a-f]{24}$", var.org_id))
    error_message = "org_id must be the organisation's ID (24 hex characters, under Organization Settings in Atlas), not its name."
  }
}

variable "region" {
  description = "Atlas region name for the cluster. Pick one that offers M0, near your AWS region."
  type        = string
  default     = "EU_WEST_1"
}

variable "termination_protection" {
  description = "Stop Atlas deleting the cluster until this is turned off (ADR 0024)."
  type        = bool
  default     = false
}
