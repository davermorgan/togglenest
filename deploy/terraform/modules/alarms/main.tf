# Tells someone when an environment goes wrong (ADR 0023): an email for any
# Lambda error or throttle, and for a run of 5xx answers from the API.
# Without an email address the alarms still show in CloudWatch.

resource "aws_sns_topic" "alerts" {
  name = "${var.name}-alerts"
}

# AWS emails a link to confirm the subscription; until it's followed,
# nothing is sent.
resource "aws_sns_topic_subscription" "email" {
  count = nonsensitive(var.email != null) ? 1 : 0

  topic_arn = aws_sns_topic.alerts.arn
  protocol  = "email"
  endpoint  = var.email
}

locals {
  # Errors are crashes and timeouts; throttles mean requests were turned away.
  lambda_alarms = merge([
    for f in var.function_names : {
      "${f}-errors"    = { function = f, metric = "Errors", what = "failed (crashed or timed out)" }
      "${f}-throttles" = { function = f, metric = "Throttles", what = "was throttled" }
    }
  ]...)
}

resource "aws_cloudwatch_metric_alarm" "lambda" {
  for_each = local.lambda_alarms

  alarm_name        = each.key
  alarm_description = "${each.value.function} ${each.value.what} in the last 5 minutes."
  namespace         = "AWS/Lambda"
  metric_name       = each.value.metric
  dimensions        = { FunctionName = each.value.function }

  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = 1
  treat_missing_data  = "notBreaching"

  alarm_actions = [aws_sns_topic.alerts.arn]
  ok_actions    = [aws_sns_topic.alerts.arn]
}

# A service can answer 5xx without its Lambda failing, such as when it
# can't reach the database.
resource "aws_cloudwatch_metric_alarm" "api_5xx" {
  alarm_name        = "${var.name}-api-5xx"
  alarm_description = "The API answered 5xx at least ${var.api_5xx_threshold} times in 5 minutes."
  namespace         = "AWS/ApiGateway"
  metric_name       = "5xx"
  dimensions        = { ApiId = var.api_id }

  statistic           = "Sum"
  period              = 300
  evaluation_periods  = 1
  comparison_operator = "GreaterThanOrEqualToThreshold"
  threshold           = var.api_5xx_threshold
  treat_missing_data  = "notBreaching"

  alarm_actions = [aws_sns_topic.alerts.arn]
  ok_actions    = [aws_sns_topic.alerts.arn]
}
