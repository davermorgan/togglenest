# Set in CI from the `site` GitHub environment's variables, as TF_VAR_<name>.

variable "aws_region" {
  type    = string
  default = "eu-west-2"
}

variable "name_prefix" {
  type    = string
  default = "togglenest"
}

variable "domain_name" {
  description = "The site's domain, e.g. togglenest.com. Its www redirects to it."
  type        = string
}

variable "cloudflare_zone_id" {
  description = "The Cloudflare zone of domain_name."
  type        = string
}
