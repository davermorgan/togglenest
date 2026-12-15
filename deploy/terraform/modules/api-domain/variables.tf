variable "name" {
  type = string
}

variable "domain_name" {
  description = "The API's own hostname, e.g. api.example.com."
  type        = string
}

variable "api_hostname" {
  description = "The HTTP API's hostname, where requests go."
  type        = string
}

variable "certificate_arn" {
  description = "A us-east-1 certificate that covers domain_name."
  type        = string
}
