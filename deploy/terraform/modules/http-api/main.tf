# API Gateway HTTP API (ADR 0009): the same job as the local gateway in
# gateway/ (ADR 0004). Every route under /api/<service>/ needs a valid token
# from the user pool; libs/go/lambdahttp then sets X-User-Id from its `sub`
# (ADR 0006). Open routes, like OFREP's, need no token: the service checks
# SDK keys itself (ADR 0007). API Gateway picks the most specific route, so
# open routes win over their service's catch-all.

terraform {
  required_providers {
    aws = {
      source = "hashicorp/aws"
    }
  }
}

resource "aws_apigatewayv2_api" "this" {
  name          = var.name
  protocol_type = "HTTP"
  description   = "Togglenest's API, on /api"

  # For OFREP from browsers on other origins (ADR 0007). It applies to every
  # route, but the management routes take a bearer token, never a cookie, so
  # another origin can't use someone's session.
  dynamic "cors_configuration" {
    for_each = length(var.cors_origins) > 0 ? [1] : []
    content {
      allow_origins  = var.cors_origins
      allow_methods  = ["GET", "POST", "OPTIONS"]
      allow_headers  = ["content-type", "authorization", "x-api-key", "if-none-match"]
      expose_headers = ["etag", "retry-after"]
      max_age        = 3600
    }
  }
}

resource "aws_apigatewayv2_authorizer" "jwt" {
  api_id           = aws_apigatewayv2_api.this.id
  name             = "jwt"
  authorizer_type  = "JWT"
  identity_sources = ["$request.header.Authorization"]

  jwt_configuration {
    issuer   = var.issuer
    audience = var.audiences
  }
}

resource "aws_apigatewayv2_integration" "service" {
  for_each = var.services

  api_id                 = aws_apigatewayv2_api.this.id
  integration_type       = "AWS_PROXY"
  integration_uri        = each.value.invoke_arn
  payload_format_version = "2.0"
}

resource "aws_apigatewayv2_route" "service" {
  for_each = var.services

  api_id             = aws_apigatewayv2_api.this.id
  route_key          = "ANY /api/${each.key}/{proxy+}"
  target             = "integrations/${aws_apigatewayv2_integration.service[each.key].id}"
  authorization_type = "JWT"
  authorizer_id      = aws_apigatewayv2_authorizer.jwt.id
}

locals {
  # "flags/ofrep" belongs to the flags service.
  open = { for path in var.open_paths : path => split("/", path)[0] }
}

resource "aws_apigatewayv2_route" "open" {
  for_each = local.open

  api_id    = aws_apigatewayv2_api.this.id
  route_key = "ANY /api/${each.key}/{proxy+}"
  target    = "integrations/${aws_apigatewayv2_integration.service[each.value].id}"
}

resource "aws_lambda_permission" "service" {
  for_each = var.services

  statement_id  = "api-gateway"
  action        = "lambda:InvokeFunction"
  function_name = each.value.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.this.execution_arn}/*/*"
}

# A customer-managed KMS key costs a monthly fee; AWS-managed keys already
# encrypt it (ADR 0009, and Checkov skips the same checks in .checkov.yaml).
resource "aws_cloudwatch_log_group" "access" { # nosemgrep: terraform.aws.security.aws-cloudwatch-log-group-unencrypted.aws-cloudwatch-log-group-unencrypted
  name              = "/aws/apigateway/${var.name}"
  retention_in_days = var.log_retention_days
}

resource "aws_apigatewayv2_stage" "default" {
  api_id      = aws_apigatewayv2_api.this.id
  name        = "$default"
  auto_deploy = true

  # A cap on cost and on connections to the database (ADR 0009).
  default_route_settings {
    throttling_burst_limit = var.throttle.burst
    throttling_rate_limit  = var.throttle.rate
  }

  # No query strings or headers: they can hold SDK keys or customers' data.
  access_log_settings {
    destination_arn = aws_cloudwatch_log_group.access.arn
    format = jsonencode({
      requestId = "$context.requestId"
      routeKey  = "$context.routeKey"
      status    = "$context.status"
      latencyMs = "$context.responseLatency"
      sub       = "$context.authorizer.claims.sub"
      error     = "$context.authorizer.error"
    })
  }
}
