variable "name" {
  description = "Function name, also used for its role and log group, e.g. togglenest-dev-flags."
  type        = string
}

variable "binary" {
  description = "Path to the service's bootstrap binary, built by .github/scripts/build-lambdas.sh."
  type        = string
}

variable "environment" {
  description = "Environment variables: the service's whole config (ADR 0004)."
  type        = map(string)
  default     = {}
}

variable "mongodb" {
  description = "If the function uses MongoDB: the Atlas project, cluster and the service's database. Its user is the function's role, with `role` on that database (readWrite unless set)."
  type = object({
    project_id   = string
    cluster_name = string
    database     = string
    role         = optional(string, "readWrite")
  })
  default = null
}

variable "policies" {
  description = "Extra IAM policies for the function's role, by name, e.g. { queue = <policy JSON> }. A map so its keys are known at plan time, even when the policies aren't."
  type        = map(string)
  default     = {}
}

variable "memory_mb" {
  description = "Memory, which also sets CPU. 256 MB keeps TLS handshakes to Atlas quick on a cold start."
  type        = number
  default     = 256
}

variable "timeout_seconds" {
  description = "Under API Gateway's 30-second limit (ADR 0009)."
  type        = number
  default     = 15
}

variable "log_retention_days" {
  type    = number
  default = 14
}

variable "telemetry" {
  description = <<-EOT
    Where the function sends traces, metrics and logs (ADR 0010):
    the OpenTelemetry collector layer runs beside it, takes OTLP from the
    code on localhost and exports it as its config says. The config can
    read the secret (secret_arn) at cold start. null: nothing is exported.
  EOT
  type = object({
    layer_arn        = string
    collector_config = string # YAML or JSON, inline
    secret_arn       = string
  })
  default = null
}
