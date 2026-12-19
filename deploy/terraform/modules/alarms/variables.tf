variable "name" {
  description = "The environment's name, e.g. togglenest-prod."
  type        = string
}

variable "email" {
  description = "Where alerts go. Null for none."
  type        = string
  sensitive   = true
  default     = null
}

variable "function_names" {
  description = "The environment's Lambdas."
  type        = list(string)
}

variable "api_id" {
  description = "The HTTP API's ID."
  type        = string
}

variable "api_5xx_threshold" {
  description = "5xx answers in 5 minutes that count as trouble."
  type        = number
  default     = 5
}
