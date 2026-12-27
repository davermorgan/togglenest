# One whole Togglenest environment on AWS (ADR 0009): sign-in, the API and
# its Lambdas, the database, and the web app. envs/dev and envs/prod are
# this with different settings. A domain is optional: without one the site
# is on CloudFront's own *.cloudfront.net address.

terraform {
  required_providers {
    aws = {
      source                = "hashicorp/aws"
      configuration_aliases = [aws.us_east_1]
    }
    cloudflare = {
      source = "cloudflare/cloudflare"
    }
    mongodbatlas = {
      source = "mongodb/mongodbatlas"
    }
    archive = {
      source = "hashicorp/archive"
    }
  }
}

locals {
  has_domain     = var.domain != null
  has_api_domain = try(var.domain.api_name, null) != null
  # Where people use the web app, and the API on /api of it.
  site_url = local.has_domain ? "https://${var.domain.name}" : "https://${module.site.domain_name}"
  # The base URL for OFREP providers (ADR 0015).
  sdk_base_url = local.has_api_domain ? "https://${var.domain.api_name}/flags" : "${local.site_url}/api/flags"
}

module "mongodb" {
  source = "../mongodb-atlas"

  name   = var.name
  org_id = var.atlas_org_id
  region = var.atlas_region

  termination_protection = var.deletion_protection
}

locals {
  # Services sign in to Atlas with their Lambda's role: no passwords.
  mongodb_uri = "${module.mongodb.srv_address}/?authSource=%24external&authMechanism=MONGODB-AWS&retryWrites=true&w=majority"
}

data "aws_region" "current" {}

# What operators see in the admin console (ADR 0034).
locals {
  about = {
    TOGGLENEST_VERSION     = var.app_version
    TOGGLENEST_COMMIT      = var.app_commit
    TOGGLENEST_ENVIRONMENT = var.environment
  }

  region      = data.aws_region.current.region
  aws_console = "https://${local.region}.console.aws.amazon.com"
  # Log groups' names, escaped as CloudWatch's addresses have them.
  logs = "${local.aws_console}/cloudwatch/home?region=${local.region}#logsV2:log-groups/log-group/$252Faws$252Flambda$252F"
  actions = var.repository == "" ? [] : [
    "Deploys https://github.com/${var.repository}/actions/workflows/deploy-${var.environment}.yml",
    "Security scans https://github.com/${var.repository}/actions/workflows/security.yml",
  ]
  links = concat([
    "Alarms ${local.aws_console}/cloudwatch/home?region=${local.region}#alarmsV2:?search=${var.name}",
    "Logs from identity ${local.logs}${var.name}-identity",
    "Logs from flags ${local.logs}${var.name}-flags",
    "Database https://cloud.mongodb.com/v2/${module.mongodb.project_id}#/clusters/detail/${module.mongodb.cluster_name}",
    "User pool ${local.aws_console}/cognito/v2/idp/user-pools/${module.users.id}/user-management/users?region=${local.region}",
    "Budgets https://console.aws.amazon.com/costmanagement/home#/budgets",
  ], local.actions, [var.console_links])
}

module "identity" {
  source = "../service-lambda"

  name   = "${var.name}-identity"
  binary = "${var.lambda_dir}/identity/bootstrap"
  environment = merge(local.about, {
    MONGODB_URI           = local.mongodb_uri
    MONGODB_DATABASE      = "identity"
    IDENTITY_SIGN_UP      = var.sign_up
    IDENTITY_MAX_MEMBERS  = var.max_members
    IDENTITY_OPERATORS    = join(",", var.operators)
    IDENTITY_OPERATOR_ACR = join(",", var.operator_acr)
    # As the operator, through the API, to delete an organisation's flags
    # (ADR 0030).
    IDENTITY_FLAGS_URL = "${module.api.endpoint}/api/flags"
    IDENTITY_SDK_URL   = local.sdk_base_url
    IDENTITY_LINKS     = join("\n", local.links)
  })
  mongodb = {
    project_id   = module.mongodb.project_id
    cluster_name = module.mongodb.cluster_name
    database     = "identity"
  }
}

module "flags" {
  source = "../service-lambda"

  name   = "${var.name}-flags"
  binary = "${var.lambda_dir}/flags/bootstrap"
  environment = merge(local.about, {
    MONGODB_URI      = local.mongodb_uri
    MONGODB_DATABASE = "flags"
    # As the caller, through the API, like any client (ADR 0005).
    FLAGS_IDENTITY_URL = "${module.api.endpoint}/api/identity"
    # Unless an operator gives an organisation its own (ADR 0032).
    FLAGS_MAX_PROJECTS            = var.limits.projects
    FLAGS_MAX_FLAGS               = var.limits.flags
    FLAGS_MAX_SDK_KEYS            = var.limits.sdk_keys
    FLAGS_MAX_REQUESTS_PER_SECOND = var.limits.requests_per_second
  })
  mongodb = {
    project_id   = module.mongodb.project_id
    cluster_name = module.mongodb.cluster_name
    database     = "flags"
  }
}

module "users" {
  source = "../user-pool"

  name                = var.name
  domain_prefix       = var.name
  urls                = distinct(["${local.site_url}/", "https://${module.site.domain_name}/"])
  deletion_protection = var.deletion_protection
  email               = var.ses_email ? { identity_arn = module.email[0].identity_arn, from_address = module.email[0].from_address } : null
}

# The domain's SES identity and its DNS records, made whenever there's a
# domain. Cognito sends through it only once ses_email is on: until AWS
# gives the account production access, SES sends only to verified addresses
# (ADR 0026).
module "email" {
  count  = local.has_domain ? 1 : 0
  source = "../email"

  domain             = var.domain.name
  cloudflare_zone_id = var.domain.cloudflare_zone_id
}

module "api" {
  source = "../http-api"

  name      = var.name
  issuer    = module.users.issuer
  audiences = [module.users.client_id]
  services = {
    identity = { function_name = module.identity.function_name, invoke_arn = module.identity.invoke_arn }
    flags    = { function_name = module.flags.function_name, invoke_arn = module.flags.invoke_arn }
  }
  open_paths   = ["flags/ofrep"]
  cors_origins = var.cors_origins
}

module "certificate" {
  count  = local.has_domain ? 1 : 0
  source = "../certificate"
  providers = {
    aws = aws.us_east_1
  }

  primary_name = var.domain.name
  names = {
    for name in compact([var.domain.name, var.domain.api_name]) : name => var.domain.cloudflare_zone_id
  }
}

module "site" {
  source = "../static-site"

  name            = var.name
  api_hostname    = module.api.hostname
  aliases         = local.has_domain ? [var.domain.name] : []
  certificate_arn = local.has_domain ? module.certificate[0].arn : null
  password        = var.site_password
  # Sign-in: the issuer's metadata and keys, and the token endpoint.
  connect_origins = [
    regex("^https://[^/]+", module.users.issuer),
    module.users.sign_in_origin,
  ]
}

module "api_domain" {
  count  = local.has_api_domain ? 1 : 0
  source = "../api-domain"

  name            = var.name
  domain_name     = var.domain.api_name
  api_hostname    = module.api.hostname
  certificate_arn = module.certificate[0].arn
}

resource "cloudflare_dns_record" "api" {
  count = local.has_api_domain ? 1 : 0

  zone_id = var.domain.cloudflare_zone_id
  name    = var.domain.api_name
  type    = "CNAME"
  content = module.api_domain[0].domain_name
  ttl     = 1
  proxied = false
  comment = "Togglenest ${var.name}. Managed by Terraform."
}

resource "cloudflare_dns_record" "site" {
  count = local.has_domain ? 1 : 0

  zone_id = var.domain.cloudflare_zone_id
  name    = var.domain.name
  type    = "CNAME"
  content = module.site.domain_name
  ttl     = 1
  proxied = false
  comment = "Togglenest ${var.name}. Managed by Terraform."
}

module "alarms" {
  source = "../alarms"

  name           = var.name
  email          = var.alert_email
  function_names = [module.identity.function_name, module.flags.function_name]
  api_id         = module.api.id
}
