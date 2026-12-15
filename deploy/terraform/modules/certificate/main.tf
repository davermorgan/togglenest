# An ACM certificate validated by DNS records in Cloudflare (ADR 0009). Only
# used when the environment has a domain.
# Pass the us-east-1 provider for CloudFront and Cognito.

terraform {
  required_providers {
    aws = {
      source = "hashicorp/aws"
    }
    cloudflare = {
      source = "cloudflare/cloudflare"
    }
  }
}

resource "aws_acm_certificate" "this" {
  domain_name               = var.primary_name
  subject_alternative_names = sort([for name in keys(var.names) : name if name != var.primary_name])
  validation_method         = "DNS"

  lifecycle {
    create_before_destroy = true
  }
}

# Keep these for as long as the certificate exists: ACM checks them again at
# every renewal.
resource "cloudflare_dns_record" "validation" {
  for_each = {
    for option in aws_acm_certificate.this.domain_validation_options : option.domain_name => option
  }

  zone_id = var.names[each.key]
  name    = trimsuffix(each.value.resource_record_name, ".")
  type    = each.value.resource_record_type
  content = trimsuffix(each.value.resource_record_value, ".")
  ttl     = 1 # automatic
  proxied = false
  comment = "ACM validation for ${each.key}. Managed by Terraform; don't delete."
}

resource "aws_acm_certificate_validation" "this" {
  certificate_arn         = aws_acm_certificate.this.arn
  validation_record_fqdns = [for record in cloudflare_dns_record.validation : record.name]
}
