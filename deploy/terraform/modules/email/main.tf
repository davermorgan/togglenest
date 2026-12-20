# Sends the environment's sign-in emails through Amazon SES from its own
# domain (ADR 0026): the domain's SES identity, and the DNS records in
# Cloudflare that let mail servers trust it. Only with a domain.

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

data "aws_region" "current" {}

locals {
  mail_from = "mail.${var.domain}"
}

resource "aws_sesv2_email_identity" "this" {
  email_identity = var.domain
}

# Easy DKIM: SES signs each message, and these three records publish its keys.
resource "cloudflare_dns_record" "dkim" {
  count = 3

  zone_id = var.cloudflare_zone_id
  name    = "${aws_sesv2_email_identity.this.dkim_signing_attributes[0].tokens[count.index]}._domainkey.${var.domain}"
  type    = "CNAME"
  content = "${aws_sesv2_email_identity.this.dkim_signing_attributes[0].tokens[count.index]}.dkim.amazonses.com"
  ttl     = 1
  proxied = false
  comment = "SES DKIM for ${var.domain}. Managed by Terraform."
}

# Bounces go to mail.<domain>, which passes SPF in line with the From address.
resource "aws_sesv2_email_identity_mail_from_attributes" "this" {
  email_identity         = aws_sesv2_email_identity.this.email_identity
  mail_from_domain       = local.mail_from
  behavior_on_mx_failure = "USE_DEFAULT_VALUE"
}

resource "cloudflare_dns_record" "mail_from_mx" {
  zone_id  = var.cloudflare_zone_id
  name     = local.mail_from
  type     = "MX"
  content  = "feedback-smtp.${data.aws_region.current.region}.amazonses.com"
  priority = 10
  ttl      = 1
  comment  = "SES MAIL FROM for ${var.domain}. Managed by Terraform."
}

resource "cloudflare_dns_record" "mail_from_spf" {
  zone_id = var.cloudflare_zone_id
  name    = local.mail_from
  type    = "TXT"
  content = "\"v=spf1 include:amazonses.com ~all\""
  ttl     = 1
  comment = "SES MAIL FROM for ${var.domain}. Managed by Terraform."
}

# Tells mail servers what to do with mail that claims to be from the domain
# but fails DKIM and SPF. Nothing else sends from it.
resource "cloudflare_dns_record" "dmarc" {
  zone_id = var.cloudflare_zone_id
  name    = "_dmarc.${var.domain}"
  type    = "TXT"
  content = "\"v=DMARC1; p=quarantine; adkim=r; aspf=r\""
  ttl     = 1
  comment = "DMARC for ${var.domain}. Managed by Terraform."
}
