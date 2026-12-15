variable "primary_name" {
  description = "The certificate's main hostname. Must also be a key of names."
  type        = string
}

variable "names" {
  description = "Every hostname on the certificate, mapped to the ID of the Cloudflare zone it's in."
  type        = map(string)

  validation {
    condition     = length(var.names) > 0
    error_message = "A certificate needs at least one name."
  }
}
