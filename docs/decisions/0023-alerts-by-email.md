# 0023. A budget and alarms that send email

- Status: Accepted
- Date: 2026-12-19

## Context

The hosted service runs on AWS with nobody watching it (ADR 0009). Telemetry is wired in (ADR 0010) but needs a backend, and nothing told anyone when a service failed or when spending rose. API Gateway's throttling caps cost (ADR 0009), but a mistake in Terraform, or a runaway resource outside it, wouldn't be caught until the bill came.

## Decision

- **A monthly budget for the AWS account**, made by `bootstrap`: an email when actual spend passes 80%, and when AWS forecasts it'll pass 100%. $10 to start. A budget covers a whole account, and dev and prod share one, so it's set up once there, not in each environment. It's optional, for self-hosters.
- **CloudWatch alarms in each environment**, in `modules/alarms`: any Lambda error or throttle in five minutes, and five or more 5xx answers from the API in five minutes. They send to an SNS topic per environment, which emails `ALERT_EMAIL` when it's set, and again when the alarm clears.
- **The address is a GitHub secret** and a sensitive Terraform variable, so it stays out of the public Actions logs.
- **Email is enough for now.** No pager, chat or on-call: there's one person to tell.

## Consequences

- The free tier covers it: ten alarms and two budgets cost nothing, nor do SNS emails at this volume.
- Each address has to confirm its SNS subscription from AWS's email before alerts arrive.
- Any Lambda error alerts, even one. If that's noisy, raise the threshold rather than ignore the emails.
- Dev's alarms can send too. Leaving dev's `ALERT_EMAIL` unset keeps them in CloudWatch only.
- Atlas sends its own alerts to the organisation's owners; these don't repeat them.
