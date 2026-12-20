# One macro service's Lambda (ADR 0009): ARM, the provided.al2023 runtime, and
# the binary from .github/scripts/build-lambdas.sh. With `mongodb` set, it also
# creates the function's Atlas database user: its IAM role, limited to the
# service's own database (ADR 0003).

terraform {
  required_providers {
    aws = {
      source = "hashicorp/aws"
    }
    archive = {
      source = "hashicorp/archive"
    }
    mongodbatlas = {
      source = "mongodb/mongodbatlas"
    }
  }
}

data "aws_iam_policy_document" "assume" {
  statement {
    actions = ["sts:AssumeRole"]

    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "this" {
  name               = var.name
  description        = "The ${var.name} Lambda. Atlas trusts it as a database user (ADR 0003)."
  assume_role_policy = data.aws_iam_policy_document.assume.json
}

# A customer-managed KMS key costs a monthly fee; AWS-managed keys already
# encrypt it (ADR 0009, and Checkov skips the same checks in .checkov.yaml).
resource "aws_cloudwatch_log_group" "this" { # nosemgrep: terraform.aws.security.aws-cloudwatch-log-group-unencrypted.aws-cloudwatch-log-group-unencrypted
  name              = "/aws/lambda/${var.name}"
  retention_in_days = var.log_retention_days
}

data "aws_iam_policy_document" "logs" {
  statement {
    actions   = ["logs:CreateLogStream", "logs:PutLogEvents"]
    resources = ["${aws_cloudwatch_log_group.this.arn}:*"]
  }
}

resource "aws_iam_role_policy" "logs" {
  name   = "logs"
  role   = aws_iam_role.this.id
  policy = data.aws_iam_policy_document.logs.json
}

# The collector reads its backend's token when the function starts (ADR 0010).
data "aws_iam_policy_document" "telemetry" {
  count = var.telemetry == null ? 0 : 1

  statement {
    actions   = ["secretsmanager:GetSecretValue"]
    resources = [var.telemetry.secret_arn]
  }
}

resource "aws_iam_role_policy" "telemetry" {
  count = var.telemetry == null ? 0 : 1

  name   = "telemetry"
  role   = aws_iam_role.this.id
  policy = data.aws_iam_policy_document.telemetry[0].json
}

locals {
  # The code sends to the collector beside it; the collector's config is
  # inline (its yaml: provider), so nothing extra goes in the zip.
  telemetry_environment = var.telemetry == null ? {} : {
    OTEL_EXPORTER_OTLP_ENDPOINT        = "http://localhost:4318"
    OPENTELEMETRY_COLLECTOR_CONFIG_URI = "yaml:${var.telemetry.collector_config}"
  }
}

resource "aws_iam_role_policy" "extra" {
  for_each = var.policies

  name   = each.key
  role   = aws_iam_role.this.id
  policy = each.value
}

data "archive_file" "this" {
  type             = "zip"
  source_file      = var.binary
  output_path      = "${dirname(var.binary)}/lambda.zip"
  output_file_mode = "0755"
}

# No X-Ray: tracing is OpenTelemetry (ADR 0010).
resource "aws_lambda_function" "this" { # nosemgrep: terraform.aws.security.aws-lambda-x-ray-tracing-not-active.aws-lambda-x-ray-tracing-not-active
  function_name = var.name
  role          = aws_iam_role.this.arn
  runtime       = "provided.al2023"
  handler       = "bootstrap"
  architectures = ["arm64"]
  memory_size   = var.memory_mb
  timeout       = var.timeout_seconds

  filename = data.archive_file.this.output_path
  # The binary's hash, not the zip's: zips differ on every build because of
  # file times, but the build is reproducible, so this only changes with the code.
  source_code_hash = filebase64sha256(var.binary)

  layers = var.telemetry == null ? [] : [var.telemetry.layer_arn]

  # AWS-managed keys encrypt it; a customer-managed key costs a monthly fee
  # (ADR 0009). No secrets go here: services sign in to Atlas with IAM.
  environment { # nosemgrep: terraform.aws.security.aws-lambda-environment-unencrypted.aws-lambda-environment-unencrypted
    variables = merge(var.environment, local.telemetry_environment)
  }

  logging_config {
    log_format = "Text"
    log_group  = aws_cloudwatch_log_group.this.name
  }

  depends_on = [aws_iam_role_policy.logs, aws_iam_role_policy.telemetry]
}

resource "mongodbatlas_database_user" "this" {
  count = var.mongodb == null ? 0 : 1

  project_id         = var.mongodb.project_id
  username           = aws_iam_role.this.arn
  auth_database_name = "$external"
  aws_iam_type       = "ROLE"

  roles {
    role_name     = var.mongodb.role
    database_name = var.mongodb.database
  }

  scopes {
    name = var.mongodb.cluster_name
    type = "CLUSTER"
  }
}
