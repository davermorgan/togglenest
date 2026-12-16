# The public site, togglenest.com (ADR 0017): its built files in a private S3
# bucket, served by CloudFront on the domain and its www. Separate from the
# environments, with its own state, so it deploys without touching the
# product. Self-hosted deployments don't need it.

terraform {
  required_version = "~> 1.17"

  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 6.70"
    }
    cloudflare = {
      source  = "cloudflare/cloudflare"
      version = "~> 5.29"
    }
  }

  # The bucket comes from bootstrap and is passed at init:
  #   terraform init -backend-config="bucket=<TF_STATE_BUCKET>" -backend-config="region=<AWS_REGION>"
  backend "s3" {
    key          = "site/terraform.tfstate"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = local.tags
  }
}

# CloudFront's certificates live in us-east-1.
provider "aws" {
  alias  = "us_east_1"
  region = "us-east-1"

  default_tags {
    tags = local.tags
  }
}

# Reads CLOUDFLARE_API_TOKEN.
provider "cloudflare" {}

locals {
  name  = "${var.name_prefix}-site"
  names = [var.domain_name, "www.${var.domain_name}"]
  tags = {
    Project     = "togglenest"
    Environment = "site"
    ManagedBy   = "terraform"
  }
}

resource "aws_s3_bucket" "this" {
  bucket_prefix = "${local.name}-"
  force_destroy = true # only built files: CI puts them back
}

resource "aws_s3_bucket_public_access_block" "this" {
  bucket                  = aws_s3_bucket.this.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

data "aws_iam_policy_document" "bucket" {
  statement {
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.this.arn}/*"]

    principals {
      type        = "Service"
      identifiers = ["cloudfront.amazonaws.com"]
    }

    condition {
      test     = "StringEquals"
      variable = "AWS:SourceArn"
      values   = [aws_cloudfront_distribution.this.arn]
    }
  }
}

resource "aws_s3_bucket_policy" "this" {
  bucket = aws_s3_bucket.this.id
  policy = data.aws_iam_policy_document.bucket.json
}

module "certificate" {
  source = "../modules/certificate"
  providers = {
    aws = aws.us_east_1
  }

  primary_name = var.domain_name
  names        = { for name in local.names : name => var.cloudflare_zone_id }
}

resource "aws_cloudfront_origin_access_control" "this" {
  name                              = local.name
  origin_access_control_origin_type = "s3"
  signing_behavior                  = "always"
  signing_protocol                  = "sigv4"
}

# Sends www to the bare domain, and finds each page's index.html.
resource "aws_cloudfront_function" "this" {
  name    = local.name
  runtime = "cloudfront-js-2.0"
  publish = true
  code    = file("${path.module}/viewer-request.js")
}

data "aws_cloudfront_cache_policy" "optimised" {
  name = "Managed-CachingOptimized"
}

# The site has no scripts, forms or frames (ADR 0016), so it allows none.
# Highlighted code has inline styles.
resource "aws_cloudfront_response_headers_policy" "this" {
  name = local.name

  security_headers_config {
    content_security_policy {
      content_security_policy = file("${path.module}/content-security-policy.txt")
      override                = true
    }

    content_type_options {
      override = true
    }

    frame_options {
      frame_option = "DENY"
      override     = true
    }

    referrer_policy {
      referrer_policy = "strict-origin-when-cross-origin"
      override        = true
    }

    strict_transport_security {
      access_control_max_age_sec = 31536000
      override                   = true
    }
  }
}

resource "aws_cloudfront_distribution" "this" {
  enabled             = true
  is_ipv6_enabled     = true
  comment             = local.name
  default_root_object = "index.html"
  aliases             = local.names
  price_class         = "PriceClass_100"

  origin {
    origin_id                = "site"
    domain_name              = aws_s3_bucket.this.bucket_regional_domain_name
    origin_access_control_id = aws_cloudfront_origin_access_control.this.id
  }

  default_cache_behavior {
    target_origin_id           = "site"
    viewer_protocol_policy     = "redirect-to-https"
    allowed_methods            = ["GET", "HEAD"]
    cached_methods             = ["GET", "HEAD"]
    cache_policy_id            = data.aws_cloudfront_cache_policy.optimised.id
    response_headers_policy_id = aws_cloudfront_response_headers_policy.this.id
    compress                   = true

    function_association {
      event_type   = "viewer-request"
      function_arn = aws_cloudfront_function.this.arn
    }
  }

  # S3 answers 403 for a missing file, as CloudFront can't list the bucket.
  custom_error_response {
    error_code         = 403
    response_code      = 404
    response_page_path = "/404.html"
  }

  restrictions {
    geo_restriction {
      restriction_type = "none"
    }
  }

  viewer_certificate {
    acm_certificate_arn      = module.certificate.arn
    ssl_support_method       = "sni-only"
    minimum_protocol_version = "TLSv1.2_2021"
  }
}

# Cloudflare answers the bare domain's CNAME with addresses, so it can sit
# beside the domain's mail records.
resource "cloudflare_dns_record" "this" {
  for_each = toset(local.names)

  zone_id = var.cloudflare_zone_id
  name    = each.key
  type    = "CNAME"
  content = aws_cloudfront_distribution.this.domain_name
  ttl     = 1
  proxied = false
  comment = "Togglenest's public site. Managed by Terraform."
}
