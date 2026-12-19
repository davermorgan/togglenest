output "topic_arn" {
  description = "The SNS topic alerts go to."
  value       = aws_sns_topic.alerts.arn
}
