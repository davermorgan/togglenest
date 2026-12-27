# The dev environment (ADR 0009): applied by CI on every push to main, to
# try changes before prod. Its data is for testing.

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
    mongodbatlas = {
      source  = "mongodb/mongodbatlas"
      version = "~> 2.22"
    }
    archive = {
      source  = "hashicorp/archive"
      version = "~> 2.8"
    }
  }

  # The bucket comes from bootstrap and is passed at init:
  #   terraform init -backend-config="bucket=<TF_STATE_BUCKET>" -backend-config="region=<AWS_REGION>"
  backend "s3" {
    key          = "envs/dev/terraform.tfstate"
    encrypt      = true
    use_lockfile = true
  }
}

provider "aws" {
  region = var.aws_region

  default_tags {
    tags = {
      Project     = "togglenest"
      Environment = "dev"
      ManagedBy   = "terraform"
    }
  }
}

# CloudFront's certificates live in us-east-1.
provider "aws" {
  alias  = "us_east_1"
  region = "us-east-1"

  default_tags {
    tags = {
      Project     = "togglenest"
      Environment = "dev"
      ManagedBy   = "terraform"
    }
  }
}

# Reads MONGODB_ATLAS_CLIENT_ID and MONGODB_ATLAS_CLIENT_SECRET.
provider "mongodbatlas" {}

# Reads CLOUDFLARE_API_TOKEN. Only used with a domain.
provider "cloudflare" {}

module "environment" {
  source = "../../modules/environment"
  providers = {
    aws           = aws
    aws.us_east_1 = aws.us_east_1
  }

  name         = "${var.name_prefix}-dev"
  lambda_dir   = "${path.root}/../../../../build/lambda"
  atlas_org_id = var.atlas_org_id
  atlas_region = var.atlas_region
  domain = var.domain_name == "" ? null : {
    name               = var.domain_name
    api_name           = var.api_domain_name == "" ? null : var.api_domain_name
    cloudflare_zone_id = var.cloudflare_zone_id
  }
  # Dev is never public: its pages ask for a password first (ADR 0019).
  site_password       = var.site_password
  sign_up             = var.sign_up
  max_members         = var.max_members
  operators           = var.operators
  operator_acr        = var.operator_acr
  ses_email           = var.ses_email
  alert_email         = nonsensitive(var.alert_email == "") ? null : var.alert_email
  deletion_protection = false

  environment   = "dev"
  app_version   = var.app_version
  app_commit    = var.app_commit
  repository    = var.repository
  console_links = var.console_links
}
