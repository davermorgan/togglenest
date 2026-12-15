variable "name" {
  type = string
}

variable "issuer" {
  description = "The OpenID Connect issuer whose tokens are accepted."
  type        = string
}

variable "audiences" {
  description = "Accepted token audiences: for Cognito access tokens, the web app's client ID (checked against client_id)."
  type        = list(string)
}

variable "services" {
  description = "Each service's Lambda, by the name in its path: /api/<name>/."
  type = map(object({
    function_name = string
    invoke_arn    = string
  }))
}

variable "open_paths" {
  description = "Paths under /api/ that need no token, each starting with its service's name, e.g. [\"flags/ofrep\"] (ADR 0007)."
  type        = list(string)
  default     = []
}

variable "cors_origins" {
  description = "Origins browsers may call the API from, or [\"*\"]. Empty: no CORS."
  type        = list(string)
  default     = []
}

variable "throttle" {
  description = "Requests per second, steady and in bursts, across the whole API."
  type = object({
    rate  = number
    burst = number
  })
  default = { rate = 50, burst = 100 }
}

variable "log_retention_days" {
  type    = number
  default = 14
}
