# Observability

Services send logs, traces and metrics with OpenTelemetry (ADR 0010) when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.

Locally, `task up:observability` adds Grafana's `otel-lgtm` container: open http://localhost:3010. Services in Docker send to it; for one run from source, set `OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:14318`.

## What's recorded

- A span per request, named after its operation in the spec, with the caller and these attributes where they apply: `togglenest.organisation.id`, `togglenest.project.id`, `togglenest.flag.key`, `togglenest.environment`, `togglenest.sdk_key.id`, `togglenest.evaluation.reason`.
- Metrics: `togglenest.flags.evaluations` (by reason, and whether in bulk), `togglenest.flags.changes`, `togglenest.flags.operator.actions` (by action), `togglenest.identity.accounts.joined`, `togglenest.identity.invite_codes.created`, `togglenest.identity.team_invites.created`, `togglenest.identity.members.changes` (by what changed), `togglenest.identity.operator.actions` (by action), and HTTP server metrics.
- JSON logs with the trace and span IDs.

**Never recorded**: evaluation contexts (the customer's users' data), names, emails, operators' reasons, SDK secrets, tokens, query strings.

## Alarms

Each environment on AWS has CloudWatch alarms (ADR 0023): any error or throttle in a service's Lambda, and five or more 5xx answers from the API, in five minutes. They email the environment's `ALERT_EMAIL` secret when it's set, and the account's budget emails the address given to bootstrap. See [infrastructure](infrastructure.md).
